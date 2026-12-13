package handlers

import (
	"context"
	"errors"
	"net/http"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

// applyCharges: o.Total masuk sebagai nilai setelah diskon. Pajak dihitung setelah layanan.
func applyCharges(o *models.Order, cafe models.Cafe) {
	o.Service = o.Total * cafe.ServicePercent / 100
	o.Tax = (o.Total + o.Service) * cafe.TaxPercent / 100
	o.Total += o.Service + o.Tax
}

func (h H) MoveTable(c *gin.Context) {
	var in struct {
		OrderID string `json:"order_id" binding:"required,alphanum"`
		Table   string `json:"table" binding:"required,alphanum,max=10"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "data tidak valid")
		return
	}
	if denied(c, "pindah") {
		fail(c, http.StatusForbidden, "Anda tidak diizinkan memindah meja")
		return
	}
	cafeID := middleware.User(c).CafeID
	db := h.FB.Store
	tables := db.Collection(models.ColTables)
	ref := db.Collection(models.ColOrders).Doc(in.OrderID)
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if err != nil {
			return errors.New("pesanan tidak ditemukan")
		}
		var o models.Order
		if err := snap.DataTo(&o); err != nil || o.CafeID != cafeID ||
			(o.Status != "menunggu_pembayaran" && o.Status != "diproses") {
			return errors.New("pesanan tidak bisa dipindah")
		}
		target := tables.Doc(cafeID + "_" + in.Table)
		ts, err := tx.Get(target)
		var t models.Table
		if err != nil || ts.DataTo(&t) != nil || t.Status != "kosong" {
			return errors.New("meja tujuan tidak kosong")
		}
		// Meja lama hanya dikosongkan bila tidak ada pesanan aktif lain.
		others := 0
		if o.TableNumber != "" {
			docs, err := tx.Documents(db.Collection(models.ColOrders).Where("cafe_id", "==", cafeID).Where("table_number", "==", o.TableNumber)).GetAll()
			if err != nil {
				return err
			}
			for _, x := range decode[models.Order](docs) {
				if x.ID != o.ID && (x.Status == "menunggu_pembayaran" || x.Status == "diproses") {
					others++
				}
			}
		}
		status := "terisi"
		if o.Status == "menunggu_pembayaran" {
			status = "menunggu_pembayaran"
		}
		if err := tx.Update(ref, []firestore.Update{{Path: "table_number", Value: in.Table}}); err != nil {
			return err
		}
		if err := tx.Update(target, []firestore.Update{{Path: "status", Value: status}, {Path: "current_order_id", Value: o.ID}}); err != nil {
			return err
		}
		if o.TableNumber == "" || others > 0 {
			return nil
		}
		return tx.Update(tables.Doc(cafeID+"_"+o.TableNumber),
			[]firestore.Update{{Path: "status", Value: "kosong"}, {Path: "current_order_id", Value: ""}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
