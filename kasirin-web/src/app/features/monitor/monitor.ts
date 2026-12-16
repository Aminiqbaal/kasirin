import { HttpClient } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Status {
  database_ok: boolean; database_ms: number; uptime_minutes: number; goroutines: number; memory_mb: number; go_version: string;
  stuck_orders: number; failing_webhooks: string[]; batches_expired: number; batches_soon: number;
}

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Monitoring sistem</h1>
      <div class="flex gap-2"><button class="border px-4 py-2" (click)="load()">Muat ulang</button><span role="status">{{ message() }}</span></div>
      @if (s(); as d) {
        <div class="grid gap-3 sm:grid-cols-3">
          <div class="card p-4" [class.!bg-red-50]="!d.database_ok"><p class="text-sm text-slate-500">Database</p><p class="text-2xl font-extrabold">{{ d.database_ok ? 'Normal' : 'Bermasalah' }}</p><p class="text-xs">{{ d.database_ms }} ms</p></div>
          <div class="card p-4"><p class="text-sm text-slate-500">Server aktif</p><p class="text-2xl font-extrabold">{{ d.uptime_minutes }} mnt</p><p class="text-xs">Mulai ulang saat server tidur atau deploy</p></div>
          <div class="card p-4"><p class="text-sm text-slate-500">Memori / proses</p><p class="text-2xl font-extrabold">{{ d.memory_mb }} MB</p><p class="text-xs">{{ d.goroutines }} goroutine · {{ d.go_version }}</p></div>
        </div>
        <div class="card space-y-1 p-4">
          <h2 class="!mt-0 font-bold">Perlu perhatian</h2>
          <p [class.text-red-600]="d.stuck_orders > 0">{{ d.stuck_orders }} pesanan menunggu pembayaran lebih dari 30 menit</p>
          <p [class.text-red-600]="d.batches_expired > 0">{{ d.batches_expired }} batch bahan sudah kedaluwarsa, {{ d.batches_soon }} segera (7 hari)</p>
          @for (w of d.failing_webhooks; track w) { <p class="text-red-600">Webhook gagal: {{ w }}</p> }
          @if (!d.stuck_orders && !d.batches_expired && !d.failing_webhooks.length) { <p class="text-emerald-700">Tidak ada masalah terdeteksi.</p> }
        </div>
      }
    </main>`,
})
export class Monitor implements OnInit {
  private http = inject(HttpClient);
  s = signal<Status | null>(null);
  message = signal('');

  ngOnInit() { this.load(); }

  load() {
    this.message.set('Memuat...');
    this.http.get<Status>('/api/owner/monitor').subscribe({
      next: (d) => { this.s.set(d); this.message.set(''); }, error: () => this.message.set('Status tidak bisa dibaca.'),
    });
  }
}
