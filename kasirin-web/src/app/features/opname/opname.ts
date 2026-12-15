import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';

interface Item { id: string; name: string; stock: number; unit: string }
interface Data {
  menus: Item[]; ingredients: Item[]; cafes: { id: string; name: string }[];
  history: { note: string; value: number; created_at: string; rows: { name: string; system: number; counted: number }[] }[];
}

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Stok opname dan transfer</h1>
      <p role="status">{{ message() }}</p>
      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Hitung fisik</h2>
        <p class="text-sm text-slate-500">Isi hanya barang yang Anda hitung. Kosong berarti dilewati.</p>
        @for (i of items(); track i.id) {
          <label class="flex items-center justify-between gap-2 border-b py-1">
            <span>{{ i.name }} · sistem {{ i.stock }} {{ i.unit }}</span>
            <input class="count w-32" type="number" min="0" [attr.data-id]="i.id" [attr.data-kind]="i.kind" /></label>
        } @empty { <p>Belum ada barang yang stoknya dicatat.</p> }
        <input #note class="w-full" placeholder="Catatan opname" />
        <button class="w-full bg-emerald-700 p-2 text-white" (click)="save(note.value)">Simpan opname</button>
      </div>
      <div class="card flex flex-wrap gap-2 p-4">
        <h2 class="!mt-0 w-full font-bold">Transfer bahan ke cafe lain</h2>
        @if (data()?.cafes?.length) {
          <select #ing class="grow" aria-label="Bahan">@for (i of data()?.ingredients; track i.id) { <option [value]="i.id">{{ i.name }} ({{ i.stock }} {{ i.unit }})</option> }</select>
          <select #cafe aria-label="Cafe tujuan">@for (c of data()?.cafes; track c.id) { <option [value]="c.id">{{ c.name }}</option> }</select>
          <input #qty type="number" min="1" placeholder="Jumlah" />
          <button class="border px-4" (click)="send('transfer', { ingredient_id: ing.value, cafe_id: cafe.value, qty: +qty.value }); qty.value = ''">Kirim</button>
        } @else { <p class="text-sm">Anda perlu minimal dua cafe.</p> }
      </div>
      @for (h of data()?.history; track h.created_at) {
        <article class="p-4">
          <p class="font-bold">{{ h.created_at.slice(0, 10) }} · selisih Rp{{ h.value.toLocaleString('id-ID') }} · {{ h.note }}</p>
          @for (r of h.rows; track $index) { <p class="text-sm">{{ r.name }}: {{ r.system }} → {{ r.counted }}</p> }
        </article>
      }
    </main>`,
})
export class Opname implements OnInit {
  private http = inject(HttpClient);
  data = signal<Data | null>(null);
  message = signal('');
  items = computed(() => [
    ...(this.data()?.menus.map((m) => ({ ...m, kind: 'menu' })) ?? []),
    ...(this.data()?.ingredients.map((m) => ({ ...m, kind: 'bahan' })) ?? []),
  ]);

  ngOnInit() { this.load(); }

  private load() {
    this.http.get<Data>('/api/owner/opname').subscribe({ next: (d) => this.data.set(d), error: () => this.message.set('Gagal memuat.') });
  }

  send(path: string, body: object, after?: () => void) {
    this.message.set('Menyimpan...');
    this.http.post(`/api/owner/${path}`, body).subscribe({
      next: () => { this.message.set('Tersimpan'); after?.(); this.load(); },
      error: (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.'),
    });
  }

  save(note: string) {
    const inputs = [...document.querySelectorAll<HTMLInputElement>('input.count')].filter((i) => i.value !== '');
    const counts = inputs.map((i) => ({ kind: i.dataset['kind'], id: i.dataset['id'], counted: Math.round(Number(i.value)) }));
    this.send('opname', { note, counts }, () => inputs.forEach((i) => (i.value = '')));
  }
}
