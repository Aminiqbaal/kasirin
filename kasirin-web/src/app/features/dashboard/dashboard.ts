import { Component, OnDestroy, OnInit, computed, inject, signal } from '@angular/core';
import { Firestore, Unsubscribe, collection, onSnapshot, query, where } from '@angular/fire/firestore';
import { Order } from '../../core/models';
import { AuthService } from '../../core/services/auth.service';
import { Branches } from '../branches/branches';

const day = (d: Date) => d.toLocaleDateString('en-CA');

@Component({
  imports: [Branches],
  template: `
    <main class="space-y-4 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h1 class="text-2xl font-bold">Dashboard</h1>
        <input type="date" aria-label="Tanggal" [value]="date()" (change)="date.set($any($event.target).value)" />
      </div>
      <app-branches />
      @if (loading()) {
        <p class="card p-6 text-center">Memuat data...</p>
      } @else {
        <div class="grid gap-3 sm:grid-cols-3">
          @for (s of stats(); track s[0]) {
            <div class="card p-4"><p class="text-sm text-slate-500">{{ s[0] }}</p><p class="text-2xl font-extrabold text-emerald-700">{{ s[1] }}</p></div>
          }
        </div>
        <div class="grid gap-3 lg:grid-cols-2">
          @for (c of charts(); track c.title) {
            <div class="card overflow-hidden">
              <p class="bg-emerald-700 px-4 py-3 font-bold text-white">{{ c.title }}</p>
              <div class="p-3">
                <p class="text-xs text-slate-500">Tertinggi: {{ c.max.toLocaleString('id-ID') }}</p>
                <svg viewBox="0 0 230 80" class="w-full" role="img" [attr.aria-label]="c.title + ' per jam'">
                  <polygon [attr.points]="'0,80 ' + c.points + ' 230,80'" fill="#16a3c4" opacity=".25" />
                  <polyline [attr.points]="c.points" fill="none" stroke="#0b6fb8" stroke-width="1.5" />
                </svg>
                <div class="flex justify-between text-xs text-slate-500"><span>00.00</span><span>06.00</span><span>12.00</span><span>18.00</span><span>23.00</span></div>
              </div>
            </div>
          }
        </div>
      }
      <p role="alert" class="text-red-600">{{ error() }}</p>
    </main>`,
})
export class Dashboard implements OnInit, OnDestroy {
  private db = inject(Firestore);
  private auth = inject(AuthService);
  private stop?: Unsubscribe;
  private orders = signal<Order[]>([]);
  date = signal(day(new Date()));
  loading = signal(true);
  error = signal('');

  private paid = computed(() => this.orders().filter((o) =>
    o.payment_status === 'paid' && o.status !== 'batal' && !!o.paid_at && day(o.paid_at.toDate()) === this.date()));

  stats = computed(() => {
    const total = this.paid().reduce((s, o) => s + o.total, 0);
    const count = this.paid().length;
    const rp = (n: number) => 'Rp' + Math.round(n).toLocaleString('id-ID');
    return [['Jumlah transaksi', String(count)], ['Pendapatan', rp(total)], ['Rata-rata per transaksi', rp(count ? total / count : 0)]];
  });

  charts = computed(() => {
    const count = Array<number>(24).fill(0);
    const money = Array<number>(24).fill(0);
    for (const o of this.paid()) {
      const hour = o.paid_at!.toDate().getHours();
      count[hour] += 1;
      money[hour] += o.total;
    }
    const chart = (title: string, values: number[]) => {
      const max = Math.max(...values);
      return { title, max, points: values.map((v, i) => `${i * 10},${78 - (max ? (v / max) * 72 : 0)}`).join(' ') };
    };
    return [chart('Grafik transaksi', count), chart('Grafik pendapatan', money)];
  });

  async ngOnInit() {
    const cafe = (await this.auth.claims())!.cafe_id;
    this.stop = onSnapshot(query(collection(this.db, 'orders'), where('cafe_id', '==', cafe)),
      (s) => { this.orders.set(s.docs.map((d) => d.data() as Order)); this.loading.set(false); },
      () => { this.loading.set(false); this.error.set('Data tidak bisa dibaca. Periksa status langganan.'); });
  }

  ngOnDestroy() { this.stop?.(); }
}
