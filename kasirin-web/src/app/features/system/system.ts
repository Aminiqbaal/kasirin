import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

interface Role { id: string; name: string; permissions: string[]; menus: string[] }
interface Staff { uid: string; name: string; role_id: string; cafe_ids?: string[] }

const PERMS: [string, string][] = [['diskon', 'Memberi diskon'], ['harga', 'Ubah harga manual'], ['keuangan', 'Catat pemasukan/pengeluaran'], ['pindah', 'Pindah meja'], ['batal', 'Void dan refund']];
const MENUS: [string, string][] = [['pos', 'POS'], ['riwayat', 'Riwayat & refund'], ['shift', 'Shift & kas'], ['piutang', 'Piutang'], ['dapur', 'Layar dapur'], ['absensi', 'Absensi'], ['sdm', 'Cuti & slip gaji'], ['permintaan', 'Minta beli']];
const DIRECTORY: [string, [string, string][]][] = [
  ['Toko dan bisnis', [['/owner/manage', 'Profil, logo, pajak, rekening, QRIS'], ['/owner/settings', 'Struk, WiFi, plugin, komisi, absensi'], ['/owner/cafes', 'Outlet (cafe) milik Anda'], ['/owner/subscription', 'Langganan dan pembayaran']]],
  ['Pengguna', [['/owner/manage', 'Akun kasir (tambah, nonaktifkan)'], ['/owner/hr', 'Data karyawan dan kontrak']]],
  ['Keamanan dan audit', [['/owner/audit', 'Audit log dan riwayat login'], ['/owner/devices', 'Manajemen perangkat']]],
  ['Integrasi dan data', [['/owner/integrations', 'API key, webhook, backup, restore'], ['/owner/export', 'Ekspor Excel']]],
  ['Pemantauan', [['/owner/monitor', 'Kesehatan sistem']]],
];

