import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnDestroy, OnInit, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { Firestore, Unsubscribe, collection, doc, onSnapshot, query, where } from '@angular/fire/firestore';
import { toDataURL } from 'qrcode';
import { compressImage } from '../../core/image';
import { Branches } from '../branches/branches';
import { AppUser, Cafe, CafeTable, MenuItem } from '../../core/models';
import { AuthService } from '../../core/services/auth.service';

@Component({
  imports: [ReactiveFormsModule, Branches],
  styles: `input:not([type=file]), textarea { width: 100%; }
    form:not(.plain), section { background: #fff; border: 1px solid #e3ecf7; border-radius: 1rem; padding: 1rem; }
    section form { border: 0; padding: 0; }
    button { border: 1px solid #0b6fb8; padding: .45rem .9rem; color: #0b6fb8; }
    form button { background: #0b6fb8; color: #fff; }`,
  template: `
    <main class="mx-auto max-w-2xl space-y-8 p-4">
      <header class="space-y-3"><h1 class="text-2xl font-bold">Kelola toko</h1></header>
      <p class="sticky top-0 rounded-lg bg-amber-100 px-3 empty:hidden" role="status">{{ message() }}</p>

      <app-branches />
      <label class="block">Logo kafe (tampil di struk dan halaman pelanggan)
        <input type="file" accept="image/*" (change)="upload($event, 'logo')" /></label>
      @if (logo()) { <img [src]="logo()" alt="Logo kafe" class="h-20" /> }

      <form [formGroup]="profile" (ngSubmit)="saveProfile()" class="space-y-2">
        <h2 class="text-xl font-bold">Profil dan pembayaran</h2>
        <input formControlName="name" placeholder="Nama kafe" />
        <input formControlName="address" placeholder="Alamat" />
        <input formControlName="receipt_footer" placeholder="Footer struk" />
        <label>Pajak (%)<input type="number" min="0" max="100" formControlName="tax_percent" /></label>
        <label>Biaya layanan (%)<input type="number" min="0" max="100" formControlName="service_percent" /></label>
        <div formGroupName="bank" class="space-y-2">
          <input formControlName="bank_name" placeholder="Nama bank" />
          <input formControlName="account_number" placeholder="Nomor rekening" />
          <input formControlName="account_name" placeholder="Atas nama" />
        </div>
        <textarea formControlName="qris_payload" placeholder="Payload QRIS statis (diawali 000201)"></textarea>
        <button [disabled]="profile.invalid">Simpan profil</button>
      </form>

      <section class="space-y-2">
        <h2 class="text-xl font-bold">Menu</h2>
        <form [formGroup]="menu" (ngSubmit)="addMenu()" class="grid gap-2 sm:grid-cols-2">
          <input formControlName="name" placeholder="Nama menu" />
          <input formControlName="category" placeholder="Kategori" />
          <input formControlName="subcategory" placeholder="Subkategori (opsional)" />
          <input type="number" formControlName="price" placeholder="Harga" />
          <input formControlName="sku" placeholder="Kode/barcode" />
          <textarea class="sm:col-span-2" formControlName="description" maxlength="200" placeholder="Deskripsi menu (maks. 200 huruf)"></textarea>
          <label class="sm:col-span-2">Foto menu <input type="file" accept="image/*" (change)="upload($event, 'new')" /></label>
          @if (photo()) { <img [src]="photo()" alt="Pratinjau foto" class="h-32 rounded-xl object-cover" /> }
          <button class="sm:col-span-2" [disabled]="menu.invalid">Tambah menu</button>
        </form>
        @for (m of menus(); track m.id) {
          <article class="flex gap-3 border p-3">
            <label class="size-20 shrink-0 cursor-pointer overflow-hidden rounded-xl bg-emerald-100 text-center text-xs">
              @if (m.photo_url) { <img [src]="m.photo_url" [alt]="m.name" class="size-full object-cover" /> } @else { <span class="mt-7 block">+ Foto</span> }
              <input type="file" accept="image/*" class="hidden" (change)="upload($event, m)" /></label>
            <div class="min-w-0 grow space-y-2">
              <p class="font-bold">{{ m.name }} · Rp{{ m.price.toLocaleString('id-ID') }}</p>
              <textarea rows="2" maxlength="200" [value]="m.description || ''" placeholder="Deskripsi" aria-label="Deskripsi" (change)="setDescription(m, $any($event.target).value)"></textarea>
              <input [value]="m.category || ''" (change)="setLabel(m, 'category', $any($event.target).value)" placeholder="Kategori" aria-label="Kategori" />
              <input [value]="m.subcategory || ''" (change)="setLabel(m, 'subcategory', $any($event.target).value)" placeholder="Subkategori" aria-label="Subkategori" />
              <input [value]="unitText(m)" (change)="setUnits(m, $any($event.target).value)" placeholder="Satuan jual: Dus:24:60000, Lusin:12" aria-label="Satuan jual" />
              <input [value]="variantText(m)" (change)="setVariants(m, $any($event.target).value)" placeholder="Varian: Large:5000, Small:-2000" aria-label="Varian" />
              <input [value]="bundleText(m)" (change)="setBundle(m, $any($event.target).value)" placeholder="Isi paket: Kopi Susu x2, Roti Bakar x1" aria-label="Isi paket" />
              <input [value]="m.sku || ''" (change)="setSku(m, $any($event.target).value)" placeholder="Kode" aria-label="Kode barang" />
              <div class="flex gap-2">
                <button (click)="toggle(m)">{{ m.available ? 'Tersedia' : 'Habis' }}</button>
                <button (click)="send('delete', 'menus/' + m.id)">Hapus</button>
              </div>
            </div>
          </article>
        }
      </section>

      <section class="space-y-2">
        <h2 class="text-xl font-bold">Meja dan QR</h2>
        <div class="flex gap-2">
          <input #no placeholder="Nomor meja, mis. 05" />
          <button (click)="send('post', 'tables', { number: no.value }); no.value = ''">Tambah</button>
        </div>
        <div class="grid grid-cols-2 gap-3 md:grid-cols-3">
          @for (t of tables(); track t.id) {
            <div class="rounded border p-2 text-center">
              <p class="font-bold">Meja {{ t.number }}</p>
              <img [src]="qr()[t.number]" [alt]="'QR meja ' + t.number" />
              <a class="underline" [href]="qr()[t.number]" [download]="'meja-' + t.number + '.png'">Unduh</a>
              <button (click)="send('delete', 'tables/' + t.number)">Hapus</button>
            </div>
          }
        </div>
      </section>

      <section class="space-y-2">
        <h2 class="text-xl font-bold">Kasir</h2>
        <form [formGroup]="kasir" (ngSubmit)="addKasir()" class="space-y-2">
          <input formControlName="name" placeholder="Nama kasir" />
          <input type="email" formControlName="email" placeholder="Email" autocomplete="off" />
          <input type="password" formControlName="password" placeholder="Password (min. 6)" autocomplete="new-password" />
          <button [disabled]="kasir.invalid">Tambah kasir</button>
        </form>
        @for (k of staff(); track k.uid) {
          <p class="flex flex-wrap items-center gap-2 border-b py-2">
            <span class="grow">{{ k.name }} · {{ k.email }}</span>
            <button (click)="send('put', 'kasir/' + k.uid, { name: k.name, active: !k.active })">{{ k.active ? 'Aktif' : 'Nonaktif' }}</button>
            <button (click)="send('delete', 'kasir/' + k.uid)">Hapus</button>
          </p>
        }
      </section>
    </main>`,
})
export class Owner implements OnInit, OnDestroy {
  private db = inject(Firestore);
  private http = inject(HttpClient);
  private auth = inject(AuthService);
  private fb = inject(FormBuilder).nonNullable;
  private stops: Unsubscribe[] = [];
  message = signal('');
  logo = signal('');
  photo = signal('');
  menus = signal<MenuItem[]>([]);
  tables = signal<CafeTable[]>([]);
  staff = signal<AppUser[]>([]);
  qr = signal<Record<string, string>>({});

