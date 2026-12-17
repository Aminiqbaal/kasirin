import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';

interface Line { ingredient_id: string; name: string; unit: string; qty: number }
interface Req { id: string; user_name: string; note: string; lines: Line[]; status: string; created_at: string }

@Component({
  imports: [RouterLink],
  template: `
    <main class="space-y-4 p-4">
      <a class="underline" routerLink="/kasir/dashboard">← Kasir</a>
      <h1>Permintaan pembelian</h1>
      <p role="status">{{ message() }}</p>
      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Buat permintaan</h2>
        <div class="flex flex-wrap gap-2">
          <select #ing class="grow" aria-label="Bahan">@for (i of ingredients(); track i.id) { <option [value]="i.id">{{ i.name }} ({{ i.unit }})</option> }</select>
          <input #qty class="w-32" type="number" min="1" placeholder="Jumlah" />
          <button class="border px-4" (click)="add(ing.value, +qty.value); qty.value = ''">+ Baris</button>
        </div>
        @for (l of lines(); track $index) { <p class="border-b py-1 text-sm">{{ l.name }} · {{ l.qty.toLocaleString('id-ID') }} {{ l.unit }}</p> }
        <input #note class="w-full" placeholder="Catatan (opsional), mis. stok tinggal sedikit" />
        <button class="w-full bg-emerald-700 p-2 text-white" [disabled]="!lines().length" (click)="send(note.value)">Kirim permintaan</button>
      </div>
      @for (r of requests(); track r.id) {
        <article class="space-y-2 p-4">
          <p class="flex justify-between font-bold"><span>{{ r.user_name }} · {{ r.created_at.slice(0, 10) }}</span><span class="chip">{{ r.status.replace('_', ' ') }}</span></p>
          @for (l of r.lines; track $index) {
            <p class="flex flex-wrap items-center justify-between gap-2 text-sm">{{ l.name }} · {{ l.qty.toLocaleString('id-ID') }} {{ l.unit }}
              @if (owner() && r.status === 'disetujui') { <input class="price w-36" type="number" min="1" [attr.data-req]="r.id" placeholder="Total harga (Rp)" /> }</p>
          }
          @if (r.note) { <p class="text-sm text-slate-500">{{ r.note }}</p> }
          @if (owner() && r.status === 'menunggu') {
            <div class="flex gap-2"><button class="border px-3" (click)="decide(r.id, 'approve')">Setujui</button><button class="border px-3" (click)="decide(r.id, 'reject')">Tolak</button></div>
          }
          @if (owner() && r.status === 'disetujui') {
            <div class="flex gap-2"><input #sup class="grow" placeholder="Nama supplier" /><button class="bg-emerald-700 px-3 text-white" (click)="convert(r.id, sup.value)">Buat PO</button></div>
          }
        </article>
      } @empty { <p>Belum ada permintaan.</p> }
    </main>`,
})
export class Requests implements OnInit {
  private http = inject(HttpClient);
  private auth = inject(AuthService);
  requests = signal<Req[]>([]);
  ingredients = signal<{ id: string; name: string; unit: string }[]>([]);
  lines = signal<Line[]>([]);
  owner = signal(false);
  message = signal('');

  async ngOnInit() {
    this.owner.set((await this.auth.claims())?.role === 'owner');
    this.load();
  }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<{ requests: Req[]; ingredients: { id: string; name: string; unit: string }[] }>('/api/pos/pr').subscribe({
      next: (d) => { this.requests.set(d.requests); this.ingredients.set(d.ingredients); }, error: this.onError,
    });
  }

  add(ingredient_id: string, qty: number) {
    const i = this.ingredients().find((x) => x.id === ingredient_id);
    if (i && qty >= 1) this.lines.update((l) => [...l, { ingredient_id, name: i.name, unit: i.unit, qty: Math.round(qty) }]);
  }

  send(note: string) {
    this.http.post('/api/pos/pr', { note, lines: this.lines().map((l) => ({ ingredient_id: l.ingredient_id, qty: l.qty })) }).subscribe({
      next: () => { this.lines.set([]); this.message.set('Permintaan terkirim.'); this.load(); }, error: this.onError,
    });
  }

  decide(id: string, decision: string, body: object = {}) {
    this.http.post(`/api/owner/pr/${id}/${decision}`, body).subscribe({ next: () => this.load(), error: this.onError });
  }

  convert(id: string, supplier: string) {
    const prices = [...document.querySelectorAll<HTMLInputElement>(`input.price[data-req="${id}"]`)].map((i) => Math.round(Number(i.value) || 0));
    this.decide(id, 'convert', { supplier, prices });
  }
}
