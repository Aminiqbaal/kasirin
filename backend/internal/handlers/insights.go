package handlers

import (
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

// linearForecast: regresi linear sederhana atas deret harian, dipakai memperkirakan hari-hari berikutnya.
func linearForecast(series []int64, ahead int) []int64 {
	n := float64(len(series))
	if n < 2 {
		return make([]int64, ahead)
	}
	var sx, sy, sxy, sxx float64
	for i, v := range series {
		x, y := float64(i), float64(v)
		sx, sy, sxy, sxx = sx+x, sy+y, sxy+x*y, sxx+x*x
	}
	slope := (n*sxy - sx*sy) / (n*sxx - sx*sx)
	intercept := (sy - slope*sx) / n
	out := make([]int64, ahead)
	for i := range out {
		out[i] = max(0, int64(math.Round(intercept+slope*(n+float64(i)))))
	}
	return out
}

type tally struct {
	Name    string  `json:"name"`
	Qty     int64   `json:"qty"`
	Revenue int64   `json:"revenue"`
	Margin  float64 `json:"margin"` // persen; -1 = harga modal belum diisi
	cogs    int64
}

func ranked(m map[string]*tally, margins bool) []tally {
	list := []tally{}
	for _, t := range m {
		t.Margin = -1
		if margins && t.cogs > 0 && t.Revenue > 0 {
			t.Margin = math.Round(float64(t.Revenue-t.cogs)*1000/float64(t.Revenue)) / 10
		}
		list = append(list, *t)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Revenue > list[j].Revenue })
	return list
}

func (h H) Insights(c *gin.Context) {
	days, err := strconv.Atoi(c.DefaultQuery("days", "30"))
	if err != nil || days < 7 || days > 365 {
		fail(c, http.StatusBadRequest, "periode 7 sampai 365 hari")
		return
	}
	u, db := middleware.User(c), h.FB.Store
	orderDocs, e1 := db.Collection(models.ColOrders).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	menuDocs, e2 := db.Collection(models.ColMenus).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	userDocs, e3 := db.Collection(models.ColUsers).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	peopleDocs, e4 := db.Collection(colCustomers).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	costs, e5 := h.costMap(c, u.CafeID)
	recipe, bundle, _ := h.cogsSets(c, u.CafeID)
	materials, _, e6 := h.kitchenData(c, u.CafeID)
	for _, err := range []error{e1, e2, e3, e4, e5, e6} {
		if err != nil {
			fail(c, http.StatusInternalServerError, "gagal memuat analitik")
			return
		}
	}

	wib := time.FixedZone("WIB", 7*3600)
	now := time.Now().In(wib)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, wib).AddDate(0, 0, 1-days)
	menus := map[string]models.Menu{}
	for _, m := range decode[models.Menu](menuDocs) {
		menus[m.ID] = m
	}
	names := map[string]string{}
	for _, p := range decode[models.User](userDocs) {
		names[p.UID] = p.Name
	}

	products, categories, staff := map[string]*tally{}, map[string]*tally{}, map[string]*tally{}
	series := make([]int64, days)
	lastBuy := map[string]time.Time{}
	var cogs int64
	bump := func(m map[string]*tally, key string, qty, revenue, cost int64) {
		if m[key] == nil {
			m[key] = &tally{Name: key}
		}
		m[key].Qty, m[key].Revenue, m[key].cogs = m[key].Qty+qty, m[key].Revenue+revenue, m[key].cogs+cost
	}
	for _, o := range decode[models.Order](orderDocs) {
		if o.PaymentStatus != "paid" || o.Status == "batal" || o.PaidAt == nil {
			continue
		}
		if o.CustomerPhone != "" && o.PaidAt.After(lastBuy[o.CustomerPhone]) {
			lastBuy[o.CustomerPhone] = *o.PaidAt
		}
		if o.PaidAt.Before(start) {
			continue
		}
		if i := int(o.PaidAt.Sub(start).Hours() / 24); i >= 0 && i < days {
			series[i] += o.Total
		}
		bump(staff, names[o.PaidBy], 1, o.Total, 0)
		perItem := itemCosts(o, costs, recipe, bundle) // HPP FIFO bila tercatat
		for i, it := range o.Items {
			rev, cost := it.Price*int64(it.Qty)-it.Discount, perItem[i]
			cogs += cost
			bump(products, it.Name, int64(it.Qty), rev, cost)
			cat := menus[it.MenuID].Category
			if cat == "" {
				cat = "Tanpa kategori"
			}
			bump(categories, cat, int64(it.Qty), rev, cost)
		}
	}

	slow := []tally{}
	var stockValue float64
	for id, m := range menus {
		if t := products[m.Name]; t == nil || t.Qty < 3 {
			q := int64(0)
			if t != nil {
				q = t.Qty
			}
			slow = append(slow, tally{Name: m.Name, Qty: q})
		}
		if m.TrackStock {
			stockValue += float64(m.Stock) * float64(costs[id])
		}
	}
	sort.Slice(slow, func(i, j int) bool { return slow[i].Qty < slow[j].Qty })
	for _, m := range materials {
		stockValue += float64(m.Stock) * m.UnitCost
	}
	turnover := 0.0
	if stockValue > 0 {
		turnover = math.Round(float64(cogs)/stockValue*10) / 10
	}

	segments := map[string]int{}
	clv := []rank{}
	for _, p := range decode[customer](peopleDocs) {
		last, bought := lastBuy[p.Phone]
		switch {
		case p.Visits == 0 || !bought:
			segments["Baru"]++
		case now.Sub(last) > 30*24*time.Hour:
			segments["Tidur"]++
		case p.Visits >= 5:
			segments["Setia"]++
		default:
			segments["Aktif"]++
		}
		clv = append(clv, rank{p.Name + " · " + p.Phone, p.TotalSpent})
	}
	sort.Slice(clv, func(i, j int) bool { return clv[i].Value > clv[j].Value })

	c.JSON(http.StatusOK, gin.H{
		"products": ranked(products, true)[:min(len(products), 10)], "categories": ranked(categories, true),
		"slow": slow[:min(len(slow), 10)], "staff": ranked(staff, false), "segments": segments, "clv": clv[:min(len(clv), 10)],
		"turnover": turnover, "stock_value": int64(stockValue),
		"history": series, "forecast": linearForecast(series, 7),
	})
}
