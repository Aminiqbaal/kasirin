import { HttpClient } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

interface CashFlow {
  sales: number; income: number; expense: number; net: number;
  entries: { id: string; type: string; category: string; amount: number; note: string; created_at: string }[];
}

@Component({
  imports: [RouterLink],
  template: `
    <main class="mx-auto max-w-xl space-y-3 p-4">
      <nav class="flex gap-3 underline"><a routerLink="/owner/dashboard">← Dashboard Owner</a><a routerLink="/kasir/shift">Catat dan rekap shift</a></nav>
      <h1 class="text-2xl font-bold">Arus kas</h1>
      <div class="flex flex-wrap gap-2">
        <input #from class="rounded border p-2" type="date" aria-label="Dari" [value]="today" />
        <input #to class="rounded border p-2" type="date" aria-label="Sampai" [value]="today" />
        <button class="rounded border px-3" (click)="load(from.value, to.value)">Tampilkan</button>
      </div>
      <p role="status">{{ message() }}</p>
      @if (data(); as d) {
        <p>Penjualan Rp{{ d.sales.toLocaleString('id-ID') }}</p>
        <p>Pemasukan lain Rp{{ d.income.toLocaleString('id-ID') }}</p>
        <p>Pengeluaran Rp{{ d.expense.toLocaleString('id-ID') }}</p>
        <p class="text-2xl font-bold">Arus kas bersih Rp{{ d.net.toLocaleString('id-ID') }}</p>
        @for (e of d.entries; track e.id) {
          <p class="border-b py-1">{{ e.created_at.slice(0, 10) }} · {{ e.type }} · {{ e.category }} · Rp{{ e.amount.toLocaleString('id-ID') }} {{ e.note }}</p>
        }
      }
    </main>`,
})
export class Finance implements OnInit {
  private http = inject(HttpClient);
  today = new Date().toLocaleDateString('en-CA');
  data = signal<CashFlow | null>(null);
  message = signal('');

  ngOnInit() { this.load(this.today, this.today); }

  load(from: string, to: string) {
    this.message.set('Memuat...');
    this.http.get<CashFlow>('/api/owner/finance', { params: { from, to } }).subscribe({
      next: (d) => { this.data.set(d); this.message.set(''); },
      error: () => this.message.set('Gagal memuat arus kas.'),
    });
  }
}
