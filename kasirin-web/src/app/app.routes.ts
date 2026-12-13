import { Routes } from '@angular/router';
import { roleGuard } from './core/guards/role.guard';

export const routes: Routes = [
  { path: 'login', loadComponent: () => import('./features/auth/login').then((m) => m.Login) },
  { path: 'order', loadComponent: () => import('./features/order/order').then((m) => m.OrderPage) },
  { path: 'superadmin/dashboard', canActivate: [roleGuard('superadmin')],
    loadComponent: () => import('./features/superadmin/superadmin').then((m) => m.Superadmin) },
  { path: 'owner/dashboard', canActivate: [roleGuard('owner')],
    loadComponent: () => import('./features/owner/owner').then((m) => m.Owner) },
  { path: 'kasir/pos', canActivate: [roleGuard('kasir', 'owner')],
    loadComponent: () => import('./features/pos/pos').then((m) => m.Pos) },
  { path: 'owner/reports', canActivate: [roleGuard('owner')],
    loadComponent: () => import('./features/reports/reports').then((m) => m.Reports) },
  { path: 'kasir/dashboard', canActivate: [roleGuard('kasir', 'owner')],
    loadComponent: () => import('./features/kasir/kasir').then((m) => m.Kasir) },
  { path: '**', redirectTo: 'login' },
];
