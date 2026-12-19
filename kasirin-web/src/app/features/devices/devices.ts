import { DatePipe } from '@angular/common';
import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { deviceId } from '../../core/services/auth.service';

interface Device { id: string; user_name: string; device_id: string; label: string; ip: string; first_seen: string; last_seen: string; revoked: boolean }

@Component({
  template: `
    <main class="space-y-3 p-4">
      <h1>Perangkat</h1>
      <p class="card p-3 text-sm">Perangkat dicatat saat pengguna login. Memblokir perangkat membuat permintaannya ditolak dalam sekitar 30 detik, tanpa mengeluarkan perangkat lain milik orang yang sama. Perangkat lama tanpa penanda tidak bisa diblokir; ganti password pengguna jika perlu.</p>
      <p role="status">{{ message() }}</p>
      @for (d of devices(); track d.id) {
        <article class="flex flex-wrap items-center gap-2 p-3" [class.opacity-60]="d.revoked">
          <span class="grow"><b>{{ d.user_name }}</b> · {{ d.label }} @if (d.device_id === me) { <span class="chip">perangkat ini</span> }<br />
            <span class="text-sm text-slate-500">Terakhir {{ d.last_seen | date: 'dd/MM/yyyy HH:mm' }} · IP {{ d.ip }} · sejak {{ d.first_seen | date: 'dd/MM/yyyy' }}</span></span>
          @if (d.revoked) { <button class="border px-3" (click)="set(d.id, 'allow')">Buka blokir</button> }
          @else { <button class="border px-3 text-red-600" (click)="set(d.id, 'revoke')">Blokir</button> }
        </article>
      } @empty { <p>Belum ada perangkat tercatat. Perangkat muncul setelah pengguna login ulang.</p> }
    </main>`,
  imports: [DatePipe],
})
export class Devices implements OnInit {
  private http = inject(HttpClient);
  me = deviceId();
  devices = signal<Device[]>([]);
  message = signal('');

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<Device[]>('/api/owner/devices').subscribe({ next: (d) => this.devices.set(d), error: this.onError });
  }

  set(id: string, action: string) {
    if (action === 'revoke' && !window.confirm('Blokir perangkat ini?')) return;
    this.http.post(`/api/owner/devices/${id}/${action}`, {}).subscribe({ next: () => this.load(), error: this.onError });
  }
}
