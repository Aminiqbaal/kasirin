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

// History mengembalikan pesanan hari ini (WIB) milik cafe yang sedang dikelola.
func (h H) History(c *gin.Context) {
	docs, err := h.FB.Store.Collection(models.ColOrders).Where("cafe_id", "==", middleware.User(c).CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat riwayat")
		return
	}
	wib := time.FixedZone("WIB", 7*3600)
	today := time.Now().In(wib).Format("2006-01-02")
	list := []models.Order{}
	for _, o := range decode[models.Order](docs) {
		if o.CreatedAt.In(wib).Format("2006-01-02") == today {
			list = append(list, o)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	c.JSON(http.StatusOK, list)
}

// VoidOrder membatalkan pesanan. Yang sudah lunas menjadi refund: stok dan poin dikembalikan.
func (h H) VoidOrder(c *gin.Context) {
	var in struct {
		ID     string `json:"order_id" binding:"required,alphanum"`
		Reason string `json:"reason" binding:"required,min=3,max=150"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "alasan wajib diisi (minimal 3 huruf)")
		return
	}
	if denied(c, "batal") {
		fail(c, http.StatusForbidden, "Anda tidak diizinkan membatalkan transaksi")
		return
	}
	u, db := middleware.User(c), h.FB.Store
	ref := db.Collection(models.ColOrders).Doc(in.ID)
	refunded := false
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var o models.Order
		if err != nil || snap.DataTo(&o) != nil || o.CafeID != u.CafeID {
			return errors.New("pesanan tidak ditemukan")
		}
		if o.Status == "batal" {
			return errors.New("pesanan sudah dibatalkan")
		}
		if o.Credit > 0 {
			return errors.New("pesanan berutang tidak bisa direfund otomatis; catat pelunasan lalu koreksi lewat jurnal")
		}
		// Semua pembacaan harus selesai sebelum penulisan pertama.
		at := o.CreatedAt
		if o.PaidAt != nil {
			at = *o.PaidAt
		}
		if h.periodClosed(c, u.CafeID, at.In(wibZone).Format("2006-01")) {
			return errors.New("periode transaksi ini sudah ditutup; buka kembali periodenya untuk membatalkan")
		}
		freeTable := false
		var table *firestore.DocumentRef
		if o.TableNumber != "" {
			table = db.Collection(models.ColTables).Doc(u.CafeID + "_" + o.TableNumber)
			if s, err := tx.Get(table); err == nil {
				var t models.Table
				freeTable = s.DataTo(&t) == nil && t.CurrentOrderID == ref.ID
			}
		}
		restore := func() error { return nil }
		payment := o.PaymentStatus
		var member *firestore.DocumentRef
		if o.PaymentStatus == "paid" {
			back := append([]models.OrderItem{}, o.Items...)
			for i := range back {
				back[i].Qty, back[i].BaseQty = -back[i].Qty, -back[i].BaseQty
			}
			if restore, err = h.stockSale(tx, u.CafeID, "batal "+ref.ID, back, false); err != nil {
				return err
			}
			payment = "refunded"
			refunded = true
			if o.CustomerPhone != "" {
				member = h.customerRef(u.CafeID, o.CustomerPhone)
			}
		}
		serialDocs, err := tx.Documents(db.Collection(colSerials).Where("cafe_id", "==", u.CafeID).Where("order_id", "==", ref.ID)).GetAll()
		if err != nil {
			return err
		}
		if err := restore(); err != nil {
			return err
		}
		for _, d := range serialDocs {
			if err := tx.Update(d.Ref, []firestore.Update{{Path: "status", Value: "tersedia"}, {Path: "order_id", Value: ""}}); err != nil {
				return err
			}
		}
		if member != nil {
			if err := tx.Update(member, []firestore.Update{
				{Path: "points", Value: firestore.Increment(-pointsOf(o))},
				{Path: "total_spent", Value: firestore.Increment(-o.Total)},
				{Path: "visits", Value: firestore.Increment(-1)},
			}); err != nil {
				return err
			}
		}
		if freeTable {
			if err := tx.Update(table, []firestore.Update{{Path: "status", Value: "kosong"}, {Path: "current_order_id", Value: ""}}); err != nil {
				return err
			}
		}
		return tx.Update(ref, []firestore.Update{{Path: "status", Value: "batal"}, {Path: "payment_status", Value: payment},
			{Path: "void_reason", Value: in.Reason}, {Path: "voided_by", Value: u.UID}, {Path: "voided_at", Value: time.Now()}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	if refunded {
		h.fireWebhook(c, u.CafeID, "order.refunded", gin.H{"order_id": in.ID})
	}
	c.Status(http.StatusNoContent)
}
