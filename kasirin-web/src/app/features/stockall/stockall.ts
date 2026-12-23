import { HttpClient } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

interface Row { name: string; unit: string; total: number; value: number; cells: { cafe: string; kitchen: number; warehouse: number; value: number }[] }

@Component({
  imports: [RouterLink],
  template: `
    <main class="space-y-3 p-4">
      <h1>Stok gabungan semua cafe</h1>
      <p class="card p-3 text-sm">Bahan baku semua cafe milik Anda (Dapur dan gudang tambahan) dijumlahkan menurut nama dan satuan. Nilai memakai harga modal rata-rata tiap cafe. <a class="underline" routerLink="/owner/export">Unduh sebagai Excel</a> (pilih "Stok gabungan").</p>
      <p role="status">{{ message() }}</p>
      <div class="card p-4"><p class="text-sm text-slate-500">Total nilai persediaan seluruh cafe</p><p class="text-2xl font-extrabold">Rp{{ total().toLocaleString('id-ID') }}</p></div>
      @for (r of rows(); track r.name + r.unit) {
        <article class="p-3">
          <p class="flex justify-between font-bold"><span>{{ r.name }}</span><span>{{ r.total.toLocaleString('id-ID') }} {{ r.unit }} · Rp{{ r.value.toLocaleString('id-ID') }}</span></p>
          @for (c of r.cells; track c.cafe) { <p class="text-sm text-slate-600">{{ c.cafe }}: dapur {{ c.kitchen.toLocaleString('id-ID') }} · gudang {{ c.warehouse.toLocaleString('id-ID') }} · Rp{{ c.value.toLocaleString('id-ID') }}</p> }
        </article>
      } @empty { <p>Belum ada data stok.</p> }
    </main>`,
})
export class StockAll implements OnInit {
  private http = inject(HttpClient);
  rows = signal<Row[]>([]);
  message = signal('Memuat...');

  ngOnInit() {
    this.http.get<Row[]>('/api/owner/stock-all').subscribe({
      next: (r) => { this.rows.set(r); this.message.set(''); }, error: () => this.message.set('Gagal memuat laporan.'),
    });
  }

  total = () => this.rows().reduce((s, r) => s + r.value, 0);
}
