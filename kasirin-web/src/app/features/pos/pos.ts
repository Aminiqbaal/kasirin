import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnDestroy, OnInit, computed, effect, inject, signal } from '@angular/core';
import { Firestore, Unsubscribe, collection, doc, getDoc, onSnapshot, query, where } from '@angular/fire/firestore';
import { RouterLink } from '@angular/router';
import { toDataURL } from 'qrcode';
import { Cafe, CafeTable, MenuItem, Order, PaymentMethod } from '../../core/models';
import { AuthService } from '../../core/services/auth.service';

interface Held { label: string; qty: Record<string, number>; table: string; discount: number }

const num = (e: Event) => Math.max(0, Math.floor(Number((e.target as HTMLInputElement).value) || 0));
const val = (e: Event) => (e.target as HTMLInputElement | HTMLSelectElement).value;

@Component({
  imports: [RouterLink],
  template: `
    <main class="mx-auto grid max-w-5xl gap-4 p-4 md:grid-cols-2">
      <section>
        <a class="underline" routerLink="/kasir/dashboard">← Meja dan pesanan</a>
        <input class="my-2 w-full rounded border p-2" placeholder="Cari nama, atau scan barcode" (input)="search.set(val($event))" (keydown.enter)="scan($event)" />
        <select class="mb-2 w-full rounded border p-2" (change)="category.set(val($event)); subcategory.set('')">
          <option value="">Semua kategori</option>
          @for (c of categories(); track c) { <option [value]="c">{{ c }}</option> }
        </select>
        @if (subcategories().length) {
          <select class="mb-2 w-full rounded border p-2" aria-label="Subkategori" (change)="subcategory.set(val($event))">
            <option value="">Semua subkategori</option>
            @for (c of subcategories(); track c) { <option [value]="c">{{ c }}</option> }
          </select>
        }
        <div class="grid grid-cols-2 gap-2">
          @for (m of shown(); track m.id) {
            <button class="card overflow-hidden text-left" [disabled]="!m.available" (click)="add(m.id, 1)">
              @if (m.photo_url) { <img [src]="m.photo_url" alt="" class="h-24 w-full object-cover" /> }
              <span class="block p-3">{{ m.name }}<br /><span class="text-emerald-700">Rp{{ m.price.toLocaleString('id-ID') }}</span></span>
            </button>
          }
        </div>
      </section>
      <section class="space-y-2">
        <h2 class="text-xl font-bold">Keranjang</h2>
        <button class="border px-3 py-1" [disabled]="!cart().length" (click)="hold()">Tahan transaksi</button>
        @for (h of held(); track $index) { <button class="chip mr-1" (click)="resume($index)">Lanjutkan {{ h.label }}</button> }
        @for (l of cart(); track l.menu.id) {
          <div class="flex items-center gap-2 border-b py-2">
            <span class="grow">{{ l.menu.name }}
              @if (l.menu.variants?.length) {
                <select class="ml-2" aria-label="Varian" (change)="pick(l.menu.id, $any($event.target).value)">
                  <option value="">Standar</option>
                  @for (v of l.menu.variants; track v.name) { <option [value]="v.name" [selected]="chosen()[l.menu.id] === v.name">{{ v.name }}</option> }
                </select>
              }
              @if (l.menu.units?.length) {
                <select class="ml-2" aria-label="Satuan jual" (change)="pickUnit(l.menu.id, $any($event.target).value)">
                  <option value="">Satuan dasar</option>
                  @for (u of l.menu.units; track u.name) { <option [value]="u.name" [selected]="unitPick()[l.menu.id] === u.name">{{ u.name }} (×{{ u.factor }})</option> }
                </select>
              }
              @if (l.menu.track_serial) { <input class="mt-1 block w-full" [placeholder]="'Nomor seri, pisahkan koma (' + l.qty + ' unit)'" (input)="setSerials(l.menu.id, val($event))" /> }
              <details class="mt-1 text-sm"><summary class="cursor-pointer text-slate-500">Harga / diskon</summary>
                <input class="w-28" type="number" min="1" placeholder="Harga baru" (input)="setLine(l.menu.id, 'price', num($event))" />
                <input class="w-24" type="number" min="0" max="100" placeholder="Diskon %" (input)="setLine(l.menu.id, 'pct', num($event))" />
              </details></span>
            <button class="size-9 rounded border" (click)="add(l.menu.id, -1)">−</button>{{ l.qty }}
            <button class="size-9 rounded border" (click)="add(l.menu.id, 1)">+</button>
          </div>
        } @empty { <p>Pilih menu untuk memulai.</p> }
        <select class="w-full rounded border p-2" #tbl (change)="table.set(val($event))">
          <option value="">Bawa pulang / tanpa meja</option>
          @for (t of tables(); track t.id) { <option [value]="t.number" [selected]="t.number === table()">Meja {{ t.number }}</option> }
        </select>
        <input class="w-full rounded border p-2" type="number" min="0" placeholder="Diskon (Rp)" [value]="discount() || ''" (input)="discount.set(num($event))" />
        <div class="flex gap-2">
          <input #phone class="grow rounded border p-2" type="tel" placeholder="Nomor HP member (opsional)" [value]="phone_()" (input)="setPhone(val($event))" />
          <button class="rounded border px-3" (click)="findMember()">Cari</button>
        </div>
        @if (member(); as c) {
          <p>{{ c.name }} · {{ c.tier }} · {{ c.points }} poin</p>
          @if (!c.birthday) {
            <div class="flex gap-2"><input #nb type="date" aria-label="Tanggal lahir" /><button class="border px-2" (click)="saveBirthday(nb.value)">Simpan tanggal lahir</button></div>
          }
          <input class="w-full rounded border p-2" type="number" min="0" [max]="c.points" placeholder="Tukar poin (1 poin = Rp100)" [value]="redeem() || ''" (input)="redeem.set(num($event))" />
          <select class="w-full" aria-label="Tukar hadiah" (change)="rewardId.set(val($event))">
            <option value="">Tanpa hadiah</option>
            @for (r of rewards(); track r.id) { @if (r.points <= c.points) { <option [value]="r.id">{{ r.name }} ({{ r.points }} poin)</option> } }
          </select>
          @if (rewardId() && !rewardOff()) { <p class="text-sm text-red-600">Tambahkan menu hadiahnya ke keranjang.</p> }
        } @else if (phone_()) {
          <div class="flex gap-2"><input #name class="grow rounded border p-2" placeholder="Nama pelanggan baru" /><input #bd type="date" aria-label="Tanggal lahir (opsional)" />
            <button class="rounded border px-3" (click)="register(name.value, bd.value)">Daftarkan</button></div>
        }
        <input #code class="w-full" placeholder="Kode voucher" [value]="voucher()" (change)="voucher.set(code.value)" />
        @if (promo().discount) { <p class="text-emerald-700">{{ promo().name }}: −Rp{{ promo().discount.toLocaleString('id-ID') }}</p> }
        <p class="text-2xl font-bold">Total Rp{{ total().toLocaleString('id-ID') }}</p>
        <input class="w-full rounded border p-2" type="number" min="0" placeholder="Uang tunai diterima" [value]="cash() || ''" (input)="cash.set(num($event))" />
        @if (cash() >= total() && total() > 0) { <p>Kembalian Rp{{ (cash() - total()).toLocaleString('id-ID') }}</p> }
        <details class="card p-3">
          <summary class="cursor-pointer font-semibold">Pembayaran terbagi</summary>
          @for (m of methods; track m) {
            @if (m !== 'hutang' || member()) {
              <label class="mt-2 flex items-center justify-between gap-2">{{ m }}<input class="w-36" type="number" min="0" [value]="parts()[m] || ''" (input)="setPart(m, num($event))" /></label>
            }
          }
          <p class="mt-2" [class.text-red-600]="remaining() !== 0">Sisa: Rp{{ remaining().toLocaleString('id-ID') }}</p>
          <p class="text-xs text-slate-500">Pastikan bagian QRIS sudah masuk sebelum menyimpan.</p>
          <button class="mt-2 w-full border p-2" [disabled]="!ready() || remaining() !== 0 || partList().length < 2" (click)="pay('split')">Simpan pembayaran terbagi</button>
        </details>
        <select class="w-full" aria-label="Jenis pesanan" (change)="channel.set(val($event))">
          <option value="" [selected]="!channel()">Makan di tempat / bungkus</option>
          <option value="gofood">GoFood</option><option value="grabfood">GrabFood</option><option value="shopeefood">ShopeeFood</option>
        </select>
        @if (channel()) {
          <input #orderNo class="w-full" placeholder="Nomor pesanan aplikasi" (input)="channelRef = orderNo.value" />
          <button class="w-full bg-emerald-700 p-3 text-white" [disabled]="!ready()" (click)="pay('online')">Simpan pesanan ojek online</button>
        } @else {
          <div class="flex gap-2">
          <button class="grow rounded bg-emerald-700 p-3 text-white disabled:opacity-40" [disabled]="!ready() || cash() < total()" (click)="pay('tunai')">Tunai</button>
          <button class="grow rounded border p-3 disabled:opacity-40" [disabled]="!ready()" (click)="pay('debit')">Debit</button>
          <button class="grow rounded border p-3 disabled:opacity-40" [disabled]="!ready() || redeem() > 0" (click)="pay('qris')">QRIS</button>
        </div>
        }
        <p role="status">{{ message() }}</p>
        @if (qr()) { <img [src]="qr()" alt="QRIS pembayaran" class="w-full max-w-xs" /><p>Cek uang masuk, lalu konfirmasi lunas di halaman pesanan.</p> }
      </section>
    </main>`,
})
export class Pos implements OnInit, OnDestroy {
  private db = inject(Firestore);
  private http = inject(HttpClient);
  private auth = inject(AuthService);
  private stops: Unsubscribe[] = [];
  num = num;
  val = val;
  menus = signal<MenuItem[]>([]);
  tables = signal<CafeTable[]>([]);
  qty = signal<Record<string, number>>({});
  search = signal('');
  category = signal('');
  table = signal('');
  discount = signal(0);
  cash = signal(0);
  busy = signal(false);
  methods = ['tunai', 'debit', 'qris', 'hutang'];
  parts = signal<Record<string, number>>({});
  partList = computed(() => Object.entries(this.parts()).filter(([, a]) => a > 0).map(([method, amount]) => ({ method, amount })));
  remaining = computed(() => this.total() - this.partList().reduce((s, p) => s + p.amount, 0));
  setPart(method: string, amount: number) { this.parts.update((p) => ({ ...p, [method]: amount })); }
  chosen = signal<Record<string, string>>({});
  serialText = signal<Record<string, string>>({});
  unitPick = signal<Record<string, string>>({});
  pickUnit(id: string, name: string) { this.unitPick.update((u) => ({ ...u, [id]: name })); }
  lineEdits = signal<Record<string, { price: number; pct: number }>>({});
  setLine(id: string, field: 'price' | 'pct', value: number) {
    this.lineEdits.update((e) => ({ ...e, [id]: { ...(e[id] ?? { price: 0, pct: 0 }), [field]: value } }));
  }
  lineTotal = (l: { menu: MenuItem; qty: number }) => {
    const e = this.lineEdits()[l.menu.id];
    const su = l.menu.units?.find((u) => u.name === this.unitPick()[l.menu.id]);
    const unit = e?.price ? e.price : su ? (su.price || l.menu.price * su.factor) + this.delta(l.menu) : l.menu.price + this.delta(l.menu);
    return unit * l.qty - Math.floor((unit * l.qty * (e?.pct ?? 0)) / 100);
  };
  setSerials(id: string, text: string) { this.serialText.update((s) => ({ ...s, [id]: text })); }
  serialList = (id: string) => (this.serialText()[id] ?? '').split(/[\n,]/).map((s) => s.trim()).filter(Boolean);
  pick(id: string, variant: string) { this.chosen.update((c) => ({ ...c, [id]: variant })); }
  delta = (m: MenuItem) => m.variants?.find((v) => v.name === this.chosen()[m.id])?.price_delta ?? 0;
  voucher = signal('');
  promo = signal({ discount: 0, name: '', subtotal: 0 });

