package handlers

import (
	"context"
	"errors"
	"fmt"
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

const colMutations = "stock_mutations"

type mutation struct {
	ID        string    `firestore:"id" json:"id"`
	CafeID    string    `firestore:"cafe_id" json:"cafe_id"`
	MenuName  string    `firestore:"menu_name" json:"menu_name"`
	Type      string    `firestore:"type" json:"type"`
	Delta     int       `firestore:"delta" json:"delta"`
	Balance   int       `firestore:"balance" json:"balance"`
	Note      string    `firestore:"note" json:"note"`
	CreatedAt time.Time `firestore:"created_at" json:"created_at"`
}

func (h H) writeStock(tx *firestore.Transaction, ref *firestore.DocumentRef, m models.Menu, kind string, delta int, note string, extra ...firestore.Update) error {
	balance := m.Stock + delta
	changes := append([]firestore.Update{{Path: "stock", Value: balance}, {Path: "track_stock", Value: true}}, extra...)
	if balance <= 0 {
		changes = append(changes, firestore.Update{Path: "available", Value: false})
	} else if m.TrackStock && m.Stock <= 0 {
		changes = append(changes, firestore.Update{Path: "available", Value: true})
	}
	if err := tx.Update(ref, changes); err != nil {
		return err
	}
	log := h.FB.Store.Collection(colMutations).NewDoc()
	return tx.Create(log, mutation{ID: log.ID, CafeID: m.CafeID, MenuName: m.Name, Type: kind,
		Delta: delta, Balance: balance, Note: note, CreatedAt: time.Now()})
}

func (h H) stockSale(tx *firestore.Transaction, cafeID, orderID string, items []models.OrderItem, strict bool) (func() error, error) {
	w, _, err := h.stockSaleCost(tx, cafeID, orderID, items, strict)
	return w, err
}

// stockSaleCost membaca stok dulu (syarat transaksi), lalu mengembalikan fungsi penulisnya dan biaya bahan baku (FIFO).
// strict menolak penjualan bila stok kurang.
func (h H) stockSaleCost(tx *firestore.Transaction, cafeID, orderID string, items []models.OrderItem, strict bool) (func() error, int64, error) {
	qty := map[string]int{}
	for _, it := range items {
		qty[it.MenuID] += baseQty(it)
	}
	_ = h.expandBundles(tx, qty)
	var writes []func() error
	for id, n := range qty {
		ref := h.FB.Store.Collection(models.ColMenus).Doc(id)
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		var m models.Menu
		if err := snap.DataTo(&m); err != nil {
			return nil, 0, err
		}
		if !m.TrackStock || m.CafeID != cafeID {
			continue
		}
		if strict && m.Stock < n {
			return nil, 0, fmt.Errorf("stok %s tinggal %d", m.Name, m.Stock)
		}
		writes = append(writes, func() error {
			return h.writeStock(tx, ref, m, "penjualan", -n, orderID)
		})
	}
	bahan, cost, err := h.ingredientSaleCost(tx, cafeID, orderID, qty, strict)
	if err != nil {
		return nil, 0, err
	}
	writes = append(writes, bahan)
	return func() error {
		for _, w := range writes {
			if err := w(); err != nil {
				return err
			}
		}
		return nil
	}, cost, nil
}

func (h H) AdjustStock(c *gin.Context) {
	var in struct {
		Type     string `json:"type" binding:"required,oneof=masuk keluar koreksi"`
		Qty      int    `json:"qty" binding:"min=0,max=1000000"`
		MinStock int    `json:"min_stock" binding:"min=0"`
		Unit     string `json:"unit" binding:"max=20"`
		Note     string `json:"note" binding:"max=150"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "data stok tidak valid")
		return
	}
	ref := h.FB.Store.Collection(models.ColMenus).Doc(c.Param("id"))
	err := h.FB.Store.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if err != nil {
			return errors.New("menu tidak ditemukan")
		}
		var m models.Menu
		if err := snap.DataTo(&m); err != nil || m.CafeID != middleware.User(c).CafeID {
			return errors.New("menu tidak ditemukan")
		}
		delta := in.Qty
		switch in.Type {
		case "keluar":
			delta = -in.Qty
		case "koreksi":
			delta = in.Qty - m.Stock
		}
		if m.Stock+delta < 0 && delta < 0 {
			return errors.New("stok tidak cukup")
		}
		return h.writeStock(tx, ref, m, in.Type, delta, in.Note,
			firestore.Update{Path: "min_stock", Value: in.MinStock}, firestore.Update{Path: "unit", Value: in.Unit})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

func (h H) StockHistory(c *gin.Context) {
	docs, err := h.FB.Store.Collection(colMutations).Where("cafe_id", "==", middleware.User(c).CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat riwayat")
		return
	}
	list := []mutation{}
	for _, d := range docs {
		var m mutation
		if d.DataTo(&m) == nil {
			list = append(list, m)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	c.JSON(http.StatusOK, list[:min(len(list), 100)])
}
