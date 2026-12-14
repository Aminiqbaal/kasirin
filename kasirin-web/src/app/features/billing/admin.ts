import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { CafeStatus, PaymentSettings, Plan } from '../../core/models';

interface Overview {
  owners: Record<string, string>;
  cafes: { owner_uid: string; id: string; name: string; status: CafeStatus; subscription_end_date: string }[];
  pending: { id: string; cafe_id: string; plan: Plan; note: string; proof_url: string }[];
  revenue: number;
  settings: PaymentSettings;
}

@Component({
  imports: [ReactiveFormsModule, RouterLink],
  template: `
    <main class="mx-auto max-w-xl space-y-3 p-4">
      <a class="underline" routerLink="/superadmin/dashboard">← Superadmin</a>
      <p role="status">{{ message() }}</p>
      @if (data(); as d) {
        <h1 class="text-2xl font-bold">Pendapatan Rp{{ d.revenue.toLocaleString('id-ID') }}</h1>
        <h2 class="font-bold">Menunggu verifikasi</h2>
        @for (p of d.pending; track p.id) {
          <p class="border-b py-2">{{ name(p.cafe_id) }} · {{ p.plan.name }} · Rp{{ p.plan.price.toLocaleString('id-ID') }} · Ref {{ p.note }}
            @if (p.proof_url) { <img [src]="p.proof_url" alt="Bukti transfer" class="max-h-64" /> }
            <button class="ml-2 underline" (click)="send('post', 'subscriptions/' + p.id + '/approve')">Setujui</button>
            <button class="ml-2 underline" (click)="send('post', 'subscriptions/' + p.id + '/reject')">Tolak</button></p>
        } @empty { <p>Tidak ada.</p> }
        <h2 class="font-bold">Daftar owner dan cafe</h2>
        @for (g of groups(); track g.uid) {
          <article class="space-y-2 p-4">
            <p class="font-bold">{{ g.owner }} · {{ g.cafes.length }} cafe</p>
            @for (c of g.cafes; track c.id) {
              <p class="border-b py-1">{{ c.name }} · {{ c.status }} · s.d. {{ c.subscription_end_date.slice(0, 10) }}
                <button class="ml-2 underline" (click)="send('put', 'cafes/' + c.id + '/status', { status: c.status === 'Suspended' ? 'Active' : 'Suspended' })">
                  {{ c.status === 'Suspended' ? 'Aktifkan' : 'Suspend' }}</button></p>
            }
            <div class="flex flex-wrap gap-2">
              <input #branch class="grow" placeholder="Nama cafe baru" />
              <select #plan aria-label="Paket"><option value="monthly">Bulanan</option><option value="yearly">Tahunan</option></select>
              <button class="border px-3" (click)="send('post', 'branches', { owner_uid: g.uid, cafe_name: branch.value, plan_id: plan.value }); branch.value = ''">+ Cafe (langsung aktif)</button>
            </div>
          </article>
        }
      }
      <form [formGroup]="form" (ngSubmit)="save()" class="flex flex-col gap-2">
        <h2 class="font-bold">Rekening dan harga paket</h2>
        <input class="rounded border p-2" formControlName="bank_name" placeholder="Nama bank" />
        <input class="rounded border p-2" formControlName="account_number" placeholder="Nomor rekening" />
        <input class="rounded border p-2" formControlName="account_name" placeholder="Atas nama" />
        <textarea class="rounded border p-2" formControlName="qris_payload" placeholder="Payload QRIS statis"></textarea>
        <label>Harga bulanan<input class="w-full rounded border p-2" type="number" formControlName="monthly" /></label>
        <label>Harga tahunan<input class="w-full rounded border p-2" type="number" formControlName="yearly" /></label>
        <button class="rounded bg-emerald-700 p-2 text-white">Simpan</button>
      </form>
    </main>`,
})
export class BillingAdmin implements OnInit {
  private http = inject(HttpClient);
  data = signal<Overview | null>(null);
  message = signal('');
  form = inject(FormBuilder).nonNullable.group({
    bank_name: [''], account_number: [''], account_name: [''], qris_payload: [''], monthly: [0], yearly: [0],
  });

  ngOnInit() { this.load(); }

  groups = computed(() => {
    const d = this.data();
    if (!d) return [];
    return [...new Set(d.cafes.map((c) => c.owner_uid))].map((uid) =>
      ({ uid, owner: d.owners[uid] ?? uid, cafes: d.cafes.filter((c) => c.owner_uid === uid) }));
  });

  name = (id: string) => this.data()?.cafes.find((c) => c.id === id)?.name ?? id;

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Overview>('/api/superadmin/overview').subscribe({
      next: (d) => {
        this.data.set(d);
        if (!this.form.pristine) return;
        const price = (id: string) => d.settings.plans.find((p) => p.id === id)?.price ?? 0;
        this.form.patchValue({ ...d.settings.bank, qris_payload: d.settings.qris_payload, monthly: price('monthly'), yearly: price('yearly') });
      },
      error: this.onError,
    });
  }

  send(method: 'post' | 'put', path: string, body: object = {}) {
    this.message.set('Menyimpan...');
    this.http.request(method, `/api/superadmin/${path}`, { body }).subscribe({
      next: () => { this.message.set('Tersimpan'); this.load(); }, error: this.onError,
    });
  }

  save() {
    const v = this.form.getRawValue();
    this.send('put', 'payment-settings', {
      bank: { bank_name: v.bank_name, account_number: v.account_number, account_name: v.account_name },
      qris_payload: v.qris_payload,
      plans: [
        { id: 'monthly', name: 'Paket Bulanan', price: v.monthly, duration_months: 1 },
        { id: 'yearly', name: 'Paket Tahunan', price: v.yearly, duration_months: 12 },
      ],
    });
  }
}
