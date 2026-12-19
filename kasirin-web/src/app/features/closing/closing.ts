import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';

interface Period { month: string; closed: boolean; closed_by: string; revenue: number; expense: number; profit: number }
interface Bank { lines: { key: string; date: string; note: string; amount: number; cleared: boolean }[]; book: number; cleared: number; account: string }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Tutup periode dan rekonsiliasi bank</h1>
      <p role="status">{{ message() }}</p>

      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Tutup periode</h2>
        <p class="text-sm text-slate-500">Bulan yang ditutup menyimpan ringkasannya dan menolak refund atau jurnal bertanggal di bulan itu. Hanya bulan yang sudah lewat yang bisa ditutup.</p>
        @for (m of months; track m) {
          <p class="flex flex-wrap items-center gap-2 border-b py-2">
            <b class="w-20">{{ m }}</b>
            <span class="grow text-sm">{{ info(m) }}</span>
            @if (status(m)) { <button class="border px-3" (click)="act(m, 'reopen')">Buka kembali</button> }
            @else { <button class="bg-emerald-700 px-3 text-white" (click)="act(m, 'close')">Tutup</button> }
          </p>
        }
      </div>

      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Rekonsiliasi bank (akun 102)</h2>
        <div class="flex flex-wrap items-end gap-2">
          <label class="text-sm">Dari<input #from class="block" type="date" [value]="first" /></label>
          <label class="text-sm">Sampai<input #to class="block" type="date" [value]="today" /></label>
          <label class="text-sm">Saldo rekening koran<input #stmt class="block" type="number" placeholder="Rp" (input)="statement.set(+stmt.value)" /></label>
          <button class="border px-4 py-2" (click)="load(from.value, to.value)">Tampilkan</button>
        </div>
        @if (bank(); as b) {
          <div class="grid gap-2 sm:grid-cols-3">
            <div class="card p-3 text-sm">Saldo buku<br /><b>{{ rp(b.book) }}</b></div>
            <div class="card p-3 text-sm">Sudah dicocokkan<br /><b>{{ rp(b.cleared) }}</b></div>
            <div class="card p-3 text-sm" [class.!bg-amber-100]="difference() !== 0">Selisih dengan rekening koran<br /><b>{{ rp(difference()) }}</b></div>
          </div>
          <p class="text-sm text-slate-500">Centang baris yang muncul di rekening koran. Selisih nol berarti cocok.</p>
          @for (l of b.lines; track l.key) {
            <label class="flex items-center gap-2 border-b py-1 text-sm">
              <input type="checkbox" [checked]="l.cleared" (change)="clear(l.key, $any($event.target).checked)" />
              <span class="grow">{{ l.date.slice(0, 10) }} · {{ l.note }}</span><b [class.text-red-600]="l.amount < 0">{{ rp(l.amount) }}</b></label>
          } @empty { <p>Tidak ada mutasi bank.</p> }
        }
      </div>
      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Impor rekening koran (CSV)</h2>
        <p class="text-sm text-slate-500">Kolom: tanggal, keterangan, jumlah (masuk positif, keluar negatif) atau tanggal, keterangan, keluar, masuk. Pemisah koma atau titik koma. Mutasi dicocokkan otomatis dengan baris buku yang sama jumlahnya (selisih tanggal maks. 3 hari).</p>
        <input #file type="file" accept=".csv,text/csv" aria-label="Berkas CSV" />
        <button class="bg-emerald-700 px-4 py-2 text-white" (click)="importCsv(file)">Impor dan cocokkan</button>
        @if (imported(); as r) {
          <p class="text-sm">{{ r.matched }} dari {{ r.rows }} mutasi cocok otomatis.</p>
          @for (u of r.unmatched; track $index) { <p class="text-sm text-red-600">Belum cocok: {{ u.date.slice(0, 10) }} · {{ u.desc }} · {{ rp(u.amount) }}</p> }
        }
      </div>
    </main>`,
})
export class Closing implements OnInit {
  private http = inject(HttpClient);
  today = new Date().toLocaleDateString('en-CA');
  first = this.today.slice(0, 8) + '01';
  months = this.lastMonths();
  periods = signal<Period[]>([]);
  bank = signal<Bank | null>(null);
  statement = signal<number | null>(null);
  imported = signal<{ rows: number; matched: number; unmatched: { date: string; desc: string; amount: number }[] } | null>(null);
  message = signal('');
  range = { from: this.first, to: this.today };
  difference = computed(() => (this.statement() ?? 0) - (this.bank()?.cleared ?? 0));

  ngOnInit() { this.loadPeriods(); this.load(this.first, this.today); }

  rp = (n: number) => (n < 0 ? '−' : '') + 'Rp' + Math.abs(n).toLocaleString('id-ID');

  private lastMonths() {
    const now = new Date();
    return Array.from({ length: 6 }, (_, i) => {
      const d = new Date(now.getFullYear(), now.getMonth() - 1 - i, 1);
      return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
    });
  }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private loadPeriods() {
    this.http.get<Period[]>('/api/owner/periods').subscribe({ next: (p) => this.periods.set(p), error: this.onError });
  }

  status = (m: string) => this.periods().find((p) => p.month === m)?.closed ?? false;

  info(m: string) {
    const p = this.periods().find((x) => x.month === m);
    return p?.closed ? `Ditutup oleh ${p.closed_by} · pendapatan ${this.rp(p.revenue)} · beban ${this.rp(p.expense)} · laba ${this.rp(p.profit)}` : 'Terbuka';
  }

  act(month: string, action: string) {
    this.http.post(`/api/owner/periods/${month}/${action}`, {}).subscribe({
      next: () => { this.message.set(action === 'close' ? 'Periode ditutup.' : 'Periode dibuka kembali.'); this.loadPeriods(); }, error: this.onError,
    });
  }

  load(from: string, to: string) {
    this.range = { from, to };
    this.http.get<Bank>('/api/owner/books', { params: { from, to, account: '102' } }).subscribe({ next: (b) => this.bank.set(b), error: this.onError });
  }

  async importCsv(input: HTMLInputElement) {
    const file = input.files?.[0];
    if (!file) return;
    this.http.post<{ rows: number; matched: number; unmatched: { date: string; desc: string; amount: number }[] }>('/api/owner/bank/import', { csv: await file.text() }).subscribe({
      next: (r) => { this.imported.set(r); this.load(this.range.from, this.range.to); }, error: this.onError,
    });
  }

  clear(key: string, cleared: boolean) {
    this.http.post('/api/owner/bank/clear', { keys: [key], cleared }).subscribe({
      next: () => this.load(this.range.from, this.range.to), error: this.onError,
    });
  }
}
