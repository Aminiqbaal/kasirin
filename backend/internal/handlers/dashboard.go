package handlers

import (
	"net/http"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

type rank struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
}

func top(m map[string]int64, n int) []rank {
	list := []rank{}
	for k, v := range m {
		list = append(list, rank{k, v})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Value > list[j].Value })
	return list[:min(len(list), n)]
}

// Dashboard merangkum satu periode (WIB) beserta periode sebelumnya sebagai pembanding.
func (h H) Dashboard(c *gin.Context) {
	days, err := strconv.Atoi(c.DefaultQuery("days", "7"))
	if err != nil || days < 1 || days > 365 {
		fail(c, http.StatusBadRequest, "periode tidak valid")
		return
	}
	u := middleware.User(c)
	wib := time.FixedZone("WIB", 7*3600)
	now := time.Now().In(wib)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, wib).AddDate(0, 0, 1-days)
	before := start.AddDate(0, 0, -days)

	db := h.FB.Store
	byCafe := func(col, id string) ([]models.Order, error) {
		docs, err := db.Collection(col).Where("cafe_id", "==", id).Documents(c).GetAll()
		return decode[models.Order](docs), err
	}
	orders, e1 := byCafe(models.ColOrders, u.CafeID)
	entries, e2 := db.Collection(colFinance).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	menus, e3 := db.Collection(models.ColMenus).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	people, e4 := db.Collection(colCustomers).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	costs, e5 := h.costMap(c, u.CafeID)
	recipe, bundle, _ := h.cogsSets(c, u.CafeID)
	materials, _, e6 := h.kitchenData(c, u.CafeID)
	cafes, e7 := h.ownedCafes(c, u.UID)
	for _, err := range []error{e1, e2, e3, e4, e5, e6, e7} {
		if err != nil {
			fail(c, http.StatusInternalServerError, "gagal memuat dashboard")
			return
		}
	}

	paid := func(o models.Order, from time.Time) bool {
		return o.PaymentStatus == "paid" && o.Status != "batal" && o.PaidAt != nil && !o.PaidAt.Before(from)
	}
	var sales, previous, count, tax, cogs, commission, income, expense, inventory, receipts, credit int64
	series := make([]int64, days)
	items, methods := map[string]int64{}, map[string]int64{}
	recent := []models.Order{}
	for _, o := range orders {
		if !paid(o, before) {
			continue
		}
		if o.PaidAt.Before(start) {
			previous += o.Total
			continue
		}
		sales += o.Total
		count++
		tax += o.Tax
		commission += o.Commission
		credit += o.Credit
		if o.PaymentMethod == "split" {
			for _, p := range o.Payments {
				methods[p.Method] += p.Amount
			}
		} else {
			methods[o.PaymentMethod] += o.Total
		}
		if i := int(o.PaidAt.Sub(start).Hours() / 24); i >= 0 && i < days {
			series[i] += o.Total
		}
		for _, it := range o.Items {
			items[it.Name] += int64(it.Qty)
		}
		cogs += orderCOGS(o, costs, recipe, bundle)
		recent = append(recent, o)
	}
	sort.Slice(recent, func(i, j int) bool { return recent[i].PaidAt.After(*recent[j].PaidAt) })

	for _, e := range decode[entry](entries) {
		if e.CreatedAt.Before(start) {
			continue
		}
		if e.Type != "pengeluaran" {
			income += e.Amount
			if e.Receivable {
				receipts += e.Amount
			}
			continue
		}
		expense += e.Amount
		if e.Inventory {
			inventory += e.Amount
		}
	}

	low := []gin.H{}
	for _, m := range decode[models.Menu](menus) {
		if m.TrackStock && m.Stock <= m.MinStock {
			low = append(low, gin.H{"name": m.Name, "left": strconv.Itoa(m.Stock) + " " + m.Unit})
		}
	}
	for _, m := range materials {
		if m.Stock <= 0 || (m.ReorderPoint > 0 && m.Stock <= m.ReorderPoint) {
			low = append(low, gin.H{"name": m.Name, "left": "habis"})
		}
	}
	spend := map[string]int64{}
	for _, p := range decode[customer](people) {
		spend[p.Name+" · "+p.Phone] = p.TotalSpent
	}
	branches := map[string]int64{}
	for _, cafe := range cafes {
		list := orders
		if cafe.ID != u.CafeID {
			if list, err = byCafe(models.ColOrders, cafe.ID); err != nil {
				fail(c, http.StatusInternalServerError, "gagal memuat cabang")
				return
			}
		}
		branches[cafe.Name] += 0
		for _, o := range list {
			if paid(o, start) {
				branches[cafe.Name] += o.Total
			}
		}
	}

	labels := []string{}
	for i := range days {
		labels = append(labels, start.AddDate(0, 0, i).Format("2006-01-02"))
	}
	gross := sales - tax - cogs
	c.JSON(http.StatusOK, gin.H{
		"sales": sales, "previous": previous, "count": count, "gross": gross,
		"net":      gross - commission + (income - receipts) - (expense - inventory),
		"cash_in":  sales - credit - commission + income,
		"cash_out": expense,
		"labels":   labels, "series": series,
		"best": top(items, 5), "methods": top(methods, 5), "customers": top(spend, 5), "branches": top(branches, 20),
		"low": low, "recent": slices.Clip(recent[:min(len(recent), 8)]),
	})
}
