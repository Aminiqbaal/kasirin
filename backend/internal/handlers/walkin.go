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

// CreateWalkIn mencatat pesanan dari kasir. Harga dihitung server.
// Tunai/debit langsung lunas; QRIS menunggu konfirmasi kasir.
func (h H) CreateWalkIn(c *gin.Context) {
	var in struct {
		Table    string `json:"table" binding:"omitempty,alphanum,max=10"`
		Method   string `json:"payment_method" binding:"required,oneof=qris tunai debit"`
		Discount int64  `json:"discount" binding:"min=0"`
		Cash     int64  `json:"cash_received" binding:"min=0"`
		Items    []struct {
			MenuID string `json:"menu_id" binding:"required,alphanum"`
			Qty    int    `json:"qty" binding:"min=1,max=100"`
			Note   string `json:"note" binding:"max=150"`
		} `json:"items" binding:"required,min=1,max=50,dive"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pesanan tidak valid")
		return
	}
	cafeID := middleware.User(c).CafeID
	db := h.FB.Store
	ref := db.Collection(models.ColOrders).NewDoc()
	var order models.Order

	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		now := time.Now()
		order = models.Order{ID: ref.ID, CafeID: cafeID, TableNumber: in.Table, PaymentMethod: in.Method,
			PaymentStatus: "unpaid", Status: "menunggu_pembayaran", Source: "kasir", CreatedAt: now}
		table := db.Collection(models.ColTables).Doc(cafeID + "_" + in.Table)
		if in.Table != "" {
			if _, err := tx.Get(table); err != nil {
				return errors.New("meja tidak ditemukan")
			}
		}
		for _, it := range in.Items {
			snap, err := tx.Get(db.Collection(models.ColMenus).Doc(it.MenuID))
			if err != nil {
				return errors.New("menu tidak ditemukan")
			}
			var m models.Menu
			if err := snap.DataTo(&m); err != nil || m.CafeID != cafeID || !m.Available {
				return errors.New("menu tidak tersedia")
			}
			order.Items = append(order.Items, models.OrderItem{MenuID: it.MenuID, Name: m.Name, Price: m.Price, Qty: it.Qty, Note: it.Note})
			order.Total += m.Price * int64(it.Qty)
		}
		if in.Discount >= order.Total {
			return errors.New("diskon melebihi total")
		}
		order.Discount = in.Discount
		order.Total -= in.Discount
		tableStatus := "menunggu_pembayaran"
		if in.Method != "qris" {
			if in.Method == "tunai" {
				if in.Cash < order.Total {
					return errors.New("uang diterima kurang")
				}
				order.CashReceived = in.Cash
			}
			order.PaymentStatus, order.Status, order.PaidAt = "paid", "diproses", &now
			order.PaidBy = middleware.User(c).UID
			tableStatus = "terisi"
		}
		sale, err := h.stockSale(tx, cafeID, ref.ID, order.Items, true)
		if err != nil {
			return err
		}
		if order.PaymentStatus == "paid" {
			if err := sale(); err != nil {
				return err
			}
		}
		if err := tx.Create(ref, order); err != nil {
			return err
		}
		if in.Table == "" {
			return nil
		}
		return tx.Update(table, []firestore.Update{{Path: "status", Value: tableStatus}, {Path: "current_order_id", Value: ref.ID}})
	})
	if err != nil {
		fail(c, http.StatusConflict, "pesanan gagal: "+err.Error())
		return
	}
	c.JSON(http.StatusCreated, order)
}
