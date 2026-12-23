import { HttpClient } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';

interface Tally { name: string; qty: number; revenue: number; margin: number }
interface Data {
  products: Tally[]; categories: Tally[]; slow: Tally[]; staff: Tally[]; segments: Record<string, number>;
  clv: { name: string; value: number }[]; turnover: number; stock_value: number; history: number[]; forecast: number[];
}

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Analitik bisnis</h1>
      <div class="flex flex-wrap gap-2">
        @for (d of [7, 30, 90]; track d) { <button class="chip" [class.!bg-navy]="days() === d" [class.!text-white]="days() === d" (click)="load(d)">{{ d }} hari</button> }
        <button class="chip" (click)="exportCsv()">Ekspor CSV (Excel)</button>
        <button class="chip" (click)="print()">Cetak / simpan PDF</button>
      </div>
      <p role="status">{{ message() }}</p>
      @if (data(); as d) {
        <div class="grid gap-3 sm:grid-cols-3">
          <div class="card p-4"><p class="text-sm text-slate-500">Perputaran stok</p><p class="text-2xl font-extrabold">{{ d.turnover }}×</p><p class="text-xs text-slate-500">HPP ÷ nilai stok saat ini</p></div>
          <div class="card p-4"><p class="text-sm text-slate-500">Nilai persediaan</p><p class="text-2xl font-extrabold">Rp{{ d.stock_value.toLocaleString('id-ID') }}</p></div>
          <div class="card p-4"><p class="text-sm text-slate-500">Ramalan 7 hari</p><p class="text-2xl font-extrabold">Rp{{ forecastTotal().toLocaleString('id-ID') }}</p><p class="text-xs text-slate-500">Tren linear, hanya perkiraan</p></div>
        </div>
        <div class="card p-4">
          <h2 class="!mt-0 font-bold">Penjualan harian dan ramalan</h2>
          <div class="flex h-36 items-end gap-px">
            @for (b of bars(); track $index) { <div class="flex-1 rounded-t" [class.bg-emerald-700]="!b.guess" [class.bg-accent]="b.guess" [style.height.%]="b.h"></div> }
          </div>
          <p class="text-xs text-slate-500">Biru: aktual · oranye: ramalan</p>
        </div>
        <div class="grid gap-3 lg:grid-cols-2">
          @for (t of tables(); track t.title) {
            <div class="card p-4">
              <h2 class="!mt-0 font-bold">{{ t.title }}</h2>
              @for (r of t.rows; track $index) { <p class="flex justify-between gap-2 border-b py-1 text-sm"><span>{{ r[0] }}</span><b>{{ r[1] }}</b></p> } @empty { <p class="text-sm text-slate-500">Belum ada data.</p> }
            </div>
          }
        </div>
      }
    </main>`,
})
export class Insights implements OnInit {
  private http = inject(HttpClient);
  data = signal<Data | null>(null);
  days = signal(30);
  message = signal('');
  private rp = (n: number) => 'Rp' + Math.round(n).toLocaleString('id-ID');

  ngOnInit() { this.load(30); }

  load(days: number) {
    this.days.set(days);
    this.message.set('Memuat...');
    this.http.get<Data>('/api/owner/insights', { params: { days } }).subscribe({
      next: (d) => { this.data.set(d); this.message.set(''); }, error: () => this.message.set('Gagal memuat analitik.'),
    });
  }

  forecastTotal = computed(() => this.data()?.forecast.reduce((s, v) => s + v, 0) ?? 0);

  bars = computed(() => {
    const d = this.data();
    if (!d) return [];
    const all = [...d.history.map((v) => ({ v, guess: false })), ...d.forecast.map((v) => ({ v, guess: true }))];
    const max = Math.max(1, ...all.map((a) => a.v));
    return all.map((a) => ({ h: Math.max(1, (a.v / max) * 100), guess: a.guess }));
  });

  private margin = (t: Tally) => (t.margin < 0 ? 'modal belum diisi' : t.margin + '%');

  tables = computed(() => {
    const d = this.data();
    if (!d) return [];
    return [
      { title: 'Produk dan margin (HPP FIFO untuk pesanan baru)', rows: d.products.map((p) => [`${p.name} · ${p.qty}×`, `${this.rp(p.revenue)} · ${this.margin(p)}`]) },
      { title: 'Kategori', rows: d.categories.map((p) => [`${p.name} · ${p.qty}×`, `${this.rp(p.revenue)} · ${this.margin(p)}`]) },
      { title: 'Produk lambat laku (< 3 terjual)', rows: d.slow.map((p) => [p.name, `${p.qty}×`]) },
      { title: 'Kinerja karyawan', rows: d.staff.map((p) => [`${p.name || '(tanpa nama)'} · ${p.qty} transaksi`, this.rp(p.revenue)]) },
      { title: 'Segmen pelanggan', rows: Object.entries(d.segments).map(([k, v]) => [k, String(v)]) },
      { title: 'Nilai pelanggan tertinggi', rows: d.clv.map((p) => [p.name, this.rp(p.value)]) },
    ];
  });

  exportCsv() {
    const lines = this.tables().flatMap((t) => [`"${t.title}"`, ...t.rows.map((r) => `"${r[0]}","${r[1]}"`), '']);
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob(['\ufeff' + lines.join('\n')], { type: 'text/csv;charset=utf-8' }));
    a.download = `analitik-${this.days()}-hari.csv`;
    a.click();
    URL.revokeObjectURL(a.href);
  }

  print() { window.print(); }
}
