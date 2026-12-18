import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';

interface Promo { birthday_days?: number; id: string; name: string; code: string; type: string; value: number; used: number; quota: number; active: boolean }

@Component({
  imports: [ReactiveFormsModule],
  template: `
    <main class="space-y-4 p-4">
      <h1>Promo dan voucher</h1>
      <p role="status">{{ message() }}</p>
      <form class="card grid gap-2 p-4 sm:grid-cols-2" [formGroup]="form" (ngSubmit)="create()">
        <label>Nama promo<input class="w-full" formControlName="name" /></label>
        <label>Kode voucher (kosong = otomatis)<input class="w-full" formControlName="code" /></label>
        <label>Jenis<select class="w-full" formControlName="type"><option value="percent">Diskon persen</option><option value="amount">Potongan rupiah</option><option value="b1g1">Beli 1 gratis 1</option></select></label>
        <label>Nilai (% atau Rp)<input class="w-full" type="number" min="0" formControlName="value" /></label>
        <label>Menu (untuk beli 1 gratis 1)<select class="w-full" formControlName="menu_id"><option value="">-</option>@for (m of menus(); track m.id) { <option [value]="m.id">{{ m.name }}</option> }</select></label>
        <label>Minimal belanja<input class="w-full" type="number" min="0" formControlName="min_purchase" /></label>
        <label>Mulai tanggal<input class="w-full" type="date" formControlName="from_date" /></label>
        <label>Sampai tanggal<input class="w-full" type="date" formControlName="to_date" /></label>
        <label>Happy hour dari jam<input class="w-full" type="number" min="0" max="23" formControlName="from_hour" /></label>
        <label>sampai jam (sama = sepanjang hari)<input class="w-full" type="number" min="0" max="23" formControlName="to_hour" /></label>
        <label>Khusus ulang tahun: ± berapa hari (0 = tidak)<input class="w-full" type="number" min="0" max="30" formControlName="birthday_days" /></label>
        <label>Kuota (0 = tanpa batas)<input class="w-full" type="number" min="0" formControlName="quota" /></label>
        <button class="bg-emerald-700 p-2 text-white sm:col-span-2" [disabled]="form.invalid">Buat promo</button>
      </form>
      @for (p of promos(); track p.id) {
        <article class="flex flex-wrap items-center gap-2 p-4">
          <span class="grow"><b>{{ p.name }}</b> {{ p.code || 'otomatis' }}{{ p.birthday_days ? ' · ulang tahun ±' + p.birthday_days + ' hari' : '' }} · {{ p.type }} {{ p.value || '' }} · dipakai {{ p.used }}{{ p.quota ? '/' + p.quota : '' }}</span>
          <button class="border px-3" (click)="change('post', p.id)">{{ p.active ? 'Aktif' : 'Nonaktif' }}</button>
          <button class="border px-3 text-red-600" (click)="change('delete', p.id)">Hapus</button>
        </article>
      }
    </main>`,
})
export class Promos implements OnInit {
  private http = inject(HttpClient);
  promos = signal<Promo[]>([]);
  menus = signal<{ id: string; name: string }[]>([]);
  message = signal('');
  form = inject(FormBuilder).nonNullable.group({
    name: ['', Validators.required], code: [''], type: ['percent'], value: [10], menu_id: [''], min_purchase: [0],
    from_date: [''], to_date: [''], from_hour: [0], to_hour: [0], quota: [0], birthday_days: [0],
  });

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<{ promos: Promo[]; menus: { id: string; name: string }[] }>('/api/owner/promos').subscribe({
      next: (d) => { this.promos.set(d.promos); this.menus.set(d.menus); }, error: this.onError,
    });
  }

  create() {
    this.http.post('/api/owner/promos', this.form.getRawValue()).subscribe({
      next: () => { this.form.reset(); this.message.set('Promo dibuat.'); this.load(); }, error: this.onError,
    });
  }

  change(method: 'post' | 'delete', id: string) {
    this.http.request(method, `/api/owner/promos/${id}`).subscribe({ next: () => this.load(), error: this.onError });
  }
}
