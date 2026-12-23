package handlers

import (
	"time"
	"net/http"
	"slices"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

// MyOutlets: outlet yang boleh dipilih kasir (daftar yang ditetapkan owner, ditambah outlet saat ini).
func (h H) MyOutlets(c *gin.Context) {
	u := middleware.User(c)
	ids := slices.Compact(append([]string{u.CafeID}, u.CafeIDs...))
	out := []gin.H{}
	for _, id := range ids {
		if snap, err := h.FB.Store.Collection(models.ColCafes).Doc(id).Get(c); err == nil {
			var cafe models.Cafe
			if snap.DataTo(&cafe) == nil {
				out = append(out, gin.H{"id": id, "name": cafe.Name, "active": cafe.HasAccess(time.Now())})
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"current": u.CafeID, "outlets": out})
}

// SwitchOutlet memindahkan kasir ke outlet lain yang diizinkan. Shift yang masih terbuka harus ditutup dulu,
// karena kas shift terikat pada outlet tempat shift dibuka.
func (h H) SwitchOutlet(c *gin.Context) {
	var in struct {
		CafeID string `json:"cafe_id" binding:"required,alphanum"`
	}
	u := middleware.User(c)
	if c.ShouldBindJSON(&in) != nil || !(in.CafeID == u.CafeID || slices.Contains(u.CafeIDs, in.CafeID)) {
		fail(c, http.StatusForbidden, "outlet itu tidak ditugaskan kepada Anda")
		return
	}
	open, err := h.FB.Store.Collection(colShifts).Where("user_uid", "==", u.UID).Where("status", "==", "open").Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memeriksa shift")
		return
	}
	if len(open) > 0 {
		fail(c, http.StatusConflict, "tutup shift di outlet ini dulu sebelum pindah")
		return
	}
	err = h.FB.Auth.SetCustomUserClaims(c, u.UID, map[string]interface{}{"role": string(models.RoleKasir), "cafe_id": in.CafeID})
	if err == nil {
		_, err = h.FB.Store.Collection(models.ColUsers).Doc(u.UID).Update(c, []firestore.Update{{Path: "cafe_id", Value: in.CafeID}})
	}
	done(c, err)
}

// AssignOutlets: owner menetapkan outlet mana saja (miliknya sendiri) yang boleh dipilih seorang kasir.
func (h H) AssignOutlets(c *gin.Context) {
	var in struct {
		CafeIDs []string `json:"cafe_ids" binding:"max=20,dive,alphanum"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "daftar outlet tidak valid")
		return
	}
	ref, ok := h.ownKasir(c)
	if !ok {
		return
	}
	u := middleware.User(c)
	owned, err := h.ownedCafes(c, u.UID)
	mine := map[string]bool{}
	for _, x := range owned {
		mine[x.ID] = true
	}
	list := []string{}
	for _, id := range in.CafeIDs {
		if err != nil || !mine[id] {
			fail(c, http.StatusForbidden, "outlet bukan milik Anda")
			return
		}
		if id != u.CafeID && !slices.Contains(list, id) {
			list = append(list, id)
		}
	}
	_, err = ref.Update(c, []firestore.Update{{Path: "cafe_ids", Value: list}})
	done(c, err)
}