  profile = this.fb.group({
    name: ['', Validators.required], address: [''], receipt_footer: [''], qris_payload: [''], tax_percent: [0], service_percent: [0],
    bank: this.fb.group({ bank_name: [''], account_number: [''], account_name: [''] }),
  });
  menu = this.fb.group({ name: ['', Validators.required], category: [''], subcategory: [''], sku: [''], description: [''], price: [0, Validators.min(1)] });
  kasir = this.fb.group({
    name: ['', Validators.required], email: ['', [Validators.required, Validators.email]],
    password: ['', [Validators.required, Validators.minLength(6)]],
  });

  async ngOnInit() {
    const cafe = (await this.auth.claims())!.cafe_id;
    const mine = where('cafe_id', '==', cafe);
    const locked = () => this.message.set('Data tidak bisa dibaca. Periksa status langganan.');
    const list = <T>(name: string, set: (rows: T[]) => void) =>
      onSnapshot(query(collection(this.db, name), mine), (s) => set(s.docs.map((d) => d.data() as T)), locked);

    this.stops = [
      onSnapshot(doc(this.db, 'cafes', cafe), (s) => {
        this.logo.set((s.data() as Cafe).logo_url ?? '');
        if (this.profile.pristine) this.profile.patchValue(s.data() as Cafe);
      }, locked),
      list<MenuItem>('menus', (rows) => this.menus.set(rows)),
      list<AppUser>('users', (rows) => this.staff.set(rows.filter((u) => u.role === 'kasir'))),
      list<CafeTable>('tables', async (rows) => {
        this.tables.set(rows.sort((a, b) => a.number.localeCompare(b.number)));
        const codes = await Promise.all(rows.map(async (t) =>
          [t.number, await toDataURL(`${location.origin}/order?cafe=${cafe}&table=${t.number}`, { width: 400 })]));
        this.qr.set(Object.fromEntries(codes));
      }),
    ];
  }

