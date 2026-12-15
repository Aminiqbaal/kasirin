import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

interface Debtor { phone: string; name: string; debt: number }

@Component({
  imports: [RouterLink],
  template: `
    <main class="space-y-3 p-4">
      <a class="underline" routerLink="/kasir/dashboard">← Kasir</a>
      <h1>Piutang pelanggan</h1>
      <p role="status">{{ message() }}</p>
      <div class="card p-4"><p class="text-sm text-slate-500">Total piutang</p><p class="text-2xl font-extrabold">Rp{{ total().toLocaleString('id-ID') }}</p></div>
      @for (d of debtors(); track d.phone) {
        <article class="flex flex-wrap items-center gap-2 p-3">
          <span class="grow"><b>{{ d.name }}</b> · {{ d.phone }} · Rp{{ d.debt.toLocaleString('id-ID') }}</span>
          <input #amount class="w-32" type="number" min="1" [max]="d.debt" [value]="d.debt" aria-label="Jumlah bayar" />
          <select #method aria-label="Metode"><option>tunai</option><option>debit</option><option>qris</option></select>
          <button class="bg-emerald-700 px-3 py-1 text-white" (click)="pay(d.phone, +amount.value, method.value)">Terima</button>
        </article>
      } @empty { <p>Tidak ada piutang.</p> }
    </main>`,
})
export class Debts implements OnInit {
  private http = inject(HttpClient);
  debtors = signal<Debtor[]>([]);
  message = signal('');
  total = computed(() => this.debtors().reduce((s, d) => s + d.debt, 0));

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Debtor[]>('/api/pos/debts').subscribe({ next: (d) => this.debtors.set(d), error: this.onError });
  }

  pay(phone: string, amount: number, method: string) {
    this.http.post(`/api/pos/customers/${phone}/debt`, { amount, method }).subscribe({
      next: () => { this.message.set('Pembayaran dicatat.'); this.load(); }, error: this.onError,
    });
  }
}
