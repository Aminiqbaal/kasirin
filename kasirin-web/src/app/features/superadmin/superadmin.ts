import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { Cafe } from '../../core/models';

@Component({
  imports: [ReactiveFormsModule, RouterLink],
  template: `
    <main class="mx-auto max-w-md space-y-8 p-4">
      <a class="underline" routerLink="/superadmin/billing">Kelola langganan dan daftar kafe →</a>
      <p class="font-semibold">{{ message() }}</p>
      <form [formGroup]="pass" (ngSubmit)="changePassword()" class="flex flex-col gap-2">
        <h2 class="text-xl font-bold">Ganti password</h2>
        <input class="rounded border p-2" type="password" formControlName="old_password" placeholder="Password lama" />
        <input class="rounded border p-2" type="password" formControlName="new_password" placeholder="Password baru (min. 8)" />
        <button class="rounded bg-slate-800 p-2 text-white" [disabled]="pass.invalid">Simpan password</button>
      </form>
      <form [formGroup]="owner" (ngSubmit)="createOwner()" class="flex flex-col gap-2">
        <h2 class="text-xl font-bold">Buat Owner kafe</h2>
        <input class="rounded border p-2" formControlName="owner_name" placeholder="Nama Owner" />
        <input class="rounded border p-2" formControlName="cafe_name" placeholder="Nama kafe" />
        <input class="rounded border p-2" type="email" formControlName="email" placeholder="Email Owner" />
        <input class="rounded border p-2" type="password" formControlName="password" placeholder="Password (min. 6)" />
        <select class="rounded border p-2" formControlName="plan_id">
          <option value="monthly">Bulanan</option><option value="yearly">Tahunan</option>
        </select>
        <button class="rounded bg-emerald-700 p-2 text-white" [disabled]="owner.invalid">Buat Owner</button>
      </form>
    </main>`,
})
export class Superadmin {
  private http = inject(HttpClient);
  private fb = inject(FormBuilder).nonNullable;
  message = signal('');
  pass = this.fb.group({ old_password: ['', Validators.required], new_password: ['', [Validators.required, Validators.minLength(8)]] });
  owner = this.fb.group({
    owner_name: ['', Validators.required], cafe_name: ['', Validators.required],
    email: ['', [Validators.required, Validators.email]],
    password: ['', [Validators.required, Validators.minLength(6)]], plan_id: ['monthly'],
  });

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal');

  changePassword() {
    this.http.post('/api/superadmin/password', this.pass.getRawValue()).subscribe({
      next: () => { this.pass.reset(); this.message.set('Password diganti'); }, error: this.onError,
    });
  }

  createOwner() {
    this.http.post<Cafe>('/api/superadmin/owners', this.owner.getRawValue()).subscribe({
      next: (c) => { this.owner.reset(); this.message.set(`Kafe dibuat. ID: ${c.id}`); }, error: this.onError,
    });
  }
}
