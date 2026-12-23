import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnDestroy, OnInit, computed, inject, input, signal } from '@angular/core';
import { Firestore, Unsubscribe, doc, onSnapshot } from '@angular/fire/firestore';
import { toDataURL } from 'qrcode';
import { MenuItem, Order, PaymentMethod } from '../../core/models';

@Component({
  template: `
    <main class="mx-auto max-w-md p-4 pb-8">
      <section class="rounded-2xl bg-gradient-to-br from-navy via-royal to-teal-brand p-5 text-white">
        @if (logo()) { <img [src]="logo()" alt="" class="mb-3 size-16 rounded-xl bg-white object-contain p-1" /> }
        <h1 class="text-2xl font-extrabold">{{ name() }}</h1>
        <p class="opacity-90">{{ table() ? 'Meja ' + table() : 'Pesan online, ambil di tempat' }}</p>
      </section>
      <p class="my-2 text-red-600" role="alert">{{ error() }}</p>
      @if (order(); as o) {
        <div class="card space-y-2 p-5 text-center">
          <p class="text-sm text-slate-500">Status pesanan</p>
          <p class="text-2xl font-extrabold capitalize text-emerald-700">{{ o.status.replace('_', ' ') }}</p>
          <p class="text-lg font-bold">Total Rp{{ o.total.toLocaleString('id-ID') }}</p>
          @if (qr() && o.payment_status === 'unpaid') {
            <img [src]="qr()" alt="QRIS pembayaran" class="w-full" />
            <p>Setelah membayar, tunjukkan bukti ke kasir.</p>
          }
        </div>
      } @else {
        @if (!table()) {
          <input #who class="mb-2 w-full" placeholder="Nama Anda" (input)="buyer = who.value" />
          <input #hp class="mb-2 w-full" type="tel" placeholder="Nomor HP" (input)="contact = hp.value" />
        }
        @for (g of groups(); track g.title) {
          <h2 class="mt-4 mb-1 text-lg font-bold text-navy">{{ g.title }}</h2>
        @for (m of g.items; track m.id) {
          <article class="mb-3 overflow-hidden">
            @if (m.photo_url) { <img [src]="m.photo_url" [alt]="m.name" class="h-44 w-full object-cover" /> }
            <div class="p-4">
              <h2 class="!mt-0 text-lg font-bold">{{ m.name }}</h2>
              @if (m.description) { <p class="text-sm text-slate-500">{{ m.description }}</p> }
              <div class="mt-3 flex items-center justify-between">
                <span class="font-extrabold text-emerald-700">Rp{{ m.price.toLocaleString('id-ID') }}</span>
                <span class="flex items-center gap-3">
                  @if (qty()[m.id]) {
                    <button class="size-10 border" aria-label="Kurangi" (click)="add(m.id, -1)">−</button>
                    <span class="font-bold">{{ qty()[m.id] }}</span>
                  }
                  <button class="size-10 bg-emerald-700 text-xl text-white" aria-label="Tambah" (click)="add(m.id, 1)">+</button>
                </span>
              </div>
              @if (qty()[m.id]) {
                @if (m.variants?.length) {
                  <select class="mt-3 w-full" aria-label="Pilih varian" (change)="pick(m.id, $any($event.target).value)">
                    <option value="">Pilihan standar</option>
                    @for (v of m.variants; track v.name) { <option [value]="v.name">{{ v.name }} ({{ v.price_delta >= 0 ? '+' : '' }}Rp{{ v.price_delta.toLocaleString('id-ID') }})</option> }
                  </select>
                }
                <input #n class="mt-3 w-full" placeholder="Catatan, mis. tanpa gula" (input)="notes[m.id] = n.value" />
              }
            </div>
          </article>
        }
        }
        @if (total()) {
          <div class="card sticky bottom-3 space-y-2 p-4">
            <p class="flex justify-between text-lg font-extrabold"><span>Subtotal</span><span>Rp{{ total().toLocaleString('id-ID') }}</span></p>
            @if (charges()) { <p class="text-xs text-slate-500">{{ charges() }}</p> }
            <input #code class="w-full" placeholder="Kode voucher (opsional)" (input)="voucher = code.value" />
            <button class="w-full bg-emerald-700 p-3 text-white" [disabled]="busy()" (click)="checkout('qris')">Bayar dengan QRIS</button>
            <button class="w-full border p-3" [disabled]="busy()" (click)="checkout('tunai')">Bayar di kasir</button>
          </div>
        }
      }
    </main>`,
})
export class OrderPage implements OnInit, OnDestroy {
  cafe = input('');
  table = input('');
  private http = inject(HttpClient);
  private db = inject(Firestore);
  private stop?: Unsubscribe;
  name = signal('');
  logo = signal('');
  buyer = '';
  chosen = signal<Record<string, string>>({});
  pick(id: string, variant: string) { this.chosen.update((c) => ({ ...c, [id]: variant })); }
  delta = (m: MenuItem) => m.variants?.find((v) => v.name === this.chosen()[m.id])?.price_delta ?? 0;
  voucher = '';
  contact = '';
  charges = signal('');
  menus = signal<MenuItem[]>([]);
  qty = signal<Record<string, number>>({});
  notes: Record<string, string> = {};
  order = signal<Order | null>(null);
  qr = signal('');
  error = signal('');
  busy = signal(false);
  groups = computed(() => {
    const map = new Map<string, MenuItem[]>();
    for (const m of this.menus()) {
      const title = `${m.category || 'Lainnya'}${m.subcategory ? ' › ' + m.subcategory : ''}`;
      map.set(title, [...(map.get(title) ?? []), m]);
    }
    return [...map].sort((a, b) => a[0].localeCompare(b[0])).map(([title, items]) => ({ title, items }));
  });
  total = computed(() => this.menus().reduce((s, m) => s + (m.price + this.delta(m)) * (this.qty()[m.id] ?? 0), 0));