  constructor() {
    // hitung ulang diskon setiap keranjang atau kode voucher berubah
    effect((onCleanup) => {
      const items = Object.entries(this.qty()).filter(([, q]) => q > 0).map(([menu_id, qty]) => ({ menu_id, qty, variant: this.chosen()[menu_id] ?? '', price: this.lineEdits()[menu_id]?.price || 0, discount_pct: this.lineEdits()[menu_id]?.pct || 0, unit: this.unitPick()[menu_id] ?? '' }));
      const code = this.voucher().trim();
      const channel = this.channel();
      const member = !!this.member();
      this.promo.set({ discount: 0, name: '', subtotal: 0 });
      if (!items.length) return;
      const request = this.http.post<{ discount: number; name: string; subtotal: number }>('/api/pos/quote', { items, code, channel, member, phone: member ? this.phone_() : '' }).subscribe({
        next: (p) => { this.promo.set(p); this.message.set(''); },
        error: (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Promo gagal dihitung.'),
      });
      onCleanup(() => request.unsubscribe());
    });
  }
  held = signal<Held[]>([]);
  private holdKey = '';
  private lastBody = '';
  private requestId = '';
  channel = signal('');
  channelRef = '';
  message = signal('');
  qr = signal('');

  subcategory = signal('');
  subcategories = computed(() => [...new Set(this.menus().filter((m) => !this.category() || m.category === this.category()).map((m) => m.subcategory).filter(Boolean))]);
  categories = computed(() => [...new Set(this.menus().map((m) => m.category).filter(Boolean))]);
  shown = computed(() => this.menus().filter((m) =>
    `${m.name} ${m.sku ?? ''}`.toLowerCase().includes(this.search().toLowerCase()) && (!this.category() || m.category === this.category()) && (!this.subcategory() || m.subcategory === this.subcategory())));
  cart = computed(() => this.menus().filter((m) => this.qty()[m.id]).map((menu) => ({ menu, qty: this.qty()[menu.id] })));
  base = computed(() => Math.max(0, (this.promo().subtotal || this.cart().reduce((s, l) => s + this.lineTotal(l), 0)) - this.discount() - this.redeem() * 100 - this.promo().discount - this.rewardOff()));
  rates = signal({ service: 0, tax: 0 });
  total = computed(() => {
    const service = Math.floor((this.base() * this.rates().service) / 100);
    return this.base() + service + Math.floor(((this.base() + service) * this.rates().tax) / 100);
  });
  phone_ = signal('');
  redeem = signal(0);
  member = signal<{ name: string; points: number; debt?: number; tier?: string; birthday?: string } | null>(null);
  rewards = signal<{ id: string; name: string; points: number; type: string; amount: number; menu_id: string }[]>([]);
  rewardId = signal('');
  rewardOff = computed(() => {
    const r = this.rewards().find((x) => x.id === this.rewardId());
    if (!r) return 0;
    if (r.type === 'amount') return r.amount;
    const line = this.cart().find((l) => l.menu.id === r.menu_id);
    return line ? line.menu.price + this.delta(line.menu) : 0;
  });
  ready = computed(() => this.total() > 0 && !this.busy());

  async ngOnInit() {
    const cafeId = (await this.auth.claims())!.cafe_id;
    const mine = where('cafe_id', '==', cafeId);
    this.holdKey = 'kasirin.hold.' + cafeId;
    this.http.get<{ rewards: { id: string; name: string; points: number; type: string; amount: number; menu_id: string }[] }>('/api/pos/rewards').subscribe({ next: (d) => this.rewards.set(d.rewards) });
    try { this.held.set(JSON.parse(localStorage.getItem(this.holdKey) ?? '[]')); } catch { this.held.set([]); }
    const cafe = (await getDoc(doc(this.db, 'cafes', cafeId))).data() as Cafe;
    this.rates.set({ service: cafe.service_percent ?? 0, tax: cafe.tax_percent ?? 0 });
    const locked = () => this.message.set('Data tidak bisa dibaca. Periksa status langganan.');
    this.stops = [
      onSnapshot(query(collection(this.db, 'menus'), mine), (s) => this.menus.set(s.docs.map((d) => d.data() as MenuItem)), locked),
      onSnapshot(query(collection(this.db, 'tables'), mine), (s) =>
        this.tables.set(s.docs.map((d) => d.data() as CafeTable).sort((a, b) => a.number.localeCompare(b.number))), locked),
    ];
  }

  ngOnDestroy() { this.stops.forEach((s) => s()); }

  private saveHeld(list: Held[]) {
    this.held.set(list);
    try { localStorage.setItem(this.holdKey, JSON.stringify(list)); } catch { this.message.set('Tahanan tidak tersimpan di perangkat ini.'); }
  }

  hold() {
    const label = (this.table() ? 'Meja ' + this.table() + ' ' : '') + new Date().toLocaleTimeString('id-ID');
    this.saveHeld([...this.held(), { label, qty: this.qty(), table: this.table(), discount: this.discount() }]);
    this.qty.set({});
    this.discount.set(0);
    this.table.set('');
  }

  resume(index: number) {
    if (this.cart().length) { this.message.set('Selesaikan atau tahan keranjang saat ini dulu.'); return; }
    const h = this.held()[index];
    this.qty.set(h.qty);
    this.table.set(h.table);
    this.discount.set(h.discount);
    this.saveHeld(this.held().filter((_, i) => i !== index));
  }

  scan(e: Event) {
    const code = val(e).trim().toLowerCase();
    const found = this.menus().find((m) => m.available && !!code && m.sku?.toLowerCase() === code);
    if (!found) return;
    this.add(found.id, 1);
    (e.target as HTMLInputElement).value = '';
    this.search.set('');
  }

  add(id: string, n: number) {
    this.qr.set('');
    this.qty.update((q) => ({ ...q, [id]: Math.min(100, Math.max(0, (q[id] ?? 0) + n)) }));
    if (!this.qty()[id]) this.lineEdits.update((e) => { const { [id]: removed, ...rest } = e; void removed; return rest; });
  }

  pay(payment_method: PaymentMethod) {
    this.busy.set(true);
    this.message.set('Menyimpan...');
    this.qr.set('');
    const items = this.cart().map((l) => ({ menu_id: l.menu.id, qty: l.qty, variant: this.chosen()[l.menu.id] ?? '', serials: this.serialList(l.menu.id), price: this.lineEdits()[l.menu.id]?.price || 0, discount_pct: this.lineEdits()[l.menu.id]?.pct || 0, unit: this.unitPick()[l.menu.id] ?? '' }));
    const body = { items, payment_method, voucher: this.voucher().trim(), reward_id: this.rewardId(), channel: this.channel(), channel_ref: this.channel() ? this.channelRef : '', table: this.table(), discount: this.discount(),
      cash_received: payment_method === 'tunai' ? this.cash() : 0,
      customer_phone: this.member() ? this.phone_() : '', payments: payment_method === 'split' ? this.partList() : [], redeem_points: this.redeem() };
    const signature = JSON.stringify(body);
    if (signature !== this.lastBody) {
      this.lastBody = signature;
      this.requestId = crypto.randomUUID().replaceAll('-', '');
    }
    this.http.post<Order>('/api/pos/orders', { ...body, request_id: this.requestId }).subscribe({
      next: (o) => {
        const change = payment_method === 'tunai' ? ` Kembalian Rp${(body.cash_received - o.total).toLocaleString('id-ID')}.` : '';
        this.lastBody = '';
        this.message.set('Pesanan tersimpan.' + change);
        this.qty.set({});
        this.discount.set(0);
        this.cash.set(0);
        this.table.set('');
        this.serialText.set({});
        this.lineEdits.set({});
        this.unitPick.set({});
        this.rewardId.set('');
        this.parts.set({});
        this.voucher.set('');
        this.channel.set('');
        this.channelRef = '';
        this.setPhone('');
        this.busy.set(false);
        if (payment_method === 'qris') this.showQr(o.id);
      },
      error: (e: HttpErrorResponse) => { this.busy.set(false); this.message.set(e.error?.error ?? 'Gagal. Coba lagi.'); },
    });
  }

  saveBirthday(birthday: string) {
    if (!birthday) return;
    this.http.put(`/api/pos/customers/${this.phone_()}/birthday`, { birthday }).subscribe({
      next: () => { this.member.update((m) => (m ? { ...m, birthday } : m)); this.message.set('Tanggal lahir tersimpan.'); },
      error: (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal menyimpan.'),
    });
  }

  setPhone(v: string) {
    this.phone_.set(v.replace(/\D/g, ''));
    this.member.set(null);
    this.redeem.set(0);
  }

  findMember() {
    const phone = this.phone_();
    if (!phone) return;
    this.http.get<{ name: string; points: number; debt?: number }>(`/api/pos/customers/${phone}`).subscribe({
      next: (c) => { if (phone === this.phone_()) this.member.set(c); this.message.set(c.debt ? `Piutang member: Rp${c.debt.toLocaleString('id-ID')}` : ''); },
      error: (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal mencari.'),
    });
  }

  register(name: string, birthday = '') {
    this.http.post<{ name: string; points: number }>('/api/pos/customers', { phone: this.phone_(), name, birthday }).subscribe({
      next: (c) => { this.member.set(c); this.message.set('Member terdaftar.'); },
      error: (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal mendaftar.'),
    });
  }

  private showQr(id: string) {
    this.http.get<{ payload: string }>(`/api/public/orders/${id}/qris`).subscribe({
      next: async (r) => this.qr.set(await toDataURL(r.payload, { width: 320 })),
      error: (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'QRIS gagal dibuat.'),
    });
  }
}
