import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Profile { department: string; position: string; status: string; join_date: string; phone: string }
interface Staff { uid: string; name: string; active: boolean; profile: Profile }
interface Contract { id: string; user_name: string; type: string; start: string; end: string; salary: number; status: string }
interface Review { user_name: string; period: string; discipline: number; teamwork: number; speed: number; service: number; average: number; comment: string; transactions: number; revenue: number; present_days: number; late_count: number; overtime_minutes: number }
interface Data { staff: Staff[]; contracts: Contract[]; alerts: Contract[]; reviews: Review[]; departments: string[]; positions: string[] }

const SCORES: [string, string][] = [['discipline', 'Disiplin'], ['teamwork', 'Kerja sama'], ['speed', 'Kecepatan'], ['service', 'Pelayanan']];

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Karyawan dan kinerja</h1>
      <p role="status">{{ message() }}</p>
      @if (data(); as d) {
        @if (d.alerts.length) {
          <div class="card !bg-amber-50 p-4"><h2 class="!mt-0 font-bold">Kontrak segera berakhir (30 hari)</h2>
            @for (a of d.alerts; track a.id) { <p class="text-sm">{{ a.user_name }} · {{ a.type }} · berakhir {{ a.end }}</p> }</div>
        }
        <h2>Data karyawan</h2>
        @for (s of d.staff; track s.uid) {
          <article class="staff space-y-2 p-4" [attr.data-uid]="s.uid">
            <p class="font-bold">{{ s.name }} {{ s.active ? '' : '(nonaktif)' }}</p>
            <div class="grid gap-2 sm:grid-cols-5">
              <select data-f="department" aria-label="Departemen"><option value="">Departemen</option>@for (x of d.departments; track x) { <option [selected]="s.profile.department === x">{{ x }}</option> }</select>
              <select data-f="position" aria-label="Jabatan"><option value="">Jabatan</option>@for (x of d.positions; track x) { <option [selected]="s.profile.position === x">{{ x }}</option> }</select>
              <select data-f="status" aria-label="Status"><option value="">Status</option>@for (x of statuses; track x) { <option [selected]="s.profile.status === x">{{ x }}</option> }</select>
              <input data-f="join_date" type="date" [value]="s.profile.join_date || ''" aria-label="Tanggal masuk" />
              <input data-f="phone" [value]="s.profile.phone || ''" placeholder="Telepon" />
            </div>
            <button class="border px-4 py-1" (click)="saveProfile($event)">Simpan</button>
          </article>
        } @empty { <p>Belum ada kasir.</p> }

        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Daftar departemen dan jabatan</h2>
          <label class="block text-sm">Departemen (pisahkan dengan koma)<input #dep class="w-full" [value]="d.departments.join(', ')" /></label>
          <label class="block text-sm">Jabatan<input #pos class="w-full" [value]="d.positions.join(', ')" /></label>
          <button class="border px-4 py-1" (click)="saveLists(dep.value, pos.value)">Simpan daftar</button>
        </div>

        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Kontrak kerja</h2>
          <div class="grid gap-2 sm:grid-cols-3">
            <select #cu aria-label="Karyawan">@for (s of d.staff; track s.uid) { <option [value]="s.uid">{{ s.name }}</option> }</select>
            <select #ct aria-label="Jenis"><option>PKWT</option><option>PKWTT</option><option value="magang">magang</option></select>
            <input #cs type="date" aria-label="Mulai" /><input #ce type="date" aria-label="Berakhir (kosong untuk PKWTT)" />
            <input #cg type="number" min="0" placeholder="Gaji pokok (info)" /><input #cn placeholder="Catatan" />
          </div>
          <button class="bg-emerald-700 px-4 py-2 text-white" (click)="post('hr/contracts', { user_uid: cu.value, type: ct.value, start: cs.value, end: ce.value, salary: +cg.value, notes: cn.value })">Buat kontrak (mengakhiri kontrak aktif sebelumnya)</button>
          @for (k of d.contracts; track k.id) {
            <p class="flex flex-wrap items-center gap-2 border-b py-1 text-sm"><span class="grow">{{ k.user_name }} · {{ k.type }} · {{ k.start }} s.d. {{ k.end || 'tanpa batas' }}</span><span class="chip">{{ k.status }}</span>
              @if (k.status === 'aktif') { <button class="border px-2" (click)="post('hr/contracts/' + k.id + '/end', {})">Akhiri</button> }</p>
          }
        </div>

        <div class="card space-y-2 p-4">
          <h2 class="!mt-0 font-bold">Penilaian kinerja bulanan</h2>
          <p class="text-sm text-slate-500">Transaksi, omzet, kehadiran, terlambat, dan lembur diambil otomatis dari data bulan itu.</p>
          <div class="grid gap-2 sm:grid-cols-3">
            <select #ru aria-label="Karyawan">@for (s of d.staff; track s.uid) { <option [value]="s.uid">{{ s.name }}</option> }</select>
            <input #rp type="month" [value]="month" aria-label="Bulan" />
            @for (f of scores; track f[0]) { <label class="text-sm">{{ f[1] }} (1-5)<input class="score w-full" type="number" min="1" max="5" value="3" [attr.data-f]="f[0]" /></label> }
          </div>
          <input #rc class="w-full" placeholder="Catatan penilaian" />
          <button class="bg-emerald-700 px-4 py-2 text-white" (click)="review(ru.value, rp.value, rc.value)">Simpan penilaian</button>
          @for (r of d.reviews; track r.user_name + r.period) {
            <p class="border-b py-1 text-sm"><b>{{ r.user_name }} · {{ r.period }} · {{ r.average }}/5</b><br />
              {{ r.transactions }} transaksi · Rp{{ r.revenue.toLocaleString('id-ID') }} · hadir {{ r.present_days }} · terlambat {{ r.late_count }} · lembur {{ r.overtime_minutes }} mnt {{ r.comment ? '· ' + r.comment : '' }}</p>
          }
        </div>
      }
    </main>`,
})
export class HrAdmin implements OnInit {
  private http = inject(HttpClient);
  statuses = ['tetap', 'kontrak', 'probation', 'magang'];
  scores = SCORES;
  month = new Date().toLocaleDateString('en-CA').slice(0, 7);
  data = signal<Data | null>(null);
  message = signal('');

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Data>('/api/owner/hr').subscribe({ next: (d) => this.data.set(d), error: this.onError });
  }

  post(path: string, body: object) {
    this.http.post(`/api/owner/${path}`, body).subscribe({ next: () => { this.message.set('Tersimpan'); this.load(); }, error: this.onError });
  }

  saveProfile(e: Event) {
    const card = (e.target as HTMLElement).closest('article')!;
    const body: Record<string, string> = {};
    card.querySelectorAll<HTMLInputElement | HTMLSelectElement>('[data-f]').forEach((i) => (body[i.dataset['f']!] = i.value));
    this.http.put(`/api/owner/hr/profile/${card.dataset['uid']}`, body).subscribe({ next: () => this.message.set('Data karyawan tersimpan.'), error: this.onError });
  }

  saveLists(departments: string, positions: string) {
    const split = (s: string) => s.split(',').map((x) => x.trim()).filter(Boolean);
    this.http.put('/api/owner/hr/lists', { departments: split(departments), positions: split(positions) }).subscribe({
      next: () => { this.message.set('Daftar tersimpan.'); this.load(); }, error: this.onError,
    });
  }

  review(user_uid: string, period: string, comment: string) {
    const body: Record<string, string | number> = { user_uid, period, comment };
    document.querySelectorAll<HTMLInputElement>('input.score').forEach((i) => (body[i.dataset['f']!] = Math.round(Number(i.value))));
    this.post('hr/reviews', body);
  }
}
