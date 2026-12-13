# kaSIrin (Tahap 1)

## Struktur proyek
```
kasirin/
├── backend/
│   ├── cmd/server, cmd/seeder
│   ├── internal/config, firebase, models      (Tahap 1)
│   └── internal/handlers, middleware, qris, pdf  (Tahap 2)
├── frontend/                    (disalin ke proyek Angular)
│   └── src/app/
│       ├── core/models                        (Tahap 1)
│       ├── core/services, core/guards         (Tahap 3)
│       ├── features/auth, features/order      (Tahap 3)
│       └── features/superadmin, owner, kasir  (Tahap 4)
├── firestore.rules, storage.rules, firebase.json
```

## Skema Firestore
| Koleksi / dokumen | Isi |
|---|---|
| superadmin_settings/payment | rekening, QRIS, daftar paket |
| superadmin_settings/credentials | hash password superadmin (hanya backend) |
| cafes/{cafeId} | profil, branding struk, rekening, status & masa langganan |
| subscriptions/{id} | riwayat dan bukti pembayaran langganan |
| users/{uid} | role, cafe_id, aktif/nonaktif |
| tables, menus, orders | data operasional, selalu memiliki cafe_id |

## 1. Prasyarat
Go terbaru, Node.js 22 atau 24 LTS (versi minor terbaru), Firebase CLI.

## 2. Firebase Console (kasirin-c35a2)
1. Authentication > Sign-in method: aktifkan Email/Password.
2. Authentication > Settings > User actions: matikan "Enable create (sign-up)".
3. Firestore Database: buat database (default), mode production.
4. Storage: aktifkan (memerlukan paket Blaze).
5. Project settings > General: tambahkan Web App, salin apiKey dan appId ke
   `frontend/src/environments/environment.ts`. Cek juga nama storage bucket.

## 3. serviceAccountKey.json
1. Project settings > Service accounts > Generate new private key.
2. Ganti nama file menjadi `serviceAccountKey.json`, letakkan di `backend/`.
3. Jangan pernah commit atau kirim file ini. Jika bocor, hapus key di Google Cloud IAM.

## 4. Backend
```bash
cd backend
cp .env.example .env
go mod tidy
go run ./cmd/seeder
go run ./cmd/server    # cek http://localhost:8080/api/health
```

## 5. Deploy security rules
```bash
firebase login
firebase deploy --only firestore:rules,storage --project kasirin-c35a2
```

## 6. Frontend
Dari folder `kasirin/`:
```bash
npx @angular/cli@22 new kasirin-web --style=css --ssr=false --routing
cd kasirin-web
npm install @angular/fire@^22 firebase@^12.18.0
npm install -D tailwindcss @tailwindcss/postcss postcss
cp -r ../frontend/. .
npx ng serve --proxy-config proxy.conf.json
```
Buka http://localhost:4200.

## Catatan keamanan
Password `123` sangat mudah ditebak. Pakai hanya untuk pengembangan lokal, atau isi
SUPERADMIN_PASSWORD yang kuat sebelum seeder pertama dijalankan.

## Menjalankan alur inti
1. Di folder Angular: `npm install qrcode && npm install -D @types/qrcode`, lalu salin ulang `frontend/.`.
2. Jalankan seeder, server, dan `ng serve`. Login superadmin, ganti password, buat Owner, catat ID kafe.
3. Di `backend/`: `go run ./cmd/demo ID_KAFE "PAYLOAD_QRIS_STATIS"` (menu, meja 01-05, QRIS).
4. Pelanggan: `http://localhost:4200/order?cafe=ID_KAFE&table=01`
5. Kasir: keluar dengan menutup sesi browser lain atau pakai jendela privat, login sebagai Owner.
