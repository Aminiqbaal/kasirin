import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { toDataURL } from 'qrcode';
import { compressImage } from '../../core/image';
import { Branches } from '../branches/branches';
import { BankAccount, CafeStatus, Plan } from '../../core/models';

interface Billing {
  cafe: { name: string; status: CafeStatus; subscription_end_date: string };
  plans: Plan[];
  bank: BankAccount;
  qris: Record<string, string>;
  history: { id: string; plan: Plan; status: string; note: string; created_at: string }[];
}

@Component({
  imports: [RouterLink, Branches],
  template: `
    <main class="mx-auto max-w-md space-y-3 p-4">
      <a class="underline" routerLink="/owner/dashboard">← Dashboard Owner</a>
      <h1 class="text-2xl font-bold">Langganan</h1>
      <p role="status">{{ message() }}</p>
      <app-branches />
      @if (data(); as d) {
        <p>{{ d.cafe.name }} · {{ d.cafe.status }} · sisa {{ days(d.cafe.subscription_end_date) }} hari</p>
        @for (p of d.plans; track p.id) {
          <button class="w-full rounded border p-3" [class.bg-emerald-100]="plan() === p.id" (click)="choose(p.id)">
            {{ p.name }} · Rp{{ p.price.toLocaleString('id-ID') }}</button>
        }
        <p>Transfer ke {{ d.bank.bank_name || '(rekening belum diatur)' }} {{ d.bank.account_number }} {{ d.bank.account_name }}</p>
        @if (qr()) { <img [src]="qr()" alt="QRIS langganan" /> }
        <input #ref class="w-full rounded border p-2" placeholder="Nomor referensi transfer" />
        <label class="block">Bukti transfer<input type="file" accept="image/*" (change)="attach($event)" /></label>
        @if (proof()) { <img [src]="proof()" alt="Bukti transfer" class="max-h-48" /> }
        <button class="w-full rounded bg-emerald-700 p-3 text-white disabled:opacity-40" [disabled]="!plan() || !proof()" (click)="send(ref.value)">Kirim untuk diverifikasi</button>
        @for (h of d.history; track h.id) { <p class="border-b py-1">{{ h.plan.name }} · {{ h.status }} · {{ h.note }}</p> }
      }
    </main>`,
})
export class Subscription implements OnInit {
  private http = inject(HttpClient);
  data = signal<Billing | null>(null);
  plan = signal('');
  proof = signal('');
  qr = signal('');
  message = signal('');

  ngOnInit() { this.load(); }

  days = (end: string) => Math.max(0, Math.ceil((Date.parse(end) - Date.now()) / 86_400_000));

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Billing>('/api/billing').subscribe({ next: (d) => this.data.set(d), error: this.onError });
  }

  async choose(id: string) {
    this.plan.set(id);
    const payload = this.data()?.qris[id];
    this.qr.set(payload ? await toDataURL(payload, { width: 320 }) : '');
  }

  async attach(e: Event) {
    const file = (e.target as HTMLInputElement).files?.[0];
    if (!file) return;
    try {
      this.proof.set(await compressImage(file, 1200, 290_000));
    } catch {
      this.message.set('Gambar tidak bisa dipakai.');
    }
  }

  send(reference: string) {
    this.http.post('/api/billing', { plan_id: this.plan(), reference, proof_url: this.proof() }).subscribe({
      next: () => { this.message.set('Terkirim. Menunggu verifikasi.'); this.load(); }, error: this.onError,
    });
  }
}
