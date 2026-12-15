import { DatePipe } from '@angular/common';
import { HttpClient } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Log { user_name: string; role: string; action: string; ip: string; at: string }
interface Login { user_name: string; role: string; ip: string; device: string; at: string }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Audit log dan riwayat login</h1>
      <p role="status">{{ message() }}</p>
      <div class="card overflow-x-auto p-4">
        <h2 class="!mt-0 font-bold">Perubahan data (100 terakhir)</h2>
        <table class="w-full text-sm">
          <thead><tr class="border-b text-left"><th class="py-2">Waktu</th><th>Pengguna</th><th>Aksi</th><th>IP</th></tr></thead>
          <tbody>@for (l of logs(); track $index) {
            <tr class="border-b"><td class="py-1">{{ l.at | date: 'dd/MM HH:mm:ss' }}</td><td>{{ l.user_name }} ({{ l.role }})</td><td>{{ l.action }}</td><td>{{ l.ip }}</td></tr>
          } @empty { <tr><td>Belum ada catatan.</td></tr> }</tbody>
        </table>
      </div>
      <div class="card overflow-x-auto p-4">
        <h2 class="!mt-0 font-bold">Riwayat login (50 terakhir)</h2>
        <table class="w-full text-sm">
          <thead><tr class="border-b text-left"><th class="py-2">Waktu</th><th>Pengguna</th><th>IP</th><th>Perangkat</th></tr></thead>
          <tbody>@for (l of logins(); track $index) {
            <tr class="border-b"><td class="py-1">{{ l.at | date: 'dd/MM HH:mm' }}</td><td>{{ l.user_name }} ({{ l.role }})</td><td>{{ l.ip }}</td><td class="max-w-xs truncate">{{ l.device }}</td></tr>
          } @empty { <tr><td>Belum ada catatan.</td></tr> }</tbody>
        </table>
      </div>
    </main>`,
  imports: [DatePipe],
})
export class Audit implements OnInit {
  private http = inject(HttpClient);
  logs = signal<Log[]>([]);
  logins = signal<Login[]>([]);
  message = signal('Memuat...');

  ngOnInit() {
    this.http.get<{ logs: Log[]; logins: Login[] }>('/api/owner/audit').subscribe({
      next: (d) => { this.logs.set(d.logs); this.logins.set(d.logins); this.message.set(''); },
      error: () => this.message.set('Gagal memuat audit.'),
    });
  }
}
