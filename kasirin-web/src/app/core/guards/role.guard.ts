import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { Role } from '../models';
import { AuthService } from '../services/auth.service';

export const roleGuard = (...roles: Role[]): CanActivateFn => async () => {
  const auth = inject(AuthService);
  const router = inject(Router);
  const claims = await auth.claims();
  return claims && roles.includes(claims.role) ? true : router.parseUrl('/login');
};
