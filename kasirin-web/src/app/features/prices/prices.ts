import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Data { menus: { id: string; name: string; price: number }[]; lists: Record<string, Record<string, number>> }
const TARGETS: [string, string][] = [['member', 'Harga member'], ['gofood', 'GoFood'], ['grabfood', 'GrabFood'], ['shopeefood', 'ShopeeFood']];

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Daftar harga</h1>
      <p class="card p-3 text-sm">Harga khusus hanya dipakai di kasir (POS): member terdaftar memakai <b>Harga member</b>, pesanan ojek online memakai harga platformnya. Menu yang dikosongkan memakai harga normal. Selisih varian tetap berlaku.</p>
      <p role="status">{{ message() }}</p>
      <div class="flex flex-wrap items-center gap-2">
        <select aria-label="Daftar harga" (change)="target.set($any($event.target).value)">
          @for (t of targets; track t[0]) { <option [value]="t[0]">{{ t[1] }}</option> }
        </select>
        <input #pct class="w-28" type="number" placeholder="Naik/turun %" aria-label="Persen" />
        <button class="border px-3 py-2" (click)="fill(+pct.value)">Isi dari harga normal</button>
        <button class="bg-emerald-700 px-4 py-2 text-white" (click)="save()">Simpan</button>
      </div>
      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Samakan harga ke cafe lain</h2>
        <p class="text-sm text-slate-500">Menyalin harga menu dan semua daftar harga di cafe ini ke cafe yang Anda pilih. Menu dicocokkan lewat nama.</p>
        @for (c of others(); track c.id) { <label class="flex gap-2"><input type="checkbox" class="sync" [value]="c.id" /> {{ c.name }}</label> } @empty { <p class="text-sm">Anda hanya punya satu cafe.</p> }
        @if (others().length) { <button class="border px-4 py-2" (click)="sync()">Salin harga</button> }
      </div>
      @for (m of data()?.menus; track m.id + target()) {
        <label class="card flex items-center justify-between gap-2 p-3">
          <span>{{ m.name }} <span class="text-sm text-slate-500">normal Rp{{ m.price.toLocaleString('id-ID') }}</span></span>
          <input class="price w-36" type="number" min="0" [attr.data-id]="m.id" [value]="data()?.lists?.[target()]?.[m.id] ?? ''" placeholder="harga normal" />
        </label>
      }
    </main>`,
})
export class Prices implements OnInit {
  private http = inject(HttpClient);
  targets = TARGETS;
  target = signal('member');
  data = signal<Data | null>(null);
  message = signal('');

  others = signal<{ id: string; name: string }[]>([]);

  ngOnInit() {
    this.load();
    this.http.get<{ current: string; branches: { id: string; name: string }[] }>('/api/billing/branches').subscribe({
      next: (r) => this.others.set(r.branches.filter((b) => b.id !== r.current)),
    });
  }

  sync() {
    const cafe_ids = [...document.querySelectorAll<HTMLInputElement>('input.sync:checked')].map((i) => i.value);
    if (!cafe_ids.length || !window.confirm('Harga menu di cafe terpilih akan diganti dengan harga cafe ini.')) return;
    this.http.post<{ menus_changed: number }>('/api/owner/prices/sync', { cafe_ids }).subscribe({
      next: (r) => this.message.set(`${r.menus_changed} harga menu diperbarui.`), error: this.onError,
    });
  }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Data>('/api/owner/prices').subscribe({ next: (d) => this.data.set(d), error: this.onError });
  }

  private inputs = () => [...document.querySelectorAll<HTMLInputElement>('input.price')];

  fill(percent: number) {
    const base = new Map(this.data()?.menus.map((m) => [m.id, m.price]));
    this.inputs().forEach((i) => (i.value = String(Math.max(1, Math.round((base.get(i.dataset['id']!) ?? 0) * (1 + percent / 100))))));
  }

  save() {
    const prices: Record<string, number> = {};
    this.inputs().filter((i) => Number(i.value) > 0).forEach((i) => (prices[i.dataset['id']!] = Math.round(Number(i.value))));
    this.http.put(`/api/owner/prices/${this.target()}`, { prices }).subscribe({
      next: () => { this.message.set('Daftar harga tersimpan.'); this.load(); }, error: this.onError,
    });
  }
}
