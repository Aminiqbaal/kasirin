package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log"
	"time"

	"cloud.google.com/go/firestore"
	"firebase.google.com/go/v4/auth"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"kasirin-backend/internal/config"
	"kasirin-backend/internal/firebase"
	"kasirin-backend/internal/models"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cfg := config.Load()

	fb, err := firebase.New(ctx, cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer fb.Close()

	uid := ensureAuthUser(ctx, fb.Auth, cfg.SuperadminEmail)

	if err := fb.Auth.SetCustomUserClaims(ctx, uid, map[string]interface{}{"role": string(models.RoleSuperadmin)}); err != nil {
		log.Fatalf("set claims: %v", err)
	}
	if err := fb.Auth.RevokeRefreshTokens(ctx, uid); err != nil {
		log.Fatalf("revoke token: %v", err)
	}

	_, err = fb.Store.Collection(models.ColUsers).Doc(uid).Set(ctx, map[string]interface{}{
		"uid": uid, "email": cfg.SuperadminEmail, "name": "Super Admin",
		"role": string(models.RoleSuperadmin), "cafe_id": "", "active": true,
		"created_at": firestore.ServerTimestamp,
	}, firestore.MergeAll)
	if err != nil {
		log.Fatalf("tulis users: %v", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.SuperadminPassword), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("hash password: %v", err)
	}
	settings := fb.Store.Collection(models.ColSettings)

	// Create tidak menimpa dokumen lama, jadi password yang sudah diganti tetap aman.
	createOnce(ctx, settings.Doc(models.DocCredentials), models.SuperadminCredentials{
		UID: uid, Email: cfg.SuperadminEmail, PasswordHash: string(hash),
		MustChangePassword: true, UpdatedAt: time.Now(),
	})
	createOnce(ctx, settings.Doc(models.DocPayment), models.PaymentSettings{
		Plans: []models.Plan{ // contoh harga, ubah dari dashboard
			{ID: "monthly", Name: "Paket Bulanan", Price: 99000, DurationMonths: 1},
			{ID: "yearly", Name: "Paket Tahunan", Price: 990000, DurationMonths: 12},
		},
	})

	log.Printf("Superadmin siap: %s (uid %s)", cfg.SuperadminEmail, uid)
	if len(cfg.SuperadminPassword) < 8 {
		log.Print("PERINGATAN: password superadmin lemah. Ganti sebelum aplikasi online.")
	}
}

// ensureAuthUser selalu memasang password acak di Firebase Auth, sehingga login
// superadmin hanya bisa lewat backend (verifikasi bcrypt lalu Custom Token).
func ensureAuthUser(ctx context.Context, client *auth.Client, email string) string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		log.Fatalf("random: %v", err)
	}
	password := base64.RawURLEncoding.EncodeToString(buf)

	user, err := client.GetUserByEmail(ctx, email)
	switch {
	case auth.IsUserNotFound(err):
		user, err = client.CreateUser(ctx, (&auth.UserToCreate{}).
			Email(email).Password(password).DisplayName("Super Admin").EmailVerified(true))
	case err == nil:
		user, err = client.UpdateUser(ctx, user.UID, (&auth.UserToUpdate{}).
			Password(password).Disabled(false))
	}
	if err != nil {
		log.Fatalf("akun auth: %v", err)
	}
	return user.UID
}

func createOnce(ctx context.Context, ref *firestore.DocumentRef, data interface{}) {
	_, err := ref.Create(ctx, data)
	switch {
	case status.Code(err) == codes.AlreadyExists:
		log.Printf("%s sudah ada, dilewati", ref.ID)
	case err != nil:
		log.Fatalf("buat %s: %v", ref.ID, err)
	}
}
