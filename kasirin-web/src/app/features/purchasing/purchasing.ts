import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';

interface Line { ingredient_id: string; name: string; unit: string; qty: number; received: number; returned?: number; price: number }
interface PO { id: string; supplier: string; status: string; lines: Line[]; total: number; billed: number; paid: number; created_at: string }
interface Data { suppliers: { id: string; name: string }[]; orders: PO[]; ingredients: { id: string; name: string; unit: string }[] }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Pembelian</h1>
      <p role="status">{{ message() }}</p>
      <div class="card p-4"><p class="text-sm text-slate-500">Hutang ke supplier</p><p class="text-2xl font-extrabold">Rp{{ debt().toLocaleString('id-ID') }}</p></div>
      <div class="card flex flex-wrap gap-2 p-4">
        <input #sname class="grow" placeholder="Nama supplier" /><input #phone placeholder="Telepon" />
        <button class="border px-4 py-2" (click)="post('suppliers', { name: sname.value, phone: phone.value }); sname.value = ''; phone.value = ''">+ Supplier</button>
      </div>
      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Buat pesanan pembelian (PO)</h2>
        <select #sup class="w-full" aria-label="Supplier">
          @for (s of data()?.suppliers; track s.id) { <option>{{ s.name }}</option> }</select>
        <div class="flex flex-wrap gap-2">
          <select #ing class="grow" aria-label="Bahan">
            @for (i of data()?.ingredients; track i.id) { <option [value]="i.id">{{ i.name }} ({{ i.unit }})</option> }</select>
          <input #qty type="number" min="1" placeholder="Jumlah (g/ml/pcs)" />
          <input #price type="number" min="1" placeholder="Total harga (Rp)" />
          <button class="border px-4" (click)="addLine(ing.value, +qty.value, +price.value); qty.value = ''; price.value = ''">+ Baris</button>
        </div>
        @for (l of lines(); track $index) { <p class="border-b py-1">{{ l.name }} {{ l.qty }} · Rp{{ l.price.toLocaleString('id-ID') }}</p> }
        <button class="w-full bg-emerald-700 p-2 text-white" [disabled]="!lines().length || !data()?.suppliers?.length" (click)="createPO(sup.value)">Simpan PO</button>
      </div>
      @for (p of data()?.orders; track p.id) {
        <article class="space-y-2 p-4">
          <p class="flex justify-between font-bold"><span>{{ p.supplier }} · {{ p.created_at.slice(0, 10) }}</span><span class="chip">{{ p.status }}</span></p>
          <p class="text-sm">Total Rp{{ p.total.toLocaleString('id-ID') }} · diterima Rp{{ p.billed.toLocaleString('id-ID') }} · dibayar Rp{{ p.paid.toLocaleString('id-ID') }}</p>
          @for (l of p.lines; track $index) {
            <label class="flex flex-wrap items-center justify-between gap-2">{{ l.name }} {{ l.received }}/{{ l.qty }} {{ l.unit }}@if (l.returned) { (retur {{ l.returned }}) }
              @if (p.status === 'disetujui' || p.status === 'sebagian') { <input class="rcv w-32" type="number" min="0" [max]="l.qty - l.received" [value]="l.qty - l.received" [attr.data-po]="p.id" /> }</label>
          }
          @if (p.billed > 0) {
            <details class="rounded border p-2">
              <summary class="cursor-pointer text-sm font-semibold">Retur barang ke supplier</summary>
              @for (l of p.lines; track $index) {
                <label class="mt-1 flex items-center justify-between gap-2 text-sm">{{ l.name }} (bisa diretur {{ l.received - (l.returned || 0) }})
                  <input class="ret w-28" type="number" min="0" [max]="l.received - (l.returned || 0)" value="0" [attr.data-po]="p.id" /></label>
              }
              <div class="mt-2 flex gap-2"><input #why class="grow" placeholder="Alasan retur" /><button class="border px-3 text-red-600" (click)="giveBack(p.id, why.value)">Retur</button></div>
            </details>
          }
          @if (p.paid > p.billed) {
            <div class="flex items-center gap-2 text-sm">Kelebihan bayar Rp{{ (p.paid - p.billed).toLocaleString('id-ID') }}
              <button class="border px-3" (click)="act2('po-refund', p.id, { amount: p.paid - p.billed })">Terima refund</button></div>
          }
          @if (p.status === 'draft') { <button class="border px-4 py-2" (click)="act(p.id, 'approve')">Setujui</button> }
          @if (p.status === 'disetujui' || p.status === 'sebagian') { <button class="bg-emerald-700 px-4 py-2 text-white" (click)="receive(p.id)">Terima barang</button> }
          @if (p.billed > p.paid) {
            <div class="flex gap-2"><input #pay type="number" min="1" [max]="p.billed - p.paid" [value]="p.billed - p.paid" aria-label="Jumlah bayar" />
              <button class="border px-4" (click)="act(p.id, 'pay', { amount: +pay.value })">Bayar</button></div>
          }
        </article>
      }
    </main>`,
})
export class Purchasing implements OnInit {
  private http = inject(HttpClient);
  data = signal<Data | null>(null);
  lines = signal<{ ingredient_id: string; name: string; qty: number; price: number }[]>([]);
  message = signal('');
  debt = computed(() => this.data()?.orders.reduce((s, p) => s + p.billed - p.paid, 0) ?? 0);

  ngOnInit() { this.load(); }

  private load() {
    this.http.get<Data>('/api/owner/purchasing').subscribe({ next: (d) => this.data.set(d), error: () => this.message.set('Gagal memuat.') });
  }

  addLine(ingredient_id: string, qty: number, price: number) {
    const name = this.data()?.ingredients.find((i) => i.id === ingredient_id)?.name;
    if (name && qty >= 1 && price >= 1) this.lines.update((l) => [...l, { ingredient_id, name, qty: Math.round(qty), price: Math.round(price) }]);
  }

  post(path: string, body: object, after?: () => void) {
    this.message.set('Menyimpan...');
    this.http.post(`/api/owner/${path}`, body).subscribe({
      next: () => { this.message.set('Tersimpan'); after?.(); this.load(); },
      error: (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.'),
    });
  }

  createPO(supplier: string) { this.post('po', { supplier, lines: this.lines() }, () => this.lines.set([])); }

  act(id: string, action: string, body: object = {}) { this.post(`po/${id}/${action}`, body); }

  giveBack(id: string, reason: string) {
    const qty = [...document.querySelectorAll<HTMLInputElement>(`input.ret[data-po="${id}"]`)].map((i) => Math.round(Number(i.value) || 0));
    this.post(`po-return/${id}`, { qty, reason });
  }

  act2(path: string, id: string, body: object) { this.post(`${path}/${id}`, body); }

  receive(id: string) {
    const inputs = document.querySelectorAll<HTMLInputElement>(`input.rcv[data-po="${id}"]`);
    this.act(id, 'receive', { qty: [...inputs].map((i) => Math.round(Number(i.value) || 0)) });
  }
}
