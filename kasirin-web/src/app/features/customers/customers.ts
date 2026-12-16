import { HttpClient } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

interface Customer { tier: string; phone: string; name: string; points: number; total_spent: number; visits: number }
interface Visit { id: string; total: number; created_at: string; items: { name: string; qty: number }[] }

@Component({
  imports: [RouterLink],
  template: `
    <main class="mx-auto max-w-xl space-y-3 p-4">
      <a class="underline" routerLink="/owner/dashboard">← Dashboard Owner</a>
      <h1 class="text-2xl font-bold">Pelanggan</h1>
      <input class="w-full rounded border p-2" placeholder="Cari nama atau nomor HP" (input)="search.set($any($event.target).value)" />
      <p role="status">{{ message() }}</p>
      @for (c of shown(); track c.phone) {
        <button class="block w-full border-b py-2 text-left" (click)="open(c.phone)">
          {{ c.name }} · {{ c.tier }} · {{ c.phone }} · {{ c.points }} poin · {{ c.visits }}× · Rp{{ c.total_spent.toLocaleString('id-ID') }}</button>
        @if (selected() === c.phone) {
          @for (v of visits(); track v.id) {
            <p class="pl-4 text-sm">{{ v.created_at.slice(0, 10) }} · Rp{{ v.total.toLocaleString('id-ID') }} ·
              @for (i of v.items; track $index) { {{ i.qty }}× {{ i.name }}; }</p>
          } @empty { <p class="pl-4 text-sm">Belum ada transaksi.</p> }
        }
      }
    </main>`,
})
export class Customers implements OnInit {
  private http = inject(HttpClient);
  private all = signal<Customer[]>([]);
  search = signal('');
  selected = signal('');
  visits = signal<Visit[]>([]);
  message = signal('Memuat...');
  shown = computed(() => this.all().filter((c) => `${c.name} ${c.phone}`.toLowerCase().includes(this.search().toLowerCase())));

  ngOnInit() {
    this.http.get<Customer[]>('/api/owner/customers').subscribe({
      next: (list) => { this.all.set(list); this.message.set(''); },
      error: () => this.message.set('Gagal memuat pelanggan.'),
    });
  }

  open(phone: string) {
    this.selected.set(phone);
    this.visits.set([]);
    this.http.get<Visit[]>(`/api/owner/customers/${phone}/orders`).subscribe({
      next: (v) => this.visits.set(v), error: () => this.message.set('Gagal memuat riwayat.'),
    });
  }
}
