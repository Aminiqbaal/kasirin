import { Component } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Outlets } from '../branches/outlets';

@Component({
  imports: [RouterLink, Outlets],
  template: `<main class="p-8 text-center"><h1 class="text-2xl font-bold">Akses terkunci</h1>
    <p>Langganan kafe tidak aktif. Hubungi Owner, atau pindah ke outlet lain di bawah.</p><app-outlets /><a class="underline" routerLink="/login">Kembali ke login</a></main>`,
})
export class Locked {}