@Component({
  imports: [RouterLink],
  template: `
    <main class="space-y-4 p-4">
      <h1>Pusat sistem</h1>
      <nav class="flex flex-wrap gap-2">
        @for (t of tabs; track t[0]) { <button class="chip" [class.!bg-navy]="tab() === t[0]" [class.!text-white]="tab() === t[0]" (click)="tab.set(t[0])">{{ t[1] }}</button> }
      </nav>
      <p role="status">{{ message() }}</p>

      @if (tab() === 'peran') {
        <p class="card p-3 text-sm">Peran menentukan <b>izin</b> yang dijaga server (diskon, harga, dll.) dan <b>menu</b> yang tampil di halaman kasir. Menu hanya mengatur tampilan, bukan penghalang akses. Mengubah peran langsung berlaku untuk semua kasir yang memakainya.</p>
        <div class="card role space-y-2 p-4" data-id="">
          <h2 class="!mt-0 font-bold">Peran baru</h2>
          <input class="rname w-full" placeholder="Nama peran, mis. Supervisor" />
          <div class="grid gap-1 sm:grid-cols-2">
            <div><b class="text-sm">Izin</b>@for (p of perms; track p[0]) { <label class="flex gap-2 text-sm"><input type="checkbox" class="perm" [value]="p[0]" /> {{ p[1] }}</label> }</div>
            <div><b class="text-sm">Menu kasir</b>@for (m of menus; track m[0]) { <label class="flex gap-2 text-sm"><input type="checkbox" class="menu" [value]="m[0]" /> {{ m[1] }}</label> }</div>
          </div>
          <button class="bg-emerald-700 px-4 py-2 text-white" (click)="saveRole($event)">Buat peran</button>
        </div>
        @for (r of roles(); track r.id) {
          <article class="role space-y-2 p-4" [attr.data-id]="r.id">
            <input class="rname w-full font-bold" [value]="r.name" aria-label="Nama peran" />
            <div class="grid gap-1 sm:grid-cols-2">
              <div>@for (p of perms; track p[0]) { <label class="flex gap-2 text-sm"><input type="checkbox" class="perm" [value]="p[0]" [checked]="r.permissions.includes(p[0])" /> {{ p[1] }}</label> }</div>
              <div>@for (m of menus; track m[0]) { <label class="flex gap-2 text-sm"><input type="checkbox" class="menu" [value]="m[0]" [checked]="r.menus.includes(m[0])" /> {{ m[1] }}</label> }</div>
            </div>
            <div class="flex gap-2"><button class="border px-4 py-1" (click)="saveRole($event)">Simpan</button><button class="border px-4 py-1 text-red-600" (click)="removeRole(r.id)">Hapus</button></div>
          </article>
        }
        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Penugasan peran</h2>
          @for (s of staff(); track s.uid) {
            <label class="flex items-center justify-between gap-2">{{ s.name }}
              <select [attr.aria-label]="'Peran ' + s.name" (change)="assign(s.uid, $any($event.target).value)">
                <option value="">Tanpa peran (izin manual)</option>
                @for (r of roles(); track r.id) { <option [value]="r.id" [selected]="s.role_id === r.id">{{ r.name }}</option> }
              </select></label>
          } @empty { <p class="text-sm">Belum ada kasir.</p> }
        </div>
      }

      @if (tab() === 'outlet') {
        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Outlet yang boleh dipilih kasir</h2>
          <p class="text-sm text-slate-500">Kasir selalu bisa memakai outlet tempatnya sekarang. Centang outlet lain agar ia bisa berpindah sendiri (shift harus ditutup dulu). Izin dan menu kasir tetap mengikuti pengaturan saat ini. Hanya kasir yang sedang bertugas di outlet yang Anda kelola yang tampil di sini.</p>
          @for (s of staff(); track s.uid) {
            <div class="border-b py-2"><b>{{ s.name }}</b>
              <div class="flex flex-wrap gap-3">
                @for (c of cafes(); track c.id) { <label class="flex gap-2 text-sm"><input type="checkbox" [checked]="s.cafe_ids?.includes(c.id)" (change)="toggleOutlet(s, c.id, $any($event.target).checked)" /> {{ c.name }}</label> }
              </div></div>
          } @empty { <p class="text-sm">Belum ada kasir.</p> }
        </div>
      }

      @if (tab() === 'notif') {
        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Pemberitahuan yang ingin saya terima</h2>
          <p class="text-sm text-slate-500">Berlaku untuk akun Anda sendiri, pada ikon 🔔.</p>
          @for (k of kinds(); track k[0]) { <label class="flex gap-2"><input type="checkbox" class="kind" [value]="k[0]" [checked]="!muted().includes(k[0])" /> {{ k[1] }}</label> }
          <button class="bg-emerald-700 px-4 py-2 text-white" (click)="saveNotif()">Simpan</button>
        </div>
      }

      @if (tab() === 'aman') {
        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Kebijakan password kasir</h2>
          <label class="block text-sm">Panjang minimal password akun kasir baru atau yang diganti<input #min class="w-full" type="number" min="6" max="32" [value]="minPassword()" /></label>
          <button class="border px-4 py-2" (click)="saveSecurity(+min.value)">Simpan</button>
        </div>
        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Keluarkan dari semua perangkat</h2>
          <p class="text-sm text-slate-500">Mencabut seluruh sesi seorang kasir. Ia harus login ulang. Gunakan jika perangkat hilang atau akun dicurigai.</p>
          @for (s of staff(); track s.uid) { <p class="flex items-center justify-between">{{ s.name }}<button class="border px-3 text-red-600" (click)="forceLogout(s.uid, s.name)">Keluarkan</button></p> }
        </div>
      }

      @if (tab() === 'pusat') {
        @for (g of directory; track g[0]) {
          <div class="card p-4"><h2 class="!mt-0 font-bold">{{ g[0] }}</h2>
            @for (l of g[1]; track l[1]) { <p class="border-b py-1"><a class="underline" [routerLink]="l[0]">{{ l[1] }}</a></p> }</div>
        }
      }
    </main>`,
})
export class SystemHub implements OnInit {
  private http = inject(HttpClient);
  tabs: [string, string][] = [['peran', 'Peran & hak akses'], ['notif', 'Notifikasi'], ['outlet', 'Outlet kasir'], ['aman', 'Keamanan'], ['pusat', 'Semua pengaturan']];
  perms = PERMS;
  menus = MENUS;
  directory = DIRECTORY;
  tab = signal('peran');
  roles = signal<Role[]>([]);
  staff = signal<Staff[]>([]);
  kinds = signal<[string, string][]>([]);
  muted = signal<string[]>([]);
  minPassword = signal(6);
  cafes = signal<{ id: string; name: string }[]>([]);
  message = signal('');