  ngOnDestroy() { this.stops.forEach((s) => s()); }

  send(method: 'post' | 'put' | 'delete', path: string, body?: object, after?: () => void) {
    if (method === 'delete' && !this.askDelete(path)) return;
    this.message.set('Menyimpan...');
    this.http.request(method, `/api/owner/${path}`, { body }).subscribe({
      next: () => { this.message.set('Tersimpan'); after?.(); },
      error: (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.'),
    });
  }

  private askDelete = (path: string) => window.confirm(`Hapus ${path.split('/')[0]} ini?`);

  saveProfile() {
    this.send('put', 'profile', this.profile.getRawValue(), () => this.profile.markAsPristine());
  }

  addMenu() {
    this.send('post', 'menus', { ...this.menu.getRawValue(), photo_url: this.photo(), available: true },
      () => { this.menu.reset(); this.photo.set(''); });
  }

  setDescription(m: MenuItem, description: string) { this.send('put', `menus/${m.id}`, { ...m, description: description.trim() }); }

  setLabel(m: MenuItem, field: 'category' | 'subcategory', value: string) { this.send('put', `menus/${m.id}`, { ...m, [field]: value.trim() }); }

  unitText = (m: MenuItem) => (m.units ?? []).map((u) => `${u.name}:${u.factor}${u.price ? ':' + u.price : ''}`).join(', ');

  setUnits(m: MenuItem, text: string) {
    const units = text.split(',').map((p) => p.trim()).filter(Boolean).map((p) => {
      const [name, factor, price] = p.split(':');
      return { name: name.trim(), factor: Math.round(Number(factor) || 0), price: Math.round(Number(price) || 0) };
    });
    this.send('put', `menus/${m.id}`, { ...m, units });
  }

  variantText = (m: MenuItem) => (m.variants ?? []).map((v) => `${v.name}:${v.price_delta}`).join(', ');

  bundleText = (m: MenuItem) => (m.bundle ?? []).map((b) => `${this.menus().find((x) => x.id === b.menu_id)?.name ?? '?'} x${b.qty}`).join(', ');

  setVariants(m: MenuItem, text: string) {
    const variants = text.split(',').map((p) => p.trim()).filter(Boolean).map((p) => {
      const [name, delta] = p.split(':');
      return { name: name.trim(), price_delta: Math.round(Number(delta) || 0) };
    });
    this.send('put', `menus/${m.id}`, { ...m, variants });
  }

  setBundle(m: MenuItem, text: string) {
    const bundle: { menu_id: string; qty: number }[] = [];
    for (const part of text.split(',').map((p) => p.trim()).filter(Boolean)) {
      const match = /^(.*?)\s*x\s*(\d+)$/i.exec(part);
      const found = this.menus().find((x) => x.name.toLowerCase() === (match?.[1] ?? part).trim().toLowerCase());
      if (!found) { this.message.set(`Menu "${part}" tidak ditemukan.`); return; }
      bundle.push({ menu_id: found.id, qty: Number(match?.[2] ?? 1) });
    }
    this.send('put', `menus/${m.id}`, { ...m, bundle });
  }

  setSku(m: MenuItem, sku: string) { this.send('put', `menus/${m.id}`, { ...m, sku: sku.trim() }); }

  async upload(e: Event, target: 'logo' | 'new' | MenuItem) {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    try {
      if (target === 'logo') this.send('put', 'logo', { logo_url: await compressImage(file, 400, 190_000) });
      else if (target === 'new') this.photo.set(await compressImage(file, 320, 55_000));
      else this.send('put', `menus/${target.id}`, { ...target, photo_url: await compressImage(file, 320, 55_000) });
    } catch {
      this.message.set('Gambar tidak bisa dipakai. Pilih foto JPG atau PNG lain.');
    }
  }

  toggle(m: MenuItem) { this.send('put', `menus/${m.id}`, { ...m, available: !m.available }); }

  addKasir() { this.send('post', 'kasir', this.kasir.getRawValue(), () => this.kasir.reset()); }
}
