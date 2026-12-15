import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { Slip } from '../hr/hr';

interface Profile { base: number; allowance: number; meal_per_day: number; overtime_per_hour: number; late_penalty: number; bpjs_percent: number; tax_percent: number }
interface Staff { uid: string; name: string; profile: Profile }
const FIELDS: [keyof Profile, string][] = [['base', 'Gaji pokok'], ['allowance', 'Tunjangan'], ['meal_per_day', 'Uang makan/hari'],
  ['overtime_per_hour', 'Lembur/jam'], ['late_penalty', 'Denda terlambat'], ['bpjs_percent', 'BPJS %'], ['tax_percent', 'Pajak %']];

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Penggajian</h1>
      <p class="card p-3 text-sm">BPJS dan pajak memakai persentase tetap yang Anda isi sendiri. Ini bukan perhitungan PPh 21 resmi; sesuaikan dengan akuntan Anda.</p>
      <p role="status">{{ message() }}</p>
      @for (s of staff(); track s.uid) {
        <article class="space-y-2 p-4">
          <p class="font-bold">{{ s.name }}</p>
          <div class="grid gap-2 sm:grid-cols-4">
            @for (f of fields; track f[0]) { <label class="text-sm">{{ f[1] }}<input class="w-full" type="number" min="0" [attr.data-f]="f[0]" [value]="s.profile[f[0]] || 0" /></label> }
          </div>
          <button class="border px-4 py-1" (click)="save(s.uid, $event)">Simpan komponen gaji</button>
        </article>
      } @empty { <p>Belum ada kasir.</p> }
      <div class="card flex flex-wrap gap-2 p-4">
        <input #month type="month" [value]="current" aria-label="Bulan" />
        <button class="bg-emerald-700 px-4 py-2 text-white" (click)="run(month.value)">Hitung gaji bulan ini</button>
      </div>
      @for (s of slips(); track s.id) {
        <article class="flex flex-wrap items-center gap-2 p-3">
          <span class="grow">{{ s.user_name }} · {{ s.month }} · bruto Rp{{ s.gross.toLocaleString('id-ID') }} · potongan Rp{{ s.deductions.toLocaleString('id-ID') }} · <b>bersih Rp{{ s.net.toLocaleString('id-ID') }}</b></span>
          <span class="chip">{{ s.status }}</span>
          @if (s.status === 'draft') { <button class="border px-3" (click)="pay(s.id)">Bayar</button> }
        </article>
      }
    </main>`,
})
export class Payroll implements OnInit {
  private http = inject(HttpClient);
  fields = FIELDS;
  current = new Date().toLocaleDateString('en-CA').slice(0, 7);
  staff = signal<Staff[]>([]);
  slips = signal<Slip[]>([]);
  message = signal('');

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<{ staff: Staff[]; slips: Slip[] }>('/api/owner/payroll').subscribe({
      next: (d) => { this.staff.set(d.staff); this.slips.set(d.slips); }, error: this.onError,
    });
  }

  save(uid: string, e: Event) {
    const box = (e.target as HTMLElement).closest('article')!;
    const body: Record<string, number> = {};
    box.querySelectorAll<HTMLInputElement>('input[data-f]').forEach((i) => (body[i.dataset['f']!] = Math.round(Number(i.value) || 0)));
    this.http.put(`/api/owner/payroll/profile/${uid}`, body).subscribe({ next: () => this.message.set('Komponen gaji tersimpan.'), error: this.onError });
  }

  run(month: string) {
    this.http.post<{ slips: number }>('/api/owner/payroll/run', { month }).subscribe({
      next: (r) => { this.message.set(`${r.slips} slip dihitung.`); this.load(); }, error: this.onError,
    });
  }

  pay(id: string) {
    this.http.post(`/api/owner/payroll/pay/${id}`, {}).subscribe({ next: () => { this.message.set('Gaji dibayar dan dicatat sebagai pengeluaran.'); this.load(); }, error: this.onError });
  }
}
