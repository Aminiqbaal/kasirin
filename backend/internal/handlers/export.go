package handlers

import (
	"strings"
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

// Export mengunduh data cafe sebagai berkas Excel. Jenis: penjualan, jurnal, stok, pelanggan.
func (h H) Export(c *gin.Context) {
	u, db := middleware.User(c), h.FB.Store
	kind, from, to := c.Query("type"), c.Query("from"), c.Query("to")
	if _, e1 := time.Parse("2006-01-02", from); e1 != nil || kind == "" {
		from = time.Now().In(wibZone).AddDate(0, 0, -30).Format("2006-01-02")
	}
	if _, e2 := time.Parse("2006-01-02", to); e2 != nil {
		to = time.Now().In(wibZone).Format("2006-01-02")
	}
	inRange := func(t time.Time) bool {
		d := t.In(wibZone).Format("2006-01-02")
		return d >= from && d <= to
	}
	var sheets []sheet
	switch kind {
	case "penjualan":
		orders, e1 := db.Collection(models.ColOrders).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
		users, e2 := db.Collection(models.ColUsers).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
		if e1 != nil || e2 != nil {
			fail(c, http.StatusInternalServerError, "gagal membaca penjualan")
			return
		}
		names := map[string]string{}
		for _, p := range decode[models.User](users) {
			names[p.UID] = p.Name
		}
		head := sheet{Name: "Transaksi", Rows: [][]any{{"Waktu bayar", "No. pesanan", "Meja", "Metode", "Kasir", "Diskon", "Layanan", "Pajak", "Total", "Pelanggan", "Promo"}}}
		items := sheet{Name: "Item", Rows: [][]any{{"No. pesanan", "Waktu bayar", "Menu", "Jumlah", "Harga satuan", "Subtotal"}}}
		list := decode[models.Order](orders)
		sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.Before(list[j].CreatedAt) })
		for _, o := range list {
			if o.PaymentStatus != "paid" || o.Status == "batal" || o.PaidAt == nil || !inRange(*o.PaidAt) {
				continue
			}
			at := o.PaidAt.In(wibZone).Format("2006-01-02 15:04")
			head.Rows = append(head.Rows, []any{at, o.ID, o.TableNumber, o.PaymentMethod, names[o.PaidBy], o.Discount, o.Service, o.Tax, o.Total, o.CustomerPhone, o.Promo})
			for _, it := range o.Items {
				items.Rows = append(items.Rows, []any{o.ID, at, it.Name, it.Qty, it.Price, it.Price*int64(it.Qty) - it.Discount})
			}
		}
		sheets = []sheet{head, items}
	case "jurnal":
		lines, err := h.journalData(c, u.CafeID)
		if err != nil {
			fail(c, http.StatusInternalServerError, "gagal menyusun jurnal")
			return
		}
		sort.Slice(lines, func(i, j int) bool { return lines[i].Date.Before(lines[j].Date) })
		rows := [][]any{{"Tanggal", "Keterangan", "Akun debit", "Akun kredit", "Jumlah"}}
		balance := map[string]int64{}
		for _, l := range lines {
			if d := l.Date.In(wibZone).Format("2006-01-02"); d > to {
				continue
			}
			balance[l.Debit] += l.Amount
			balance[l.Credit] -= l.Amount
			if inRange(l.Date) {
				rows = append(rows, []any{l.Date.In(wibZone).Format("2006-01-02 15:04"), l.Note, l.Debit + " " + accounts[l.Debit], l.Credit + " " + accounts[l.Credit], l.Amount})
			}
		}
		saldo := [][]any{{"Akun", "Nama", "Debit", "Kredit"}}
		codes := make([]string, 0, len(accounts))
		for code := range accounts {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		for _, code := range codes {
			if b := balance[code]; b > 0 {
				saldo = append(saldo, []any{code, accounts[code], b, 0})
			} else if b < 0 {
				saldo = append(saldo, []any{code, accounts[code], 0, -b})
			}
		}
		sheets = []sheet{{Name: "Jurnal", Rows: rows}, {Name: "Neraca saldo", Rows: saldo}}
	case "stok":
		materials, _, e1 := h.kitchenData(c, u.CafeID)
		batches, e2 := db.Collection(colBatches).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
		menus, e3 := db.Collection(models.ColMenus).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
		if e1 != nil || e2 != nil || e3 != nil {
			fail(c, http.StatusInternalServerError, "gagal membaca stok")
			return
		}
		bahan := [][]any{{"Bahan", "Satuan", "Stok", "Harga modal per satuan", "Titik pesan ulang", "Stok maksimum", "Nilai persediaan"}}
		for _, m := range materials {
			bahan = append(bahan, []any{m.Name, m.Unit, m.Stock, m.UnitCost, m.ReorderPoint, m.MaxStock, m.UnitCost * float64(m.Stock)})
		}
		bt := [][]any{{"Bahan", "Jumlah", "Harga modal per satuan", "Diterima", "Kedaluwarsa"}}
		for _, b := range decode[stockBatch](batches) {
			bt = append(bt, []any{b.Name, b.Qty, b.UnitCost, b.ReceivedAt.In(wibZone).Format("2006-01-02"), b.Expiry})
		}
		mn := [][]any{{"Menu", "Kategori / subkategori", "Harga", "Dilacak", "Stok", "Minimum", "Maksimum"}}
		for _, m := range decode[models.Menu](menus) {
			track := "tidak"
			if m.TrackStock {
				track = "ya"
			}
			mn = append(mn, []any{m.Name, strings.TrimSpace(m.Category + " / " + m.Subcategory), m.Price, track, m.Stock, m.MinStock, m.MaxStock})
		}
		sheets = []sheet{{Name: "Bahan", Rows: bahan}, {Name: "Batch", Rows: bt}, {Name: "Menu", Rows: mn}}
	case "stok-gabungan":
		rows, err := h.stockAllData(c, u.UID)
		if err != nil {
			fail(c, http.StatusInternalServerError, "gagal menyusun stok gabungan")
			return
		}
		sh := [][]any{{"Bahan", "Satuan", "Total", "Nilai", "Cafe", "Dapur", "Gudang", "Nilai cafe"}}
		for _, r := range rows {
			for i, cell := range r.Cells {
				if i == 0 {
					sh = append(sh, []any{r.Name, r.Unit, r.Total, r.Value, cell.Cafe, cell.Kitchen, cell.Warehouse, cell.Value})
				} else {
					sh = append(sh, []any{"", "", "", "", cell.Cafe, cell.Kitchen, cell.Warehouse, cell.Value})
				}
			}
		}
		sheets = []sheet{{Name: "Stok gabungan", Rows: sh}}
	case "pelanggan":
		docs, err := db.Collection(colCustomers).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
		if err != nil {
			fail(c, http.StatusInternalServerError, "gagal membaca pelanggan")
			return
		}
		tiers := h.tiers(c, u.CafeID)
		rows := [][]any{{"Nama", "Telepon", "Tingkat", "Poin", "Total belanja", "Kunjungan", "Piutang", "Tanggal lahir"}}
		for _, p := range decode[customer](docs) {
			rows = append(rows, []any{p.Name, p.Phone, tierFor(tiers, p.TotalSpent).Name, p.Points, p.TotalSpent, p.Visits, p.Debt, p.Birthday})
		}
		sheets = []sheet{{Name: "Pelanggan", Rows: rows}}
	default:
		fail(c, http.StatusBadRequest, "jenis ekspor tidak dikenal")
		return
	}
	data, err := buildXLSX(sheets)
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membuat berkas Excel")
		return
	}
	c.Header("Content-Disposition", `attachment; filename="kasirin-`+kind+`-`+to+`.xlsx"`)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}
