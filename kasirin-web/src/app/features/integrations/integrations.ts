import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, inject, signal } from '@angular/core';

interface Key { id: string; name: string; scopes: string[]; created_at: string }
interface Hook { id: string; url: string; events: string[]; last_status: string; last_at: string }

@Component({
  template: `
    <main class="space-y-4 p-4">
      <h1>Integrasi dan backup</h1>
      <p role="status">{{ message() }}</p>
      @if (secret()) { <p class="card break-all border-2 !border-accent p-3 text-sm"><b>Simpan sekarang, tidak akan ditampilkan lagi:</b><br />{{ secret() }}</p> }

      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Kunci API (hanya baca)</h2>
        <p class="text-sm text-slate-500">Kirim header <code>X-API-Key</code> ke <code>/api/v1/menus</code> atau <code>/api/v1/orders</code>. Data pelanggan tidak ikut terkirim.</p>
        <div class="flex flex-wrap gap-2">
          <input #name class="grow" placeholder="Nama kunci, mis. Aplikasi laporan" />
          <label><input #menus type="checkbox" checked /> menu</label><label><input #orders type="checkbox" /> pesanan</label>
          <button class="bg-emerald-700 px-4 py-2 text-white" (click)="createKey(name.value, menus.checked, orders.checked)">Buat kunci</button>
        </div>
        @for (k of keys(); track k.id) {
          <p class="flex justify-between border-b py-1"><span>{{ k.name }} · {{ k.scopes.join(', ') }}</span><button class="text-red-600" (click)="remove('apikeys', k.id)">Cabut</button></p>
        }
      </div>

      <div class="card space-y-2 p-4">
        <h2 class="!mt-0 font-bold">Webhook</h2>
        <p class="text-sm text-slate-500">Dikirim saat pesanan lunas atau di-refund. Verifikasi header <code>X-Kasirin-Signature</code> (HMAC-SHA256 dari isi dengan rahasia webhook).</p>
        <div class="flex flex-wrap gap-2">
          <input #url class="grow" placeholder="https://contoh.com/hook" />
          <label><input #paid type="checkbox" checked /> lunas</label><label><input #refund type="checkbox" /> refund</label>
          <button class="bg-emerald-700 px-4 py-2 text-white" (click)="createHook(url.value, paid.checked, refund.checked)">Tambah</button>
        </div>
        @for (w of hooks(); track w.id) {
          <p class="flex justify-between gap-2 border-b py-1"><span class="break-all">{{ w.url }} · {{ w.events.join(', ') }} · terakhir: {{ w.last_status || '-' }}</span><button class="text-red-600" (click)="remove('webhooks', w.id)">Hapus</button></p>
        }
      </div>

      <div class="card p-4">
        <h2 class="!mt-0 font-bold">Backup data cafe</h2>
        <p class="text-sm text-slate-500">Unduh menu, meja, pesanan, bahan, pembelian, pelanggan, promo, keuangan, dan jurnal sebagai satu file JSON. Pemulihan hanya mengembalikan <b>data induk</b> (menu, meja, bahan, resep, supplier, promo) dan menimpa data yang berID sama. Riwayat transaksi, keuangan, dan pelanggan tidak ikut dipulihkan.</p>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <button class="border px-4 py-2" (click)="backup()">Unduh backup</button>
          <input #file type="file" accept="application/json" aria-label="File backup" />
          <button class="border px-4 py-2 text-red-600" (click)="restore(file)">Pulihkan dari file</button>
        </div>
      </div>
    </main>`,
})
export class Integrations implements OnInit {
  private http = inject(HttpClient);
  keys = signal<Key[]>([]);
  hooks = signal<Hook[]>([]);
  secret = signal('');
  message = signal('');

  ngOnInit() { this.load(); }

  private onError = (e: HttpErrorResponse) => this.message.set(e.error?.error ?? 'Gagal. Coba lagi.');

  private load() {
    this.http.get<{ keys: Key[]; webhooks: Hook[] }>('/api/owner/integrations').subscribe({
      next: (d) => { this.keys.set(d.keys); this.hooks.set(d.webhooks); }, error: this.onError,
    });
  }

  createKey(name: string, menus: boolean, orders: boolean) {
    const scopes = [menus ? 'menus' : '', orders ? 'orders' : ''].filter(Boolean);
    this.http.post<{ key: string }>('/api/owner/apikeys', { name, scopes }).subscribe({
      next: (r) => { this.secret.set(r.key); this.load(); }, error: this.onError,
    });
  }

  createHook(url: string, paid: boolean, refund: boolean) {
    const events = [paid ? 'order.paid' : '', refund ? 'order.refunded' : ''].filter(Boolean);
    this.http.post<{ secret: string }>('/api/owner/webhooks', { url, events }).subscribe({
      next: (r) => { this.secret.set('Rahasia webhook: ' + r.secret); this.load(); }, error: this.onError,
    });
  }

  remove(kind: string, id: string) {
    if (window.confirm('Hapus? Aplikasi yang memakainya akan berhenti bekerja.')) {
      this.http.delete(`/api/owner/${kind}/${id}`).subscribe({ next: () => this.load(), error: this.onError });
    }
  }

  async restore(input: HTMLInputElement) {
    const file = input.files?.[0];
    if (!file || !window.confirm('Pulihkan data induk dari file ini? Data dengan ID yang sama akan ditimpa.')) return;
    try {
      const body = JSON.parse(await file.text());
      this.http.post<{ restored: number }>('/api/owner/restore', body).subscribe({
        next: (r) => { this.message.set(`${r.restored} data dipulihkan.`); input.value = ''; }, error: this.onError,
      });
    } catch {
      this.message.set('File bukan JSON backup yang valid.');
    }
  }

  backup() {
    this.http.get('/api/owner/backup', { responseType: 'blob' }).subscribe({
      next: (blob) => {
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `backup-kasirin-${new Date().toLocaleDateString('en-CA')}.json`;
        a.click();
        URL.revokeObjectURL(a.href);
      },
      error: this.onError,
    });
  }
}
