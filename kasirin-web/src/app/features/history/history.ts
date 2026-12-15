import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

interface Row { id: string; total: number; payment_method: string; payment_status: string; status: string; table_number: string; created_at: string; items: { name: string; qty: number }[] }

@Component({
  imports: [RouterLink],
  template: `
    <main class="space-y-3 p-4">
      <a class="underline" routerLink="/kasir/dashboard">← Kasir</a>
      <h1>Riwayat hari ini</h1>
      <p role="status">{{ message() }}</p>
      @for (o of rows(); track o.id) {
        <article class="p-4" [class.opacity-60]="o.status === 'batal'">
          <p class="font-bold">{{ time(o.created_at) }} · {{ o.table_number ? 'Meja ' + o.table_number : 'Tanpa meja' }} · Rp{{ o.total.toLocaleString('id-ID') }}</p>
          <p class="text-sm">{{ o.payment_method }} · {{ o.payment_status }} · {{ o.status }}</p>
          <p class="text-sm">@for (i of o.items; track $index) { {{ i.qty }}× {{ i.name }}; }</p>
          @if (o.status !== 'batal') {
            <div class="mt-2 flex flex-wrap gap-2">
              <input #reason class="grow" placeholder="Alasan pembatalan" />
              <button class="border px-4 text-red-600" (click)="cancel(o.id, reason.value)">{{ o.payment_status === 'paid' ? 'Refund' : 'Void' }}</button>
            </div>
          }
        </article>
      } @empty { <p>Belum ada transaksi.</p> }
    </main>`,
})
export class History implements OnInit {
  private http = inject(HttpClient);
  rows = signal<Row[]>([]);
  message = signal('');

  ngOnInit() { this.load(); }

  time = (t: string) => new Date(t).toLocaleTimeString('id-ID');

  private load() {
    this.http.get<Row[]>('/api/pos/history').subscribe({ next: (r) => this.rows.set(r), error: () => this.message.set('Gagal memuat.') });
  }

  cancel(order_id: string, reason: string) {
    this.message.set('Memproses...');
    this.http.post('/api/pos/void', { order_id, reason }).subscribe({
      next: () => { this.message.set('Transaksi dibatalkan.'); this.load(); },
      error: (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.'),
    });
  }
}
