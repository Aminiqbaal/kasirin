import { HttpClient } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

interface CashFlow {
  sales: number; income: number; expense: number; net: number; tax: number; cogs: number; profit: number;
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
        <h2 class="font-bold">Laba rugi (perkiraan)</h2>
        <p>Pajak dipungut Rp{{ d.tax.toLocaleString('id-ID') }} · Harga modal terjual Rp{{ d.cogs.toLocaleString('id-ID') }}</p>
        <p class="text-2xl font-bold">Laba Rp{{ d.profit.toLocaleString('id-ID') }}</p>
        @for (e of d.entries; track e.id) {
          <p class="border-b py-1">{{ e.created_at.slice(0, 10) }} · {{ e.type }} · {{ e.category }} · Rp{{ e.amount.toLocaleString('id-ID') }} {{ e.note }}</p>
        }
      }
      <h2 class="font-bold">Harga modal per menu</h2>
      @for (m of costs(); track m.id) {
        <label class="flex items-center justify-between gap-2">{{ m.name }}
          <input class="w-32 rounded border p-2" type="number" min="0" [value]="m.cost" (change)="saveCost(m.id, +$any($event.target).value)" /></label>
      }
    </main>`,
})
export class Finance implements OnInit {
  private http = inject(HttpClient);
  today = new Date().toLocaleDateString('en-CA');
  data = signal<CashFlow | null>(null);
  message = signal('');

  costs = signal<{ id: string; name: string; cost: number }[]>([]);

  ngOnInit() {
    this.load(this.today, this.today);
    this.http.get<{ id: string; name: string; cost: number }[]>('/api/owner/costs').subscribe({
      next: (c) => this.costs.set(c), error: () => this.message.set('Gagal memuat harga modal.'),
    });
  }

  saveCost(id: string, cost: number) {
    this.http.put(`/api/owner/costs/${id}`, { cost }).subscribe({
      next: () => this.message.set('Tersimpan. Klik Tampilkan untuk menghitung ulang.'),
      error: () => this.message.set('Gagal menyimpan.'),
    });
  }

  load(from: string, to: string) {
    this.message.set('Memuat...');
    this.http.get<CashFlow>('/api/owner/finance', { params: { from, to } }).subscribe({
      next: (d) => { this.data.set(d); this.message.set(''); },
      error: () => this.message.set('Gagal memuat arus kas.'),
    });
  }
}
