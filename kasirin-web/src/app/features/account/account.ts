import { HttpClient } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { Auth, EmailAuthProvider, reauthenticateWithCredential, updatePassword } from '@angular/fire/auth';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { firstValueFrom } from 'rxjs';

@Component({
  imports: [ReactiveFormsModule],
  template: `
    <main class="p-4">
      <form [formGroup]="form" (ngSubmit)="save()" class="card mx-auto flex max-w-sm flex-col gap-3 p-5">
        <h1 class="text-xl font-bold">Ubah password</h1>
        <input [type]="show() ? 'text' : 'password'" formControlName="old" placeholder="Password lama" autocomplete="current-password" />
        <input [type]="show() ? 'text' : 'password'" formControlName="next" placeholder="Password baru (min. 8)" autocomplete="new-password" />
        <label class="flex gap-2"><input type="checkbox" (change)="show.set(!show())" /> Tampilkan password</label>
        <button class="bg-emerald-700 p-3 text-white" [disabled]="form.invalid || busy()">Simpan</button>
        <p role="status">{{ message() }}</p>
      </form>
    </main>`,
})
export class Account {
  private auth = inject(Auth);
  private http = inject(HttpClient);
  form = inject(FormBuilder).nonNullable.group({ old: ['', Validators.required], next: ['', [Validators.required, Validators.minLength(8)]] });
  show = signal(false);
  busy = signal(false);
  message = signal('');

  async save() {
    this.busy.set(true);
    const { old, next } = this.form.getRawValue();
    const user = this.auth.currentUser!;
    try {
      if ((await user.getIdTokenResult()).claims['role'] === 'superadmin') {
        await firstValueFrom(this.http.post('/api/superadmin/password', { old_password: old, new_password: next }));
      } else {
        await reauthenticateWithCredential(user, EmailAuthProvider.credential(user.email!, old));
        await updatePassword(user, next);
      }
      this.form.reset();
      this.message.set('Password berhasil diganti.');
    } catch {
      this.message.set('Gagal. Periksa password lama Anda.');
    } finally {
      this.busy.set(false);
    }
  }
}
