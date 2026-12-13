package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

func (h H) activeCafe(c *gin.Context) (cafe models.Cafe, ok bool) {
	snap, err := h.FB.Store.Collection(models.ColCafes).Doc(c.Param("cafe")).Get(c)
	if err != nil || snap.DataTo(&cafe) != nil || !cafe.HasAccess(time.Now()) {
		fail(c, http.StatusPaymentRequired, "pemesanan sedang tidak tersedia")
		return cafe, false
	}
	return cafe, true
}

func (h H) PublicMenu(c *gin.Context) {
	cafe, ok := h.activeCafe(c)
	if !ok {
		return
	}
	docs, err := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafe.ID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca menu")
		return
	}
	menus := []models.Menu{}
	for _, d := range docs {
		var m models.Menu
		if d.DataTo(&m) == nil && m.Available {
			menus = append(menus, m)
		}
	}
	c.JSON(http.StatusOK, gin.H{"name": cafe.Name, "logo_url": cafe.LogoURL, "menus": menus})
}

// CreateOrder: harga dan total dihitung server dari database.
func (h H) CreateOrder(c *gin.Context) {
	var in struct {
		Table  string `json:"table" binding:"required,alphanum,max=10"`
		Method string `json:"payment_method" binding:"required,oneof=qris tunai debit"`
		Items  []struct {
			MenuID string `json:"menu_id" binding:"required,alphanum"`
			Qty    int    `json:"qty" binding:"min=1,max=50"`
			Note   string `json:"note" binding:"max=150"`
		} `json:"items" binding:"required,min=1,max=30,dive"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pesanan tidak valid")
		return
	}
	cafe, ok := h.activeCafe(c)
	if !ok {
		return
	}
	db := h.FB.Store
	ref := db.Collection(models.ColOrders).NewDoc()
	table := db.Collection(models.ColTables).Doc(cafe.ID + "_" + in.Table)

	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		if _, err := tx.Get(table); err != nil {
			return err
		}
		o := models.Order{ID: ref.ID, CafeID: cafe.ID, TableNumber: in.Table, PaymentMethod: in.Method,
			PaymentStatus: "unpaid", Status: "menunggu_pembayaran", Source: "qr", CreatedAt: time.Now()}
		for _, it := range in.Items {
			snap, err := tx.Get(db.Collection(models.ColMenus).Doc(it.MenuID))
			if err != nil {
				return err
			}
			var m models.Menu
			if err := snap.DataTo(&m); err != nil || m.CafeID != cafe.ID || !m.Available {
				return errors.New("menu tidak tersedia")
			}
			o.Items = append(o.Items, models.OrderItem{MenuID: it.MenuID, Name: m.Name, Price: m.Price, Qty: it.Qty, Note: it.Note})
			o.Total += m.Price * int64(it.Qty)
		}
		if err := tx.Create(ref, o); err != nil {
			return err
		}
		return tx.Update(table, []firestore.Update{{Path: "status", Value: "menunggu_pembayaran"}, {Path: "current_order_id", Value: ref.ID}})
	})
	if err != nil {
		fail(c, http.StatusConflict, "pesanan gagal, periksa meja dan menu")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": ref.ID})
}

// OrderAction: confirm (lunas) atau done (selesai).
func (h H) OrderAction(c *gin.Context) {
	o, ok := h.order(c)
	if !ok {
		return
	}
	if o.CafeID != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "pesanan tidak ditemukan")
		return
	}
	var changes []firestore.Update
	var tableStatus string
	switch a := c.Param("action"); {
	case a == "confirm" && o.Status == "menunggu_pembayaran":
		changes = []firestore.Update{{Path: "payment_status", Value: "paid"}, {Path: "status", Value: "diproses"}, {Path: "paid_at", Value: time.Now()}}
		tableStatus = "terisi"
	case a == "done" && o.Status == "diproses":
		changes = []firestore.Update{{Path: "status", Value: "selesai"}}
		tableStatus = "selesai"
	default:
		fail(c, http.StatusConflict, "aksi tidak sesuai status pesanan")
		return
	}
	batch := h.FB.Store.Batch()
	batch.Update(h.FB.Store.Collection(models.ColOrders).Doc(o.ID), changes)
	if o.TableNumber != "" { // bawa pulang tidak punya meja
	batch.Update(h.FB.Store.Collection(models.ColTables).Doc(o.CafeID+"_"+o.TableNumber),
		[]firestore.Update{{Path: "status", Value: tableStatus}})
	}
	if _, err := batch.Commit(c); err != nil {
		fail(c, http.StatusInternalServerError, "gagal menyimpan")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h H) ResetTable(c *gin.Context) {
	ref := h.FB.Store.Collection(models.ColTables).Doc(middleware.User(c).CafeID + "_" + c.Param("number"))
	_, err := ref.Update(c, []firestore.Update{{Path: "status", Value: "kosong"}, {Path: "current_order_id", Value: ""}})
	if err != nil {
		fail(c, http.StatusNotFound, "meja tidak ditemukan")
		return
	}
	c.Status(http.StatusNoContent)
}
