import { HttpInterceptorFn } from '@angular/common/http';
import { signal } from '@angular/core';
import { finalize } from 'rxjs';

export const pending = signal(0);

export const loadingInterceptor: HttpInterceptorFn = (req, next) => {
  pending.update((n) => n + 1);
  return next(req).pipe(finalize(() => pending.update((n) => n - 1)));
};
