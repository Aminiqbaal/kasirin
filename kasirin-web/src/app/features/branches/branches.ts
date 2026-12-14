import { HttpClient } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { Auth } from '@angular/fire/auth';

@Component({
  selector: 'app-branches',
  template: `
    @if (branches().length > 1) {
      <label class="block">Cabang
        <select class="w-full rounded border p-2" (change)="switch($any($event.target).value)">
          @for (b of branches(); track b.id) { <option [value]="b.id" [selected]="b.id === current()">{{ b.name }}</option> }
        </select></label>
    }
    <p role="status">{{ message() }}</p>`,
})
export class Branches implements OnInit {
  private http = inject(HttpClient);
  private auth = inject(Auth);
  branches = signal<{ id: string; name: string }[]>([]);
  current = signal('');
  message = signal('');

  ngOnInit() {
    this.http.get<{ current: string; branches: { id: string; name: string }[] }>('/api/billing/branches').subscribe({
      next: (r) => { this.current.set(r.current); this.branches.set(r.branches); },
      error: () => this.message.set('Daftar cabang gagal dimuat.'),
    });
  }

  switch(cafe_id: string) {
    this.message.set('Berpindah cabang...');
    this.http.post('/api/billing/switch', { cafe_id }).subscribe({
      next: async () => { await this.auth.currentUser?.getIdToken(true); location.reload(); },
      error: () => this.message.set('Gagal pindah cabang.'),
    });
  }
}
