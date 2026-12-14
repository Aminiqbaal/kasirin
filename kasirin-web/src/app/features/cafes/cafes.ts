import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { Auth } from '@angular/fire/auth';

interface MyCafe { id: string; name: string; active: boolean; until: string }

@Component({
  template: `
    <main class="space-y-3 p-4">
      <h1 class="text-2xl font-bold">Cafe saya</h1>
      <p role="status">{{ message() }}</p>
      <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        @for (c of cafes(); track c.id) {
          <article class="space-y-2 p-4" [class.ring-2]="c.id === current()">
            <h2 class="!mt-0 text-lg font-bold">{{ c.name }}</h2>
            <p class="text-sm">{{ c.active ? 'Aktif sampai ' + c.until.slice(0, 10) : 'Belum aktif' }}</p>
            @if (c.id === current()) {
              <p class="font-semibold text-emerald-700">Sedang dikelola</p>
            } @else {
              <button class="w-full bg-emerald-700 p-2 text-white" (click)="switch(c.id)">{{ c.active ? 'Kelola' : 'Aktifkan' }}</button>
            }
          </article>
        }
      </div>
      <div class="card flex flex-wrap gap-2 p-4">
        <input #name class="grow" placeholder="Nama cafe baru" maxlength="60" />
        <button class="bg-emerald-700 px-4 py-2 text-white" (click)="add(name)">+ Tambah cafe</button>
        <p class="w-full text-sm text-slate-500">Setiap cafe memiliki langganan, menu, meja, dan kasir sendiri. Cafe baru aktif setelah pembayaran disetujui.</p>
      </div>
    </main>`,
})
export class Cafes implements OnInit {
  private http = inject(HttpClient);
  private auth = inject(Auth);
  cafes = signal<MyCafe[]>([]);
  current = signal('');
  message = signal('');

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<{ current: string; branches: MyCafe[] }>('/api/billing/branches').subscribe({
      next: (r) => { this.current.set(r.current); this.cafes.set(r.branches); }, error: this.onError,
    });
  }

  add(input: HTMLInputElement) {
    const cafe_name = input.value.trim();
    if (!cafe_name) return;
    this.http.post('/api/billing/branches', { cafe_name }).subscribe({
      next: () => { input.value = ''; this.message.set('Cafe ditambahkan.'); this.load(); }, error: this.onError,
    });
  }

  switch(cafe_id: string) {
    this.message.set('Berpindah cafe...');
    this.http.post('/api/billing/switch', { cafe_id }).subscribe({
      next: async () => { await this.auth.currentUser?.getIdToken(true); location.assign('/owner/dashboard'); },
      error: this.onError,
    });
  }
}
