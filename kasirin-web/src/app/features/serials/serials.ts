import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Menu { id: string; name: string; track_serial: boolean; stock: number }
interface Found { menu: string; serial: string; status: string; order_id: string; sold_at: string }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Nomor seri</h1>
      <p class="card p-3 text-sm">Untuk barang yang dilacak per unit (mis. botol edisi terbatas, merchandise, voucher fisik). Menu bernomor seri hanya dijual lewat kasir dan tidak tampil di halaman QR. Stok menu sama dengan jumlah unit tersedia.</p>
      <p role="status">{{ message() }}</p>
      @for (m of menus(); track m.id) {
        <article class="space-y-2 p-3">
          <p class="flex items-center justify-between"><b>{{ m.name }} · stok {{ m.stock }}</b>
            <button class="border px-3 text-sm" (click)="toggle(m)">{{ m.track_serial ? 'Matikan nomor seri' : 'Aktifkan nomor seri' }}</button></p>
          @if (m.track_serial) {
            <textarea class="sn w-full" rows="2" [attr.data-menu]="m.id" placeholder="Satu nomor seri per baris atau pisahkan dengan koma"></textarea>
            <button class="bg-emerald-700 px-3 py-1 text-white" (click)="add(m.id, $event)">Masukkan unit</button>
          }
        </article>
      }
      <h2>Bahan baku bernomor seri (satuan pcs)</h2>
      <p class="card p-3 text-sm">Untuk bahan yang dihitung per unit, mis. tabung gas dan galon. Saat resep memakai bahan ini, nomor seri yang paling lama dipakai lebih dulu dan tercatat pada pesanannya. Pembelian lewat halaman Bahan atau PO menambah stok tanpa nomor seri; gunakan form di sini untuk unit bernomor.</p>
      @for (i of ingredients(); track i.id) {
        <article class="space-y-2 p-3">
          <p class="flex items-center justify-between"><b>{{ i.name }} · stok {{ i.stock }}</b>
            <button class="border px-3 text-sm" (click)="toggleBahan(i)">{{ i.track_serial ? 'Matikan nomor seri' : 'Aktifkan nomor seri' }}</button></p>
          @if (i.track_serial) {
            <textarea class="sn w-full" rows="2" placeholder="Satu nomor seri per baris atau pisahkan dengan koma"></textarea>
            <button class="bg-emerald-700 px-3 py-1 text-white" (click)="addBahan(i.id, $event)">Masukkan unit</button>
          }
        </article>
      } @empty { <p class="text-sm">Belum ada bahan bersatuan pcs.</p> }
      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Cari nomor seri (garansi / pelacakan)</h2>
        <div class="flex gap-2"><input #q class="grow" placeholder="Nomor seri" /><button class="border px-4" (click)="find(q.value)">Cari</button></div>
        @for (f of found(); track f.serial + f.menu) { <p class="text-sm">{{ f.menu }} · {{ f.serial }} · <b>{{ f.status }}</b>{{ f.order_id ? ' · pesanan ' + f.order_id : '' }}</p> }
      </div>
    </main>`,
})
export class Serials implements OnInit {
  private http = inject(HttpClient);
  menus = signal<Menu[]>([]);
  ingredients = signal<Menu[]>([]);
  found = signal<Found[]>([]);
  message = signal('');

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load(q = '') {
    this.http.get<{ menus: Menu[]; ingredients: Menu[]; found?: Found[] }>('/api/owner/serials', { params: q ? { q } : {} }).subscribe({
      next: (d) => { this.menus.set(d.menus); this.ingredients.set(d.ingredients); if (q) this.found.set(d.found ?? []); }, error: this.onError,
    });
  }

  toggleBahan(i: Menu) {
    this.http.post('/api/owner/serials/bahan/toggle', { ingredient_id: i.id, enabled: !i.track_serial }).subscribe({ next: () => this.load(), error: this.onError });
  }

  addBahan(ingredient_id: string, e: Event) {
    const box = (e.target as HTMLElement).closest('article')!.querySelector('textarea') as HTMLTextAreaElement;
    const serials = box.value.split(/[\n,]/).map((s) => s.trim()).filter(Boolean);
    this.http.post('/api/owner/serials/bahan', { ingredient_id, serials }).subscribe({
      next: () => { box.value = ''; this.message.set(`${serials.length} unit dimasukkan.`); this.load(); }, error: this.onError,
    });
  }

  find(q: string) { if (q.trim()) this.load(q.trim()); }

  toggle(m: Menu) {
    this.http.post('/api/owner/serials/toggle', { menu_id: m.id, enabled: !m.track_serial }).subscribe({ next: () => this.load(), error: this.onError });
  }

  add(menu_id: string, e: Event) {
    const box = (e.target as HTMLElement).closest('article')!.querySelector('textarea') as HTMLTextAreaElement;
    const serials = box.value.split(/[\n,]/).map((s) => s.trim()).filter(Boolean);
    this.http.post('/api/owner/serials', { menu_id, serials }).subscribe({
      next: () => { box.value = ''; this.message.set(`${serials.length} unit dimasukkan.`); this.load(); }, error: this.onError,
    });
  }
}
