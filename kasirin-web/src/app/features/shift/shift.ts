import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

interface ShiftRow { id: string; user_name: string; opened_at: string; opening_cash: number; expected_cash: number; actual_cash: number; note: string }

@Component({
  imports: [RouterLink],
  template: `
    <main class="mx-auto max-w-md space-y-3 p-4">
      <a class="underline" routerLink="/kasir/dashboard">← Kasir</a>
      <h1 class="text-2xl font-bold">Shift kasir</h1>
      <p role="status">{{ message() }}</p>
      @if (open(); as s) {
        <p>Dibuka {{ time(s.opened_at) }} · modal Rp{{ s.opening_cash.toLocaleString('id-ID') }}</p>
        <input #actual class="w-full rounded border p-2" type="number" min="0" placeholder="Uang fisik di laci" />
        <input #note class="w-full rounded border p-2" placeholder="Catatan" />
        <button class="w-full rounded bg-slate-800 p-3 text-white" (click)="actual.value && send('shift/close', { actual_cash: +actual.value, note: note.value })">Tutup shift</button>
      } @else {
        <input #opening class="w-full rounded border p-2" type="number" min="0" placeholder="Modal awal di laci" />
        <button class="w-full rounded bg-emerald-700 p-3 text-white" (click)="opening.value && send('shift/open', { opening_cash: +opening.value })">Buka shift</button>
      }

      <h2 class="font-bold">Catat pemasukan / pengeluaran</h2>
      <select #type class="w-full rounded border p-2" aria-label="Jenis"><option value="pengeluaran">Pengeluaran</option><option value="pemasukan">Pemasukan lain</option></select>
      <input #category class="w-full rounded border p-2" placeholder="Kategori, mis. belanja bahan" />
      <input #amount class="w-full rounded border p-2" type="number" min="1" placeholder="Jumlah (Rp)" />
      <label class="flex gap-2"><input #cash type="checkbox" checked /> Tunai dari/ke laci kasir</label>
      <label class="flex gap-2"><input #stock type="checkbox" /> Belanja bahan/stok (tidak dihitung dua kali di laba rugi)</label>
      <button class="w-full rounded border p-3"
        (click)="send('finance', { type: type.value, category: category.value, amount: +amount.value, cash: cash.checked, inventory: stock.checked }, amount)">Simpan catatan</button>

      <h2 class="font-bold">Rekap shift</h2>
      @for (s of history(); track s.id) {
        <p class="border-b py-1">{{ time(s.opened_at) }} · {{ s.user_name }} · seharusnya Rp{{ s.expected_cash.toLocaleString('id-ID') }} ·
          fisik Rp{{ s.actual_cash.toLocaleString('id-ID') }} · selisih Rp{{ (s.actual_cash - s.expected_cash).toLocaleString('id-ID') }} {{ s.note }}</p>
      }
    </main>`,
})
export class ShiftPage implements OnInit {
  private http = inject(HttpClient);
  open = signal<ShiftRow | null>(null);
  history = signal<ShiftRow[]>([]);
  message = signal('');

  ngOnInit() { this.load(); }

  time = (t: string) => new Date(t).toLocaleString('id-ID');

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<{ open: ShiftRow | null; history: ShiftRow[] }>('/api/pos/shift').subscribe({
      next: (r) => { this.open.set(r.open); this.history.set(r.history); }, error: this.onError,
    });
  }

  send(path: string, body: object, clear?: HTMLInputElement) {
    this.message.set('Menyimpan...');
    this.http.post(`/api/pos/${path}`, body).subscribe({
      next: () => { this.message.set('Tersimpan'); if (clear) clear.value = ''; this.load(); }, error: this.onError,
    });
  }
}
