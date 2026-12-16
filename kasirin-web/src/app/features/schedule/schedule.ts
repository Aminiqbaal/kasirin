import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Shift { name: string; start: string; end: string }
interface Data { staff: { uid: string; name: string }[]; entries: { user_uid: string; date: string; shift: string }[]; shifts: Shift[] }

function monday(d: Date) {
  const x = new Date(d);
  x.setDate(x.getDate() - ((x.getDay() + 6) % 7));
  return x;
}
const iso = (d: Date) => d.toLocaleDateString('en-CA');

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Jadwal shift</h1>
      <p role="status">{{ message() }}</p>
      <div class="flex items-center gap-2">
        <button class="border px-3 py-1" (click)="move(-7)">←</button>
        <b>{{ days()[0] }} s.d. {{ days()[6] }}</b>
        <button class="border px-3 py-1" (click)="move(7)">→</button>
      </div>
      @if (data(); as d) {
        <div class="card overflow-x-auto p-3">
          <table class="w-full text-sm">
            <thead><tr class="border-b text-left"><th class="py-2">Karyawan</th>@for (day of days(); track day) { <th>{{ label(day) }}</th> }</tr></thead>
            <tbody>
              @for (s of d.staff; track s.uid) {
                <tr class="border-b"><td class="py-1 font-semibold">{{ s.name }}</td>
                  @for (day of days(); track day) {
                    <td><select [attr.aria-label]="s.name + ' ' + day" (change)="set(s.uid, day, $any($event.target).value)">
                      <option value="">—</option>
                      @for (sh of d.shifts; track sh.name) { <option [value]="sh.name" [selected]="current(s.uid, day) === sh.name">{{ sh.name }}</option> }
                      <option value="libur" [selected]="current(s.uid, day) === 'libur'">Libur</option>
                    </select></td>
                  }</tr>
              } @empty { <tr><td>Belum ada kasir.</td></tr> }
            </tbody>
          </table>
        </div>
        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Jam tiap shift</h2>
          <p class="text-sm text-slate-500">Jam ini dipakai absensi untuk menentukan terlambat dan lembur karyawan yang dijadwalkan.</p>
          @for (sh of d.shifts; track $index) {
            <div class="def grid grid-cols-3 gap-2">
              <input data-f="name" [value]="sh.name" aria-label="Nama shift" /><input data-f="start" type="time" [value]="sh.start" aria-label="Mulai" /><input data-f="end" type="time" [value]="sh.end" aria-label="Selesai" />
            </div>
          }
          <button class="bg-emerald-700 px-4 py-2 text-white" (click)="saveDefs()">Simpan jam shift</button>
        </div>
      }
    </main>`,
})
export class Schedule implements OnInit {
  private http = inject(HttpClient);
  start = signal(iso(monday(new Date())));
  data = signal<Data | null>(null);
  message = signal('');
  days = () => Array.from({ length: 7 }, (_, i) => { const d = new Date(this.start() + 'T00:00:00'); d.setDate(d.getDate() + i); return iso(d); });

  ngOnInit() { this.load(); }

  label = (day: string) => new Date(day + 'T00:00:00').toLocaleDateString('id-ID', { weekday: 'short', day: 'numeric' });
  current = (uid: string, day: string) => this.data()?.entries.find((e) => e.user_uid === uid && e.date === day)?.shift ?? '';

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Data>('/api/owner/schedule', { params: { from: this.start() } }).subscribe({ next: (d) => this.data.set(d), error: this.onError });
  }

  move(delta: number) {
    const d = new Date(this.start() + 'T00:00:00');
    d.setDate(d.getDate() + delta);
    this.start.set(iso(d));
    this.load();
  }

  set(user_uid: string, date: string, shift: string) {
    this.http.put('/api/owner/schedule', { user_uid, date, shift }).subscribe({ next: () => this.load(), error: this.onError });
  }

  saveDefs() {
    const shifts = [...document.querySelectorAll('.def')].map((row) => {
      const v = (f: string) => (row.querySelector(`[data-f="${f}"]`) as HTMLInputElement).value;
      return { name: v('name').trim(), start: v('start'), end: v('end') };
    });
    this.http.put('/api/owner/shifts', { shifts }).subscribe({ next: () => this.message.set('Jam shift tersimpan.'), error: this.onError });
  }
}
