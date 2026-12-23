import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Sched { id: string; frequency: string; email: string; enabled: boolean; last_sent: string }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Laporan terjadwal</h1>
      <p role="status">{{ message() }}</p>
      @if (!ready()) {
        <p class="card !bg-amber-50 p-3 text-sm">Pengiriman email belum aktif di server: {{ smtp() ? '' : 'SMTP belum diatur. ' }}{{ cron() ? '' : 'CRON_SECRET belum diatur. ' }}Jadwal tetap bisa dibuat, tetapi email baru terkirim setelah keduanya diatur (lihat panduan pemasangan).</p>
      }
      <div class="card flex flex-wrap items-end gap-2 p-4">
        <label class="text-sm">Frekuensi<select #freq class="block"><option value="harian">Harian (data kemarin)</option><option value="mingguan">Mingguan (Senin, 7 hari terakhir)</option><option value="bulanan">Bulanan (tanggal 1, bulan lalu)</option></select></label>
        <label class="grow text-sm">Kirim ke email<input #email class="block w-full" type="email" placeholder="owner@contoh.com" /></label>
        <button class="bg-emerald-700 px-4 py-2 text-white" (click)="create(freq.value, email.value)">Tambah jadwal</button>
      </div>
      @for (s of schedules(); track s.id) {
        <article class="flex flex-wrap items-center gap-2 p-3" [class.opacity-60]="!s.enabled">
          <span class="grow"><b>{{ s.frequency }}</b> · {{ s.email }}<br /><span class="text-sm text-slate-500">Terakhir terkirim: {{ s.last_sent || 'belum pernah' }}</span></span>
          <button class="border px-3" (click)="act(s.id, 'test')">Kirim sekarang</button>
          <button class="border px-3" (click)="act(s.id, 'toggle')">{{ s.enabled ? 'Aktif' : 'Nonaktif' }}</button>
          <button class="border px-3 text-red-600" (click)="remove(s.id)">Hapus</button>
        </article>
      } @empty { <p>Belum ada jadwal.</p> }
    </main>`,
})
export class Scheduled implements OnInit {
  private http = inject(HttpClient);
  schedules = signal<Sched[]>([]);
  smtp = signal(false);
  cron = signal(false);
  message = signal('');

  ready = () => this.smtp() && this.cron();

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<{ schedules: Sched[]; smtp: boolean; cron: boolean }>('/api/owner/report-schedules').subscribe({
      next: (d) => { this.schedules.set(d.schedules); this.smtp.set(d.smtp); this.cron.set(d.cron); }, error: this.onError,
    });
  }

  create(frequency: string, email: string) {
    this.http.post('/api/owner/report-schedules', { frequency, email }).subscribe({ next: () => { this.message.set('Jadwal ditambahkan.'); this.load(); }, error: this.onError });
  }

  act(id: string, action: string) {
    this.message.set(action === 'test' ? 'Mengirim...' : '');
    this.http.post(`/api/owner/report-schedules/${id}/${action}`, {}).subscribe({ next: () => { this.message.set(action === 'test' ? 'Email terkirim.' : ''); this.load(); }, error: this.onError });
  }

  remove(id: string) { this.http.delete(`/api/owner/report-schedules/${id}`).subscribe({ next: () => this.load(), error: this.onError }); }
}
