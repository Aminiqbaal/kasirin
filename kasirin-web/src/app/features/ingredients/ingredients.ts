import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Ingredient { id: string; name: string; unit: string; stock: number; unit_cost: number }
interface Item { ingredient_id: string; qty: number }
interface Data { ingredients: Ingredient[]; menus: { id: string; name: string }[]; recipes: { menu_id: string; items: Item[] }[] }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Bahan baku dan resep</h1>
      <p role="status">{{ message() }}</p>
      <div class="grid gap-3 sm:grid-cols-3">
        @for (i of data()?.ingredients; track i.id) {
          <article class="p-4" [class.!bg-amber-100]="i.stock <= 0">
            <p class="font-bold">{{ i.name }}</p>
            <p class="text-2xl font-extrabold text-emerald-700">{{ show(i) }}</p>
            <p class="text-xs text-slate-500">Rp{{ i.unit_cost.toLocaleString('id-ID', { maximumFractionDigits: 2 }) }} per {{ i.unit }}</p>
          </article>
        }
      </div>
      <div class="card grid gap-2 p-4 sm:grid-cols-3">
        <h2 class="font-bold sm:col-span-3">Beli / tambah bahan</h2>
        <select #id aria-label="Bahan"><option value="">+ Bahan baru</option>
          @for (i of data()?.ingredients; track i.id) { <option [value]="i.id">{{ i.name }}</option> }</select>
        <input #name placeholder="Nama bahan baru" />
        <input #price type="number" min="0" placeholder="Total harga beli (Rp)" />
        <input #qty type="number" min="0" placeholder="Jumlah, mis. 2" />
        <input #pack type="number" min="0" value="1" aria-label="Isi per kemasan" />
        <select #unit aria-label="Satuan"><option>kg</option><option>g</option><option>l</option><option>ml</option><option>pcs</option></select>
        <label class="text-sm sm:col-span-3">Tanggal kedaluwarsa (opsional)<input #exp class="block w-full" type="date" /></label>
        <p class="text-xs text-slate-500 sm:col-span-3">Contoh susu 2 kaleng @100 ml: jumlah 2, isi per kemasan 100, satuan ml.</p>
        <button class="bg-emerald-700 p-2 text-white sm:col-span-3"
          (click)="buy({ id: id.value, name: name.value, price: +price.value, qty: +qty.value, pack: +pack.value, unit: unit.value, expiry: exp.value })">Simpan pembelian</button>
      </div>
      <div class="card space-y-2 p-4">
        <h2 class="font-bold">Resep per porsi</h2>
        <select class="w-full" aria-label="Menu" (change)="pick($any($event.target).value)">
          <option value="">Pilih menu</option>
          @for (m of data()?.menus; track m.id) { <option [value]="m.id" [selected]="m.id === menu()">{{ m.name }}</option> }
        </select>
        @if (menu()) {
          @for (r of rows(); track $index) {
            <p class="flex justify-between border-b py-1"><span>{{ label(r) }}</span><button class="text-red-600" (click)="remove($index)">Hapus</button></p>
          }
          <div class="flex flex-wrap gap-2">
            <select #ing class="grow" aria-label="Bahan resep">
              @for (i of data()?.ingredients; track i.id) { <option [value]="i.id">{{ i.name }} ({{ i.unit }})</option> }</select>
            <input #amount type="number" min="1" placeholder="Takaran (g/ml/pcs)" />
            <button class="border px-3" (click)="push(ing.value, +amount.value); amount.value = ''">+ Bahan</button>
          </div>
          <button class="w-full bg-emerald-700 p-2 text-white" (click)="saveRecipe()">Simpan resep</button>
        }
      </div>
    </main>`,
})
export class Ingredients implements OnInit {
  private http = inject(HttpClient);
  data = signal<Data | null>(null);
  menu = signal('');
  rows = signal<Item[]>([]);
  message = signal('');

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Data>('/api/owner/ingredients').subscribe({ next: (d) => this.data.set(d), error: this.onError });
  }

  show(i: Ingredient) {
    const big = i.unit !== 'pcs' && Math.abs(i.stock) >= 1000;
    return `${(big ? i.stock / 1000 : i.stock).toLocaleString('id-ID')} ${big ? (i.unit === 'g' ? 'kg' : 'l') : i.unit}`;
  }

  label(r: Item) {
    const i = this.data()?.ingredients.find((x) => x.id === r.ingredient_id);
    return `${i?.name ?? '?'} ${r.qty} ${i?.unit ?? ''}`;
  }

  pick(id: string) {
    this.menu.set(id);
    this.rows.set([...(this.data()?.recipes.find((r) => r.menu_id === id)?.items ?? [])]);
  }

  push(ingredient_id: string, qty: number) {
    if (ingredient_id && qty >= 1) this.rows.update((r) => [...r, { ingredient_id, qty: Math.round(qty) }]);
  }

  remove(index: number) { this.rows.update((r) => r.filter((_, i) => i !== index)); }

  buy(body: object) {
    this.http.post('/api/owner/ingredients', body).subscribe({ next: () => { this.message.set('Stok bahan tersimpan.'); this.load(); }, error: this.onError });
  }

  saveRecipe() {
    this.http.put(`/api/owner/recipes/${this.menu()}`, { items: this.rows() }).subscribe({
      next: () => { this.message.set('Resep tersimpan.'); this.load(); }, error: this.onError,
    });
  }
}