  private onError = (e: HttpErrorResponse) => { this.busy.set(false); this.error.set(e.error?.error ?? 'Gagal terhubung'); };

  ngOnInit() {
    this.http.get<{ logo_url: string; name: string; menus: MenuItem[]; service_percent: number; tax_percent: number }>(`/api/public/cafes/${this.cafe()}`).subscribe({
      next: (r) => { this.name.set(r.name); this.logo.set(r.logo_url); if (r.service_percent || r.tax_percent) this.charges.set(`Belum termasuk layanan ${r.service_percent}% dan pajak ${r.tax_percent}%.`); this.menus.set(r.menus); }, error: this.onError,
    });
  }

  ngOnDestroy() { this.stop?.(); }

  add(id: string, n: number) {
    this.qty.update((q) => ({ ...q, [id]: Math.min(50, Math.max(0, (q[id] ?? 0) + n)) }));
  }

  checkout(method: PaymentMethod) {
    this.busy.set(true);
    this.error.set('');
    const items = Object.entries(this.qty()).filter(([, q]) => q > 0)
      .map(([menu_id, qty]) => ({ menu_id, qty, note: this.notes[menu_id] ?? '', variant: this.chosen()[menu_id] ?? '' }));
    this.http.post<{ id: string }>(`/api/public/cafes/${this.cafe()}/orders`, { table: this.table() ?? '', customer_name: this.buyer, voucher: this.voucher.trim(), contact: this.contact, payment_method: method, items })
      .subscribe({ next: ({ id }) => this.watch(id, method), error: this.onError });
  }

  private watch(id: string, method: PaymentMethod) {
    this.stop = onSnapshot(doc(this.db, 'orders', id), (s) => this.order.set(s.data() as Order));
    if (method !== 'qris') return;
    this.http.get<{ payload: string }>(`/api/public/orders/${id}/qris`).subscribe({
      next: async (r) => this.qr.set(await toDataURL(r.payload, { width: 320 })), error: this.onError,
    });
  }
}
