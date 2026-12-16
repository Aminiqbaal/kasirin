import { Component, inject, signal } from '@angular/core';
import { Auth, onAuthStateChanged } from '@angular/fire/auth';
import { NavigationCancel, NavigationEnd, NavigationError, NavigationStart, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { pending } from './core/loading';

const KEY = 'kasirin.sidebar';
function saved(): boolean {
  try { return localStorage.getItem(KEY) !== 'hidden'; } catch { return true; }
}

@Component({
  selector: 'app-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive],
  template: `
    <div class="h-1 bg-gradient-to-r from-royal via-teal-brand to-accent" [class.animate-pulse]="navigating() || pending()"></div>
    <header class="flex items-center gap-3 bg-white px-4 py-2 shadow-sm">
      @if (role() === 'owner' && inApp()) {
        <button class="size-10 border text-xl" aria-label="Tampilkan atau sembunyikan menu" [attr.aria-expanded]="open()" (click)="toggle()">☰</button>
      }
      <img src="/logo-icon.png" alt="" class="size-9" />
      <span class="grow text-xl font-extrabold text-navy">ka<span class="text-emerald-700">SI</span>rin</span>
      @if (role() && inApp()) {
        <a class="chip" routerLink="/akun">Ubah password</a>
        <button class="chip" (click)="logout()">Keluar</button>
      }
    </header>
    @if (navigating() || pending()) {
      <div class="fixed right-4 bottom-4 z-50 flex items-center gap-2 rounded-full bg-navy px-4 py-2 text-sm text-white shadow-lg" role="status">
        <span class="size-4 animate-spin rounded-full border-2 !border-white !border-t-transparent"></span> Memuat...
      </div>
    }
    <div class="md:flex">
      @if (role() === 'owner' && inApp() && open()) {
        <aside class="shrink-0 bg-gradient-to-b from-navy to-royal p-3 text-white md:min-h-screen md:w-60">
          <nav aria-label="Menu Owner" class="flex flex-wrap gap-2 md:sticky md:top-3 md:flex-col md:gap-1">
            @for (l of links; track l[0]) {
              <a class="rounded-xl px-4 py-2 font-semibold hover:bg-white/15" [routerLink]="l[0]"
                routerLinkActive="bg-white !text-navy">{{ l[1] }}</a>
            }
          </nav>
        </aside>
      }
      <div class="min-w-0 flex-1" [class.wide]="role() && inApp()"><router-outlet /></div>
    </div>
    <footer class="p-4 text-center text-xs tracking-widest text-slate-500">POS SYSTEM BY SITUDIO</footer>`,
})
export class App {
  private router = inject(Router);
  private auth = inject(Auth);
  pending = pending;
  role = signal('');
  inApp = signal(false);
  navigating = signal(true);
  open = signal(saved());
  links = [
    ['/owner/dashboard', 'Dashboard'], ['/owner/cafes', 'Cafe saya'], ['/owner/manage', 'Kelola toko'], ['/owner/subscription', 'Langganan'],
    ['/owner/stock', 'Stok'], ['/owner/opname', 'Opname & transfer'], ['/owner/ingredients', 'Bahan & resep'], ['/owner/batches', 'Batch & kedaluwarsa'], ['/owner/purchasing', 'Pembelian'], ['/owner/finance', 'Keuangan'], ['/owner/books', 'Akuntansi'], ['/owner/closing', 'Tutup periode & bank'], ['/owner/customers', 'Pelanggan'], ['/kasir/absensi', 'Absensi'], ['/kasir/piutang', 'Piutang'], ['/kasir/sdm', 'Cuti & slip gaji'], ['/owner/payroll', 'Penggajian'], ['/owner/promos', 'Promo'], ['/owner/prices', 'Daftar harga'], ['/owner/schedule', 'Jadwal shift'], ['/owner/loyalty', 'Tier & reward'],
    ['/owner/settings', 'Pengaturan'], ['/owner/integrations', 'Integrasi & backup'], ['/owner/monitor', 'Monitoring'], ['/owner/audit', 'Audit log'], ['/owner/reports', 'Laporan'], ['/owner/insights', 'Analitik'], ['/kasir/dashboard', 'Buka kasir'],
  ];

  constructor() {
    onAuthStateChanged(this.auth, async (user) =>
      this.role.set(user ? ((await user.getIdTokenResult()).claims['role'] as string) : ''));
    this.router.events.subscribe((e) => {
      if (e instanceof NavigationStart) this.navigating.set(true);
      if (e instanceof NavigationEnd || e instanceof NavigationCancel || e instanceof NavigationError) {
        this.navigating.set(false);
        this.inApp.set(!/^\/(login|order)/.test(this.router.url));
      }
    });
  }

  toggle() {
    this.open.update((v) => !v);
    try { localStorage.setItem(KEY, this.open() ? 'shown' : 'hidden'); } catch { /* abaikan */ }
  }

  async logout() {
    await this.auth.signOut();
    await this.router.navigateByUrl('/login');
  }
}
