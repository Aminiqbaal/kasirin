import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnDestroy, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Outlets } from '../branches/outlets';
import { Firestore, Unsubscribe, collection, doc, getDoc, onSnapshot, query, where } from '@angular/fire/firestore';
import { CafeTable, Order, TableStatus } from '../../core/models';
import { AuthService } from '../../core/services/auth.service';

@Component({
  imports: [RouterLink, Outlets],
  template: `
    <main class="p-4">
      <app-outlets />
      <p class="text-red-600">{{ error() }}</p>
      <button class="chip" (click)="toggleSound()">Suara pesanan baru: {{ sound() ? 'aktif' : 'mati' }}</button>
      @if (show('pos')) { <a class="mb-3 inline-block rounded bg-emerald-700 px-4 py-2 text-white" routerLink="/kasir/pos">+ Pesanan baru</a> } @if (show('shift')) { <a class="ml-3 underline" routerLink="/kasir/shift">Shift dan kas</a> } @if (show('riwayat')) { <a class="ml-3 underline" routerLink="/kasir/riwayat">Riwayat / refund</a> } @if (show('absensi')) { <a class="ml-3 underline" routerLink="/kasir/absensi">Absensi</a> } @if (show('permintaan')) { <a class="ml-3 underline" routerLink="/kasir/permintaan">Minta beli</a> } @if (show('piutang')) { <a class="ml-3 underline" routerLink="/kasir/piutang">Piutang</a> } @if (show('sdm')) { <a class="ml-3 underline" routerLink="/kasir/sdm">Cuti & slip</a> } @if (kitchen()) { @if (show('dapur')) { <a class="ml-3 underline" routerLink="/kasir/dapur">Layar dapur</a> } }
      <h2 class="text-xl font-bold">Meja</h2>
      <div class="my-3 grid grid-cols-3 gap-3 md:grid-cols-6">
        @for (t of tables(); track t.id) {
          <div class="rounded-lg p-3 text-center" [class]="colors[t.status]">
            <p class="text-2xl font-bold">{{ t.number }}</p>
            <p>{{ t.status.replace('_', ' ') }}</p>
            @if (t.status === 'selesai') { <button class="underline" (click)="post('tables/' + t.number + '/reset')">Kosongkan</button> }
          </div>
        }
      </div>
      <h2 class="text-xl font-bold">Pesanan aktif</h2>
      @for (o of orders(); track o.id) {
        <article class="my-2 rounded border p-3">
          <p class="font-bold">{{ o.table_number ? 'Meja ' + o.table_number : 'Bawa pulang' }} · Rp{{ o.total.toLocaleString('id-ID') }} · {{ o.payment_method }}</p>
          @if (o.channel) { <p class="font-semibold text-emerald-700">{{ o.channel }} · {{ o.channel_ref }}</p> }
          @if (o.customer_name) { <p>Online: {{ o.customer_name }} · {{ o.contact }}</p> }
          @for (i of o.items; track $index) { <p>{{ i.qty }}x {{ i.name }} {{ i.note }}</p> }
          <div class="mt-2 flex flex-wrap gap-4">
            <select class="rounded border p-2" aria-label="Pindah meja" (change)="move(o.id, $any($event.target))">
              <option value="">Pindah meja…</option>
              @for (t of tables(); track t.id) { @if (t.status === 'kosong') { <option [value]="t.number">Meja {{ t.number }}</option> } }
            </select>
            @if (o.status === 'menunggu_pembayaran') {
              <button class="rounded bg-emerald-700 px-3 py-2 text-white" (click)="post('orders/' + o.id + '/confirm')">Konfirmasi lunas</button>
            } @else {
              <button class="rounded bg-slate-800 px-3 py-2 text-white" (click)="post('orders/' + o.id + '/done')">Selesai</button>
              <button class="underline" (click)="receipt(o.id)">Unduh struk</button>
            }
          </div>
        </article>
      } @empty { <p>Belum ada pesanan.</p> }
    </main>`,
})
export class Kasir implements OnInit, OnDestroy {
  private db = inject(Firestore);
  private http = inject(HttpClient);
  private auth = inject(AuthService);
  private stops: Unsubscribe[] = [];
  tables = signal<CafeTable[]>([]);
  orders = signal<Order[]>([]);
  error = signal('');
  kitchen = signal(false);
  menus = signal<string[]>([]);
  show = (m: string) => this.menus().length === 0 || this.menus().includes(m);
  private firstLoad = true;
  sound = signal((() => { try { return localStorage.getItem('kasirin.sound') !== 'off'; } catch { return true; } })());

