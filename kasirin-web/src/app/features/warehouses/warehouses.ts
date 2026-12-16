import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';

interface Stock { warehouse_id: string; ingredient_id: string; name: string; unit: string; qty: number; unit_cost: number }
interface Move { id: string; from: string; to: string; name: string; unit: string; qty: number; status: string }
interface Data { warehouses: { id: string; name: string }[]; stocks: Stock[]; kitchen: { id: string; name: string; unit: string; stock: number }[]; transfers: Move[] }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Gudang</h1>
      <p class="card p-3 text-sm">Gudang <b>Dapur</b> adalah stok yang dipotong resep saat menu terjual. Gudang tambahan menyimpan cadangan dan tidak terpotong penjualan; pindahkan ke Dapur lewat transfer. Jumlah dalam satuan dasar (g, ml, pcs).</p>
      <p role="status">{{ message() }}</p>
      <div class="card flex flex-wrap gap-2 p-4">
        <input #wname class="grow" placeholder="Nama gudang baru, mis. Gudang Utama" />
        <button class="bg-emerald-700 px-4 py-2 text-white" (click)="post('warehouses', { name: wname.value }); wname.value = ''">+ Gudang</button>
      </div>
      @if (data(); as d) {
        @for (w of places(); track w.id) {
          <article class="space-y-1 p-4">
            <h2 class="!mt-0 font-bold">{{ w.name }}</h2>
            @for (s of rows(w.id); track s.ingredient_id) { <p class="flex justify-between border-b py-1 text-sm"><span>{{ s.name }}</span><b>{{ s.qty.toLocaleString('id-ID') }} {{ s.unit }}</b></p> }
              @empty { <p class="text-sm text-slate-500">Kosong.</p> }
          </article>
        }
        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Stok masuk ke gudang tambahan</h2>
          <div class="flex flex-wrap gap-2">
            <select #rw aria-label="Gudang">@for (w of d.warehouses; track w.id) { <option [value]="w.id">{{ w.name }}</option> }</select>
            <select #ri aria-label="Bahan">@for (i of d.kitchen; track i.id) { <option [value]="i.id">{{ i.name }} ({{ i.unit }})</option> }</select>
            <input #rq class="w-32" type="number" min="1" placeholder="Jumlah" /><input #rp class="w-36" type="number" min="0" placeholder="Total harga (Rp)" />
            <button class="border px-4 py-2" (click)="post('warehouses/' + rw.value + '/receive', { ingredient_id: ri.value, qty: +rq.value, price: +rp.value })">Simpan</button>
          </div>
        </div>
        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Minta transfer antar gudang</h2>
          <div class="flex flex-wrap gap-2">
            <select #from aria-label="Dari">@for (w of places(); track w.id) { <option [value]="w.id">{{ w.name }}</option> }</select>
            <select #to aria-label="Ke">@for (w of places(); track w.id) { <option [value]="w.id" [selected]="w.id !== 'dapur' && false">{{ w.name }}</option> }</select>
            <select #ti aria-label="Bahan">@for (i of d.kitchen; track i.id) { <option [value]="i.id">{{ i.name }} ({{ i.unit }})</option> }</select>
            <input #tq class="w-32" type="number" min="1" placeholder="Jumlah" />
            <button class="bg-emerald-700 px-4 py-2 text-white" (click)="post('wh-transfers', { from: from.value, to: to.value, ingredient_id: ti.value, qty: +tq.value })">Ajukan</button>
          </div>
          @for (m of d.transfers; track m.id) {
            <p class="flex flex-wrap items-center gap-2 border-b py-1 text-sm"><span class="grow">{{ name(m.from) }} → {{ name(m.to) }} · {{ m.name }} {{ m.qty.toLocaleString('id-ID') }} {{ m.unit }}</span>
              <span class="chip">{{ m.status }}</span>
              @if (m.status === 'menunggu') { <button class="border px-3" (click)="post('wh-transfers/' + m.id + '/approve', {})">Setujui</button><button class="border px-3" (click)="post('wh-transfers/' + m.id + '/reject', {})">Tolak</button> }</p>
          }
        </div>
      }
    </main>`,
})
export class Warehouses implements OnInit {
  private http = inject(HttpClient);
  data = signal<Data | null>(null);
  message = signal('');
  places = computed(() => [{ id: 'dapur', name: 'Dapur' }, ...(this.data()?.warehouses ?? [])]);

  ngOnInit() { this.load(); }

  name = (id: string) => this.places().find((w) => w.id === id)?.name ?? id;

  rows(id: string): { ingredient_id: string; name: string; unit: string; qty: number }[] {
    const d = this.data();
    if (!d) return [];
    return id === 'dapur'
      ? d.kitchen.filter((i) => i.stock > 0).map((i) => ({ ingredient_id: i.id, name: i.name, unit: i.unit, qty: i.stock }))
      : d.stocks.filter((s) => s.warehouse_id === id && s.qty > 0);
  }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Data>('/api/owner/warehouses').subscribe({ next: (d) => this.data.set(d), error: this.onError });
  }

  post(path: string, body: object) {
    this.message.set('Menyimpan...');
    this.http.post(`/api/owner/${path}`, body).subscribe({ next: () => { this.message.set('Tersimpan'); this.load(); }, error: this.onError });
  }
}
