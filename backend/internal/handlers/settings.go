package handlers

import (
	"net/http"
	"slices"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

// denied: hak yang dicabut owner dari seorang kasir. Kosong berarti semua boleh.
func denied(c *gin.Context, permission string) bool {
	u := middleware.User(c)
	return u.Role == models.RoleKasir && slices.Contains(u.Denied, permission)
}

func (h H) SaveSettings(c *gin.Context) {
	var in struct {
		Online          bool `json:"online_enabled"`
		KitchenDisabled bool `json:"kitchen_disabled"`
		Width           int  `json:"receipt_width" binding:"oneof=58 80"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pengaturan tidak valid")
		return
	}
	_, err := h.FB.Store.Collection(models.ColCafes).Doc(middleware.User(c).CafeID).Update(c, []firestore.Update{
		{Path: "online_enabled", Value: in.Online},
		{Path: "kitchen_disabled", Value: in.KitchenDisabled},
		{Path: "receipt_width", Value: in.Width},
	})
	done(c, err)
}

func (h H) SaveAccess(c *gin.Context) {
	var in struct {
		Denied []string `json:"denied" binding:"max=5,dive,oneof=diskon keuangan pindah batal harga"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "hak akses tidak valid")
		return
	}
	if ref, ok := h.ownKasir(c); ok {
		_, err := ref.Update(c, []firestore.Update{{Path: "denied", Value: in.Denied}})
		done(c, err)
	}
}

func (h H) SaveWifi(c *gin.Context) {
	var in struct {
		SSID     string `json:"wifi_ssid" binding:"max=40"`
		Password string `json:"wifi_password" binding:"max=64"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "data WiFi tidak valid")
		return
	}
	_, err := h.FB.Store.Collection(models.ColCafes).Doc(middleware.User(c).CafeID).Update(c, []firestore.Update{
		{Path: "wifi_ssid", Value: in.SSID}, {Path: "wifi_password", Value: in.Password},
	})
	done(c, err)
}
