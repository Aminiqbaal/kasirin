import { Routes } from '@angular/router';
import { activeGuard } from './core/guards/subscription.guard';
import { roleGuard } from './core/guards/role.guard';

export const routes: Routes = [
  { path: 'login', loadComponent: () => import('./features/auth/login').then((m) => m.Login) },
  { path: 'order', loadComponent: () => import('./features/order/order').then((m) => m.OrderPage) },
  { path: 'superadmin/dashboard', canActivate: [roleGuard('superadmin')],
    loadComponent: () => import('./features/superadmin/superadmin').then((m) => m.Superadmin) },
  { path: 'owner/dashboard', canActivate: [roleGuard('owner'), activeGuard],
    loadComponent: () => import('./features/owner/owner').then((m) => m.Owner) },
  { path: 'kasir/dapur', canActivate: [roleGuard('kasir', 'owner'), activeGuard],
    loadComponent: () => import('./features/kitchen/kitchen').then((m) => m.Kitchen) },
  { path: 'kasir/shift', canActivate: [roleGuard('kasir', 'owner'), activeGuard],
    loadComponent: () => import('./features/shift/shift').then((m) => m.ShiftPage) },
  { path: 'owner/customers', canActivate: [roleGuard('owner'), activeGuard],
    loadComponent: () => import('./features/customers/customers').then((m) => m.Customers) },
  { path: 'owner/finance', canActivate: [roleGuard('owner'), activeGuard],
    loadComponent: () => import('./features/finance/finance').then((m) => m.Finance) },
  { path: 'kasir/pos', canActivate: [roleGuard('kasir', 'owner'), activeGuard],
    loadComponent: () => import('./features/pos/pos').then((m) => m.Pos) },
  { path: 'owner/stock', canActivate: [roleGuard('owner'), activeGuard],
    loadComponent: () => import('./features/stock/stock').then((m) => m.Stock) },
  { path: 'owner/reports', canActivate: [roleGuard('owner'), activeGuard],
    loadComponent: () => import('./features/reports/reports').then((m) => m.Reports) },
  { path: 'kasir/dashboard', canActivate: [roleGuard('kasir', 'owner'), activeGuard],
    loadComponent: () => import('./features/kasir/kasir').then((m) => m.Kasir) },
  { path: 'owner/subscription', canActivate: [roleGuard('owner')],
    loadComponent: () => import('./features/billing/subscription').then((m) => m.Subscription) },
  { path: 'superadmin/billing', canActivate: [roleGuard('superadmin')],
    loadComponent: () => import('./features/billing/admin').then((m) => m.BillingAdmin) },
  { path: 'locked', loadComponent: () => import('./features/billing/locked').then((m) => m.Locked) },
  { path: '**', redirectTo: 'login' },
];
