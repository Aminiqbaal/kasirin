import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Tier { name: string; min_spent: number; multiplier: number }
interface Reward { id: string; name: string; points: number; type: string; amount: number; menu_id: string }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Tier member dan reward</h1>
      <p role="status">{{ message() }}</p>
      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Tingkat member</h2>
        <p class="text-sm text-slate-500">Tingkat ditentukan oleh total belanja seumur hidup. Pengali 125 berarti poin 1,25 kali lipat. Tingkat pertama harus mulai dari 0.</p>
        @for (t of tiers(); track $index) {
          <div class="tier grid grid-cols-3 gap-2">
            <input data-f="name" [value]="t.name" aria-label="Nama tingkat" />
            <input data-f="min_spent" type="number" min="0" [value]="t.min_spent" aria-label="Minimal belanja" />
            <input data-f="multiplier" type="number" min="100" max="300" [value]="t.multiplier" aria-label="Pengali poin" />
          </div>
        }
        <button class="bg-emerald-700 px-4 py-2 text-white" (click)="saveTiers()">Simpan tingkat</button>
      </div>
      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Katalog hadiah</h2>
        <div class="flex flex-wrap gap-2">
          <input #name class="grow" placeholder="Nama hadiah, mis. Gratis Kopi Susu" />
          <input #points class="w-28" type="number" min="1" placeholder="Poin" />
          <select #type aria-label="Jenis"><option value="menu">Menu gratis</option><option value="amount">Potongan Rp</option></select>
          <select #menu aria-label="Menu">@for (m of menus(); track m.id) { <option [value]="m.id">{{ m.name }}</option> }</select>
          <input #amount class="w-32" type="number" min="0" placeholder="Rp potongan" />
          <button class="bg-emerald-700 px-4 py-2 text-white" (click)="addReward(name.value, +points.value, type.value, menu.value, +amount.value)">Tambah</button>
        </div>
        @for (r of rewards(); track r.id) {
          <p class="flex justify-between border-b py-1"><span>{{ r.name }} · {{ r.points }} poin · {{ r.type === 'menu' ? 'menu gratis' : 'potong Rp' + r.amount.toLocaleString('id-ID') }}</span>
            <button class="text-red-600" (click)="remove(r.id)">Hapus</button></p>
        } @empty { <p class="text-sm">Belum ada hadiah.</p> }
      </div>
    </main>`,
})
export class Loyalty implements OnInit {
  private http = inject(HttpClient);
  tiers = signal<Tier[]>([]);
  rewards = signal<Reward[]>([]);
  menus = signal<{ id: string; name: string }[]>([]);
  message = signal('');

  ngOnInit() {
    this.load();
    this.http.get<{ menus: { id: string; name: string }[] }>('/api/owner/promos').subscribe({ next: (d) => this.menus.set(d.menus) });
  }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<{ rewards: Reward[]; tiers: Tier[] }>('/api/pos/rewards').subscribe({
      next: (d) => { this.rewards.set(d.rewards); this.tiers.set(d.tiers); }, error: this.onError,
    });
  }

  saveTiers() {
    const tiers = [...document.querySelectorAll('.tier')].map((row) => {
      const v = (f: string) => (row.querySelector(`[data-f="${f}"]`) as HTMLInputElement).value;
      return { name: v('name'), min_spent: Math.round(Number(v('min_spent'))), multiplier: Math.round(Number(v('multiplier'))) };
    });
    this.http.put('/api/owner/tiers', { tiers }).subscribe({ next: () => this.message.set('Tingkat tersimpan.'), error: this.onError });
  }

  addReward(name: string, points: number, type: string, menu_id: string, amount: number) {
    this.http.post('/api/owner/rewards', { name, points, type, menu_id: type === 'menu' ? menu_id : '', amount: type === 'amount' ? amount : 0 }).subscribe({
      next: () => { this.message.set('Hadiah ditambahkan.'); this.load(); }, error: this.onError,
    });
  }

  remove(id: string) { this.http.delete(`/api/owner/rewards/${id}`).subscribe({ next: () => this.load(), error: this.onError }); }
}
