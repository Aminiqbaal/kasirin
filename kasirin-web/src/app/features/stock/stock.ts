import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnDestroy, OnInit, inject, signal } from '@angular/core';
import { Firestore, Unsubscribe, collection, onSnapshot, query, where } from '@angular/fire/firestore';
import { RouterLink } from '@angular/router';
import { MenuItem } from '../../core/models';
import { AuthService } from '../../core/services/auth.service';

interface Mutation { id: string; menu_name: string; type: string; delta: number; balance: number; note: string; created_at: string }

@Component({
  imports: [RouterLink],
  template: `
    <main class="mx-auto max-w-2xl space-y-3 p-4">
      <a class="underline" routerLink="/owner/dashboard">← Dashboard Owner</a>
      <h1 class="text-2xl font-bold">Stok barang</h1>
      <p role="status">{{ message() }}</p>
      @for (m of menus(); track m.id) {
        <div class="rounded border p-3" [class.bg-amber-100]="low(m)">
          <p class="font-bold">{{ m.name }} ·
            {{ m.track_stock ? m.stock + ' ' + (m.unit || '') : 'stok belum dicatat' }}
            @if (low(m)) { <span>· menipis</span> }</p>
          <div class="mt-2 flex flex-wrap gap-2">
            <select #type class="rounded border p-2" aria-label="Jenis">
              <option value="koreksi">Stok awal / koreksi</option><option value="masuk">Masuk</option><option value="keluar">Keluar</option>
            </select>
            <input #qty class="w-24 rounded border p-2" type="number" min="0" placeholder="Jumlah" />
            <input #min class="w-24 rounded border p-2" type="number" min="0" placeholder="Minimum" [value]="m.min_stock || 0" />
            <input #unit class="w-24 rounded border p-2" placeholder="Satuan" [value]="m.unit || ''" />
            <input #note class="grow rounded border p-2" placeholder="Catatan" />
            <button class="rounded bg-emerald-700 px-3 text-white"
              (click)="save(m.id, { type: type.value, qty: +qty.value, min_stock: +min.value, unit: unit.value, note: note.value }); qty.value = ''; note.value = ''">Simpan</button>
          </div>
        </div>
      }
      <h2 class="font-bold">Riwayat mutasi (100 terakhir)</h2>
      @for (h of history(); track h.id) {
        <p class="border-b py-1">{{ time(h.created_at) }} · {{ h.menu_name }} · {{ h.type }} {{ h.delta }} · sisa {{ h.balance }} {{ h.note }}</p>
      }
    </main>`,
})
export class Stock implements OnInit, OnDestroy {
  private db = inject(Firestore);
  private http = inject(HttpClient);
  private auth = inject(AuthService);
  private stop?: Unsubscribe;
  menus = signal<MenuItem[]>([]);
  history = signal<Mutation[]>([]);
  message = signal('');

  async ngOnInit() {
    const cafe = (await this.auth.claims())!.cafe_id;
    this.stop = onSnapshot(query(collection(this.db, 'menus'), where('cafe_id', '==', cafe)),
      (s) => this.menus.set(s.docs.map((d) => d.data() as MenuItem)),
      () => this.message.set('Data tidak bisa dibaca.'));
    this.loadHistory();
  }

  ngOnDestroy() { this.stop?.(); }

  low = (m: MenuItem) => !!m.track_stock && (m.stock ?? 0) <= (m.min_stock ?? 0);
  time = (t: string) => new Date(t).toLocaleString('id-ID');

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private loadHistory() {
    this.http.get<Mutation[]>('/api/owner/stock').subscribe({ next: (h) => this.history.set(h), error: this.onError });
  }

  save(id: string, body: object) {
    this.message.set('Menyimpan...');
    this.http.post(`/api/owner/stock/${id}`, body).subscribe({
      next: () => { this.message.set('Tersimpan'); this.loadHistory(); }, error: this.onError,
    });
  }
}
