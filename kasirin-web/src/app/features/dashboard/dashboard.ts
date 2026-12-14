import { HttpClient } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Branches } from '../branches/branches';

interface Rank { name: string; value: number }
interface Data {
  sales: number; previous: number; count: number; gross: number; net: number; cash_in: number; cash_out: number;
  labels: string[]; series: number[]; best: Rank[]; methods: Rank[]; customers: Rank[]; branches: Rank[];
  low: { name: string; left: string }[];
  recent: { id: string; total: number; payment_method: string; table_number: string; paid_at: string }[];
}

@Component({
  imports: [Branches, RouterLink],
  template: `
    <main class="space-y-4 p-4">
      <h1 class="text-2xl font-bold">Dashboard</h1>
      <app-branches />
      <div class="flex flex-wrap gap-2">
        @for (p of periods; track p[0]) {
          <button class="chip" [class.!bg-navy]="days() === p[0]" [class.!text-white]="days() === p[0]" (click)="load(+p[0])">{{ p[1] }}</button>
        }
      </div>
      <p role="status">{{ message() }}</p>
      @if (data(); as d) {
        <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          @for (s of stats(); track s[0]) {
            <div class="card border-l-4 !border-l-royal p-4">
              <p class="text-xs font-semibold tracking-wide text-slate-500 uppercase">{{ s[0] }}</p>
              <p class="text-2xl font-extrabold">{{ s[1] }}</p>
              <p class="text-xs text-slate-500">{{ s[2] }}</p>
            </div>
          }
        </div>
        <div class="card p-4">
          <div class="flex items-center justify-between">
            <h2 class="!mt-0 font-bold">Grafik penjualan</h2>
            <select aria-label="Kelompokkan" (change)="group.set($any($event.target).value)">
              <option value="day">Harian</option><option value="week">Mingguan</option><option value="month">Bulanan</option></select>
          </div>
          <div class="mt-3 flex h-44 items-end gap-1">
            @for (b of bars(); track b.label) {
              <div class="flex-1 rounded-t bg-emerald-700" [style.height.%]="b.height" [title]="b.label + ': Rp' + b.value.toLocaleString('id-ID')"></div>
            }
          </div>
          <div class="flex justify-between text-xs text-slate-500"><span>{{ bars()[0]?.label }}</span><span>{{ bars().at(-1)?.label }}</span></div>
        </div>
        <div class="grid gap-3 lg:grid-cols-2">
          @for (l of lists(); track l.title) {
            <div class="card p-4">
              <h2 class="!mt-0 font-bold">{{ l.title }}</h2>
              @for (r of l.rows; track $index) {
                <p class="flex justify-between gap-2 border-b py-2"><span>{{ r[0] }}</span><b [class.text-red-600]="l.alert">{{ r[1] }}</b></p>
              } @empty { <p class="text-sm text-slate-500">Belum ada data.</p> }
            </div>
          }
        </div>
        <a class="underline" routerLink="/owner/reports">Lihat semua transaksi</a>
      }
    </main>`,
})
export class Dashboard implements OnInit {
  private http = inject(HttpClient);
  periods: [number, string][] = [[1, 'Hari ini'], [7, '7 hari'], [30, '30 hari'], [90, '90 hari'], [365, '1 tahun']];
  days = signal(7);
  data = signal<Data | null>(null);
  group = signal('day');
  message = signal('');

  ngOnInit() { this.load(7); }

  load(days: number) {
    this.days.set(days);
    this.message.set('Memuat data...');
    this.http.get<Data>('/api/owner/dashboard', { params: { days } }).subscribe({
      next: (d) => { this.data.set(d); this.message.set(''); },
      error: () => this.message.set('Dashboard gagal dimuat.'),
    });
  }

  private rp = (n: number) => 'Rp' + Math.round(n).toLocaleString('id-ID');

  stats = computed(() => {
    const d = this.data();
    if (!d) return [];
    const change = d.previous ? `${(((d.sales - d.previous) / d.previous) * 100).toFixed(1)}% dari periode sebelumnya` : 'Belum ada pembanding';
    return [
      ['Total omzet', this.rp(d.sales), change], ['Total transaksi', String(d.count), 'Transaksi lunas'],
      ['Rata-rata transaksi', this.rp(d.count ? d.sales / d.count : 0), ''], ['Laba kotor', this.rp(d.gross), 'Setelah HPP'],
      ['Laba bersih', this.rp(d.net), 'Setelah komisi dan beban'], ['Arus kas', this.rp(d.cash_in - d.cash_out), `Masuk ${this.rp(d.cash_in)} · keluar ${this.rp(d.cash_out)}`],
    ];
  });

  bars = computed(() => {
    const d = this.data();
    if (!d) return [];
    const sums = new Map<string, number>();
    d.labels.forEach((date, i) => {
      const key = this.group() === 'month' ? date.slice(0, 7) : this.group() === 'week' ? d.labels[i - (i % 7)] : date;
      sums.set(key, (sums.get(key) ?? 0) + d.series[i]);
    });
    const max = Math.max(1, ...sums.values());
    return [...sums].map(([label, value]) => ({ label, value, height: Math.max(1, (value / max) * 100) }));
  });

  lists = computed(() => {
    const d = this.data();
    if (!d) return [];
    const money = (rows: Rank[]) => rows.map((r) => [r.name, this.rp(r.value)]);
    return [
      { title: 'Produk terlaris', alert: false, rows: d.best.map((r) => [r.name, `${r.value} terjual`]) },
      { title: 'Stok menipis', alert: true, rows: d.low.map((r) => [r.name, r.left]) },
      { title: 'Transaksi terbaru', alert: false, rows: d.recent.map((o) => [`${new Date(o.paid_at).toLocaleString('id-ID')} · ${o.payment_method}`, this.rp(o.total)]) },
      { title: 'Metode pembayaran', alert: false, rows: money(d.methods) },
      { title: 'Pelanggan teratas (sepanjang waktu)', alert: false, rows: money(d.customers) },
      { title: 'Performa cabang', alert: false, rows: money(d.branches) },
    ];
  });
}
