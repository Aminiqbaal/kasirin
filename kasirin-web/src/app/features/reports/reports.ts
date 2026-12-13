import { Component, OnInit, computed, inject, signal } from '@angular/core';
import { Firestore, collection, getDocs, query, where } from '@angular/fire/firestore';
import { RouterLink } from '@angular/router';
import { Order } from '../../core/models';
import { AuthService } from '../../core/services/auth.service';

const day = (d: Date) => d.toLocaleDateString('en-CA');

@Component({
  imports: [RouterLink],
  template: `
    <main class="mx-auto max-w-xl space-y-3 p-4">
      <a class="underline" routerLink="/owner/dashboard">← Dashboard Owner</a>
      <h1 class="text-2xl font-bold">Laporan penjualan</h1>
      <div class="flex flex-wrap gap-2">
        <input class="rounded border p-2" type="date" aria-label="Dari" [value]="from()" (change)="from.set($any($event.target).value)" />
        <input class="rounded border p-2" type="date" aria-label="Sampai" [value]="to()" (change)="to.set($any($event.target).value)" />
        <select class="rounded border p-2" (change)="method.set($any($event.target).value)">
          <option value="">Semua metode</option><option value="qris">QRIS</option>
          <option value="tunai">Tunai</option><option value="debit">Debit</option>
        </select>
        <button class="rounded border px-3" (click)="export()">Ekspor CSV</button>
      </div>
      <p role="status">{{ message() }}</p>
      <p class="text-2xl font-bold">Omzet Rp{{ total().toLocaleString('id-ID') }}</p>
      <p>{{ rows().length }} transaksi lunas</p>
      <h2 class="font-bold">Produk terlaris</h2>
      @for (p of top(); track p[0]) { <p>{{ p[0] }}: {{ p[1] }}</p> }
      <h2 class="font-bold">Transaksi</h2>
      @for (o of rows(); track o.id) {
        <p class="border-b py-1">{{ o.paid_at!.toDate().toLocaleString('id-ID') }} · {{ o.payment_method }} · Rp{{ o.total.toLocaleString('id-ID') }}</p>
      }
    </main>`,
})
export class Reports implements OnInit {
  private db = inject(Firestore);
  private auth = inject(AuthService);
  private orders = signal<Order[]>([]);
  from = signal(day(new Date()));
  to = signal(day(new Date()));
  method = signal('');
  message = signal('Memuat...');

  rows = computed(() => this.orders().filter((o) => {
    if (o.payment_status !== 'paid' || o.status === 'batal' || !o.paid_at) return false;
    const d = day(o.paid_at.toDate());
    return d >= this.from() && d <= this.to() && (!this.method() || o.payment_method === this.method());
  }).sort((a, b) => b.paid_at!.toMillis() - a.paid_at!.toMillis()));
  total = computed(() => this.rows().reduce((s, o) => s + o.total, 0));
  top = computed(() => {
    const count: Record<string, number> = {};
    this.rows().forEach((o) => o.items.forEach((i) => (count[i.name] = (count[i.name] ?? 0) + i.qty)));
    return Object.entries(count).sort((a, b) => b[1] - a[1]).slice(0, 5);
  });

  async ngOnInit() {
    try {
      const cafe = (await this.auth.claims())!.cafe_id;
      const snap = await getDocs(query(collection(this.db, 'orders'), where('cafe_id', '==', cafe)));
      this.orders.set(snap.docs.map((d) => d.data() as Order));
      this.message.set('');
    } catch {
      this.message.set('Laporan gagal dimuat. Periksa status langganan.');
    }
  }

  export() {
    const lines = this.rows().map((o) => [o.id, o.paid_at!.toDate().toISOString(), o.payment_method, o.total].join(','));
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([['id,waktu,metode,total', ...lines].join('\n')], { type: 'text/csv' }));
    a.download = `laporan-${this.from()}-${this.to()}.csv`;
    a.click();
    URL.revokeObjectURL(a.href);
  }
}
