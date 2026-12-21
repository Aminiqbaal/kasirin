package handlers

import (
	"strconv"
	"context"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"firebase.google.com/go/v4/auth"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

type account struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
}

// createAccount membuat user Auth beserta claims; dihapus lagi bila claims gagal.
func (h H) createAccount(ctx context.Context, a account, name string, role models.Role, cafeID string) (string, error) {
	u, err := h.FB.Auth.CreateUser(ctx, (&auth.UserToCreate{}).Email(a.Email).Password(a.Password).DisplayName(name))
	if err != nil {
		return "", err
	}
	claims := map[string]interface{}{"role": string(role), "cafe_id": cafeID}
	if err := h.FB.Auth.SetCustomUserClaims(ctx, u.UID, claims); err != nil {
		_ = h.FB.Auth.DeleteUser(ctx, u.UID)
		return "", err
	}
	return u.UID, nil
}

func (h H) CreateOwner(c *gin.Context) {
	var in struct {
		account
		OwnerName string `json:"owner_name" binding:"required"`
		CafeName  string `json:"cafe_name" binding:"required"`
		PlanID    string `json:"plan_id" binding:"required"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "data belum lengkap (password minimal 6 karakter)")
		return
	}
	var settings models.PaymentSettings
	snap, err := h.FB.Store.Collection(models.ColSettings).Doc(models.DocPayment).Get(c)
	if err != nil || snap.DataTo(&settings) != nil {
		fail(c, http.StatusInternalServerError, "paket belum tersedia")
		return
	}
	var plan *models.Plan
	for i := range settings.Plans {
		if settings.Plans[i].ID == in.PlanID {
			plan = &settings.Plans[i]
		}
	}
	if plan == nil {
		fail(c, http.StatusBadRequest, "paket tidak dikenal")
		return
	}

	cafeRef := h.FB.Store.Collection(models.ColCafes).NewDoc()
	uid, err := h.createAccount(c, in.account, in.OwnerName, models.RoleOwner, cafeRef.ID)
	if err != nil {
		fail(c, http.StatusConflict, "gagal membuat akun: "+err.Error())
		return
	}
	now := time.Now()
	cafe := models.Cafe{
		ID: cafeRef.ID, Name: in.CafeName, OwnerUID: uid, Status: models.CafeActive, PlanID: plan.ID,
		SubscriptionStart: now, SubscriptionEndDate: now.AddDate(0, plan.DurationMonths, 0), CreatedAt: now,
	}
	user := models.User{UID: uid, Email: in.Email, Name: in.OwnerName, Role: models.RoleOwner,
		CafeID: cafe.ID, Active: true, CreatedAt: now}

	err = h.FB.Store.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		if err := tx.Create(cafeRef, cafe); err != nil {
			return err
		}
		return tx.Create(h.FB.Store.Collection(models.ColUsers).Doc(uid), user)
	})
	if err != nil {
		_ = h.FB.Auth.DeleteUser(c, uid)
		fail(c, http.StatusInternalServerError, "gagal menyimpan kafe")
		return
	}
	c.JSON(http.StatusCreated, cafe)
}

func (h H) CreateKasir(c *gin.Context) {
	var in struct {
		account
		Name string `json:"name" binding:"required"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "data belum lengkap (password minimal 6 karakter)")
		return
	}
	cafeID := middleware.User(c).CafeID
	if min := h.minPassword(c, cafeID); len(in.Password) < min {
		fail(c, http.StatusBadRequest, "password minimal "+strconv.Itoa(min)+" karakter")
		return
	}
	uid, err := h.createAccount(c, in.account, in.Name, models.RoleKasir, cafeID)
	if err != nil {
		fail(c, http.StatusConflict, "gagal membuat akun: "+err.Error())
		return
	}
	user := models.User{UID: uid, Email: in.Email, Name: in.Name, Role: models.RoleKasir,
		CafeID: cafeID, Active: true, CreatedAt: time.Now()}
	if _, err := h.FB.Store.Collection(models.ColUsers).Doc(uid).Create(c, user); err != nil {
		_ = h.FB.Auth.DeleteUser(c, uid)
		fail(c, http.StatusInternalServerError, "gagal menyimpan kasir")
		return
	}
	c.JSON(http.StatusCreated, user)
}

// ownKasir memastikan target adalah kasir di kafe milik owner yang login.
func (h H) ownKasir(c *gin.Context) (*firestore.DocumentRef, bool) {
	ref := h.FB.Store.Collection(models.ColUsers).Doc(c.Param("uid"))
	snap, err := ref.Get(c)
	var u models.User
	if err != nil || snap.DataTo(&u) != nil || u.Role != models.RoleKasir || u.CafeID != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "kasir tidak ditemukan")
		return nil, false
	}
	return ref, true
}

func (h H) UpdateKasir(c *gin.Context) {
	var in struct {
		Name     string `json:"name" binding:"required"`
		Password string `json:"password" binding:"omitempty,min=6"`
		Active   *bool  `json:"active" binding:"required"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "nama dan status wajib diisi")
		return
	}
	ref, ok := h.ownKasir(c)
	if !ok {
		return
	}
	if min := h.minPassword(c, middleware.User(c).CafeID); in.Password != "" && len(in.Password) < min {
		fail(c, http.StatusBadRequest, "password minimal "+strconv.Itoa(min)+" karakter")
		return
	}
	change := (&auth.UserToUpdate{}).DisplayName(in.Name).Disabled(!*in.Active)
	if in.Password != "" {
		change = change.Password(in.Password)
	}
	_, err := h.FB.Auth.UpdateUser(c, ref.ID, change)
	if err == nil {
		_, err = ref.Update(c, []firestore.Update{{Path: "name", Value: in.Name}, {Path: "active", Value: *in.Active}})
	}
	if err == nil && (!*in.Active || in.Password != "") {
		err = h.FB.Auth.RevokeRefreshTokens(c, ref.ID)
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memperbarui kasir")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h H) DeleteKasir(c *gin.Context) {
	ref, ok := h.ownKasir(c)
	if !ok {
		return
	}
	err := h.FB.Auth.DeleteUser(c, ref.ID)
	if err == nil {
		_, err = ref.Delete(c)
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal menghapus kasir")
		return
	}
	c.Status(http.StatusNoContent)
}
