package middleware

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/firebase"
	"kasirin-backend/internal/models"
)

func abort(c *gin.Context, code int, msg string) { c.AbortWithStatusJSON(code, gin.H{"error": msg}) }

func User(c *gin.Context) models.User { return c.MustGet("user").(models.User) }

func Auth(fb *firebase.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			abort(c, http.StatusUnauthorized, "token tidak ada")
			return
		}
		tok, err := fb.Auth.VerifyIDTokenAndCheckRevoked(c, raw)
		if err != nil {
			abort(c, http.StatusUnauthorized, "token tidak valid")
			return
		}
		snap, err := fb.Store.Collection(models.ColUsers).Doc(tok.UID).Get(c)
		var u models.User
		if err != nil || snap.DataTo(&u) != nil || !u.Active {
			abort(c, http.StatusForbidden, "akun tidak aktif")
			return
		}
		if claim, _ := tok.Claims["cafe_id"].(string); claim != u.CafeID {
			abort(c, http.StatusUnauthorized, "cabang berubah, silakan login ulang")
			return
		}
		if id := c.GetHeader("X-Device-Id"); id != "" && u.Role != models.RoleSuperadmin && deviceBlocked(c, fb, u.UID, id) {
			abort(c, http.StatusUnauthorized, "perangkat ini diblokir oleh owner")
			return
		}
		c.Set("user", u)
		c.Next()
	}
}

func Roles(roles ...models.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !slices.Contains(roles, User(c).Role) {
			abort(c, http.StatusForbidden, "akses ditolak")
			return
		}
		c.Next()
	}
}

func SubscriptionGuard(fb *firebase.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := User(c).CafeID
		if id == "" {
			abort(c, http.StatusForbidden, "akun tidak terikat kafe")
			return
		}
		ref := fb.Store.Collection(models.ColCafes).Doc(id)
		snap, err := ref.Get(c)
		var cafe models.Cafe
		if err != nil || snap.DataTo(&cafe) != nil {
			abort(c, http.StatusForbidden, "data kafe tidak bisa dibaca")
			return
		}
		if !cafe.HasAccess(time.Now()) {
			if cafe.Status == models.CafeActive { // tandai kedaluwarsa
				_, _ = ref.Update(c, []firestore.Update{{Path: "status", Value: models.CafeExpired}})
			}
			abort(c, http.StatusPaymentRequired, "langganan tidak aktif")
			return
		}
		c.Set("cafe", cafe)
		c.Next()
	}
}

// PasswordChanged menahan superadmin yang masih memakai password bawaan.
func PasswordChanged(fb *firebase.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		snap, err := fb.Store.Collection(models.ColSettings).Doc(models.DocCredentials).Get(c)
		var cred models.SuperadminCredentials
		if err != nil || snap.DataTo(&cred) != nil || cred.MustChangePassword {
			abort(c, http.StatusForbidden, "ganti password superadmin terlebih dahulu")
			return
		}
		c.Next()
	}
}

// RateLimit sederhana per IP (memori, untuk satu instance server).
func RateLimit(max int, window time.Duration) gin.HandlerFunc {
	var mu sync.Mutex
	hits := map[string]int{}
	reset := time.Now().Add(window)
	return func(c *gin.Context) {
		mu.Lock()
		if time.Now().After(reset) {
			clear(hits)
			reset = time.Now().Add(window)
		}
		hits[c.ClientIP()]++
		over := hits[c.ClientIP()] > max
		mu.Unlock()
		if over {
			abort(c, http.StatusTooManyRequests, "terlalu banyak percobaan")
			return
		}
		c.Next()
	}
}
