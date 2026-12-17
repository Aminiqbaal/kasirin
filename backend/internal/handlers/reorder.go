package handlers

import (
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

// suggestQty: jumlah yang perlu dipesan agar stok (termasuk yang sudah dipesan) mencapai stok maksimum.
func suggestQty(stock, onOrder, max int) int {
	if max <= 0 {
		return 0
	}
	return max - stock - onOrder
}

func (h H) Reorder(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	materials, _, e1 := h.kitchenData(c, cafeID)
	menuDocs, e2 := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	poDocs, e3 := h.FB.Store.Collection(colPO).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil || e3 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat stok")
		return
	}
	onOrder := map[string]int{}
	for _, p := range decode[purchase](poDocs) {
		if p.Status == "diterima" {
			continue
		}
		for _, l := range p.Lines {
			onOrder[l.IngredientID] += max(0, l.Qty-l.Received)
		}
	}
	type row struct {
		Kind      string `json:"kind"`
		ID        string `json:"id"`
		Name      string `json:"name"`
		Unit      string `json:"unit"`
		Stock     int    `json:"stock"`
		Reorder   int    `json:"reorder_point"`
		Max       int    `json:"max_stock"`
		OnOrder   int    `json:"on_order"`
		Suggested int    `json:"suggested"`
		State     string `json:"state"` // pesan | berlebih | aman
	}
	rows := []row{}
	add := func(kind, id, name, unit string, stock, reorder, maxStock, ordered int) {
		r := row{kind, id, name, unit, stock, reorder, maxStock, ordered, 0, "aman"}
		switch {
		case reorder > 0 && stock+ordered <= reorder:
			r.State, r.Suggested = "pesan", max(0, suggestQty(stock, ordered, maxStock))
		case maxStock > 0 && stock > maxStock:
			r.State = "berlebih"
		}
		rows = append(rows, r)
	}
	for _, m := range materials {
		add("bahan", m.ID, m.Name, m.Unit, m.Stock, m.ReorderPoint, m.MaxStock, onOrder[m.ID])
	}
	for _, m := range decode[models.Menu](menuDocs) {
		if m.TrackStock {
			add("menu", m.ID, m.Name, m.Unit, m.Stock, m.ReorderPoint, m.MaxStock, 0)
		}
	}
	rank := map[string]int{"pesan": 0, "berlebih": 1, "aman": 2} // yang perlu tindakan tampil dulu
	sort.SliceStable(rows, func(i, j int) bool { return rank[rows[i].State] < rank[rows[j].State] })
	c.JSON(http.StatusOK, rows)
}

func (h H) SaveLimits(c *gin.Context) {
	var in struct {
		Kind    string `json:"kind" binding:"oneof=bahan menu"`
		ID      string `json:"id" binding:"required,alphanum"`
		Reorder int    `json:"reorder_point" binding:"min=0,max=100000000"`
		Max     int    `json:"max_stock" binding:"min=0,max=100000000"`
	}
	if c.ShouldBindJSON(&in) != nil || (in.Max > 0 && in.Max < in.Reorder) {
		fail(c, http.StatusBadRequest, "stok maksimum tidak boleh lebih kecil dari titik pesan ulang")
		return
	}
	col := colIngredients
	if in.Kind == "menu" {
		col = models.ColMenus
	}
	ref := h.FB.Store.Collection(col).Doc(in.ID)
	snap, err := ref.Get(c)
	if err != nil || snap.Data()["cafe_id"] != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "barang tidak ditemukan")
		return
	}
	_, err = ref.Update(c, []firestore.Update{{Path: "reorder_point", Value: in.Reorder}, {Path: "max_stock", Value: in.Max}})
	done(c, err)
}

// ReorderRequest membuat satu permintaan pembelian dari semua saran pemesanan bahan.
func (h H) ReorderRequest(c *gin.Context) {
	u := middleware.User(c)
	cafeID := u.CafeID
	materials, _, e1 := h.kitchenData(c, cafeID)
	poDocs, e2 := h.FB.Store.Collection(colPO).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat stok")
		return
	}
	onOrder := map[string]int{}
	for _, p := range decode[purchase](poDocs) {
		if p.Status != "diterima" {
			for _, l := range p.Lines {
				onOrder[l.IngredientID] += max(0, l.Qty-l.Received)
			}
		}
	}
	lines := []prLine{}
	for _, m := range materials {
		if m.ReorderPoint > 0 && m.Stock+onOrder[m.ID] <= m.ReorderPoint {
			if q := suggestQty(m.Stock, onOrder[m.ID], m.MaxStock); q > 0 {
				lines = append(lines, prLine{IngredientID: m.ID, Name: m.Name, Unit: m.Unit, Qty: q})
			}
		}
	}
	if len(lines) == 0 {
		fail(c, http.StatusConflict, "tidak ada bahan yang perlu dipesan (atur stok maksimum dulu)")
		return
	}
	ref := h.FB.Store.Collection(colPR).NewDoc()
	_, err := ref.Create(c, purchaseRequest{ID: ref.ID, CafeID: cafeID, UserUID: u.UID, UserName: u.Name,
		Note: "Saran otomatis dari titik pesan ulang", Lines: lines, Status: "menunggu", CreatedAt: time.Now()})
	done(c, err)
}

