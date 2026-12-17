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

const (
	colSuppliers = "suppliers"
	colPO        = "purchase_orders"
)

type supplier struct {
	ID     string `firestore:"id" json:"id"`
	CafeID string `firestore:"cafe_id" json:"-"`
	Name   string `firestore:"name" json:"name" binding:"required,max=60"`
	Phone  string `firestore:"phone" json:"phone" binding:"max=20"`
}

type poLine struct {
	IngredientID string `firestore:"ingredient_id" json:"ingredient_id" binding:"required,alphanum"`
	Name         string `firestore:"name" json:"name"`
	Unit         string `firestore:"unit" json:"unit"`
	Qty          int    `firestore:"qty" json:"qty" binding:"min=1,max=10000000"`
	Received     int    `firestore:"received" json:"received"`
	Returned     int    `firestore:"returned" json:"returned"`
	Price        int64  `firestore:"price" json:"price" binding:"min=1"` // total harga baris
}

type purchase struct {
	ID        string    `firestore:"id" json:"id"`
	CafeID    string    `firestore:"cafe_id" json:"-"`
	Supplier  string    `firestore:"supplier" json:"supplier"`
	Status    string    `firestore:"status" json:"status"` // draft | disetujui | sebagian | diterima
	Lines     []poLine  `firestore:"lines" json:"lines"`
	Total     int64     `firestore:"total" json:"total"`
	Billed    int64     `firestore:"billed" json:"billed"` // nilai barang yang sudah diterima
	Paid      int64     `firestore:"paid" json:"paid"`
	CreatedAt time.Time `firestore:"created_at" json:"created_at"`
}

func (h H) Purchasing(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	s, e1 := h.FB.Store.Collection(colSuppliers).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	p, e2 := h.FB.Store.Collection(colPO).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	materials, _, e3 := h.kitchenData(c, cafeID)
	if e1 != nil || e2 != nil || e3 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat pembelian")
		return
	}
	orders := decode[purchase](p)
	sort.Slice(orders, func(i, j int) bool { return orders[i].CreatedAt.After(orders[j].CreatedAt) })
	c.JSON(http.StatusOK, gin.H{"suppliers": decode[supplier](s), "orders": orders, "ingredients": materials})
}

func (h H) CreateSupplier(c *gin.Context) {
	var in supplier
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "nama supplier wajib diisi")
		return
	}
	ref := h.FB.Store.Collection(colSuppliers).NewDoc()
	in.ID, in.CafeID = ref.ID, middleware.User(c).CafeID
	_, err := ref.Create(c, in)
	done(c, err)
}

func (h H) CreatePO(c *gin.Context) {
	var in struct {
		Supplier string   `json:"supplier" binding:"required,max=60"`
		Lines    []poLine `json:"lines" binding:"required,min=1,max=30,dive"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pesanan pembelian belum lengkap")
		return
	}
	cafeID := middleware.User(c).CafeID
	materials, _, err := h.kitchenData(c, cafeID)
	byID := map[string]ingredient{}
	for _, m := range materials {
		byID[m.ID] = m
	}
	var total int64
	for i, l := range in.Lines {
		m, ok := byID[l.IngredientID]
		if err != nil || !ok {
			fail(c, http.StatusBadRequest, "bahan tidak dikenal")
			return
		}
		in.Lines[i].Name, in.Lines[i].Unit, in.Lines[i].Received = m.Name, m.Unit, 0
		total += l.Price
	}
	ref := h.FB.Store.Collection(colPO).NewDoc()
	_, err = ref.Create(c, purchase{ID: ref.ID, CafeID: cafeID, Supplier: in.Supplier, Status: "draft",
		Lines: in.Lines, Total: total, CreatedAt: time.Now()})
	done(c, err)
}

// PurchaseAction: approve, receive (boleh sebagian), atau pay.
func (h H) PurchaseAction(c *gin.Context) {
	var in struct {
		Qty    []int `json:"qty" binding:"max=30"`
		Amount int64 `json:"amount" binding:"min=0"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "data tidak valid")
		return
	}
	u, action, db := middleware.User(c), c.Param("action"), h.FB.Store
	ref := db.Collection(colPO).Doc(c.Param("id"))
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var p purchase
		if err != nil || snap.DataTo(&p) != nil || p.CafeID != u.CafeID {
			return errors.New("pesanan pembelian tidak ditemukan")
		}
		switch {
		case action == "approve" && p.Status == "draft":
			return tx.Update(ref, []firestore.Update{{Path: "status", Value: "disetujui"}})
		case action == "pay":
			if in.Amount < 1 || in.Amount > p.Billed-p.Paid {
				return errors.New("jumlah melebihi hutang")
			}
			if err := tx.Update(ref, []firestore.Update{{Path: "paid", Value: p.Paid + in.Amount}}); err != nil {
				return err
			}
			e := db.Collection(colFinance).NewDoc()
			return tx.Create(e, entry{ID: e.ID, CafeID: u.CafeID, Type: "pengeluaran", Category: "Pembayaran supplier",
				Amount: in.Amount, Inventory: true, Note: p.Supplier, CreatedBy: u.UID, CreatedAt: time.Now()})
		case action == "receive" && (p.Status == "disetujui" || p.Status == "sebagian") && len(in.Qty) == len(p.Lines):
			refs := make([]*firestore.DocumentRef, len(p.Lines))
			items := map[string]*ingredient{}
			for i, l := range p.Lines {
				if in.Qty[i] < 0 || in.Qty[i] > l.Qty-l.Received {
					return errors.New("penerimaan " + l.Name + " melebihi pesanan")
				}
				refs[i] = db.Collection(colIngredients).Doc(l.IngredientID)
				s, err := tx.Get(refs[i])
				var m ingredient
				if err != nil || s.DataTo(&m) != nil {
					return errors.New("bahan " + l.Name + " tidak ditemukan")
				}
				if items[l.IngredientID] == nil {
					items[l.IngredientID] = &m
				}
			}
			status, got := "diterima", 0
			for i := range p.Lines {
				l, q := &p.Lines[i], in.Qty[i]
				if q > 0 {
					value := int64(math.Round(float64(l.Price) * float64(q) / float64(l.Qty)))
					m := items[l.IngredientID]
					old := math.Max(0, float64(m.Stock))
					m.UnitCost = (old*m.UnitCost + float64(value)) / (old + float64(q))
					m.Stock += q
					l.Received += q
					p.Billed += value
					got += q
					log := db.Collection(colMutations).NewDoc()
					if err := tx.Create(log, mutation{ID: log.ID, CafeID: u.CafeID, MenuName: m.Name, Type: "terima",
						Delta: q, Balance: m.Stock, Note: p.Supplier, CreatedAt: time.Now()}); err != nil {
						return err
					}
					bref := db.Collection(colBatches).NewDoc()
					if err := tx.Create(bref, stockBatch{ID: bref.ID, CafeID: u.CafeID, IngredientID: l.IngredientID, Name: m.Name, Qty: q,
						UnitCost: float64(value) / float64(q), ReceivedAt: time.Now()}); err != nil {
						return err
					}
				}
				if l.Received < l.Qty {
					status = "sebagian"
				}
			}
			if got == 0 {
				return errors.New("isi jumlah yang diterima")
			}
			for i, l := range p.Lines {
				if err := tx.Set(refs[i], items[l.IngredientID]); err != nil {
					return err
				}
			}
			return tx.Update(ref, []firestore.Update{{Path: "lines", Value: p.Lines}, {Path: "billed", Value: p.Billed}, {Path: "status", Value: status}})
		}
		return errors.New("aksi tidak sesuai status")
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
