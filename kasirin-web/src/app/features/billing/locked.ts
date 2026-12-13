import { Component } from '@angular/core';
import { RouterLink } from '@angular/router';

@Component({
  imports: [RouterLink],
  template: `<main class="p-8 text-center"><h1 class="text-2xl font-bold">Akses terkunci</h1>
    <p>Langganan kafe tidak aktif. Hubungi Owner.</p><a class="underline" routerLink="/login">Kembali ke login</a></main>`,
})
export class Locked {}
