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

const colBatches = "batches"

type stockBatch struct {
	ID           string    `firestore:"id" json:"id"`
	CafeID       string    `firestore:"cafe_id" json:"-"`
	IngredientID string    `firestore:"ingredient_id" json:"ingredient_id"`
	Name         string    `firestore:"name" json:"name"`
	Qty          int       `firestore:"qty" json:"qty"`
	UnitCost     float64   `firestore:"unit_cost" json:"unit_cost"`
	ReceivedAt   time.Time `firestore:"received_at" json:"received_at"`
	Expiry       string    `firestore:"expiry" json:"expiry"` // YYYY-MM-DD, kosong = tanpa kedaluwarsa
}

type cut struct {
	ID    string
	Left  int
	Taken int
	Cost  float64 // harga modal per satuan batch ini
}

// planFIFO: yang paling dekat kedaluwarsa dipakai dulu (FEFO), lalu yang paling lama diterima. Tanpa tanggal kedaluwarsa dipakai terakhir.
func planFIFO(list []stockBatch, qty int) []cut {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if (a.Expiry == "") != (b.Expiry == "") {
			return a.Expiry != ""
		}
		if a.Expiry != b.Expiry {
			return a.Expiry < b.Expiry
		}
		return a.ReceivedAt.Before(b.ReceivedAt)
	})
	var cuts []cut
	for _, b := range list {
		if qty <= 0 {
			break
		}
		take := min(qty, b.Qty)
		cuts = append(cuts, cut{b.ID, b.Qty - take, take, b.UnitCost})
		qty -= take
	}
	return cuts
}

// takeFIFOCost membaca batch, mengembalikan penulis pengurangannya dan biaya pengambilan menurut harga tiap batch.
// Bagian yang tidak punya batch dihargai dengan fallback (harga rata-rata bahan).
func (h H) takeFIFOCost(tx *firestore.Transaction, cafeID, ingredientID string, qty int, fallback float64) (func() error, int64, error) {
	noop := func() error { return nil }
	col := h.FB.Store.Collection(colBatches)
	docs, err := tx.Documents(col.Where("cafe_id", "==", cafeID).Where("ingredient_id", "==", ingredientID)).GetAll()
	if err != nil || qty <= 0 {
		return noop, 0, err
	}
	cuts := planFIFO(decode[stockBatch](docs), qty)
	var cost float64
	got := 0
	for _, x := range cuts {
		cost, got = cost+float64(x.Taken)*x.Cost, got+x.Taken
	}
	cost += float64(qty-got) * fallback
	return func() error {
		for _, x := range cuts {
			var err error
			if x.Left == 0 {
				err = tx.Delete(col.Doc(x.ID))
			} else {
				err = tx.Update(col.Doc(x.ID), []firestore.Update{{Path: "qty", Value: x.Left}})
			}
			if err != nil {
				return err
			}
		}
		return nil
	}, int64(math.Round(cost)), nil
}

func (h H) takeFIFO(tx *firestore.Transaction, cafeID, ingredientID string, qty int) (func() error, error) {
	w, _, err := h.takeFIFOCost(tx, cafeID, ingredientID, qty, 0)
	return w, err
}

