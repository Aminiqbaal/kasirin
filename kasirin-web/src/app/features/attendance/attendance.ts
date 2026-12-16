import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';

interface Row { user_uid: string; user_name: string; date: string; check_in: string; check_out: string | null; late: boolean; overtime_minutes: number; worked_minutes: number }

export function here(): Promise<{ lat: number; lng: number }> {
  return new Promise((resolve, reject) => navigator.geolocation.getCurrentPosition(
    (p) => resolve({ lat: p.coords.latitude, lng: p.coords.longitude }), reject, { enableHighAccuracy: true, timeout: 15000 }));
}

@Component({
  imports: [RouterLink],
  template: `
    <main class="space-y-3 p-4">
      <a class="underline" routerLink="/kasir/dashboard">← Kasir</a>
      <h1>Absensi</h1>
      <p role="status">{{ message() }}</p>
      <div class="card p-4">
        <p class="font-bold">{{ today }}</p>
        <p>{{ mine() ? 'Masuk ' + time(mine()!.check_in) + (mine()!.check_out ? ' · pulang ' + time(mine()!.check_out!) : '') : 'Belum absen hari ini' }}</p>
        <div class="mt-2 flex gap-2">
          <button class="grow bg-emerald-700 p-3 text-white" [disabled]="busy() || !!mine()" (click)="clock('in')">Absen masuk</button>
          <button class="grow border p-3" [disabled]="busy() || !mine() || !!mine()?.check_out" (click)="clock('out')">Absen pulang</button>
        </div>
      </div>
      <div class="card p-4">
        <h2 class="!mt-0 font-bold">Jadwal saya</h2>
        @for (p of plan(); track p.date) { <p class="border-b py-1">{{ p.date }} · {{ p.shift === 'libur' ? 'Libur' : p.shift + ' ' + p.start + '–' + p.end }}</p> } @empty { <p class="text-sm">Belum ada jadwal.</p> }
      </div>
      <h2>Rekap 31 hari</h2>
      @for (r of rows(); track r.user_uid + r.date) {
        <p class="border-b py-2">{{ r.date }} · {{ r.user_name }} · {{ time(r.check_in) }}–{{ r.check_out ? time(r.check_out) : '...' }}
          @if (r.late) { <span class="chip !border-red-300 text-red-600">Terlambat</span> }
          @if (r.overtime_minutes) { <span class="chip">Lembur {{ r.overtime_minutes }} mnt</span> }</p>
      } @empty { <p>Belum ada data.</p> }
    </main>`,
})
export class AttendancePage implements OnInit {
  private http = inject(HttpClient);
  private auth = inject(AuthService);
  rows = signal<Row[]>([]);
  plan = signal<{ date: string; shift: string; start: string; end: string }[]>([]);
  message = signal('');
  busy = signal(false);
  uid = '';
  today = new Date().toLocaleDateString('en-CA');
  mine = computed(() => this.rows().find((r) => r.user_uid === this.uid && r.date === this.today) ?? null);

  async ngOnInit() {
    this.uid = (await this.auth.currentUid()) ?? '';
    this.load();
  }

  time = (t: string) => new Date(t).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' });

  private load() {
    this.http.get<{ date: string; shift: string; start: string; end: string }[]>('/api/pos/schedule').subscribe({ next: (p) => this.plan.set(p) });
    this.http.get<Row[]>('/api/pos/attendance').subscribe({ next: (r) => this.rows.set(r), error: () => this.message.set('Gagal memuat.') });
  }

  async clock(action: 'in' | 'out') {
    this.busy.set(true);
    this.message.set('Membaca lokasi...');
    try {
      const where = await here();
      this.http.post(`/api/pos/attendance/${action}`, where).subscribe({
        next: () => { this.message.set('Absen tercatat.'); this.busy.set(false); this.load(); },
        error: (e: HttpErrorResponse) => { this.message.set(e.error?.error ?? 'Gagal. Coba lagi.'); this.busy.set(false); },
      });
    } catch {
      this.message.set('Lokasi tidak bisa dibaca. Izinkan akses lokasi di browser.');
      this.busy.set(false);
    }
  }
}
