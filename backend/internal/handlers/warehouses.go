package handlers

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
)

// "dapur" adalah gudang pemakaian bawaan: stok bahan yang dipotong resep saat penjualan.
// Gudang tambahan menyimpan stok cadangan dan tidak ikut terpotong oleh penjualan.
const (
	colWarehouses  = "warehouses"
	colWhStock     = "warehouse_stock"
	colWhTransfers = "wh_transfers"
	kitchenID      = "dapur"
)

type warehouse struct {
	ID     string `firestore:"id" json:"id"`
	CafeID string `firestore:"cafe_id" json:"-"`
	Name   string `firestore:"name" json:"name"`
}

type whStock struct {
	CafeID       string  `firestore:"cafe_id" json:"-"`
	WarehouseID  string  `firestore:"warehouse_id" json:"warehouse_id"`
	IngredientID string  `firestore:"ingredient_id" json:"ingredient_id"`
	Name         string  `firestore:"name" json:"name"`
	Unit         string  `firestore:"unit" json:"unit"`
	Qty          int     `firestore:"qty" json:"qty"`
	UnitCost     float64 `firestore:"unit_cost" json:"unit_cost"`
}

type whTransfer struct {
	ID           string    `firestore:"id" json:"id"`
	CafeID       string    `firestore:"cafe_id" json:"-"`
	From         string    `firestore:"from" json:"from"`
	To           string    `firestore:"to" json:"to"`
	IngredientID string    `firestore:"ingredient_id" json:"ingredient_id"`
	Name         string    `firestore:"name" json:"name"`
	Unit         string    `firestore:"unit" json:"unit"`
	Qty          int       `firestore:"qty" json:"qty"`
	Status       string    `firestore:"status" json:"status"` // menunggu | disetujui | ditolak
	CreatedAt    time.Time `firestore:"created_at" json:"created_at"`
}

// blend menghitung harga rata-rata tertimbang setelah stok bertambah.
func blend(oldQty int, oldCost float64, addQty int, addCost float64) float64 {
	old := math.Max(0, float64(oldQty))
	return (old*oldCost + float64(addQty)*addCost) / (old + float64(addQty))
}

func (h H) Warehouses(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	w, e1 := h.FB.Store.Collection(colWarehouses).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	s, e2 := h.FB.Store.Collection(colWhStock).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	t, e3 := h.FB.Store.Collection(colWhTransfers).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	materials, _, e4 := h.kitchenData(c, cafeID)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat gudang")
		return
	}
	moves := decode[whTransfer](t)
	sort.Slice(moves, func(i, j int) bool { return moves[i].CreatedAt.After(moves[j].CreatedAt) })
	c.JSON(http.StatusOK, gin.H{"warehouses": decode[warehouse](w), "stocks": decode[whStock](s), "kitchen": materials,
		"transfers": moves[:min(len(moves), 20)]})
}

