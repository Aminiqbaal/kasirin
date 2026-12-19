import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnDestroy, OnInit, inject, signal } from '@angular/core';
import { Firestore, Unsubscribe, collection, doc, onSnapshot, query, where } from '@angular/fire/firestore';
import { RouterLink } from '@angular/router';
import { AppUser, Cafe } from '../../core/models';
import { AuthService } from '../../core/services/auth.service';

@Component({
  imports: [RouterLink],
  template: `
    <main class="mx-auto max-w-md space-y-3 p-4">
      <a class="underline" routerLink="/owner/dashboard">← Dashboard Owner</a>
      <h1 class="text-2xl font-bold">Pengaturan</h1>
      <p role="status">{{ message() }}</p>
      @if (cafe(); as c) {
        <h2 class="font-bold">Plugin</h2>
        <label class="flex gap-2"><input #online type="checkbox" [checked]="c.online_enabled" /> Toko online (ambil di tempat)</label>
        <label class="flex gap-2"><input #kitchen type="checkbox" [checked]="!c.kitchen_disabled" /> Layar dapur</label>
        <label class="block">Lebar printer thermal
          <select #width class="w-full rounded border p-2">
            <option value="58" [selected]="c.receipt_width !== 80">58 mm</option>
            <option value="80" [selected]="c.receipt_width === 80">80 mm</option>
          </select></label>
        <button class="w-full rounded bg-emerald-700 p-3 text-white"
          (click)="put('settings', { online_enabled: online.checked, kitchen_disabled: !kitchen.checked, receipt_width: +width.value })">Simpan</button>
        @if (c.online_enabled) { <p class="break-all">Tautan toko: <a class="underline" [href]="storeUrl()">{{ storeUrl() }}</a></p> }
      }
      @if (cafe(); as c) {
        <h2 class="font-bold">Absensi karyawan</h2>
        <label class="block">Jam masuk<input #ws class="w-full" type="time" [value]="c.work_start || ''" /></label>
        <label class="block">Jam pulang<input #we class="w-full" type="time" [value]="c.work_end || ''" /></label>
        <label class="block">Radius area absen (meter, 0 = tanpa batas)<input #rad class="w-full" type="number" min="0" max="5000" [value]="c.radius || 0" /></label>
        <button class="w-full bg-emerald-700 p-3 text-white" (click)="saveWorkplace(ws.value, we.value, +rad.value)">Simpan lokasi saya sekarang sebagai lokasi cafe</button>
        <h2 class="font-bold">WiFi pelanggan (dicetak di struk)</h2>
        <input #ssid class="w-full" placeholder="Nama WiFi" maxlength="40" [value]="c.wifi_ssid || ''" />
        <input #wpass class="w-full" placeholder="Password WiFi" maxlength="64" [value]="c.wifi_password || ''" />
        <button class="w-full bg-emerald-700 p-3 text-white" (click)="put('wifi', { wifi_ssid: ssid.value, wifi_password: wpass.value })">Simpan WiFi</button>
      }
      @if (cafe(); as c) {
        <h2 class="font-bold">Komisi ojek online (%)</h2>
        <label class="block">GoFood<input #gf class="w-full" type="number" min="0" max="90" [value]="c.gofood_fee || 0" /></label>
        <label class="block">GrabFood<input #gr class="w-full" type="number" min="0" max="90" [value]="c.grabfood_fee || 0" /></label>
        <label class="block">ShopeeFood<input #sf class="w-full" type="number" min="0" max="90" [value]="c.shopeefood_fee || 0" /></label>
        <button class="w-full bg-emerald-700 p-3 text-white" (click)="put('fees', { gofood_fee: +gf.value, grabfood_fee: +gr.value, shopeefood_fee: +sf.value })">Simpan komisi</button>
      }
      <h2 class="font-bold">Hak akses kasir</h2>
      @for (k of staff(); track k.uid) {
        <fieldset class="rounded border p-2">
          <legend>{{ k.name }}</legend>
          @for (p of permissions; track p[0]) {
            <label class="flex gap-2"><input type="checkbox" [checked]="!k.denied?.includes(p[0])" (change)="toggle(k, p[0])" /> {{ p[1] }}</label>
          }
        </fieldset>
      } @empty { <p>Belum ada kasir.</p> }
    </main>`,
})
export class Settings implements OnInit, OnDestroy {
  private db = inject(Firestore);
  private http = inject(HttpClient);
  private auth = inject(AuthService);
  private stops: Unsubscribe[] = [];
  permissions = [['diskon', 'Memberi diskon'], ['keuangan', 'Mencatat pemasukan/pengeluaran'], ['pindah', 'Pindah meja'], ['batal', 'Void dan refund'], ['harga', 'Ubah harga manual']];
  cafe = signal<Cafe | null>(null);
  staff = signal<AppUser[]>([]);
  storeUrl = signal('');
  message = signal('');

  async ngOnInit() {
    const id = (await this.auth.claims())!.cafe_id;
    const locked = () => this.message.set('Data tidak bisa dibaca.');
    this.storeUrl.set(`${location.origin}/order?cafe=${id}`);
    this.stops = [
      onSnapshot(doc(this.db, 'cafes', id), (s) => this.cafe.set(s.data() as Cafe), locked),
      onSnapshot(query(collection(this.db, 'users'), where('cafe_id', '==', id)),
        (s) => this.staff.set(s.docs.map((d) => d.data() as AppUser).filter((u) => u.role === 'kasir')), locked),
    ];
  }

  ngOnDestroy() { this.stops.forEach((s) => s()); }

  put(path: string, body: object) {
    this.message.set('Menyimpan...');
    this.http.put(`/api/owner/${path}`, body).subscribe({
      next: () => this.message.set('Tersimpan'),
      error: (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.'),
    });
  }

  async saveWorkplace(work_start: string, work_end: string, radius: number) {
    try {
      const here = await new Promise<GeolocationPosition>((ok, no) => navigator.geolocation.getCurrentPosition(ok, no, { enableHighAccuracy: true, timeout: 15000 }));
      this.put('workplace', { lat: here.coords.latitude, lng: here.coords.longitude, radius, work_start, work_end });
    } catch {
      this.message.set('Lokasi tidak bisa dibaca. Izinkan akses lokasi di browser.');
    }
  }

  toggle(k: AppUser, permission: string) {
    const list = k.denied ?? [];
    this.put(`kasir/${k.uid}/access`, {
      denied: list.includes(permission) ? list.filter((p) => p !== permission) : [...list, permission],
    });
  }
}
