package handlers

import (
	"errors"
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const (
	colCustomers = "customers"
	pointValue   = 100    // 1 poin = Rp100 saat ditukar
	spendPerPt   = 10_000 // 1 poin tiap belanja Rp10.000
)

type customer struct {
	CafeID     string    `firestore:"cafe_id" json:"cafe_id"`
	Phone      string    `firestore:"phone" json:"phone"`
	Name       string    `firestore:"name" json:"name"`
	Points     int64     `firestore:"points" json:"points"`
	TotalSpent int64     `firestore:"total_spent" json:"total_spent"`
	Visits     int       `firestore:"visits" json:"visits"`
	Debt       int64     `firestore:"debt" json:"debt"`
	Tier       string    `firestore:"-" json:"tier"`
	Birthday   string    `firestore:"birthday" json:"birthday"`
	CreatedAt  time.Time `firestore:"created_at" json:"created_at"`
}

// customerRef memakai cafe_id sebagai awalan agar data tiap kafe terpisah.
func (h H) customerRef(cafeID, phone string) *firestore.DocumentRef {
	return h.FB.Store.Collection(colCustomers).Doc(cafeID + "_" + phone)
}

// loyalty membaca pelanggan dulu, lalu mengembalikan penulis poin. Poin didapat dikali pengali tingkat member.
func (h H) loyalty(tx *firestore.Transaction, cafeID, phone string, redeem int64) (func(total int64) (int64, error), error) {
	ref := h.customerRef(cafeID, phone)
	snap, err := tx.Get(ref)
	if err != nil {
		return nil, errors.New("pelanggan belum terdaftar")
	}
	var m customer
	if err := snap.DataTo(&m); err != nil {
		return nil, err
	}
	if redeem > m.Points {
		return nil, errors.New("poin tidak cukup")
	}
	mult := tierFor(h.tiersTx(tx, cafeID), m.TotalSpent).Multiplier
	return func(total int64) (int64, error) {
		earned := total / spendPerPt * mult / 100
		return earned, tx.Update(ref, []firestore.Update{
			{Path: "points", Value: m.Points - redeem + earned},
			{Path: "total_spent", Value: m.TotalSpent + total},
			{Path: "visits", Value: m.Visits + 1},
		})
	}, nil
}

func (h H) FindCustomer(c *gin.Context) {
	snap, err := h.customerRef(middleware.User(c).CafeID, c.Param("phone")).Get(c)
	var m customer
	if err != nil || snap.DataTo(&m) != nil {
		fail(c, http.StatusNotFound, "pelanggan belum terdaftar")
		return
	}
	m.Tier = tierFor(h.tiers(c, middleware.User(c).CafeID), m.TotalSpent).Name
	c.JSON(http.StatusOK, m)
}

func (h H) CreateCustomer(c *gin.Context) {
	var in struct {
		Phone string `json:"phone" binding:"required,number,min=8,max=15"`
		Name  string `json:"name" binding:"required,max=60"`
		Birthday string `json:"birthday" binding:"omitempty,datetime=2006-01-02"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi nama dan nomor HP (8-15 angka)")
		return
	}
	cafeID := middleware.User(c).CafeID
	m := customer{CafeID: cafeID, Phone: in.Phone, Name: in.Name, Birthday: in.Birthday, CreatedAt: time.Now()}
	_, err := h.customerRef(cafeID, in.Phone).Create(c, m)
	if status.Code(err) == codes.AlreadyExists {
		fail(c, http.StatusConflict, "nomor sudah terdaftar")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal menyimpan")
		return
	}
	c.JSON(http.StatusCreated, m)
}

func (h H) ListCustomers(c *gin.Context) {
	docs, err := h.FB.Store.Collection(colCustomers).Where("cafe_id", "==", middleware.User(c).CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat pelanggan")
		return
	}
	list := decode[customer](docs)
	tiers := h.tiers(c, middleware.User(c).CafeID)
	for i := range list {
		list[i].Tier = tierFor(tiers, list[i].TotalSpent).Name
	}
	sort.Slice(list, func(i, j int) bool { return list[i].TotalSpent > list[j].TotalSpent })
	c.JSON(http.StatusOK, list)
}

func (h H) CustomerOrders(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	docs, err := h.FB.Store.Collection(models.ColOrders).Where("customer_phone", "==", c.Param("phone")).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat riwayat")
		return
	}
	list := []models.Order{}
	for _, o := range decode[models.Order](docs) {
		if o.CafeID == cafeID && o.PaymentStatus == "paid" {
			list = append(list, o)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	c.JSON(http.StatusOK, list[:min(len(list), 50)])
}
