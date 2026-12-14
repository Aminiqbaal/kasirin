import { Component, inject, signal } from '@angular/core';
import { NavigationEnd, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { filter } from 'rxjs';

@Component({
  selector: 'app-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive],
  template: `
    <div class="h-1 bg-gradient-to-r from-royal via-teal-brand to-accent"></div>
    <header class="flex items-center gap-2 bg-white px-4 py-2 shadow-sm">
      <img src="/logo-icon.png" alt="" class="size-9" />
      <span class="text-xl font-extrabold text-[#17233f]">ka<span class="text-emerald-700">SI</span>rin</span>
    </header>
    <div class="md:flex">
      @if (ownerArea()) {
        <aside class="shrink-0 border-b bg-white p-3 md:min-h-screen md:w-60 md:border-r md:border-b-0">
          <nav aria-label="Menu Owner" class="flex flex-wrap gap-2 md:sticky md:top-3 md:flex-col md:gap-1">
            @for (l of links; track l[0]) {
              <a class="rounded-xl px-4 py-2 font-semibold hover:bg-emerald-100" [routerLink]="l[0]"
                routerLinkActive="bg-emerald-700 !text-white">{{ l[1] }}</a>
            }
          </nav>
        </aside>
      }
      <div class="min-w-0 flex-1"><router-outlet /></div>
    </div>
    <footer class="p-4 text-center text-xs tracking-widest text-slate-500">POS SYSTEM BY SITUDIO</footer>`,
})
export class App {
  private router = inject(Router);
  ownerArea = signal(false);
  links = [
    ['/owner/dashboard', 'Dashboard'], ['/owner/subscription', 'Langganan'], ['/owner/stock', 'Stok'],
    ['/owner/finance', 'Keuangan'], ['/owner/customers', 'Pelanggan'], ['/owner/settings', 'Pengaturan'],
    ['/owner/reports', 'Laporan'], ['/kasir/dashboard', 'Buka kasir'],
  ];

  constructor() {
    this.router.events.pipe(filter((e) => e instanceof NavigationEnd))
      .subscribe(() => this.ownerArea.set(this.router.url.startsWith('/owner')));
  }
}
