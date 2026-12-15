import { HttpClient } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';

interface Line { date: string; note: string; debit: string; credit: string; amount: number }
interface Data { accounts: Record<string, string>; lines: Line[]; balance: Record<string, number>; period: Record<string, number> }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Akuntansi</h1>
      <div class="flex flex-wrap gap-2">
        <input #from type="date" aria-label="Dari" [value]="first" /><input #to type="date" aria-label="Sampai" [value]="today" />
        <button class="border px-4" (click)="load(from.value, to.value)">Tampilkan</button>
        <select aria-label="Laporan" (change)="view.set($any($event.target).value)">
          <option value="pl">Laba rugi</option><option value="bs">Neraca</option><option value="tb">Neraca saldo</option>
          <option value="journal">Jurnal umum</option><option value="ledger">Buku besar</option></select>
        @if (view() === 'ledger') {
          <select aria-label="Akun" (change)="account.set($any($event.target).value)">
            @for (a of codes(); track a) { <option [value]="a">{{ a }} {{ name(a) }}</option> }</select>
        }
      </div>
      <p role="status">{{ message() }}</p>
      <div class="card overflow-x-auto p-4">
        <table class="w-full text-sm">
          <thead><tr class="border-b text-left"><th class="py-2">Akun / uraian</th><th class="text-right">Debit</th><th class="text-right">Kredit</th></tr></thead>
          <tbody>
            @for (r of rows(); track $index) {
              <tr class="border-b" [class.font-bold]="r.bold"><td class="py-1">{{ r.label }}</td>
                <td class="text-right">{{ money(r.debit) }}</td><td class="text-right">{{ money(r.credit) }}</td></tr>
            } @empty { <tr><td>Belum ada data.</td></tr> }
          </tbody>
        </table>
      </div>
      <form class="card grid gap-2 p-4 sm:grid-cols-2" (submit)="$event.preventDefault()">
        <h2 class="!mt-0 font-bold sm:col-span-2">Jurnal manual (mis. modal awal: debit Kas, kredit Modal)</h2>
        <label>Debit<select #d class="w-full">@for (a of codes(); track a) { <option [value]="a">{{ a }} {{ name(a) }}</option> }</select></label>
        <label>Kredit<select #k class="w-full">@for (a of codes(); track a) { <option [value]="a">{{ a }} {{ name(a) }}</option> }</select></label>
        <input #amount type="number" min="1" placeholder="Jumlah (Rp)" /><input #note placeholder="Keterangan" /><input #jd type="date" aria-label="Tanggal jurnal (kosong = hari ini)" class="sm:col-span-2" />
        <button class="bg-emerald-700 p-2 text-white sm:col-span-2" (click)="save(d.value, k.value, +amount.value, note.value, from.value, to.value, jd.value)">Simpan jurnal</button>
      </form>
    </main>`,
})
export class Books implements OnInit {
  private http = inject(HttpClient);
  today = new Date().toLocaleDateString('en-CA');
  first = this.today.slice(0, 8) + '01';
  data = signal<Data | null>(null);
  view = signal('pl');
  account = signal('101');
  message = signal('');
  codes = computed(() => Object.keys(this.data()?.accounts ?? {}).sort());

  ngOnInit() { this.load(this.first, this.today); }

  name = (code: string) => this.data()?.accounts[code] ?? code;
  money = (n: number) => (n ? 'Rp' + n.toLocaleString('id-ID') : '');

  load(from: string, to: string) {
    this.message.set('Memuat...');
    this.http.get<Data>('/api/owner/books', { params: { from, to } }).subscribe({
      next: (d) => { this.data.set(d); this.message.set(''); }, error: () => this.message.set('Gagal memuat.'),
    });
  }

  save(debit: string, credit: string, amount: number, note: string, from: string, to: string, date: string) {
    this.http.post('/api/owner/journal', { debit, credit, amount, note, date }).subscribe({
      next: () => this.load(from, to), error: () => this.message.set('Periksa akun, jumlah, dan keterangan.'),
    });
  }

  private row = (label: string, value: number, bold = false) => ({ label, debit: value > 0 ? value : 0, credit: value < 0 ? -value : 0, bold });

  rows = computed(() => {
    const d = this.data();
    if (!d) return [];
    const list = (source: Record<string, number>, digits: string) =>
      this.codes().filter((c) => digits.includes(c[0]) && source[c]).map((c) => this.row(`${c} ${this.name(c)}`, source[c]));
    const sum = (source: Record<string, number>, digits: string) =>
      Object.entries(source).filter(([c]) => digits.includes(c[0])).reduce((s, [, v]) => s + v, 0);
    switch (this.view()) {
      case 'pl': return [...list(d.period, '456'), this.row('Laba (kredit) / rugi (debit)', sum(d.period, '456'), true)];
      case 'bs': return [...list(d.balance, '123'), this.row('Laba ditahan', sum(d.balance, '456')), this.row('Selisih (harus kosong)', sum(d.balance, '123456'), true)];
      case 'tb': return list(d.balance, '123456');
      case 'journal': return d.lines.flatMap((l) => [
        this.row(`${l.date.slice(0, 10)} ${this.name(l.debit)} · ${l.note}`, l.amount),
        this.row(`— ${this.name(l.credit)}`, -l.amount)]);
      default: return d.lines.filter((l) => l.debit === this.account() || l.credit === this.account())
        .map((l) => this.row(`${l.date.slice(0, 10)} ${l.note}`, l.debit === this.account() ? l.amount : -l.amount));
    }
  });
}
