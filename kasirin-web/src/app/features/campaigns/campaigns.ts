import { HttpClient } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Row { name: string; uses: number; discount: number; revenue: number; avg_ticket: number; members: number; new_customers: number; returned: number; return_pct: number; quota: number; used: number; active: boolean }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Analitik kampanye</h1>
      <div class="flex flex-wrap gap-2">
        @for (d of [30, 90, 180, 365]; track d) { <button class="chip" [class.!bg-navy]="days() === d" [class.!text-white]="days() === d" (click)="load(d)">{{ d }} hari</button> }
      </div>
      <p role="status">{{ message() }}</p>
      <p class="card p-3 text-sm">Rata-rata nilai pesanan <b>tanpa promo</b>: Rp{{ baseline().toLocaleString('id-ID') }}. Promo dikelompokkan lewat nama, termasuk voucher dan promo ulang tahun. "Kembali" berarti member itu belanja lagi dalam 30 hari setelah memakai promo.</p>
      @for (r of rows(); track r.name) {
        <article class="space-y-1 p-4">
          <p class="flex flex-wrap items-center justify-between gap-2 font-bold">{{ r.name }}
            <span class="chip">{{ r.active ? 'aktif' : 'tidak aktif / dihapus' }}</span></p>
          <div class="grid gap-2 text-sm sm:grid-cols-4">
            <p>Dipakai<br /><b class="text-lg">{{ r.uses }}×</b>@if (r.quota) { <span class="text-slate-500"> dari kuota {{ r.quota }}</span> }</p>
            <p>Potongan<br /><b class="text-lg">Rp{{ r.discount.toLocaleString('id-ID') }}</b></p>
            <p>Omzet<br /><b class="text-lg">Rp{{ r.revenue.toLocaleString('id-ID') }}</b><br />{{ ratio(r) }}</p>
            <p>Rata-rata pesanan<br /><b class="text-lg" [class.text-emerald-700]="r.avg_ticket > baseline()">Rp{{ r.avg_ticket.toLocaleString('id-ID') }}</b></p>
          </div>
          <p class="text-sm">Member: {{ r.members }} · pelanggan baru: {{ r.new_customers }} · kembali dalam 30 hari: {{ r.returned }} ({{ r.return_pct.toFixed(0) }}%)</p>
        </article>
      } @empty { <p>Belum ada pesanan yang memakai promo pada periode ini.</p> }
    </main>`,
})
export class Campaigns implements OnInit {
  private http = inject(HttpClient);
  rows = signal<Row[]>([]);
  baseline = signal(0);
  days = signal(90);
  message = signal('');

  ngOnInit() { this.load(90); }

  ratio = (r: Row) => (r.discount > 0 ? `Rp${(r.revenue / r.discount).toFixed(1)} omzet per Rp1 potongan` : '');

  load(days: number) {
    this.days.set(days);
    this.message.set('Memuat...');
    this.http.get<{ campaigns: Row[]; baseline_ticket: number }>('/api/owner/campaigns', { params: { days } }).subscribe({
      next: (d) => { this.rows.set(d.campaigns); this.baseline.set(d.baseline_ticket); this.message.set(''); },
      error: () => this.message.set('Gagal memuat analitik kampanye.'),
    });
  }
}
