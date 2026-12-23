import { HttpClient } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';
import { Auth } from '@angular/fire/auth';

@Component({
  selector: 'app-outlets',
  template: `
    @if (outlets().length > 1) {
      <label class="block text-sm">Outlet tempat saya bekerja
        <select class="w-full" (change)="pick($any($event.target).value)">
          @for (o of outlets(); track o.id) { <option [value]="o.id" [selected]="o.id === current()">{{ o.name }}{{ o.active ? '' : ' (langganan tidak aktif)' }}</option> }
        </select></label>
    }
    <p role="status" class="text-sm">{{ message() }}</p>`,
})
export class Outlets implements OnInit {
  private http = inject(HttpClient);
  private auth = inject(Auth);
  outlets = signal<{ id: string; name: string; active: boolean }[]>([]);
  current = signal('');
  message = signal('');

  ngOnInit() {
    this.http.get<{ current: string; outlets: { id: string; name: string; active: boolean }[] }>('/api/staff/outlets').subscribe({
      next: (r) => { this.current.set(r.current); this.outlets.set(r.outlets); }, error: () => undefined,
    });
  }

  pick(cafe_id: string) {
    this.message.set('Berpindah outlet...');
    this.http.post('/api/staff/switch', { cafe_id }).subscribe({
      next: async () => { await this.auth.currentUser?.getIdToken(true); location.assign('/kasir/dashboard'); },
      error: (e) => this.message.set(e.error?.error ?? 'Gagal pindah outlet.'),
    });
  }
}
