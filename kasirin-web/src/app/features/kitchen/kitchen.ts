import { HttpClient } from '@angular/common/http';
import { Component, OnDestroy, OnInit, inject, signal } from '@angular/core';
import { Firestore, Unsubscribe, collection, onSnapshot, query, where } from '@angular/fire/firestore';
import { RouterLink } from '@angular/router';
import { Order } from '../../core/models';
import { AuthService } from '../../core/services/auth.service';

@Component({
  imports: [RouterLink],
  template: `
    <main class="p-4">
      <a class="underline" routerLink="/kasir/dashboard">← Kasir</a>
      <h1 class="text-3xl font-bold">Antrean dapur</h1>
      <p class="text-red-600">{{ error() }}</p>
      <div class="mt-3 grid gap-3 md:grid-cols-3">
        @for (o of orders(); track o.id) {
          <article class="rounded-lg border-2 p-4" [class.border-red-500]="minutes(o) >= 15">
            <p class="text-2xl font-bold">{{ o.table_number ? 'Meja ' + o.table_number : 'Bawa pulang' }}</p>
            <p>{{ minutes(o) }} menit</p>
            @for (i of o.items; track $index) { <p class="text-xl">{{ i.qty }}× {{ i.name }} <em>{{ i.note }}</em></p> }
            <button class="mt-3 w-full rounded bg-emerald-700 p-3 text-white" (click)="finish(o.id)">Selesai</button>
          </article>
        } @empty { <p>Tidak ada antrean.</p> }
      </div>
    </main>`,
})
export class Kitchen implements OnInit, OnDestroy {
  private db = inject(Firestore);
  private http = inject(HttpClient);
  private auth = inject(AuthService);
  private stop?: Unsubscribe;
  private timer?: ReturnType<typeof setInterval>;
  orders = signal<Order[]>([]);
  error = signal('');
  now = signal(Date.now());

  minutes = (o: Order) => Math.max(0, Math.floor((this.now() - (o.paid_at?.toMillis() ?? this.now())) / 60_000));

  async ngOnInit() {
    this.timer = setInterval(() => this.now.set(Date.now()), 30_000);
    const cafe = (await this.auth.claims())!.cafe_id;
    this.stop = onSnapshot(
      query(collection(this.db, 'orders'), where('cafe_id', '==', cafe), where('status', '==', 'diproses')),
      (s) => this.orders.set(s.docs.map((d) => d.data() as Order)
        .sort((a, b) => (a.paid_at?.toMillis() ?? 0) - (b.paid_at?.toMillis() ?? 0))),
      () => this.error.set('Data tidak bisa dibaca. Periksa status langganan.'),
    );
  }

  ngOnDestroy() { this.stop?.(); clearInterval(this.timer); }

  finish(id: string) {
    this.error.set('');
    this.http.post(`/api/pos/orders/${id}/done`, {}).subscribe({ error: () => this.error.set('Gagal. Coba lagi.') });
  }
}
