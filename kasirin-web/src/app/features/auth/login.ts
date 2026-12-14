import { Component, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';

@Component({
  imports: [ReactiveFormsModule],
  template: `
    <form [formGroup]="form" (ngSubmit)="submit()" class="card mx-auto mt-6 flex max-w-sm flex-col gap-3 border-t-4 !border-t-royal p-6">
      <img src="/logo.png" alt="kaSIrin, POS System by SItudio" class="mx-auto w-56" />
      <h1 class="text-center text-xl font-bold">Masuk ke akun Anda</h1>
      <input class="rounded border p-3" type="email" formControlName="email" placeholder="Email" />
      <input class="rounded border p-3" type="password" formControlName="password" placeholder="Password" />
      <button class="rounded bg-emerald-700 p-3 text-white disabled:opacity-50" [disabled]="form.invalid || busy()">Masuk</button>
      <p class="text-red-600">{{ error() }}</p>
    </form>`,
})
export class Login {
  private auth = inject(AuthService);
  private router = inject(Router);
  form = inject(FormBuilder).nonNullable.group({
    email: ['', [Validators.required, Validators.email]],
    password: ['', Validators.required],
  });
  busy = signal(false);
  error = signal('');

  async submit() {
    this.busy.set(true);
    this.error.set('');
    try {
      const { email, password } = this.form.getRawValue();
      const role = await this.auth.login(email, password);
      await this.router.navigateByUrl(`/${role}/dashboard`);
    } catch (e: any) { console.error(e);
      this.error.set('Login gagal: ' + (e.code ?? e.status ?? e.message));
    } finally {
      this.busy.set(false);
    }
  }
}
