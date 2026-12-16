import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Row { id: string; name: string; unit: string; qty: number; unit_cost: number; days_old: number; expiry: string; state: string; value: number }
interface Data { batches: Row[]; fifo_value: number; expired_value: number; buckets: Record<string, number>; unbatched: { name: string; qty: number; unit: string }[] }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Batch dan kedaluwarsa</h1>
      <p role="status">{{ message() }}</p>
      @if (data(); as d) {
        <div class="grid gap-3 sm:grid-cols-2">
          <div class="card p-4"><p class="text-sm text-slate-500">Nilai persediaan (FIFO)</p><p class="text-2xl font-extrabold">{{ rp(d.fifo_value) }}</p></div>
          <div class="card p-4" [class.!bg-amber-100]="d.expired_value > 0"><p class="text-sm text-slate-500">Nilai yang sudah kedaluwarsa</p><p class="text-2xl font-extrabold">{{ rp(d.expired_value) }}</p></div>
        </div>
        <div class="card p-4">
          <h2 class="!mt-0 font-bold">Umur stok</h2>
          @for (b of buckets(); track b[0]) { <p class="flex justify-between border-b py-1"><span>{{ b[0] }}</span><b>{{ rp(+b[1]) }}</b></p> }
        </div>
        @for (b of d.batches; track b.id) {
          <article class="flex flex-wrap items-center gap-2 p-3" [class.!bg-red-50]="b.state === 'kedaluwarsa'" [class.!bg-amber-50]="b.state === 'segera'">
            <span class="grow"><b>{{ b.name }}</b> · {{ b.qty.toLocaleString('id-ID') }} {{ b.unit }} · {{ b.days_old }} hari · {{ rp(b.value) }}
              @if (b.state !== 'baik') { <span class="chip">{{ b.state }}</span> }</span>
            <input class="w-40" type="date" [value]="b.expiry" aria-label="Tanggal kedaluwarsa" (change)="expiry(b.id, $any($event.target).value)" />
            <button class="border px-3 text-red-600" (click)="discard(b.id)">Buang</button>
          </article>
        } @empty { <p>Belum ada batch. Batch dibuat saat Anda membeli bahan atau menerima barang dari PO.</p> }
        @if (d.unbatched.length) {
          <div class="card p-4"><h2 class="!mt-0 font-bold">Stok tanpa batch (sebelum fitur ini)</h2>
            @for (u of d.unbatched; track u.name) { <p class="text-sm">{{ u.name }}: {{ u.qty.toLocaleString('id-ID') }} {{ u.unit }}</p> }</div>
        }
      }
    </main>`,
})
export class Batches implements OnInit {
  private http = inject(HttpClient);
  data = signal<Data | null>(null);
  message = signal('');

  ngOnInit() { this.load(); }

  rp = (n: number) => 'Rp' + Math.round(n).toLocaleString('id-ID');
  buckets = () => Object.entries(this.data()?.buckets ?? {});

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Data>('/api/owner/batches').subscribe({ next: (d) => this.data.set(d), error: this.onError });
  }

  expiry(id: string, value: string) {
    this.http.post(`/api/owner/batches/${id}/expiry`, { expiry: value }).subscribe({ next: () => this.load(), error: this.onError });
  }

  discard(id: string) {
    if (window.confirm('Buang batch ini? Stok berkurang dan nilainya dicatat sebagai beban.')) {
      this.http.post(`/api/owner/batches/${id}/discard`, {}).subscribe({ next: () => { this.message.set('Batch dibuang.'); this.load(); }, error: this.onError });
    }
  }
}