func (h H) Batches(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	docs, err := h.FB.Store.Collection(colBatches).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	materials, _, merr := h.kitchenData(c, cafeID)
	if err != nil || merr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat batch")
		return
	}
	units, held := map[string]string{}, map[string]int{}
	for _, m := range materials {
		units[m.ID] = m.Unit
	}
	now := time.Now().In(wibZone)
	today, soon := now.Format("2006-01-02"), now.AddDate(0, 0, 7).Format("2006-01-02")
	list := decode[stockBatch](docs)
	sort.Slice(list, func(i, j int) bool {
		if (list[i].Expiry == "") != (list[j].Expiry == "") {
			return list[i].Expiry != ""
		}
		return list[i].Expiry < list[j].Expiry
	})
	rows, buckets := []gin.H{}, map[string]int64{"0-30 hari": 0, "31-60 hari": 0, "61-90 hari": 0, "> 90 hari": 0}
	var fifo, expired int64
	for _, b := range list {
		value := int64(math.Round(b.UnitCost * float64(b.Qty)))
		age := int(now.Sub(b.ReceivedAt).Hours() / 24)
		switch {
		case age <= 30:
			buckets["0-30 hari"] += value
		case age <= 60:
			buckets["31-60 hari"] += value
		case age <= 90:
			buckets["61-90 hari"] += value
		default:
			buckets["> 90 hari"] += value
		}
		state := "baik"
		if b.Expiry != "" && b.Expiry < today {
			state, expired = "kedaluwarsa", expired+value
		} else if b.Expiry != "" && b.Expiry <= soon {
			state = "segera"
		}
		fifo += value
		held[b.IngredientID] += b.Qty
		rows = append(rows, gin.H{"id": b.ID, "name": b.Name, "unit": units[b.IngredientID], "qty": b.Qty, "unit_cost": b.UnitCost,
			"days_old": age, "expiry": b.Expiry, "state": state, "value": value})
	}
	unbatched := []gin.H{}
	for _, m := range materials {
		if left := m.Stock - held[m.ID]; left > 0 {
			unbatched = append(unbatched, gin.H{"name": m.Name, "qty": left, "unit": m.Unit})
		}
	}
	c.JSON(http.StatusOK, gin.H{"batches": rows, "fifo_value": fifo, "expired_value": expired, "buckets": buckets, "unbatched": unbatched})
}

func (h H) SetExpiry(c *gin.Context) {
	var in struct {
		Expiry string `json:"expiry" binding:"omitempty,datetime=2006-01-02"`
	}
	ref := h.FB.Store.Collection(colBatches).Doc(c.Param("id"))
	snap, err := ref.Get(c)
	if c.ShouldBindJSON(&in) != nil || err != nil || snap.Data()["cafe_id"] != middleware.User(c).CafeID {
		fail(c, http.StatusBadRequest, "batch atau tanggal tidak valid")
		return
	}
	_, err = ref.Update(c, []firestore.Update{{Path: "expiry", Value: in.Expiry}})
	done(c, err)
}

// DiscardBatch membuang batch (mis. kedaluwarsa): stok berkurang dan nilainya dicatat sebagai beban.
func (h H) DiscardBatch(c *gin.Context) {
	u, db := middleware.User(c), h.FB.Store
	ref := db.Collection(colBatches).Doc(c.Param("id"))
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var b stockBatch
		if err != nil || snap.DataTo(&b) != nil || b.CafeID != u.CafeID {
			return errors.New("batch tidak ditemukan")
		}
		ingRef := db.Collection(colIngredients).Doc(b.IngredientID)
		is, err := tx.Get(ingRef)
		var ing ingredient
		if err != nil || is.DataTo(&ing) != nil {
			return errors.New("bahan tidak ditemukan")
		}
		left := max(0, ing.Stock-b.Qty)
		value := int64(math.Round(b.UnitCost * float64(b.Qty)))
		if err := tx.Delete(ref); err != nil {
			return err
		}
		if err := tx.Update(ingRef, []firestore.Update{{Path: "stock", Value: left}}); err != nil {
			return err
		}
		log := db.Collection(colMutations).NewDoc()
		if err := tx.Create(log, mutation{ID: log.ID, CafeID: u.CafeID, MenuName: ing.Name, Type: "buang",
			Delta: -b.Qty, Balance: left, Note: "batch " + b.Expiry, CreatedAt: time.Now()}); err != nil {
			return err
		}
		if value == 0 {
			return nil
		}
		return tx.Create(db.Collection(colJournals).NewDoc(), journal{CafeID: u.CafeID, Date: time.Now(),
			Note: "Buang " + ing.Name + " (batch)", Debit: "601", Credit: "120", Amount: value})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
