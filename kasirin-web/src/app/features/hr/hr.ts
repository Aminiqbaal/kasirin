import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';

interface Leave { id: string; user_name: string; type: string; from: string; to: string; days: number; reason: string; status: string }
export interface Slip { id: string; user_name: string; month: string; gross: number; deductions: number; net: number; status: string; lines: { label: string; amount: number }[] }

@Component({
  imports: [ReactiveFormsModule, RouterLink],
  template: `
    <main class="space-y-4 p-4">
      <a class="underline" routerLink="/kasir/dashboard">← Kasir</a>
      <h1>Cuti dan slip gaji</h1>
      <p role="status">{{ message() }}</p>
      <form class="card grid gap-2 p-4 sm:grid-cols-2" [formGroup]="form" (ngSubmit)="request()">
        <h2 class="!mt-0 font-bold sm:col-span-2">Ajukan cuti / sakit / izin</h2>
        <select formControlName="type"><option value="cuti">Cuti</option><option value="sakit">Sakit</option><option value="izin">Izin (tidak dibayar)</option></select>
        <input formControlName="reason" placeholder="Alasan" />
        <label>Dari<input class="w-full" type="date" formControlName="from" /></label>
        <label>Sampai<input class="w-full" type="date" formControlName="to" /></label>
        <button class="bg-emerald-700 p-2 text-white sm:col-span-2" [disabled]="form.invalid">Ajukan</button>
      </form>
      @for (l of leaves(); track l.id) {
        <article class="flex flex-wrap items-center gap-2 p-3">
          <span class="grow">{{ l.user_name }} · {{ l.type }} · {{ l.from }} s.d. {{ l.to }} ({{ l.days }} hari) · {{ l.reason }}</span>
          <span class="chip">{{ l.status }}</span>
          @if (owner() && l.status === 'menunggu') {
            <button class="border px-3" (click)="decide(l.id, 'approve')">Setujui</button>
            <button class="border px-3" (click)="decide(l.id, 'reject')">Tolak</button>
          }
        </article>
      }
      @if (me(); as m) {
        <div class="card space-y-1 p-4">
          <h2 class="!mt-0 font-bold">Profil dan kontrak saya</h2>
          <p class="text-sm">{{ m.profile.department || '-' }} · {{ m.profile.position || '-' }} · {{ m.profile.status || '-' }} · masuk {{ m.profile.join_date || '-' }}</p>
          <p class="text-sm">Kontrak: {{ m.contract ? m.contract.type + ' ' + m.contract.start + ' s.d. ' + (m.contract.end || 'tanpa batas') : 'belum ada' }}</p>
          @for (r of m.reviews; track r.period) { <p class="border-t pt-1 text-sm"><b>Penilaian {{ r.period }}: {{ r.average }}/5</b> {{ r.comment }}</p> }
        </div>
      }
      <h2>Slip gaji</h2>
      @for (s of slips(); track s.id) {
        <article class="p-4">
          <p class="font-bold">{{ s.user_name }} · {{ s.month }} · {{ s.status }}</p>
          @for (l of s.lines; track $index) { @if (l.amount) { <p class="flex justify-between text-sm"><span>{{ l.label }}</span><span>Rp{{ l.amount.toLocaleString('id-ID') }}</span></p> } }
          <p class="mt-1 flex justify-between border-t pt-1 font-bold"><span>Diterima bersih</span><span>Rp{{ s.net.toLocaleString('id-ID') }}</span></p>
          <button class="mt-2 border px-3 py-1" (click)="print()">Cetak</button>
        </article>
      } @empty { <p>Belum ada slip gaji.</p> }
    </main>`,
})
export class Hr implements OnInit {
  private http = inject(HttpClient);
  private auth = inject(AuthService);
  leaves = signal<Leave[]>([]);
  slips = signal<Slip[]>([]);
  owner = signal(false);
  me = signal<{ profile: { department: string; position: string; status: string; join_date: string }; contract: { type: string; start: string; end: string } | null; reviews: { period: string; average: number; comment: string }[] } | null>(null);
  message = signal('');
  form = inject(FormBuilder).nonNullable.group({ type: ['cuti'], from: ['', Validators.required], to: ['', Validators.required], reason: ['', Validators.required] });

  async ngOnInit() {
    this.owner.set((await this.auth.claims())?.role === 'owner');
    this.load();
  }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Leave[]>('/api/pos/leave').subscribe({ next: (l) => this.leaves.set(l), error: this.onError });
    this.http.get<NonNullable<ReturnType<typeof this.me>>>('/api/pos/hr/me').subscribe({ next: (m) => this.me.set(m) });
    this.http.get<Slip[]>('/api/pos/payslips').subscribe({ next: (s) => this.slips.set(s), error: this.onError });
  }

  request() {
    this.http.post('/api/pos/leave', this.form.getRawValue()).subscribe({
      next: () => { this.form.reset({ type: 'cuti' }); this.message.set('Pengajuan terkirim.'); this.load(); }, error: this.onError,
    });
  }

  decide(id: string, decision: string) {
    this.http.post(`/api/owner/leave/${id}/${decision}`, {}).subscribe({ next: () => this.load(), error: this.onError });
  }

  print() { window.print(); }
}
