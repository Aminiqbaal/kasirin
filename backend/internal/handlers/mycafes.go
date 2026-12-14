package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const maxCafes = 20

// AddMyCafe: cafe baru milik owner belum aktif sampai langganannya dibayar dan disetujui.
func (h H) AddMyCafe(c *gin.Context) {
	var in struct {
		Name string `json:"cafe_name" binding:"required,max=60"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "nama cafe wajib diisi")
		return
	}
	u := middleware.User(c)
	owned, err := h.ownedCafes(c, u.UID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat cafe")
		return
	}
	if len(owned) >= maxCafes {
		fail(c, http.StatusConflict, "batas jumlah cafe tercapai")
		return
	}
	ref := h.FB.Store.Collection(models.ColCafes).NewDoc()
	now := time.Now()
	_, err = ref.Create(c, models.Cafe{ID: ref.ID, Name: in.Name, OwnerUID: u.UID, Status: models.CafeExpired,
		SubscriptionStart: now, SubscriptionEndDate: now, CreatedAt: now})
	done(c, err)
}
