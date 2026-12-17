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
	"kasirin-backend/internal/models"
)

const colPR = "purchase_requests"

type prLine struct {
	IngredientID string `firestore:"ingredient_id" json:"ingredient_id" binding:"required,alphanum"`
	Name         string `firestore:"name" json:"name"`
	Unit         string `firestore:"unit" json:"unit"`
	Qty          int    `firestore:"qty" json:"qty" binding:"min=1,max=100000000"`
}

type purchaseRequest struct {
	ID        string    `firestore:"id" json:"id"`
	CafeID    string    `firestore:"cafe_id" json:"-"`
	UserUID   string    `firestore:"user_uid" json:"user_uid"`
	UserName  string    `firestore:"user_name" json:"user_name"`
	Note      string    `firestore:"note" json:"note"`
	Lines     []prLine  `firestore:"lines" json:"lines"`
	Status    string    `firestore:"status" json:"status"` // menunggu | disetujui | ditolak | menjadi_po
	POID      string    `firestore:"po_id" json:"po_id"`
	CreatedAt time.Time `firestore:"created_at" json:"created_at"`
}

// ListPR: owner melihat semua permintaan cafe, kasir hanya miliknya. Bahan ikut dikirim untuk formulir.
func (h H) ListPR(c *gin.Context) {
	u := middleware.User(c)
	docs, err := h.FB.Store.Collection(colPR).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	materials, _, merr := h.kitchenData(c, u.CafeID)
	if err != nil || merr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat permintaan")
		return
	}
	list := []purchaseRequest{}
	for _, r := range decode[purchaseRequest](docs) {
		if u.Role == models.RoleOwner || r.UserUID == u.UID {
			list = append(list, r)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	c.JSON(http.StatusOK, gin.H{"requests": list[:min(len(list), 50)], "ingredients": materials})
}

func (h H) CreatePR(c *gin.Context) {
	var in struct {
		Note  string   `json:"note" binding:"max=150"`
		Lines []prLine `json:"lines" binding:"required,min=1,max=30,dive"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi minimal satu bahan dan jumlahnya")
		return
	}
	u := middleware.User(c)
	materials, _, err := h.kitchenData(c, u.CafeID)
	byID := map[string]ingredient{}
	for _, m := range materials {
		byID[m.ID] = m
	}
	for i, l := range in.Lines {
		m, ok := byID[l.IngredientID]
		if err != nil || !ok {
			fail(c, http.StatusBadRequest, "bahan tidak dikenal")
			return
		}
		in.Lines[i].Name, in.Lines[i].Unit = m.Name, m.Unit
	}
	ref := h.FB.Store.Collection(colPR).NewDoc()
	_, err = ref.Create(c, purchaseRequest{ID: ref.ID, CafeID: u.CafeID, UserUID: u.UID, UserName: u.Name, Note: in.Note,
		Lines: in.Lines, Status: "menunggu", CreatedAt: time.Now()})
	done(c, err)
}

// DecidePR: approve, reject, atau convert (membuat PO draft dari permintaan yang sudah disetujui).
func (h H) DecidePR(c *gin.Context) {
	var in struct {
		Supplier string  `json:"supplier" binding:"max=60"`
		Prices   []int64 `json:"prices" binding:"max=30"` // total harga per baris
	}
	_ = c.ShouldBindJSON(&in)
	u, db, action := middleware.User(c), h.FB.Store, c.Param("decision")
	ref := db.Collection(colPR).Doc(c.Param("id"))
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var r purchaseRequest
		if err != nil || snap.DataTo(&r) != nil || r.CafeID != u.CafeID {
			return errors.New("permintaan tidak ditemukan")
		}
		switch {
		case action == "approve" && r.Status == "menunggu":
			return tx.Update(ref, []firestore.Update{{Path: "status", Value: "disetujui"}})
		case action == "reject" && r.Status == "menunggu":
			return tx.Update(ref, []firestore.Update{{Path: "status", Value: "ditolak"}})
		case action == "convert" && r.Status == "disetujui":
			if in.Supplier == "" || len(in.Prices) != len(r.Lines) {
				return errors.New("isi nama supplier dan harga tiap baris")
			}
			lines := make([]poLine, len(r.Lines))
			var total int64
			for i, l := range r.Lines {
				if in.Prices[i] < 1 {
					return errors.New("harga tiap baris harus lebih dari nol")
				}
				lines[i] = poLine{IngredientID: l.IngredientID, Name: l.Name, Unit: l.Unit, Qty: l.Qty, Price: in.Prices[i]}
				total += in.Prices[i]
			}
			po := db.Collection(colPO).NewDoc()
			if err := tx.Create(po, purchase{ID: po.ID, CafeID: u.CafeID, Supplier: in.Supplier, Status: "draft", Lines: lines, Total: total, CreatedAt: time.Now()}); err != nil {
				return err
			}
			return tx.Update(ref, []firestore.Update{{Path: "status", Value: "menjadi_po"}, {Path: "po_id", Value: po.ID}})
		}
		return errors.New("aksi tidak sesuai status permintaan")
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

// planReturn memvalidasi jumlah retur per baris dan menghitung nilainya (proporsional terhadap harga baris).
func planReturn(lines []poLine, qty []int) (value int64, total int, err error) {
	if len(qty) != len(lines) {
		return 0, 0, errors.New("jumlah retur tidak sesuai baris PO")
	}
	for i, l := range lines {
		q := qty[i]
		if q < 0 || q > l.Received-l.Returned {
			return 0, 0, errors.New("retur " + l.Name + " melebihi barang yang diterima")
		}
		if q > 0 {
			value += int64(math.Round(float64(l.Price) * float64(q) / float64(l.Qty)))
			total += q
		}
	}
	if total == 0 {
		return 0, 0, errors.New("isi jumlah yang diretur")
	}
	return value, total, nil
}

// ReturnPurchase: barang dikembalikan ke supplier. Stok berkurang (FIFO), tagihan supplier berkurang.
func (h H) ReturnPurchase(c *gin.Context) {
	var in struct {
		Qty    []int  `json:"qty" binding:"max=30"`
		Reason string `json:"reason" binding:"required,min=3,max=150"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi jumlah dan alasan retur")
		return
	}
	u, db := middleware.User(c), h.FB.Store
	ref := db.Collection(colPO).Doc(c.Param("id"))
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var p purchase
		if err != nil || snap.DataTo(&p) != nil || p.CafeID != u.CafeID {
			return errors.New("pesanan pembelian tidak ditemukan")
		}
		value, _, err := planReturn(p.Lines, in.Qty)
		if err != nil {
			return err
		}
		need := map[string]int{}
		for i, l := range p.Lines {
			need[l.IngredientID] += in.Qty[i]
		}
		items, takes := map[string]*ingredient{}, []func() error{}
		for id, q := range need {
			if q == 0 {
				continue
			}
			is, err := tx.Get(db.Collection(colIngredients).Doc(id))
			var m ingredient
			if err != nil || is.DataTo(&m) != nil {
				return errors.New("bahan tidak ditemukan")
			}
			if m.Stock < q {
				return errors.New("stok " + m.Name + " lebih sedikit dari jumlah retur")
			}
			take, err := h.takeFIFO(tx, u.CafeID, id, q)
			if err != nil {
				return err
			}
			items[id], takes = &m, append(takes, take)
		}
		for i := range p.Lines {
			p.Lines[i].Returned += in.Qty[i]
		}
		for id, m := range items {
			left := m.Stock - need[id]
			if err := tx.Update(db.Collection(colIngredients).Doc(id), []firestore.Update{{Path: "stock", Value: left}}); err != nil {
				return err
			}
			log := db.Collection(colMutations).NewDoc()
			if err := tx.Create(log, mutation{ID: log.ID, CafeID: u.CafeID, MenuName: m.Name, Type: "retur beli", Delta: -need[id],
				Balance: left, Note: p.Supplier + ": " + in.Reason, CreatedAt: time.Now()}); err != nil {
				return err
			}
		}
		for _, take := range takes {
			if err := take(); err != nil {
				return err
			}
		}
		return tx.Update(ref, []firestore.Update{{Path: "lines", Value: p.Lines}, {Path: "billed", Value: p.Billed - value}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

// SupplierRefund mencatat uang kembali dari supplier ketika pembayaran sudah melebihi tagihan setelah retur.
func (h H) SupplierRefund(c *gin.Context) {
	var in struct {
		Amount int64 `json:"amount" binding:"min=1"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi jumlah refund")
		return
	}
	u, db := middleware.User(c), h.FB.Store
	ref := db.Collection(colPO).Doc(c.Param("id"))
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var p purchase
		if err != nil || snap.DataTo(&p) != nil || p.CafeID != u.CafeID {
			return errors.New("pesanan pembelian tidak ditemukan")
		}
		if in.Amount > p.Paid-p.Billed {
			return errors.New("refund melebihi kelebihan bayar")
		}
		e := db.Collection(colFinance).NewDoc()
		if err := tx.Create(e, entry{ID: e.ID, CafeID: u.CafeID, Type: "pemasukan", Category: "Refund supplier", Amount: in.Amount,
			Receivable: true, Note: p.Supplier, CreatedBy: u.UID, CreatedAt: time.Now()}); err != nil {
			return err
		}
		return tx.Update(ref, []firestore.Update{{Path: "paid", Value: p.Paid - in.Amount}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
