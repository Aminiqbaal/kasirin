package handlers

import (
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const jpegPrefix = "data:image/jpeg;base64,"

// validImage hanya menerima kosong atau data URL JPEG dengan ukuran terbatas.
func validImage(s string, max int) bool {
	if s == "" {
		return true
	}
	raw, ok := strings.CutPrefix(s, jpegPrefix)
	if !ok || len(s) > max {
		return false
	}
	_, err := base64.StdEncoding.DecodeString(raw)
	return err == nil
}

func (h H) ownedCafes(c *gin.Context, uid string) ([]models.Cafe, error) {
	docs, err := h.FB.Store.Collection(models.ColCafes).Where("owner_uid", "==", uid).Documents(c).GetAll()
	return decode[models.Cafe](docs), err
}

func (h H) Branches(c *gin.Context) {
	u := middleware.User(c)
	cafes, err := h.ownedCafes(c, u.UID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat cabang")
		return
	}
	list := []gin.H{}
	for _, x := range cafes {
		list = append(list, gin.H{"id": x.ID, "name": x.Name,
			"active": x.HasAccess(time.Now()), "until": x.SubscriptionEndDate})
	}
	c.JSON(http.StatusOK, gin.H{"current": u.CafeID, "branches": list})
}

// SwitchBranch memindahkan owner ke cafe lain miliknya (claims dan dokumen users).
func (h H) SwitchBranch(c *gin.Context) {
	var in struct {
		CafeID string `json:"cafe_id" binding:"required,alphanum"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "cabang tidak valid")
		return
	}
	u := middleware.User(c)
	snap, err := h.FB.Store.Collection(models.ColCafes).Doc(in.CafeID).Get(c)
	var cafe models.Cafe
	if err != nil || snap.DataTo(&cafe) != nil || cafe.OwnerUID != u.UID {
		fail(c, http.StatusForbidden, "bukan cabang Anda")
		return
	}
	err = h.FB.Auth.SetCustomUserClaims(c, u.UID, map[string]interface{}{"role": string(models.RoleOwner), "cafe_id": cafe.ID})
	if err == nil {
		_, err = h.FB.Store.Collection(models.ColUsers).Doc(u.UID).Update(c, []firestore.Update{{Path: "cafe_id", Value: cafe.ID}})
	}
	done(c, err)
}

// CreateBranch: superadmin menambah cabang (kafe + langganan sendiri) untuk owner yang sudah ada.
func (h H) CreateBranch(c *gin.Context) {
	var in struct {
		OwnerUID string `json:"owner_uid" binding:"required"`
		Name     string `json:"cafe_name" binding:"required,max=60"`
		PlanID   string `json:"plan_id" binding:"required"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "data cabang belum lengkap")
		return
	}
	owned, err := h.ownedCafes(c, in.OwnerUID)
	settings, serr := h.paymentSettings(c)
	if err != nil || serr != nil || len(owned) == 0 {
		fail(c, http.StatusBadRequest, "owner tidak ditemukan")
		return
	}
	for _, p := range settings.Plans {
		if p.ID != in.PlanID {
			continue
		}
		ref := h.FB.Store.Collection(models.ColCafes).NewDoc()
		now := time.Now()
		_, err := ref.Create(c, models.Cafe{ID: ref.ID, Name: in.Name, OwnerUID: in.OwnerUID, Status: models.CafeActive,
			PlanID: p.ID, SubscriptionStart: now, SubscriptionEndDate: now.AddDate(0, p.DurationMonths, 0), CreatedAt: now})
		done(c, err)
		return
	}
	fail(c, http.StatusBadRequest, "paket tidak dikenal")
}

func (h H) SaveLogo(c *gin.Context) {
	var in struct {
		Logo string `json:"logo_url"`
	}
	if c.ShouldBindJSON(&in) != nil || !validImage(in.Logo, 200_000) {
		fail(c, http.StatusBadRequest, "gambar logo tidak valid atau terlalu besar")
		return
	}
	_, err := h.FB.Store.Collection(models.ColCafes).Doc(middleware.User(c).CafeID).Update(c,
		[]firestore.Update{{Path: "logo_url", Value: in.Logo}})
	done(c, err)
}
