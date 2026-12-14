import { Component } from '@angular/core';
import { RouterOutlet } from '@angular/router';

@Component({
  selector: 'app-root',
  imports: [RouterOutlet],
  template: `
    <div class="h-1 bg-gradient-to-r from-royal via-teal-brand to-accent"></div>
    <header class="flex items-center gap-2 bg-white px-4 py-2 shadow-sm">
      <img src="/logo-icon.png" alt="" class="size-9" />
      <span class="text-xl font-extrabold text-[#17233f]">ka<span class="text-emerald-700">SI</span>rin</span>
    </header>
    <router-outlet />
    <footer class="p-4 text-center text-xs tracking-widest text-slate-500">POS SYSTEM BY SITUDIO</footer>`,
})
export class App {}
