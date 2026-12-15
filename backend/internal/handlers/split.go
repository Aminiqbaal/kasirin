package handlers

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

// validateSplit memastikan jumlah pembayaran pas dengan total. Bagian "hutang" hanya untuk member.
func validateSplit(total int64, parts []models.Payment, member bool) (credit int64, err error) {
	var sum int64
	for _, p := range parts {
		if p.Amount < 1 {
			return 0, errors.New("jumlah tiap pembayaran harus lebih dari nol")
		}
		if p.Method == "hutang" {
			if !member {
				return 0, errors.New("hutang hanya untuk member terdaftar")
			}
			credit += p.Amount
		}
		sum += p.Amount
	}
	if len(parts) < 2 || sum != total {
		return 0, errors.New("jumlah pembayaran harus sama dengan total, minimal dua metode")
	}
	return credit, nil
}

// cashOf: bagian tunai dari sebuah pesanan lunas (dipakai rekonsiliasi kas shift).
func cashOf(o models.Order) int64 {
	switch o.PaymentMethod {
	case "tunai":
		return o.Total
	case "split":
		var n int64
		for _, p := range o.Payments {
			if p.Method == "tunai" {
				n += p.Amount
			}
		}
		return n
	}
	return 0
}

func (h H) Debts(c *gin.Context) {
	docs, err := h.FB.Store.Collection(colCustomers).Where("cafe_id", "==", middleware.User(c).CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat piutang")
		return
	}
	list := []customer{}
	for _, p := range decode[customer](docs) {
		if p.Debt > 0 {
			list = append(list, p)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Debt > list[j].Debt })
	c.JSON(http.StatusOK, list)
}

// PayDebt mencatat pelunasan sebagian atau penuh. Uangnya masuk sebagai penerimaan piutang, bukan pendapatan baru.
func (h H) PayDebt(c *gin.Context) {
	var in struct {
		Amount int64  `json:"amount" binding:"min=1"`
		Method string `json:"method" binding:"oneof=tunai debit qris"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi jumlah dan metode pelunasan")
		return
	}
	u, db := middleware.User(c), h.FB.Store
	ref := h.customerRef(u.CafeID, c.Param("phone"))
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var m customer
		if err != nil || snap.DataTo(&m) != nil {
			return errors.New("pelanggan tidak ditemukan")
		}
		if in.Amount > m.Debt {
			return errors.New("jumlah melebihi piutang")
		}
		e := db.Collection(colFinance).NewDoc()
		if err := tx.Create(e, entry{ID: e.ID, CafeID: u.CafeID, Type: "pemasukan", Category: "Pelunasan piutang",
			Amount: in.Amount, Cash: in.Method == "tunai", Receivable: true, Note: m.Name, CreatedBy: u.UID, CreatedAt: time.Now()}); err != nil {
			return err
		}
		return tx.Update(ref, []firestore.Update{{Path: "debt", Value: m.Debt - in.Amount}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
