import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

interface Row { kind: string; id: string; name: string; unit: string; stock: number; reorder_point: number; max_stock: number; on_order: number; suggested: number; state: string }

@Component({
  imports: [RouterLink],
  template: `
    <main class="space-y-4 p-4">
      <h1>Stok maksimum dan titik pesan ulang</h1>
      <p class="card p-3 text-sm">Isi <b>titik pesan ulang</b> (batas stok untuk mulai memesan) dan <b>stok maksimum</b> (target isi). Saran pesanan = maksimum − stok − yang masih dipesan. Satuan dasar g, ml, pcs.</p>
      <p role="status">{{ message() }}</p>
      <button class="bg-emerald-700 px-4 py-2 text-white" (click)="request()">Buat permintaan pembelian dari saran</button>
      <a class="ml-2 underline" routerLink="/kasir/permintaan">Lihat permintaan</a>
      @for (r of rows(); track r.id) {
        <article class="flex flex-wrap items-center gap-2 p-3" [class.!bg-amber-50]="r.state === 'pesan'" [class.!bg-sky-50]="r.state === 'berlebih'">
          <span class="grow"><b>{{ r.name }}</b> ({{ r.kind }}) · stok {{ r.stock.toLocaleString('id-ID') }} {{ r.unit }}
            @if (r.on_order) { · dipesan {{ r.on_order.toLocaleString('id-ID') }} }
            @if (r.state === 'pesan') { <span class="chip">Pesan ulang {{ r.suggested ? r.suggested.toLocaleString('id-ID') + ' ' + r.unit : '(atur maksimum)' }}</span> }
            @if (r.state === 'berlebih') { <span class="chip">Melebihi maksimum</span> }</span>
          <input class="rp w-28" type="number" min="0" [value]="r.reorder_point" aria-label="Titik pesan ulang" />
          <input class="mx w-28" type="number" min="0" [value]="r.max_stock" aria-label="Stok maksimum" />
          <button class="border px-3" (click)="save(r, $event)">Simpan</button>
        </article>
      } @empty { <p>Belum ada bahan atau menu bertanda stok.</p> }
    </main>`,
})
export class Reorder implements OnInit {
  private http = inject(HttpClient);
  rows = signal<Row[]>([]);
  message = signal('');

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Row[]>('/api/owner/reorder').subscribe({ next: (r) => this.rows.set(r), error: this.onError });
  }

  save(r: Row, e: Event) {
    const card = (e.target as HTMLElement).closest('article')!;
    const num = (sel: string) => Math.round(Number((card.querySelector(sel) as HTMLInputElement).value) || 0);
    this.http.put('/api/owner/limits', { kind: r.kind, id: r.id, reorder_point: num('.rp'), max_stock: num('.mx') }).subscribe({
      next: () => { this.message.set('Batas stok tersimpan.'); this.load(); }, error: this.onError,
    });
  }

  request() {
    this.http.post('/api/owner/reorder/request', {}).subscribe({ next: () => this.message.set('Permintaan pembelian dibuat. Setujui di halaman Permintaan pembelian.'), error: this.onError });
  }
}
