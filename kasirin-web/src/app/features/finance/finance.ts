import { HttpClient } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

interface CashFlow {
  sales: number; income: number; expense: number; net: number; commission: number; tax: number; cogs: number; profit: number;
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
        <div class="grid gap-3 sm:grid-cols-3">
          @for (s of [['Penjualan', d.sales], ['Arus kas bersih', d.net], ['Laba bersih', d.profit]]; track s[0]) {
            <div class="card border-t-4 !border-t-royal p-4"><p class="text-sm text-slate-500">{{ s[0] }}</p><p class="text-2xl font-extrabold">Rp{{ (+s[1]).toLocaleString('id-ID') }}</p></div>
          }
        </div>
        <div class="card p-4">
          <h2 class="font-bold">Laporan laba rugi</h2>
          @for (row of statement(d); track row[0]) {
            <p class="flex justify-between border-b py-2" [class.font-bold]="row[2]"><span>{{ row[0] }}</span><span>Rp{{ (+row[1]).toLocaleString('id-ID') }}</span></p>
          }
          <button class="mt-3 border px-3 py-2" (click)="download(d, from.value, to.value)">Ekspor CSV</button>
        </div>
        @for (e of d.entries; track e.id) {
          <p class="border-b py-1">{{ e.created_at.slice(0, 10) }} · {{ e.type }} · {{ e.category }} · Rp{{ e.amount.toLocaleString('id-ID') }} {{ e.note }}</p>
        }
      }
      <h2 class="font-bold">Harga modal per menu</h2>
      <p class="text-sm text-slate-500">Menu yang punya resep memakai harga modal dari resep.</p>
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

  statement(d: CashFlow): [string, number, boolean][] {
    const netSales = d.sales - d.tax;
    const gross = netSales - d.cogs;
    return [['Penjualan kotor', d.sales, false], ['Pajak dipungut', -d.tax, false], ['Penjualan bersih', netSales, true],
      ['Harga pokok penjualan (HPP)', -d.cogs, false], ['Laba kotor', gross, true], ['Komisi ojek online', -d.commission, false],
      ['Beban operasional dikurangi pemasukan lain', d.profit - gross + d.commission, false], ['Laba bersih', d.profit, true]];
  }

  download(d: CashFlow, from: string, to: string) {
    const csv = this.statement(d).map(([name, value]) => `"${name}",${value}`).join('\n');
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([csv], { type: 'text/csv' }));
    a.download = `laba-rugi-${from}-${to}.csv`;
    a.click();
    URL.revokeObjectURL(a.href);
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
