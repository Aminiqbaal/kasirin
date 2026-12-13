import { inject } from '@angular/core';
import { Firestore, doc, getDoc } from '@angular/fire/firestore';
import { CanActivateFn, Router } from '@angular/router';
import { Cafe } from '../models';
import { AuthService } from '../services/auth.service';

export const activeGuard: CanActivateFn = async () => {
  const auth = inject(AuthService);
  const db = inject(Firestore);
  const router = inject(Router);
  const claims = await auth.claims();
  if (!claims?.cafe_id) return true; // ditangani roleGuard
  const cafe = (await getDoc(doc(db, 'cafes', claims.cafe_id))).data() as Cafe | undefined;
  const active = !!cafe && cafe.status !== 'Suspended' && cafe.status !== 'Expired'
    && cafe.subscription_end_date.toMillis() > Date.now();
  return active || router.parseUrl(claims.role === 'owner' ? '/owner/subscription' : '/locked');
};
