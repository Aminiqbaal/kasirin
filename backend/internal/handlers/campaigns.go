package handlers

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

type campaign struct {
	Name         string  `json:"name"`
	Uses         int     `json:"uses"`
	Discount     int64   `json:"discount"`
	Revenue      int64   `json:"revenue"`
	AvgTicket    int64   `json:"avg_ticket"`
	Members      int     `json:"members"`       // pemakaian oleh member terdaftar
	NewCustomers int     `json:"new_customers"` // pesanan pertama member itu terjadi lewat promo ini
	Returned     int     `json:"returned"`      // member yang kembali belanja dalam 30 hari setelahnya
	ReturnPct    float64 `json:"return_pct"`
	Quota        int     `json:"quota"`
	Used         int     `json:"used"`
	Active       bool    `json:"active"`
}

// campaignStats menilai tiap promo/voucher (dikelompokkan lewat nama) pada pesanan lunas sejak `from`,
// dan menghitung rata-rata nilai pesanan tanpa promo sebagai pembanding.
func campaignStats(orders []models.Order, from time.Time) (list []campaign, baseline int64) {
	paid := []models.Order{}
	for _, o := range orders {
		if o.PaymentStatus == "paid" && o.Status != "batal" && o.PaidAt != nil {
			paid = append(paid, o)
		}
	}
	sort.Slice(paid, func(i, j int) bool { return paid[i].PaidAt.Before(*paid[j].PaidAt) })
	first := map[string]string{} // telepon -> id pesanan pertama
	byPhone := map[string][]time.Time{}
	for _, o := range paid {
		if o.CustomerPhone == "" {
			continue
		}
		if _, ok := first[o.CustomerPhone]; !ok {
			first[o.CustomerPhone] = o.ID
		}
		byPhone[o.CustomerPhone] = append(byPhone[o.CustomerPhone], *o.PaidAt)
	}
	groups := map[string]*campaign{}
	var plainSum int64
	plainN := 0
	for _, o := range paid {
		if o.PaidAt.Before(from) {
			continue
		}
		if o.Promo == "" {
			plainSum += o.Total
			plainN++
			continue
		}
		g := groups[o.Promo]
		if g == nil {
			g = &campaign{Name: o.Promo}
			groups[o.Promo] = g
		}
		off := o.PromoOff
		if off == 0 {
			off = o.Discount // pesanan lama belum mencatat potongan promo terpisah
		}
		g.Uses, g.Discount, g.Revenue = g.Uses+1, g.Discount+off, g.Revenue+o.Total
		if o.CustomerPhone == "" {
			continue
		}
		g.Members++
		if first[o.CustomerPhone] == o.ID {
			g.NewCustomers++
		}
		for _, t := range byPhone[o.CustomerPhone] {
			if t.After(*o.PaidAt) && t.Sub(*o.PaidAt) <= 30*24*time.Hour {
				g.Returned++
				break
			}
		}
	}
	for _, g := range groups {
		g.AvgTicket = g.Revenue / int64(g.Uses)
		if g.Members > 0 {
			g.ReturnPct = float64(g.Returned) * 100 / float64(g.Members)
		}
		list = append(list, *g)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Uses > list[j].Uses })
	if plainN > 0 {
		baseline = plainSum / int64(plainN)
	}
	return list, baseline
}

func (h H) Campaigns(c *gin.Context) {
	days, err := strconv.Atoi(c.DefaultQuery("days", "90"))
	if err != nil || days < 7 || days > 365 {
		fail(c, http.StatusBadRequest, "periode 7 sampai 365 hari")
		return
	}
	cafeID := middleware.User(c).CafeID
	orders, e1 := h.FB.Store.Collection(models.ColOrders).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	promos, e2 := h.FB.Store.Collection(colPromos).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat kampanye")
		return
	}
	list, baseline := campaignStats(decode[models.Order](orders), time.Now().AddDate(0, 0, -days))
	byName := map[string]promo{}
	for _, p := range decode[promo](promos) {
		byName[p.Name] = p
	}
	for i := range list {
		if p, ok := byName[list[i].Name]; ok {
			list[i].Quota, list[i].Used, list[i].Active = p.Quota, p.Used, p.Active
		}
	}
	c.JSON(http.StatusOK, gin.H{"campaigns": list, "baseline_ticket": baseline})
}
