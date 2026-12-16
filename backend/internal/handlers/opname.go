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

const colOpnames = "opnames"

type opnameRow struct {
	Name    string `firestore:"name" json:"name"`
	System  int    `firestore:"system" json:"system"`
	Counted int    `firestore:"counted" json:"counted"`
	Value   int64  `firestore:"value" json:"value"` // negatif = rugi
}

type opname struct {
	CafeID    string      `firestore:"cafe_id" json:"-"`
	Note      string      `firestore:"note" json:"note"`
	Rows      []opnameRow `firestore:"rows" json:"rows"`
	Value     int64       `firestore:"value" json:"value"`
	CreatedAt time.Time   `firestore:"created_at" json:"created_at"`
}

func (h H) OpnameData(c *gin.Context) {
	u := middleware.User(c)
	menus, e1 := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	materials, _, e2 := h.kitchenData(c, u.CafeID)
	history, e3 := h.FB.Store.Collection(colOpnames).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	cafes, e4 := h.ownedCafes(c, u.UID)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat data opname")
		return
	}
	tracked := []models.Menu{}
	for _, m := range decode[models.Menu](menus) {
		if m.TrackStock {
			m.PhotoURL = ""
			tracked = append(tracked, m)
		}
	}
	others := []gin.H{}
	for _, x := range cafes {
		if x.ID != u.CafeID {
			others = append(others, gin.H{"id": x.ID, "name": x.Name})
		}
	}
	list := decode[opname](history)
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	c.JSON(http.StatusOK, gin.H{"menus": tracked, "ingredients": materials, "cafes": others, "history": list[:min(len(list), 10)]})
}

