import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';

interface Line { ingredient_id: string; name: string; unit: string; qty: number; price: number }
interface Quote { id: string; supplier: string; valid_until: string; note: string; lines: Line[]; status: string; po_id: string }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Penawaran supplier</h1>
      <p role="status">{{ message() }}</p>
      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Catat penawaran</h2>
        <div class="flex flex-wrap gap-2"><input #sup class="grow" placeholder="Nama supplier" /><label class="text-sm">Berlaku sampai <input #until type="date" /></label></div>
        <div class="flex flex-wrap gap-2">
          <select #ing class="grow" aria-label="Bahan">@for (i of ingredients(); track i.id) { <option [value]="i.id">{{ i.name }} ({{ i.unit }})</option> }</select>
          <input #qty class="w-28" type="number" min="1" placeholder="Jumlah" /><input #price class="w-36" type="number" min="1" placeholder="Total harga (Rp)" />
          <button class="border px-3" (click)="add(ing.value, +qty.value, +price.value); qty.value = ''; price.value = ''">+ Baris</button>
        </div>
        @for (l of lines(); track $index) { <p class="border-b py-1 text-sm">{{ l.name }} · {{ l.qty.toLocaleString('id-ID') }} {{ l.unit }} · Rp{{ l.price.toLocaleString('id-ID') }}</p> }
        <input #note class="w-full" placeholder="Catatan (opsional)" />
        <button class="bg-emerald-700 px-4 py-2 text-white" [disabled]="!lines().length" (click)="save(sup.value, until.value, note.value)">Simpan penawaran</button>
      </div>
      <h2>Perbandingan harga satuan (penawaran yang masih berlaku)</h2>
      @for (g of compare(); track g.name) {
        <article class="p-3"><b>{{ g.name }}</b> <span class="text-sm text-slate-500">per {{ g.unit }}</span>
          @for (o of g.offers; track o.id) { <p class="flex justify-between text-sm" [class.font-bold]="o.best" [class.text-emerald-700]="o.best"><span>{{ o.supplier }} {{ o.best ? '· termurah' : '' }}</span><span>Rp{{ o.unit.toLocaleString('id-ID', { maximumFractionDigits: 2 }) }}</span></p> }
        </article>
      } @empty { <p class="text-sm">Belum ada penawaran aktif.</p> }
      @for (q of quotes(); track q.id) {
        <article class="space-y-1 p-4" [class.opacity-60]="q.status !== 'aktif' || expired(q)">
          <p class="flex flex-wrap items-center justify-between gap-2 font-bold">{{ q.supplier }} · s.d. {{ q.valid_until }}
            <span class="chip">{{ q.status === 'dipilih' ? 'sudah jadi PO' : expired(q) ? 'kedaluwarsa' : 'aktif' }}</span></p>
          @for (l of q.lines; track $index) { <p class="text-sm">{{ l.name }} · {{ l.qty.toLocaleString('id-ID') }} {{ l.unit }} · Rp{{ l.price.toLocaleString('id-ID') }}</p> }
          <div class="flex gap-2">
            @if (q.status === 'aktif' && !expired(q)) { <button class="bg-emerald-700 px-3 py-1 text-white" (click)="toPO(q.id)">Buat PO dari penawaran ini</button> }
            <button class="border px-3 py-1 text-red-600" (click)="remove(q.id)">Hapus</button>
          </div>
        </article>
      }
    </main>`,
})
export class Quotes implements OnInit {
  private http = inject(HttpClient);
  quotes = signal<Quote[]>([]);
  ingredients = signal<{ id: string; name: string; unit: string }[]>([]);
  lines = signal<{ ingredient_id: string; name: string; unit: string; qty: number; price: number }[]>([]);
  today = signal('');
  message = signal('');

  expired = (q: Quote) => q.valid_until < this.today();

  compare = computed(() => {
    const groups = new Map<string, { name: string; unit: string; offers: { id: string; supplier: string; unit: number; best: boolean }[] }>();
    for (const q of this.quotes().filter((x) => x.status === 'aktif' && !this.expired(x))) {
      for (const l of q.lines) {
        const g = groups.get(l.ingredient_id) ?? { name: l.name, unit: l.unit, offers: [] };
        g.offers.push({ id: q.id + l.ingredient_id, supplier: q.supplier, unit: l.price / l.qty, best: false });
        groups.set(l.ingredient_id, g);
      }
    }
    return [...groups.values()].map((g) => {
      const min = Math.min(...g.offers.map((o) => o.unit));
      return { ...g, offers: g.offers.sort((a, b) => a.unit - b.unit).map((o) => ({ ...o, best: g.offers.length > 1 && o.unit === min })) };
    });
  });

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<{ quotes: Quote[]; ingredients: { id: string; name: string; unit: string }[]; today: string }>('/api/owner/quotes').subscribe({
      next: (d) => { this.quotes.set(d.quotes); this.ingredients.set(d.ingredients); this.today.set(d.today); }, error: this.onError,
    });
  }

  add(ingredient_id: string, qty: number, price: number) {
    const i = this.ingredients().find((x) => x.id === ingredient_id);
    if (i && qty >= 1 && price >= 1) this.lines.update((l) => [...l, { ingredient_id, name: i.name, unit: i.unit, qty: Math.round(qty), price: Math.round(price) }]);
  }

  save(supplier: string, valid_until: string, note: string) {
    const lines = this.lines().map((l) => ({ ingredient_id: l.ingredient_id, qty: l.qty, price: l.price }));
    this.http.post('/api/owner/quotes', { supplier, valid_until, note, lines }).subscribe({
      next: () => { this.lines.set([]); this.message.set('Penawaran disimpan.'); this.load(); }, error: this.onError,
    });
  }

  toPO(id: string) {
    this.http.post(`/api/owner/quotes/${id}/po`, {}).subscribe({ next: () => { this.message.set('PO draft dibuat. Setujui di halaman Pembelian.'); this.load(); }, error: this.onError });
  }

  remove(id: string) { this.http.delete(`/api/owner/quotes/${id}`).subscribe({ next: () => this.load(), error: this.onError }); }
}
