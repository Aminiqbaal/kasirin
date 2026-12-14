import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnDestroy, OnInit, computed, inject, input, signal } from '@angular/core';
import { Firestore, Unsubscribe, doc, onSnapshot } from '@angular/fire/firestore';
import { toDataURL } from 'qrcode';
import { MenuItem, Order, PaymentMethod } from '../../core/models';

@Component({
  template: `
    <main class="mx-auto max-w-md p-4">
      @if (logo()) { <img [src]="logo()" alt="" class="mb-2 h-16" /> }
      <h1 class="text-2xl font-bold">{{ name() }} · {{ table() ? 'Meja ' + table() : 'Pesan online, ambil di tempat' }}</h1>
      <p class="text-red-600">{{ error() }}</p>
      @if (order(); as o) {
        <p class="mt-4 text-lg">Status: {{ o.status.replace('_', ' ') }}</p>
        <p>Total: Rp{{ o.total.toLocaleString('id-ID') }}</p>
        @if (qr() && o.payment_status === 'unpaid') {
          <img [src]="qr()" alt="QRIS pembayaran" class="w-full" />
          <p>Setelah membayar, tunjukkan bukti ke kasir.</p>
        }
      } @else {
        @if (!table()) {
          <input #who class="mb-2 w-full rounded border p-2" placeholder="Nama Anda" (input)="buyer = who.value" />
          <input #hp class="mb-2 w-full rounded border p-2" type="tel" placeholder="Nomor HP" (input)="contact = hp.value" />
        }
        @for (m of menus(); track m.id) {
          <div class="border-b py-3">
            <div class="flex items-center justify-between">
              @if (m.photo_url) { <img [src]="m.photo_url" alt="" class="mr-3 size-16 rounded object-cover" /> }
              <span class="grow">{{ m.name }}<br />Rp{{ m.price.toLocaleString('id-ID') }}</span>
              <span class="flex items-center gap-3">
                <button class="size-9 rounded border" (click)="add(m.id, -1)">−</button>
                {{ qty()[m.id] || 0 }}
                <button class="size-9 rounded border" (click)="add(m.id, 1)">+</button>
              </span>
            </div>
            @if (qty()[m.id]) {
              <input #n class="mt-2 w-full rounded border p-2" placeholder="Catatan" (input)="notes[m.id] = n.value" />
            }
          </div>
        }
        <p class="my-4 font-bold">Subtotal: Rp{{ total().toLocaleString('id-ID') }}</p>
        @if (charges()) { <p class="mb-3 text-sm">{{ charges() }}</p> }
        <button class="mb-2 w-full rounded bg-emerald-700 p-3 text-white" [disabled]="!total() || busy()" (click)="checkout('qris')">Bayar dengan QRIS</button>
        <button class="w-full rounded border p-3" [disabled]="!total() || busy()" (click)="checkout('tunai')">Bayar di kasir</button>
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
  contact = '';
  charges = signal('');
  menus = signal<MenuItem[]>([]);
  qty = signal<Record<string, number>>({});
  notes: Record<string, string> = {};
  order = signal<Order | null>(null);
  qr = signal('');
  error = signal('');
  busy = signal(false);
  total = computed(() => this.menus().reduce((s, m) => s + m.price * (this.qty()[m.id] ?? 0), 0));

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
      .map(([menu_id, qty]) => ({ menu_id, qty, note: this.notes[menu_id] ?? '' }));
    this.http.post<{ id: string }>(`/api/public/cafes/${this.cafe()}/orders`, { table: this.table() ?? '', customer_name: this.buyer, contact: this.contact, payment_method: method, items })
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