// SaveOpname menyamakan stok sistem dengan hitungan fisik dan menjurnal selisih nilainya.
func (h H) SaveOpname(c *gin.Context) {
	var in struct {
		Note   string `json:"note" binding:"max=150"`
		Counts []struct {
			Kind    string `json:"kind" binding:"oneof=menu bahan"`
			ID      string `json:"id" binding:"required,alphanum"`
			Counted int    `json:"counted" binding:"min=0,max=100000000"`
		} `json:"counts" binding:"required,min=1,max=100,dive"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi minimal satu hasil hitungan")
		return
	}
	cafeID, db := middleware.User(c).CafeID, h.FB.Store
	costs, err := h.costMap(c, cafeID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca harga modal")
		return
	}
	err = db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		record := opname{CafeID: cafeID, Note: in.Note, CreatedAt: time.Now()}
		writes := []func() error{}
		seen := map[string]bool{}
		for _, x := range in.Counts {
			if seen[x.ID] {
				return errors.New("barang tercatat dua kali")
			}
			seen[x.ID] = true
			col := models.ColMenus
			if x.Kind == "bahan" {
				col = colIngredients
			}
			ref := db.Collection(col).Doc(x.ID)
			snap, err := tx.Get(ref)
			if err != nil {
				return errors.New("barang tidak ditemukan")
			}
			var row opnameRow
			if x.Kind == "menu" {
				var m models.Menu
				if err := snap.DataTo(&m); err != nil || m.CafeID != cafeID {
					return errors.New("menu tidak ditemukan")
				}
				diff := x.Counted - m.Stock
				row = opnameRow{Name: m.Name, System: m.Stock, Counted: x.Counted, Value: costs[x.ID] * int64(diff)}
				if diff != 0 {
					writes = append(writes, func() error { return h.writeStock(tx, ref, m, "opname", diff, in.Note) })
				}
			} else {
				var m ingredient
				if err := snap.DataTo(&m); err != nil || m.CafeID != cafeID {
					return errors.New("bahan tidak ditemukan")
				}
				diff := x.Counted - m.Stock
				row = opnameRow{Name: m.Name, System: m.Stock, Counted: x.Counted, Value: int64(math.Round(m.UnitCost * float64(diff)))}
				if diff != 0 {
					writes = append(writes, func() error {
						if err := tx.Update(ref, []firestore.Update{{Path: "stock", Value: x.Counted}}); err != nil {
							return err
						}
						log := db.Collection(colMutations).NewDoc()
						return tx.Create(log, mutation{ID: log.ID, CafeID: cafeID, MenuName: m.Name, Type: "opname",
							Delta: diff, Balance: x.Counted, Note: in.Note, CreatedAt: time.Now()})
					})
				}
			}
			record.Rows = append(record.Rows, row)
			record.Value += row.Value
		}
		for _, w := range writes {
			if err := w(); err != nil {
				return err
			}
		}
		if record.Value != 0 {
			debit, credit, amount := "601", "120", -record.Value
			if record.Value > 0 {
				debit, credit, amount = "120", "601", record.Value
			}
			if err := tx.Create(db.Collection(colJournals).NewDoc(), journal{CafeID: cafeID, Date: time.Now(),
				Note: "Selisih stok opname", Debit: debit, Credit: credit, Amount: amount}); err != nil {
				return err
			}
		}
		return tx.Create(db.Collection(colOpnames).NewDoc(), record)
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

// Transfer memindahkan bahan ke cafe lain milik owner yang sama.
func (h H) Transfer(c *gin.Context) {
	var in struct {
		ID     string `json:"ingredient_id" binding:"required,alphanum"`
		Target string `json:"cafe_id" binding:"required,alphanum"`
		Qty    int    `json:"qty" binding:"min=1,max=100000000"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pilih bahan, cafe tujuan, dan jumlah")
		return
	}
	u, db := middleware.User(c), h.FB.Store
	cafes, err := h.ownedCafes(c, u.UID)
	names := map[string]string{}
	for _, x := range cafes {
		names[x.ID] = x.Name
	}
	if err != nil || names[in.Target] == "" || in.Target == u.CafeID {
		fail(c, http.StatusForbidden, "cafe tujuan tidak valid")
		return
	}
	col := db.Collection(colIngredients)
	err = db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		ref := col.Doc(in.ID)
		snap, err := tx.Get(ref)
		var src ingredient
		if err != nil || snap.DataTo(&src) != nil || src.CafeID != u.CafeID {
			return errors.New("bahan tidak ditemukan")
		}
		if src.Stock < in.Qty {
			return errors.New("stok bahan tidak cukup")
		}
		docs, err := tx.Documents(col.Where("cafe_id", "==", in.Target)).GetAll()
		if err != nil {
			return err
		}
		targetRef := col.NewDoc()
		dst := ingredient{ID: targetRef.ID, CafeID: in.Target, Name: src.Name, Unit: src.Unit}
		for _, x := range decode[ingredient](docs) {
			if x.Name == src.Name && x.Unit == src.Unit {
				dst, targetRef = x, col.Doc(x.ID)
				dst.CafeID = in.Target
			}
		}
		take, err := h.takeFIFO(tx, u.CafeID, in.ID, in.Qty)
		if err != nil {
			return err
		}
		value := int64(math.Round(src.UnitCost * float64(in.Qty)))
		old := math.Max(0, float64(dst.Stock))
		dst.UnitCost = (old*dst.UnitCost + float64(value)) / (old + float64(in.Qty))
		dst.Stock += in.Qty
		src.Stock -= in.Qty
		if err := tx.Set(ref, src); err != nil {
			return err
		}
		if err := tx.Set(targetRef, dst); err != nil {
			return err
		}
		if err := take(); err != nil {
			return err
		}
		nb := db.Collection(colBatches).NewDoc()
		if err := tx.Create(nb, stockBatch{ID: nb.ID, CafeID: in.Target, IngredientID: targetRef.ID, Name: src.Name, Qty: in.Qty,
			UnitCost: src.UnitCost, ReceivedAt: time.Now()}); err != nil {
			return err
		}
		sides := []struct {
			cafe, note, debit, credit string
			delta, balance            int
		}{
			{u.CafeID, "ke " + names[in.Target], "301", "120", -in.Qty, src.Stock},
			{in.Target, "dari " + names[u.CafeID], "120", "301", in.Qty, dst.Stock},
		}
		for _, s := range sides {
			log := db.Collection(colMutations).NewDoc()
			if err := tx.Create(log, mutation{ID: log.ID, CafeID: s.cafe, MenuName: src.Name, Type: "transfer",
				Delta: s.delta, Balance: s.balance, Note: s.note, CreatedAt: time.Now()}); err != nil {
				return err
			}
			if value > 0 {
				if err := tx.Create(db.Collection(colJournals).NewDoc(), journal{CafeID: s.cafe, Date: time.Now(),
					Note: "Transfer " + src.Name + " " + s.note, Debit: s.debit, Credit: s.credit, Amount: value}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
