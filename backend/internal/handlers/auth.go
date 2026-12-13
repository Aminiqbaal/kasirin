package handlers

import (
	"net/http"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"kasirin-backend/internal/firebase"
	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

type H struct{ FB *firebase.Client }

func fail(c *gin.Context, code int, msg string) { c.JSON(code, gin.H{"error": msg}) }

func (h H) credentials(c *gin.Context) (cred models.SuperadminCredentials, err error) {
	snap, err := h.FB.Store.Collection(models.ColSettings).Doc(models.DocCredentials).Get(c)
	if err != nil {
		return cred, err
	}
	return cred, snap.DataTo(&cred)
}

// Login: superadmin mendapat custom token. Selain itu frontend diarahkan memakai
// signInWithEmailAndPassword, tanpa membocorkan email mana yang superadmin.
func (h H) Login(c *gin.Context) {
	var in struct {
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "email dan password wajib diisi")
		return
	}
	cred, err := h.credentials(c)
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca konfigurasi")
		return
	}
	if !strings.EqualFold(in.Email, cred.Email) ||
		bcrypt.CompareHashAndPassword([]byte(cred.PasswordHash), []byte(in.Password)) != nil {
		c.JSON(http.StatusOK, gin.H{"method": "firebase"})
		return
	}
	token, err := h.FB.Auth.CustomTokenWithClaims(c, cred.UID, map[string]interface{}{"role": "superadmin"})
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membuat token")
		return
	}
	c.JSON(http.StatusOK, gin.H{"method": "custom_token", "token": token,
		"must_change_password": cred.MustChangePassword})
}

func (h H) ChangeSuperadminPassword(c *gin.Context) {
	var in struct {
		Old string `json:"old_password" binding:"required"`
		New string `json:"new_password" binding:"required,min=8,max=72"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "password baru 8 sampai 72 karakter")
		return
	}
	cred, err := h.credentials(c)
	if err != nil || cred.UID != middleware.User(c).UID ||
		bcrypt.CompareHashAndPassword([]byte(cred.PasswordHash), []byte(in.Old)) != nil {
		fail(c, http.StatusForbidden, "password lama salah")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.New), bcrypt.DefaultCost)
	if err == nil {
		_, err = h.FB.Store.Collection(models.ColSettings).Doc(models.DocCredentials).Update(c, []firestore.Update{
			{Path: "password_hash", Value: string(hash)},
			{Path: "must_change_password", Value: false},
			{Path: "updated_at", Value: time.Now()},
		})
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal menyimpan")
		return
	}
	c.Status(http.StatusNoContent)
}
