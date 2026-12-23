import { HttpClient } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { Auth, onAuthStateChanged } from '@angular/fire/auth';
import { NavigationCancel, NavigationEnd, NavigationError, NavigationStart, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { pending } from './core/loading';

const KEY = 'kasirin.sidebar';
function saved(): boolean {
  try { return localStorage.getItem(KEY) !== 'hidden'; } catch { return true; }
}

type Group = { title: string; links: [string, string][] };

@Component({
  selector: 'app-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive],
  template: `
    <div class="flex h-dvh flex-col">
    <div class="h-1 shrink-0 bg-gradient-to-r from-royal via-teal-brand to-accent" [class.animate-pulse]="navigating() || pending()"></div>
    <header class="flex shrink-0 items-center gap-3 bg-white px-4 py-2 shadow-sm">
      @if (role() === 'owner' && inApp()) {
        <button class="size-10 border text-xl" aria-label="Tampilkan atau sembunyikan menu" [attr.aria-expanded]="open()" (click)="toggle()">☰</button>
      }
      <img src="/logo-icon.png" alt="" class="size-9" />
      <span class="grow text-xl font-extrabold text-navy">ka<span class="text-emerald-700">SI</span>rin</span>
      @if (role() && inApp()) {
        <div class="relative">
          <button class="chip" aria-label="Notifikasi" [attr.aria-expanded]="showAlerts()" (click)="showAlerts.set(!showAlerts())">🔔 {{ alerts().length }}</button>
          @if (showAlerts()) {
            <div class="absolute right-0 z-40 mt-2 w-80 max-w-[90vw] rounded-xl border bg-white p-2 shadow-lg">
              @for (a of alerts(); track $index) {
                <a class="block rounded-lg px-3 py-2 text-sm hover:bg-slate-50" [class.text-red-600]="a.level === 'danger'" [routerLink]="a.link" (click)="showAlerts.set(false)">{{ a.text }}</a>
              } @empty { <p class="p-3 text-sm">Tidak ada pemberitahuan.</p> }
            </div>
          }
        </div>
        <a class="chip" routerLink="/akun">Ubah password</a>
        <button class="chip" (click)="logout()">Keluar</button>
      }
    </header>
    @if (navigating() || pending()) {
      <div class="fixed right-4 bottom-4 z-50 flex items-center gap-2 rounded-full bg-navy px-4 py-2 text-sm text-white shadow-lg" role="status">
        <span class="size-4 animate-spin rounded-full border-2 !border-white !border-t-transparent"></span> Memuat...
      </div>
    }
    <div class="flex min-h-0 flex-1 flex-col md:flex-row">
      @if (role() === 'owner' && inApp() && open()) {
        <aside class="shrink-0 bg-gradient-to-b from-navy to-royal max-h-52 overflow-y-auto p-3 text-white md:max-h-none md:w-60">
          <nav aria-label="Menu Owner" class="space-y-1">
            @for (g of groups; track g.title) {
              @if (g.links.length === 1) {
                <a class="block rounded-xl px-4 py-2 font-semibold hover:bg-white/15" [routerLink]="g.links[0][0]" routerLinkActive="bg-white !text-navy">{{ g.title }}</a>
              } @else {
                <details [open]="isOpen(g)">
                  <summary class="cursor-pointer rounded-xl px-4 py-2 font-semibold hover:bg-white/15">{{ g.title }}</summary>
                  <div class="ml-3 border-l border-white/20 pl-2">
                    @for (l of g.links; track l[0]) {
                      <a class="block rounded-lg px-3 py-1.5 text-sm hover:bg-white/15" [routerLink]="l[0]" routerLinkActive="bg-white !text-navy">{{ l[1] }}</a>
                    }
                  </div>
                </details>
              }
            }
          </nav>
        </aside>
      }
      <div class="min-h-0 min-w-0 flex-1 overflow-y-auto" [class.wide]="role() && inApp()"><router-outlet /></div>
    </div>
    <footer class="shrink-0 p-2 text-center text-xs tracking-widest text-slate-500">POS SYSTEM BY SITUDIO</footer>
    </div>`,
})
export class App {
  private router = inject(Router);
  private auth = inject(Auth);
  private http = inject(HttpClient);
  alerts = signal<{ level: string; text: string; link: string }[]>([]);
  showAlerts = signal(false);
  pending = pending;
  role = signal('');
  inApp = signal(false);
  navigating = signal(true);
  open = signal(saved());
  groups: Group[] = [
    { title: '1. Dashboard', links: [['/owner/dashboard', 'Dashboard']] },
    { title: '2. POS & Kasir', links: [['/kasir/dashboard', 'Meja & pesanan aktif'], ['/kasir/pos', 'Pesanan baru (POS)'], ['/kasir/riwayat', 'Riwayat & refund'], ['/kasir/shift', 'Shift & kas'], ['/kasir/piutang', 'Piutang pelanggan']] },
    { title: '3. Master Data', links: [['/owner/manage', 'Menu, meja & kasir'], ['/owner/prices', 'Daftar harga']] },
    { title: '4. Inventory', links: [['/owner/stock', 'Stok menu'], ['/owner/ingredients', 'Bahan & resep'], ['/owner/reorder', 'Stok maks & pesan ulang'], ['/owner/serials', 'Nomor seri'], ['/owner/batches', 'Batch & kedaluwarsa'], ['/owner/opname', 'Opname & transfer']] },
    { title: '5. Pembelian', links: [['/kasir/permintaan', 'Permintaan pembelian'], ['/owner/quotes', 'Penawaran supplier'], ['/owner/purchasing', 'PO, retur & hutang']] },
    { title: '6. Keuangan & Akuntansi', links: [['/owner/finance', 'Keuangan'], ['/owner/books', 'Akuntansi'], ['/owner/closing', 'Tutup periode & bank']] },
    { title: '7. CRM & Marketing', links: [['/owner/customers', 'Pelanggan'], ['/owner/promos', 'Promo & voucher'], ['/owner/loyalty', 'Tier & reward'], ['/owner/campaigns', 'Analitik kampanye']] },
    { title: '8. SDM', links: [['/kasir/absensi', 'Absensi'], ['/kasir/sdm', 'Cuti & slip gaji'], ['/owner/hr', 'Karyawan & kinerja'], ['/owner/schedule', 'Jadwal shift'], ['/owner/payroll', 'Penggajian']] },
    { title: '9. Cabang & Gudang', links: [['/owner/cafes', 'Cafe saya'], ['/owner/warehouses', 'Gudang'], ['/owner/stock-all', 'Stok gabungan']] },
    { title: '10. Online Order', links: [['/kasir/dapur', 'Layar dapur']] },
    { title: '11. Analitik', links: [['/owner/insights', 'Analitik bisnis'], ['/owner/reports', 'Laporan penjualan'], ['/owner/export', 'Ekspor Excel'], ['/owner/scheduled', 'Laporan terjadwal']] },
    { title: '12. Sistem', links: [['/owner/sistem', 'Pusat sistem'], ['/owner/settings', 'Pengaturan toko'], ['/owner/subscription', 'Langganan'], ['/owner/audit', 'Audit & login'], ['/owner/integrations', 'Integrasi & backup'], ['/owner/devices', 'Perangkat'], ['/owner/monitor', 'Monitoring']] },
  ];
  url = signal('');
  isOpen = (g: Group) => g.links.some((l) => this.url().startsWith(l[0]));

  constructor() {
    onAuthStateChanged(this.auth, async (user) => {
      this.role.set(user ? ((await user.getIdTokenResult()).claims['role'] as string) : '');
      this.refreshAlerts();
    });
    setInterval(() => this.refreshAlerts(), 60_000);
    this.router.events.subscribe((e) => {
      if (e instanceof NavigationStart) this.navigating.set(true);
      if (e instanceof NavigationEnd || e instanceof NavigationCancel || e instanceof NavigationError) {
        this.navigating.set(false);
        this.inApp.set(!/^\/(login|order)/.test(this.router.url));
        this.url.set(this.router.url);
      }
    });
  }

  refreshAlerts() {
    if (this.role() !== 'owner' && this.role() !== 'kasir') { this.alerts.set([]); return; }
    this.http.get<{ level: string; text: string; link: string }[]>('/api/pos/alerts').subscribe({ next: (a) => this.alerts.set(a), error: () => undefined });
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
