package handlers

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
)

const colQuotes = "supplier_quotes"

type quoteLine struct {
	IngredientID string `firestore:"ingredient_id" json:"ingredient_id" binding:"required,alphanum"`
	Name         string `firestore:"name" json:"name"`
	Unit         string `firestore:"unit" json:"unit"`
	Qty          int    `firestore:"qty" json:"qty" binding:"min=1,max=100000000"`
	Price        int64  `firestore:"price" json:"price" binding:"min=1"` // total harga untuk Qty itu
}

type quote struct {
	ID         string      `firestore:"id" json:"id"`
	CafeID     string      `firestore:"cafe_id" json:"-"`
	Supplier   string      `firestore:"supplier" json:"supplier" binding:"required,max=60"`
	ValidUntil string      `firestore:"valid_until" json:"valid_until" binding:"datetime=2006-01-02"`
	Note       string      `firestore:"note" json:"note" binding:"max=150"`
	Lines      []quoteLine `firestore:"lines" json:"lines" binding:"required,min=1,max=30,dive"`
	Status     string      `firestore:"status" json:"status"` // aktif | dipilih
	POID       string      `firestore:"po_id" json:"po_id"`
	CreatedAt  time.Time   `firestore:"created_at" json:"created_at"`
}

func (h H) Quotes(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	docs, err := h.FB.Store.Collection(colQuotes).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	materials, _, merr := h.kitchenData(c, cafeID)
	if err != nil || merr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat penawaran")
		return
	}
	list := decode[quote](docs)
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	c.JSON(http.StatusOK, gin.H{"quotes": list[:min(len(list), 60)], "ingredients": materials, "today": time.Now().In(wibZone).Format("2006-01-02")})
}

func (h H) CreateQuote(c *gin.Context) {
	var in quote
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi supplier, masa berlaku, dan minimal satu bahan beserta harganya")
		return
	}
	cafeID := middleware.User(c).CafeID
	materials, _, err := h.kitchenData(c, cafeID)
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
	ref := h.FB.Store.Collection(colQuotes).NewDoc()
	in.ID, in.CafeID, in.Status, in.CreatedAt = ref.ID, cafeID, "aktif", time.Now()
	_, err = ref.Create(c, in)
	done(c, err)
}

// QuoteToPO membuat PO draft dari penawaran yang masih berlaku. Penawaran lalu ditandai dipilih.
func (h H) QuoteToPO(c *gin.Context) {
	u, db := middleware.User(c), h.FB.Store
	ref := db.Collection(colQuotes).Doc(c.Param("id"))
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var q quote
		if err != nil || snap.DataTo(&q) != nil || q.CafeID != u.CafeID {
			return errors.New("penawaran tidak ditemukan")
		}
		if q.Status != "aktif" || q.ValidUntil < time.Now().In(wibZone).Format("2006-01-02") {
			return errors.New("penawaran sudah dipilih atau kedaluwarsa")
		}
		lines := make([]poLine, len(q.Lines))
		var total int64
		for i, l := range q.Lines {
			lines[i] = poLine{IngredientID: l.IngredientID, Name: l.Name, Unit: l.Unit, Qty: l.Qty, Price: l.Price}
			total += l.Price
		}
		po := db.Collection(colPO).NewDoc()
		if err := tx.Create(po, purchase{ID: po.ID, CafeID: u.CafeID, Supplier: q.Supplier, Status: "draft", Lines: lines, Total: total, CreatedAt: time.Now()}); err != nil {
			return err
		}
		return tx.Update(ref, []firestore.Update{{Path: "status", Value: "dipilih"}, {Path: "po_id", Value: po.ID}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

func (h H) DeleteQuote(c *gin.Context) {
	ref := h.FB.Store.Collection(colQuotes).Doc(c.Param("id"))
	snap, err := ref.Get(c)
	if err != nil || snap.Data()["cafe_id"] != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "penawaran tidak ditemukan")
		return
	}
	_, err = ref.Delete(c)
	done(c, err)
}