  toggleSound() {
    const on = !this.sound();
    this.sound.set(on);
    try { localStorage.setItem('kasirin.sound', on ? 'on' : 'off'); } catch { /* abaikan */ }
    if (on && 'Notification' in window && Notification.permission === 'default') void Notification.requestPermission();
  }

  private ping(n: number) {
    if (!this.sound()) return;
    try {
      const ctx = new AudioContext();
      const tone = ctx.createOscillator();
      tone.frequency.value = 880;
      tone.connect(ctx.destination);
      tone.start();
      setTimeout(() => { tone.stop(); void ctx.close(); }, 250);
    } catch { /* browser menolak suara sebelum ada interaksi */ }
    if ('Notification' in window && Notification.permission === 'granted') new Notification('kaSIrin', { body: `${n} pesanan baru menunggu` });
  }
  colors: Record<TableStatus, string> = {
    kosong: 'bg-slate-100', menunggu_pembayaran: 'bg-amber-200', terisi: 'bg-sky-200', selesai: 'bg-emerald-200',
  };

  async ngOnInit() {
    this.http.get<{ menus: string[] | null }>('/api/pos/me').subscribe({ next: (r) => this.menus.set(r.menus ?? []) });
    const cafe = (await this.auth.claims())!.cafe_id;
    const locked = () => this.error.set('Data tidak bisa dibaca. Periksa status langganan kafe.');
    const mine = where('cafe_id', '==', cafe);
    getDoc(doc(this.db, 'cafes', cafe)).then((s) => this.kitchen.set(!s.data()?.['kitchen_disabled']), locked);
    this.stops = [
      onSnapshot(query(collection(this.db, 'tables'), mine), (s) =>
        this.tables.set(s.docs.map((d) => d.data() as CafeTable).sort((a, b) => a.number.localeCompare(b.number))), locked),
      onSnapshot(query(collection(this.db, 'orders'), mine, where('status', 'in', ['menunggu_pembayaran', 'diproses'])), (s) => {
        const fresh = s.docChanges().filter((ch) => ch.type === 'added' && (ch.doc.data() as Order).status === 'menunggu_pembayaran').length;
        if (!this.firstLoad && fresh) this.ping(fresh);
        this.firstLoad = false;
        this.orders.set(s.docs.map((d) => d.data() as Order));
      }, locked),
    ];
  }

  ngOnDestroy() { this.stops.forEach((s) => s()); }

  private onError = (e: HttpErrorResponse) => this.error.set(e.error?.error ?? 'Gagal. Coba lagi.');

  post(path: string) {
    this.error.set('');
    this.http.post(`/api/pos/${path}`, {}).subscribe({ error: this.onError });
  }

  move(order_id: string, select: HTMLSelectElement) {
    const table = select.value;
    select.value = '';
    if (!table) return;
    this.error.set('');
    this.http.post('/api/pos/move', { order_id, table }).subscribe({ error: this.onError });
  }

  receipt(id: string) {
    this.http.get(`/api/pos/orders/${id}/receipt`, { responseType: 'blob' }).subscribe({
      next: (blob) => {
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `struk-${id}.pdf`;
        a.click();
        URL.revokeObjectURL(a.href);
      },
      error: () => this.error.set('Struk gagal dibuat.'),
    });
  }
}
