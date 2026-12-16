package handlers

import (
	"context"
	"errors"
	"net/http"
	"sort"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const (
	colLoyalty = "loyalty_settings"
	colRewards = "rewards"
)

type tier struct {
	Name       string `firestore:"name" json:"name" binding:"required,max=20"`
	MinSpent   int64  `firestore:"min_spent" json:"min_spent" binding:"min=0"`
	Multiplier int64  `firestore:"multiplier" json:"multiplier" binding:"min=100,max=300"` // 100 = poin normal
}

var defaultTiers = []tier{{"Bronze", 0, 100}, {"Silver", 1_000_000, 125}, {"Gold", 5_000_000, 150}}

// tierFor memilih tingkat tertinggi yang total belanjanya sudah terpenuhi.
func tierFor(tiers []tier, spent int64) tier {
	best := tiers[0]
	for _, t := range tiers {
		if spent >= t.MinSpent && t.MinSpent >= best.MinSpent {
			best = t
		}
	}
	return best
}

func tiersFrom(snap *firestore.DocumentSnapshot, err error) []tier {
	var s struct {
		Tiers []tier `firestore:"tiers"`
	}
	if err != nil || snap.DataTo(&s) != nil || len(s.Tiers) == 0 {
		return defaultTiers
	}
	return s.Tiers
}

func (h H) tiersTx(tx *firestore.Transaction, cafeID string) []tier {
	return tiersFrom(tx.Get(h.FB.Store.Collection(colLoyalty).Doc(cafeID)))
}

func (h H) tiers(ctx context.Context, cafeID string) []tier {
	return tiersFrom(h.FB.Store.Collection(colLoyalty).Doc(cafeID).Get(ctx))
}

// pointsOf: poin yang didapat sebuah pesanan (pesanan lama belum menyimpannya).
func pointsOf(o models.Order) int64 {
	if o.Points > 0 {
		return o.Points
	}
	return o.Total / spendPerPt
}

type reward struct {
	ID     string `firestore:"id" json:"id"`
	CafeID string `firestore:"cafe_id" json:"-"`
	Name   string `firestore:"name" json:"name" binding:"required,max=40"`
	Points int64  `firestore:"points" json:"points" binding:"min=1"`
	Type   string `firestore:"type" json:"type" binding:"oneof=amount menu"`
	Amount int64  `firestore:"amount" json:"amount" binding:"min=0"`
	MenuID string `firestore:"menu_id" json:"menu_id"`
	Active bool   `firestore:"active" json:"active"`
}

// rewardValue: nilai potongan hadiah. Hadiah menu gratis hanya berlaku bila menunya ada di keranjang.
func rewardValue(r reward, items []models.OrderItem) (int64, error) {
	if r.Type == "amount" {
		return r.Amount, nil
	}
	for _, it := range items {
		if it.MenuID == r.MenuID {
			return it.Price, nil
		}
	}
	return 0, errors.New("menu hadiah belum ada di keranjang")
}

func (h H) Rewards(c *gin.Context) {
	docs, err := h.FB.Store.Collection(colRewards).Where("cafe_id", "==", middleware.User(c).CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat hadiah")
		return
	}
	list := []reward{}
	for _, r := range decode[reward](docs) {
		if r.Active || middleware.User(c).Role == models.RoleOwner {
			list = append(list, r)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Points < list[j].Points })
	c.JSON(http.StatusOK, gin.H{"rewards": list, "tiers": h.tiers(c, middleware.User(c).CafeID)})
}

func (h H) SaveReward(c *gin.Context) {
	var r reward
	if c.ShouldBindJSON(&r) != nil || (r.Type == "amount" && r.Amount < 1) || (r.Type == "menu" && r.MenuID == "") {
		fail(c, http.StatusBadRequest, "isi nama, poin, dan nilai hadiah")
		return
	}
	ref := h.FB.Store.Collection(colRewards).NewDoc()
	r.ID, r.CafeID, r.Active = ref.ID, middleware.User(c).CafeID, true
	_, err := ref.Create(c, r)
	done(c, err)
}

func (h H) DeleteReward(c *gin.Context) {
	ref := h.FB.Store.Collection(colRewards).Doc(c.Param("id"))
	snap, err := ref.Get(c)
	if err != nil || snap.Data()["cafe_id"] != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "hadiah tidak ditemukan")
		return
	}
	_, err = ref.Delete(c)
	done(c, err)
}

func (h H) SaveTiers(c *gin.Context) {
	var in struct {
		Tiers []tier `json:"tiers" binding:"required,min=1,max=4,dive"`
	}
	if c.ShouldBindJSON(&in) != nil || in.Tiers[0].MinSpent != 0 {
		fail(c, http.StatusBadRequest, "tingkat pertama harus mulai dari Rp0")
		return
	}
	for i := 1; i < len(in.Tiers); i++ {
		if in.Tiers[i].MinSpent <= in.Tiers[i-1].MinSpent {
			fail(c, http.StatusBadRequest, "batas belanja tiap tingkat harus naik")
			return
		}
	}
	_, err := h.FB.Store.Collection(colLoyalty).Doc(middleware.User(c).CafeID).Set(c, map[string]interface{}{"tiers": in.Tiers})
	done(c, err)
}