func (h H) CreateWarehouse(c *gin.Context) {
	var in struct {
		Name string `json:"name" binding:"required,max=40"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "nama gudang wajib diisi")
		return
	}
	cafeID := middleware.User(c).CafeID
	list, err := h.FB.Store.Collection(colWarehouses).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil || len(list) >= 10 {
		fail(c, http.StatusConflict, "maksimal 10 gudang")
		return
	}
	ref := h.FB.Store.Collection(colWarehouses).NewDoc()
	_, err = ref.Create(c, warehouse{ID: ref.ID, CafeID: cafeID, Name: in.Name})
	done(c, err)
}

// ownsWarehouse: id harus "dapur" atau gudang milik cafe ini.
func (h H) ownsWarehouse(c *gin.Context, cafeID, id string) bool {
	if id == kitchenID {
		return true
	}
	snap, err := h.FB.Store.Collection(colWarehouses).Doc(id).Get(c)
	return err == nil && snap.Data()["cafe_id"] == cafeID
}

// ReceiveToWarehouse mencatat pembelian langsung ke gudang tambahan (jumlah dalam satuan dasar g/ml/pcs).
func (h H) ReceiveToWarehouse(c *gin.Context) {
	var in struct {
		IngredientID string `json:"ingredient_id" binding:"required,alphanum"`
		Qty          int    `json:"qty" binding:"min=1,max=100000000"`
		Price        int64  `json:"price" binding:"min=0"`
	}
	u, db, wid := middleware.User(c), h.FB.Store, c.Param("id")
	if c.ShouldBindJSON(&in) != nil || wid == kitchenID || !h.ownsWarehouse(c, u.CafeID, wid) {
		fail(c, http.StatusBadRequest, "gudang, bahan, dan jumlah wajib valid")
		return
	}
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		is, err := tx.Get(db.Collection(colIngredients).Doc(in.IngredientID))
		var ing ingredient
		if err != nil || is.DataTo(&ing) != nil || ing.CafeID != u.CafeID {
			return errors.New("bahan tidak ditemukan")
		}
		ref := db.Collection(colWhStock).Doc(u.CafeID + "_" + wid + "_" + in.IngredientID)
		st := whStock{CafeID: u.CafeID, WarehouseID: wid, IngredientID: in.IngredientID, Name: ing.Name, Unit: ing.Unit}
		if s, err := tx.Get(ref); err == nil {
			_ = s.DataTo(&st)
		}
		cost := ing.UnitCost
		if in.Price > 0 {
			cost = float64(in.Price) / float64(in.Qty)
		}
		st.UnitCost, st.Qty = blend(st.Qty, st.UnitCost, in.Qty, cost), st.Qty+in.Qty
		if err := tx.Set(ref, st); err != nil {
			return err
		}
		if in.Price == 0 {
			return nil
		}
		e := db.Collection(colFinance).NewDoc()
		return tx.Create(e, entry{ID: e.ID, CafeID: u.CafeID, Type: "pengeluaran", Category: "Pembelian bahan",
			Amount: in.Price, Inventory: true, Note: ing.Name + " (gudang)", CreatedBy: u.UID, CreatedAt: time.Now()})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

func (h H) RequestTransfer(c *gin.Context) {
	var in struct {
		From         string `json:"from" binding:"required,alphanum"`
		To           string `json:"to" binding:"required,alphanum,nefield=From"`
		IngredientID string `json:"ingredient_id" binding:"required,alphanum"`
		Qty          int    `json:"qty" binding:"min=1,max=100000000"`
	}
	u := middleware.User(c)
	if c.ShouldBindJSON(&in) != nil || !h.ownsWarehouse(c, u.CafeID, in.From) || !h.ownsWarehouse(c, u.CafeID, in.To) {
		fail(c, http.StatusBadRequest, "pilih dua gudang berbeda, bahan, dan jumlah")
		return
	}
	snap, err := h.FB.Store.Collection(colIngredients).Doc(in.IngredientID).Get(c)
	var ing ingredient
	if err != nil || snap.DataTo(&ing) != nil || ing.CafeID != u.CafeID {
		fail(c, http.StatusBadRequest, "bahan tidak ditemukan")
		return
	}
	ref := h.FB.Store.Collection(colWhTransfers).NewDoc()
	_, err = ref.Create(c, whTransfer{ID: ref.ID, CafeID: u.CafeID, From: in.From, To: in.To, IngredientID: in.IngredientID,
		Name: ing.Name, Unit: ing.Unit, Qty: in.Qty, Status: "menunggu", CreatedAt: time.Now()})
	done(c, err)
}

// DecideTransfer: reject, atau approve yang memindahkan stok di dalam satu transaksi.
func (h H) DecideTransfer(c *gin.Context) {
	u, db := middleware.User(c), h.FB.Store
	ref := db.Collection(colWhTransfers).Doc(c.Param("id"))
	decision := c.Param("decision")
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		ts, err := tx.Get(ref)
		var t whTransfer
		if err != nil || ts.DataTo(&t) != nil || t.CafeID != u.CafeID || t.Status != "menunggu" {
			return errors.New("permintaan tidak ditemukan atau sudah diproses")
		}
		if decision == "reject" {
			return tx.Update(ref, []firestore.Update{{Path: "status", Value: "ditolak"}})
		}
		if decision != "approve" {
			return errors.New("keputusan tidak dikenal")
		}
		ingRef := db.Collection(colIngredients).Doc(t.IngredientID)
		is, err := tx.Get(ingRef)
		var ing ingredient
		if err != nil || is.DataTo(&ing) != nil {
			return errors.New("bahan tidak ditemukan")
		}
		stockRef := func(w string) *firestore.DocumentRef { return db.Collection(colWhStock).Doc(u.CafeID + "_" + w + "_" + t.IngredientID) }

		// ---- baca semua dulu
		cost, take := ing.UnitCost, func() error { return nil }
		var src, dst whStock
		if t.From == kitchenID {
			if ing.Stock < t.Qty {
				return errors.New("stok dapur tidak cukup")
			}
			if take, err = h.takeFIFO(tx, u.CafeID, t.IngredientID, t.Qty); err != nil {
				return err
			}
		} else {
			s, err := tx.Get(stockRef(t.From))
			if err != nil || s.DataTo(&src) != nil || src.Qty < t.Qty {
				return errors.New("stok gudang asal tidak cukup")
			}
			cost = src.UnitCost
		}
		if t.To != kitchenID {
			dst = whStock{CafeID: u.CafeID, WarehouseID: t.To, IngredientID: t.IngredientID, Name: ing.Name, Unit: ing.Unit}
			if s, err := tx.Get(stockRef(t.To)); err == nil {
				_ = s.DataTo(&dst)
			}
		}

		// ---- lalu tulis
		note := t.From + " → " + t.To
		logMove := func(delta, balance int) error {
			log := db.Collection(colMutations).NewDoc()
			return tx.Create(log, mutation{ID: log.ID, CafeID: u.CafeID, MenuName: ing.Name, Type: "gudang", Delta: delta, Balance: balance, Note: note, CreatedAt: time.Now()})
		}
		if t.From == kitchenID {
			if err := tx.Update(ingRef, []firestore.Update{{Path: "stock", Value: ing.Stock - t.Qty}}); err != nil {
				return err
			}
			if err := take(); err != nil {
				return err
			}
			if err := logMove(-t.Qty, ing.Stock-t.Qty); err != nil {
				return err
			}
		} else if err := tx.Update(stockRef(t.From), []firestore.Update{{Path: "qty", Value: src.Qty - t.Qty}}); err != nil {
			return err
		}
		if t.To == kitchenID {
			nb := db.Collection(colBatches).NewDoc()
			if err := tx.Create(nb, stockBatch{ID: nb.ID, CafeID: u.CafeID, IngredientID: t.IngredientID, Name: ing.Name, Qty: t.Qty,
				UnitCost: cost, ReceivedAt: time.Now()}); err != nil {
				return err
			}
			if err := tx.Update(ingRef, []firestore.Update{{Path: "stock", Value: ing.Stock + t.Qty},
				{Path: "unit_cost", Value: blend(ing.Stock, ing.UnitCost, t.Qty, cost)}}); err != nil {
				return err
			}
			if err := logMove(t.Qty, ing.Stock+t.Qty); err != nil {
				return err
			}
		} else {
			dst.UnitCost, dst.Qty = blend(dst.Qty, dst.UnitCost, t.Qty, cost), dst.Qty+t.Qty
			if err := tx.Set(stockRef(t.To), dst); err != nil {
				return err
			}
		}
		return tx.Update(ref, []firestore.Update{{Path: "status", Value: "disetujui"}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
