import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';

const TYPES: [string, string, string][] = [
  ['penjualan', 'Penjualan', 'Transaksi dan rincian item (butuh rentang tanggal)'],
  ['jurnal', 'Jurnal dan neraca saldo', 'Jurnal akuntansi dalam rentang tanggal'],
  ['stok', 'Stok', 'Bahan, batch kedaluwarsa, dan menu'],
  ['stok-gabungan', 'Stok gabungan semua cafe', 'Bahan semua cafe milik Anda, per cafe'],
  ['pelanggan', 'Pelanggan', 'Daftar member, tingkat, poin, dan piutang'],
];

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Ekspor ke Excel</h1>
      <p role="status">{{ message() }}</p>
      <div class="card flex flex-wrap items-end gap-2 p-4">
        <label class="text-sm">Dari<input #from class="block" type="date" [value]="first" /></label>
        <label class="text-sm">Sampai<input #to class="block" type="date" [value]="today" /></label>
      </div>
      @for (t of types; track t[0]) {
        <article class="flex flex-wrap items-center justify-between gap-2 p-4">
          <span><b>{{ t[1] }}</b><br /><span class="text-sm text-slate-500">{{ t[2] }}</span></span>
          <button class="bg-emerald-700 px-4 py-2 text-white" [disabled]="busy()" (click)="download(t[0], from.value, to.value)">Unduh .xlsx</button>
        </article>
      }
    </main>`,
})
export class ExportPage {
  private http = inject(HttpClient);
  types = TYPES;
  today = new Date().toLocaleDateString('en-CA');
  first = this.today.slice(0, 8) + '01';
  busy = signal(false);
  message = signal('');

  download(type: string, from: string, to: string) {
    this.busy.set(true);
    this.message.set('Menyiapkan berkas...');
    this.http.get('/api/owner/export', { params: { type, from, to }, responseType: 'blob' }).subscribe({
      next: (blob) => {
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `kasirin-${type}-${to}.xlsx`;
        a.click();
        URL.revokeObjectURL(a.href);
        this.message.set('Berkas diunduh.');
        this.busy.set(false);
      },
      error: (e: HttpErrorResponse) => { this.message.set('Gagal membuat berkas. Coba lagi.'); this.busy.set(false); void e; },
    });
  }
}
