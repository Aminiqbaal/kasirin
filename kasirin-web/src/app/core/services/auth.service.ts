import { HttpClient, HttpInterceptorFn } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Auth, signInWithCustomToken, signInWithEmailAndPassword, signOut } from '@angular/fire/auth';
import { firstValueFrom, from, switchMap } from 'rxjs';
import { Role } from '../models';

type LoginResponse = { method: 'firebase' } | { method: 'custom_token'; token: string };

@Injectable({ providedIn: 'root' })
export class AuthService {
  private auth = inject(Auth);
  private http = inject(HttpClient);

  async login(email: string, password: string): Promise<Role> {
    const res = await firstValueFrom(this.http.post<LoginResponse>('/api/auth/login', { email, password }));
    if (res.method === 'custom_token') await signInWithCustomToken(this.auth, res.token);
    else await signInWithEmailAndPassword(this.auth, email, password);
    this.http.post('/api/session', {}).subscribe({ error: () => undefined });
    return (await this.claims())!.role;
  }

  async claims(): Promise<{ role: Role; cafe_id: string } | null> {
    await this.auth.authStateReady();
    const result = await this.auth.currentUser?.getIdTokenResult();
    if (!result) return null;
    return { role: result.claims['role'] as Role, cafe_id: (result.claims['cafe_id'] as string) ?? '' };
  }

  async currentUid(): Promise<string | null> {
    await this.auth.authStateReady();
    return this.auth.currentUser?.uid ?? null;
  }

  logout = () => signOut(this.auth);
}

export function deviceId(): string {
  try {
    let id = localStorage.getItem('kasirin.device');
    if (!id) {
      id = crypto.randomUUID().replaceAll('-', '');
      localStorage.setItem('kasirin.device', id);
    }
    return id;
  } catch {
    return '';
  }
}

export const tokenInterceptor: HttpInterceptorFn = (req, next) => {
  const user = inject(Auth).currentUser;
  if (!user || !req.url.startsWith('/api/')) return next(req);
  return from(user.getIdToken()).pipe(
    switchMap((t) => next(req.clone({ setHeaders: { Authorization: `Bearer ${t}`, ...(deviceId() ? { 'X-Device-Id': deviceId() } : {}) } }))),
  );
};
