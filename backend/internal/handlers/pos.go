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
		if d.DataTo(&m) == nil && m.Available && !m.TrackSerial {
			menus = append(menus, m)
		}
	}
	c.JSON(http.StatusOK, gin.H{"name": cafe.Name, "logo_url": cafe.LogoURL, "tax_percent": cafe.TaxPercent, "service_percent": cafe.ServicePercent, "menus": menus})
}

// CreateOrder: harga dan total dihitung server dari database.
func (h H) CreateOrder(c *gin.Context) {
	var in struct {
		Table   string `json:"table" binding:"omitempty,alphanum,max=10"`
		Voucher string `json:"voucher" binding:"max=20"`
		Name    string `json:"customer_name" binding:"max=60"`
		Contact string `json:"contact" binding:"max=30"`
		Method string `json:"payment_method" binding:"required,oneof=qris tunai debit"`
		Items  []struct {
			MenuID string `json:"menu_id" binding:"required,alphanum"`
			Qty    int    `json:"qty" binding:"min=1,max=50"`
			Note   string `json:"note" binding:"max=150"`
			Variant string `json:"variant" binding:"max=30"`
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
	if in.Table == "" && (!cafe.OnlineEnabled || in.Name == "" || in.Contact == "") {
		fail(c, http.StatusBadRequest, "toko online tidak aktif, atau nama dan nomor HP belum diisi")
		return
	}
	db := h.FB.Store
	ref := db.Collection(models.ColOrders).NewDoc()
	table := db.Collection(models.ColTables).Doc(cafe.ID + "_" + in.Table)

	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		if in.Table != "" {
			if _, err := tx.Get(table); err != nil {
				return err
			}
		}
		o := models.Order{ID: ref.ID, CafeID: cafe.ID, TableNumber: in.Table, PaymentMethod: in.Method,
			PaymentStatus: "unpaid", Status: "menunggu_pembayaran", Source: "qr", CreatedAt: time.Now()}
		if in.Table == "" {
			o.Source, o.CustomerName, o.Contact = "online", in.Name, in.Contact
		}
		for _, it := range in.Items {
			snap, err := tx.Get(db.Collection(models.ColMenus).Doc(it.MenuID))
			if err != nil {
				return err
			}
			var m models.Menu
			if err := snap.DataTo(&m); err != nil || m.CafeID != cafe.ID || !m.Available || m.TrackSerial {
				return errors.New("menu tidak tersedia")
			}
			label, price, err := pickVariant(m, it.Variant)
			if err != nil {
				return err
			}
			o.Items = append(o.Items, models.OrderItem{MenuID: it.MenuID, Name: label, Price: price, Qty: it.Qty, Note: it.Note})
			o.Total += price * int64(it.Qty)
		}
		name, off, usePromo, err := h.promoTx(tx, cafe.ID, in.Voucher, o.Items, o.Total, "")
		if err != nil {
			return err
		}
		o.Promo, o.Discount, o.PromoOff = name, off, off
		o.Total -= off
		applyCharges(&o, cafe)
		if _, err := h.stockSale(tx, cafe.ID, ref.ID, o.Items, true); err != nil {
			return err
		}
		if err := usePromo(); err != nil {
			return err
		}
		if err := tx.Create(ref, o); err != nil {
			return err
		}
		if in.Table == "" {
			return nil
		}
		return tx.Update(table, []firestore.Update{{Path: "status", Value: "menunggu_pembayaran"}, {Path: "current_order_id", Value: ref.ID}})
	})
	if err != nil {
		fail(c, http.StatusConflict, "pesanan gagal, periksa meja, menu, dan voucher")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": ref.ID})
}

// OrderAction: confirm (lunas, stok berkurang) atau done (selesai).
func (h H) OrderAction(c *gin.Context) {
	action, cafeID := c.Param("action"), middleware.User(c).CafeID
	db := h.FB.Store
	ref := db.Collection(models.ColOrders).Doc(c.Param("id"))
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if err != nil {
			return errors.New("pesanan tidak ditemukan")
		}
		var o models.Order
		if err := snap.DataTo(&o); err != nil || o.CafeID != cafeID {
			return errors.New("pesanan tidak ditemukan")
		}
		var changes []firestore.Update
		var tableStatus string
		var earned, fifo int64
		sale := func() error { return nil }
		switch {
		case action == "confirm" && o.Status == "menunggu_pembayaran":
			// Uang sudah diterima, jadi stok boleh minus untuk dikoreksi owner.
			if sale, fifo, err = h.stockSaleCost(tx, cafeID, ref.ID, o.Items, false); err != nil {
				return err
			}
			if o.CustomerPhone != "" {
				award, err := h.loyalty(tx, cafeID, o.CustomerPhone, 0)
				if err != nil {
					return err
				}
				stock := sale
				sale = func() error {
					if err := stock(); err != nil {
						return err
					}
					pts, err := award(o.Total)
					earned = pts
					return err
				}
			}
			changes = []firestore.Update{{Path: "payment_status", Value: "paid"}, {Path: "status", Value: "diproses"}, {Path: "paid_at", Value: time.Now()}, {Path: "paid_by", Value: middleware.User(c).UID}}
			tableStatus = "terisi"
		case action == "done" && o.Status == "diproses":
			changes = []firestore.Update{{Path: "status", Value: "selesai"}}
			tableStatus = "selesai"
		default:
			return errors.New("aksi tidak sesuai status pesanan")
		}
		if err := sale(); err != nil {
			return err
		}
		changes = append(changes, firestore.Update{Path: "points_earned", Value: earned}, firestore.Update{Path: "fifo_cost", Value: fifo})
		if err := tx.Update(ref, changes); err != nil {
			return err
		}
		if o.TableNumber == "" {
			return nil
		}
		return tx.Update(db.Collection(models.ColTables).Doc(cafeID+"_"+o.TableNumber),
			[]firestore.Update{{Path: "status", Value: tableStatus}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	if action == "confirm" {
		h.fireWebhook(c, cafeID, "order.paid", gin.H{"order_id": ref.ID})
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
