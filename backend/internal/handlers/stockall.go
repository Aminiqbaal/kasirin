package handlers

import (
	"math"
	"net/http"
	"sort"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
)

type stockCell struct {
	Cafe      string `json:"cafe"`
	Kitchen   int    `json:"kitchen"`
	Warehouse int    `json:"warehouse"`
	Value     int64  `json:"value"`
}

type stockRow struct {
	Name  string      `json:"name"`
	Unit  string      `json:"unit"`
	Total int         `json:"total"`
	Value int64       `json:"value"`
	Cells []stockCell `json:"cells"`
}

// stockAllData menggabungkan stok bahan semua cafe milik owner (Dapur + gudang tambahan). Bahan disamakan lewat nama dan satuan.
func (h H) stockAllData(c *gin.Context, ownerUID string) ([]stockRow, error) {
	cafes, err := h.ownedCafes(c, ownerUID)
	if err != nil {
		return nil, err
	}
	rows := map[string]*stockRow{}
	for _, cafe := range cafes {
		materials, _, err := h.kitchenData(c, cafe.ID)
		if err != nil {
			return nil, err
		}
		docs, err := h.FB.Store.Collection(colWhStock).Where("cafe_id", "==", cafe.ID).Documents(c).GetAll()
		if err != nil {
			return nil, err
		}
		cells := map[string]*stockCell{}
		cell := func(name, unit string) (*stockRow, *stockCell) {
			key := name + "|" + unit
			if rows[key] == nil {
				rows[key] = &stockRow{Name: name, Unit: unit}
			}
			if cells[key] == nil {
				cells[key] = &stockCell{Cafe: cafe.Name}
				rows[key].Cells = append(rows[key].Cells, *cells[key])
			}
			return rows[key], cells[key]
		}
		_ = cell
		for _, m := range materials {
			row, ce := cell(m.Name, m.Unit)
			ce.Kitchen += m.Stock
			ce.Value += int64(math.Round(float64(m.Stock) * m.UnitCost))
			row.Total += m.Stock
			row.Value += int64(math.Round(float64(m.Stock) * m.UnitCost))
		}
		for _, w := range decode[whStock](docs) {
			row, ce := cell(w.Name, w.Unit)
			ce.Warehouse += w.Qty
			ce.Value += int64(math.Round(float64(w.Qty) * w.UnitCost))
			row.Total += w.Qty
			row.Value += int64(math.Round(float64(w.Qty) * w.UnitCost))
		}
		for key, ce := range cells { // simpan nilai akhir sel cafe ini ke baris
			r := rows[key]
			for i := range r.Cells {
				if r.Cells[i].Cafe == cafe.Name {
					r.Cells[i] = *ce
				}
			}
		}
	}
	out := make([]stockRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (h H) StockAll(c *gin.Context) {
	rows, err := h.stockAllData(c, middleware.User(c).UID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal menyusun laporan stok gabungan")
		return
	}
	c.JSON(http.StatusOK, rows)
}
