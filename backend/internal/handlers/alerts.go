package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

type alert struct {
	Level string `json:"level"` // info | warn | danger
	Text  string `json:"text"`
	Link  string `json:"link"`
}

// Alerts menyusun pemberitahuan dari data terkini. Kasir hanya melihat yang menyangkut kasir; owner melihat semuanya.
func (h H) Alerts(c *gin.Context) {
	u, db := middleware.User(c), h.FB.Store
	out := []alert{}
	add := func(level, text, link string) { out = append(out, alert{level, text, link}) }

	if docs, err := db.Collection(models.ColOrders).Where("cafe_id", "==", u.CafeID).Where("status", "==", "menunggu_pembayaran").Documents(c).GetAll(); err == nil && len(docs) > 0 {
		late := 0
		for _, o := range decode[models.Order](docs) {
			if time.Since(o.CreatedAt) > 15*time.Minute {
				late++
			}
		}
		if late > 0 {
			add("danger", fmt.Sprintf("%d pesanan menunggu pembayaran lebih dari 15 menit", late), "/kasir/dashboard")
		} else {
			add("info", fmt.Sprintf("%d pesanan menunggu pembayaran", len(docs)), "/kasir/dashboard")
		}
	}
	if u.Role != models.RoleOwner {
		c.JSON(http.StatusOK, h.filterAlerts(c, u.UID, out))
		return
	}

	low := 0
	if materials, _, err := h.kitchenData(c, u.CafeID); err == nil {
		for _, m := range materials {
			if m.Stock <= 0 || (m.ReorderPoint > 0 && m.Stock <= m.ReorderPoint) {
				low++
			}
		}
	}
	if docs, err := db.Collection(models.ColMenus).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll(); err == nil {
		for _, m := range decode[models.Menu](docs) {
			if m.TrackStock && m.Stock <= m.MinStock {
				low++
			}
		}
	}
	if low > 0 {
		add("warn", fmt.Sprintf("%d barang habis atau di bawah titik pesan ulang", low), "/owner/reorder")
	}

	today := time.Now().In(wibZone).Format("2006-01-02")
	week := time.Now().In(wibZone).AddDate(0, 0, 7).Format("2006-01-02")
	if docs, err := db.Collection(colBatches).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll(); err == nil {
		expired, soon := 0, 0
		for _, b := range decode[stockBatch](docs) {
			switch {
			case b.Expiry != "" && b.Expiry < today:
				expired++
			case b.Expiry != "" && b.Expiry <= week:
				soon++
			}
		}
		if expired > 0 {
			add("danger", fmt.Sprintf("%d batch bahan sudah kedaluwarsa", expired), "/owner/batches")
		}
		if soon > 0 {
			add("warn", fmt.Sprintf("%d batch bahan kedaluwarsa dalam 7 hari", soon), "/owner/batches")
		}
	}
	if snap, err := db.Collection(models.ColCafes).Doc(u.CafeID).Get(c); err == nil {
		var cafe models.Cafe
		if snap.DataTo(&cafe) == nil {
			if days := int(time.Until(cafe.SubscriptionEndDate).Hours() / 24); days <= 7 {
				level := "warn"
				if days <= 2 {
					level = "danger"
				}
				add(level, fmt.Sprintf("Langganan berakhir dalam %d hari", max(days, 0)), "/owner/subscription")
			}
		}
	}
	count := func(col, field, value string) int {
		docs, err := db.Collection(col).Where("cafe_id", "==", u.CafeID).Where(field, "==", value).Documents(c).GetAll()
		if err != nil {
			return 0
		}
		return len(docs)
	}
	if n := count(colPR, "status", "menunggu"); n > 0 {
		add("info", fmt.Sprintf("%d permintaan pembelian menunggu persetujuan", n), "/kasir/permintaan")
	}
	if n := count(colLeaves, "status", "menunggu"); n > 0 {
		add("info", fmt.Sprintf("%d pengajuan cuti menunggu keputusan", n), "/kasir/sdm")
	}
	if n := count(colContracts, "status", "aktif"); n > 0 {
		if docs, err := db.Collection(colContracts).Where("cafe_id", "==", u.CafeID).Where("status", "==", "aktif").Documents(c).GetAll(); err == nil {
			soon := 0
			for _, k := range decode[contract](docs) {
				if k.End != "" && k.End <= time.Now().In(wibZone).AddDate(0, 0, 30).Format("2006-01-02") {
					soon++
				}
			}
			if soon > 0 {
				add("warn", fmt.Sprintf("%d kontrak karyawan berakhir dalam 30 hari", soon), "/owner/hr")
			}
		}
	}
	if docs, err := db.Collection(colHooks).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll(); err == nil {
		for _, w := range decode[webhook](docs) {
			if w.LastStatus != "" && !strings.HasPrefix(w.LastStatus, "2") {
				add("warn", "Webhook gagal terkirim: "+w.URL, "/owner/integrations")
				break
			}
		}
	}
	c.JSON(http.StatusOK, h.filterAlerts(c, u.UID, out))
}