  ngOnInit() {
    this.loadRoles();
    this.http.get<{ current: string; branches: { id: string; name: string }[] }>('/api/billing/branches').subscribe({ next: (r) => this.cafes.set(r.branches.filter((b) => b.id !== r.current)) });
    this.http.get<{ muted: string[]; kinds: [string, string][] }>('/api/pos/notif-prefs').subscribe({ next: (d) => { this.muted.set(d.muted); this.kinds.set(d.kinds); } });
    this.http.get<{ min_password: number }>('/api/owner/security').subscribe({ next: (d) => this.minPassword.set(d.min_password) });
  }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');
  private values = (root: Element, cls: string) => [...root.querySelectorAll<HTMLInputElement>(`input.${cls}:checked`)].map((i) => i.value);

  private loadRoles() {
    this.http.get<{ roles: Role[]; staff: Staff[] }>('/api/owner/roles').subscribe({ next: (d) => { this.roles.set(d.roles); this.staff.set(d.staff); }, error: this.onError });
  }

  saveRole(e: Event) {
    const card = (e.target as HTMLElement).closest('.role')!;
    const id = card.getAttribute('data-id') ?? '';
    const body = { name: (card.querySelector('.rname') as HTMLInputElement).value.trim(), permissions: this.values(card, 'perm'), menus: this.values(card, 'menu') };
    const req = id ? this.http.put(`/api/owner/roles/${id}`, body) : this.http.post('/api/owner/roles', body);
    req.subscribe({ next: () => { this.message.set('Peran tersimpan dan diterapkan.'); this.loadRoles(); }, error: this.onError });
  }

  removeRole(id: string) {
    if (window.confirm('Hapus peran ini? Kasir yang memakainya tetap memakai izin terakhirnya.')) {
      this.http.delete(`/api/owner/roles/${id}`).subscribe({ next: () => this.loadRoles(), error: this.onError });
    }
  }

  assign(uid: string, role_id: string) {
    this.http.put(`/api/owner/staff/${uid}/role`, { role_id }).subscribe({ next: () => { this.message.set('Peran ditetapkan.'); this.loadRoles(); }, error: this.onError });
  }

  toggleOutlet(s: Staff, id: string, on: boolean) {
    const list = on ? [...(s.cafe_ids ?? []), id] : (s.cafe_ids ?? []).filter((x) => x !== id);
    this.http.put(`/api/owner/staff/${s.uid}/outlets`, { cafe_ids: list }).subscribe({ next: () => { this.message.set('Outlet kasir diperbarui.'); this.loadRoles(); }, error: this.onError });
  }

  saveNotif() {
    const all = this.kinds().map((k) => k[0]);
    const on = this.values(document.body, 'kind');
    this.http.put('/api/pos/notif-prefs', { muted: all.filter((k) => !on.includes(k)) }).subscribe({ next: () => this.message.set('Pengaturan notifikasi tersimpan.'), error: this.onError });
  }

  saveSecurity(min: number) {
    this.http.put('/api/owner/security', { min_password: min }).subscribe({ next: () => this.message.set('Kebijakan password tersimpan.'), error: this.onError });
  }

  forceLogout(uid: string, name: string) {
    if (window.confirm(`Keluarkan ${name} dari semua perangkat?`)) {
      this.http.post(`/api/owner/staff/${uid}/logout`, {}).subscribe({ next: () => this.message.set(`${name} dikeluarkan dari semua perangkat.`), error: this.onError });
    }
  }
}
