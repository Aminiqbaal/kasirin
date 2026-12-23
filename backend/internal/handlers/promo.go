package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const colPromos = "promos"

type promo struct {
	ID       string `firestore:"id" json:"id"`
	CafeID   string `firestore:"cafe_id" json:"-"`
	Name     string `firestore:"name" json:"name" binding:"required,max=60"`
	Code     string `firestore:"code" json:"code" binding:"omitempty,alphanum,max=20"` // kosong = otomatis
	Type     string `firestore:"type" json:"type" binding:"oneof=percent amount b1g1"`
	Value    int64  `firestore:"value" json:"value" binding:"min=0"`
	Min      int64  `firestore:"min_purchase" json:"min_purchase" binding:"min=0"`
	MenuID   string `firestore:"menu_id" json:"menu_id"`
	FromDate string `firestore:"from_date" json:"from_date"`
	ToDate   string `firestore:"to_date" json:"to_date"`
	FromHour int    `firestore:"from_hour" json:"from_hour" binding:"min=0,max=23"`
	ToHour   int    `firestore:"to_hour" json:"to_hour" binding:"min=0,max=23"`
	Quota    int    `firestore:"quota" json:"quota" binding:"min=0"` // 0 = tanpa batas
	Used     int    `firestore:"used" json:"used"`
	Active   bool   `firestore:"active" json:"active"`
	BirthdayDays int `firestore:"birthday_days" json:"birthday_days" binding:"min=0,max=30"` // >0: hanya untuk member yang ulang tahunnya dalam ± hari ini
}

func (p promo) discount(items []models.OrderItem, subtotal int64, now time.Time, birthday string) int64 {
	if p.BirthdayDays > 0 && !withinBirthday(birthday, now, p.BirthdayDays) {
		return 0
	}
	wib := now.In(time.FixedZone("WIB", 7*3600))
	day, hour := wib.Format("2006-01-02"), wib.Hour()
	inHour := p.FromHour == p.ToHour ||
		(p.FromHour < p.ToHour && hour >= p.FromHour && hour < p.ToHour) ||
		(p.FromHour > p.ToHour && (hour >= p.FromHour || hour < p.ToHour))
	if !p.Active || !inHour || subtotal < p.Min || (p.Quota > 0 && p.Used >= p.Quota) ||
		(p.FromDate != "" && day < p.FromDate) || (p.ToDate != "" && day > p.ToDate) {
		return 0
	}
	var d int64
	switch p.Type {
	case "percent":
		d = subtotal * min(p.Value, 100) / 100
	case "amount":
		d = p.Value
	case "b1g1":
		qty, price := 0, int64(0)
		for _, it := range items {
			if it.MenuID == p.MenuID {
				qty, price = qty+it.Qty, it.Price
			}
		}
		d = int64(qty/2) * price
	}
	return max(0, min(d, subtotal-1))
}

// bestPromo memilih satu diskon terbesar dari promo otomatis dan voucher yang diketik.
func bestPromo(list []promo, code string, items []models.OrderItem, subtotal int64, now time.Time, birthday string) (*promo, int64, error) {
	var best *promo
	var value int64
	codeOK := code == ""
	for i, p := range list {
		if p.Code != "" && !strings.EqualFold(p.Code, code) {
			continue
		}
		d := p.discount(items, subtotal, now, birthday)
		if p.Code != "" && d > 0 {
			codeOK = true
		}
		if d > value {
			best, value = &list[i], d
		}
	}
	if !codeOK {
		return nil, 0, errors.New("voucher tidak berlaku")
	}
	return best, value, nil
}

// promoTx dipakai di dalam transaksi: membaca promo dan mengembalikan penambah kuota.
func (h H) promoTx(tx *firestore.Transaction, cafeID, code string, items []models.OrderItem, subtotal int64, phone string) (string, int64, func() error, error) {
	none := func() error { return nil }
	birthday := ""
	if phone != "" {
		if s, err := tx.Get(h.customerRef(cafeID, phone)); err == nil {
			var m customer
			if s.DataTo(&m) == nil {
				birthday = m.Birthday
			}
		}
	}
	docs, err := tx.Documents(h.FB.Store.Collection(colPromos).Where("cafe_id", "==", cafeID)).GetAll()
	if err != nil {
		return "", 0, none, err
	}
	p, value, err := bestPromo(decode[promo](docs), code, items, subtotal, time.Now(), birthday)
	if err != nil || p == nil {
		return "", 0, none, err
	}
	ref := h.FB.Store.Collection(colPromos).Doc(p.ID)
	return p.Name, value, func() error {
		return tx.Update(ref, []firestore.Update{{Path: "used", Value: firestore.Increment(1)}})
	}, nil
}

// Quote menampilkan diskon sebelum kasir menerima uang.
func (h H) Quote(c *gin.Context) {
	var in struct {
		Code  string `json:"code" binding:"max=20"`
		Channel string `json:"channel" binding:"omitempty,oneof=gofood grabfood shopeefood"`
		Member  bool   `json:"member"`
		Phone   string `json:"phone" binding:"omitempty,number,max=15"`
		Items []struct {
			MenuID string `json:"menu_id" binding:"required,alphanum"`
			Qty    int    `json:"qty" binding:"min=1,max=100"`
			Variant string `json:"variant" binding:"max=30"`
			Price int64 `json:"price" binding:"min=0,max=100000000"`
			DiscountPct int `json:"discount_pct" binding:"min=0,max=100"`
			Unit string `json:"unit" binding:"max=20"`
		} `json:"items" binding:"required,min=1,max=50,dive"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "keranjang tidak valid")
		return
	}
	cafeID := middleware.User(c).CafeID
	prices := map[string]int64{}
	if target := priceTarget(in.Channel, in.Member); target != "" {
		if snap, err := h.FB.Store.Collection(colPriceLists).Doc(cafeID + "_" + target).Get(c); err == nil {
			var pl priceList
			if snap.DataTo(&pl) == nil {
				prices = pl.Prices
			}
		}
	}
	items, subtotal := []models.OrderItem{}, int64(0)
	for _, it := range in.Items {
		snap, err := h.FB.Store.Collection(models.ColMenus).Doc(it.MenuID).Get(c)
		var m models.Menu
		if err != nil || snap.DataTo(&m) != nil || m.CafeID != cafeID {
			fail(c, http.StatusBadRequest, "menu tidak ditemukan")
			return
		}
		label, price, verr := pickVariant(m, it.Variant)
		if verr != nil {
			fail(c, http.StatusBadRequest, verr.Error())
			return
		}
		if it.Unit != "" {
			var uerr error
			if price, _, uerr = applyUnit(m, it.Unit, price, it.Qty); uerr != nil {
				fail(c, http.StatusBadRequest, uerr.Error())
				return
			}
		} else {
			price = applyPrice(prices, it.MenuID, m.Price, price)
		}
		if it.Price > 0 {
			if denied(c, "harga") {
				fail(c, http.StatusForbidden, "Anda tidak diizinkan mengubah harga")
				return
			}
			price = it.Price
		}
		disc := int64(0)
		if it.DiscountPct > 0 {
			if denied(c, "diskon") {
				fail(c, http.StatusForbidden, "Anda tidak diizinkan memberi diskon")
				return
			}
			disc = lineDiscount(price, it.Qty, it.DiscountPct)
		}
		items = append(items, models.OrderItem{MenuID: it.MenuID, Name: label, Price: price, Qty: it.Qty, Discount: disc})
		subtotal += price*int64(it.Qty) - disc
	}
	docs, err := h.FB.Store.Collection(colPromos).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca promo")
		return
	}
	birthday := ""
	if in.Phone != "" {
		if s, err := h.customerRef(cafeID, in.Phone).Get(c); err == nil {
			var m customer
			if s.DataTo(&m) == nil {
				birthday = m.Birthday
			}
		}
	}
	p, value, err := bestPromo(decode[promo](docs), in.Code, items, subtotal, time.Now(), birthday)
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	name := ""
	if p != nil {
		name = p.Name
	}
	c.JSON(http.StatusOK, gin.H{"discount": value, "name": name, "subtotal": subtotal})
}

func (h H) ListPromos(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	docs, err := h.FB.Store.Collection(colPromos).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	menus, merr := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil || merr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat promo")
		return
	}
	names := []gin.H{}
	for _, m := range decode[models.Menu](menus) {
		names = append(names, gin.H{"id": m.ID, "name": m.Name})
	}
	c.JSON(http.StatusOK, gin.H{"promos": decode[promo](docs), "menus": names})
}

func (h H) CreatePromo(c *gin.Context) {
	var p promo
	if c.ShouldBindJSON(&p) != nil || (p.Type == "b1g1" && p.MenuID == "") || (p.Type != "b1g1" && p.Value <= 0) {
		fail(c, http.StatusBadRequest, "data promo belum lengkap")
		return
	}
	ref := h.FB.Store.Collection(colPromos).NewDoc()
	p.ID, p.CafeID, p.Used, p.Active = ref.ID, middleware.User(c).CafeID, 0, true
	p.Code = strings.ToUpper(p.Code)
	_, err := ref.Create(c, p)
	done(c, err)
}

// ChangePromo: DELETE menghapus, POST membalik status aktif.
func (h H) ChangePromo(c *gin.Context) {
	ref := h.FB.Store.Collection(colPromos).Doc(c.Param("id"))
	snap, err := ref.Get(c)
	var p promo
	if err != nil || snap.DataTo(&p) != nil || p.CafeID != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "promo tidak ditemukan")
		return
	}
	if c.Request.Method == http.MethodDelete {
		_, err = ref.Delete(c)
	} else {
		_, err = ref.Update(c, []firestore.Update{{Path: "active", Value: !p.Active}})
	}
	done(c, err)
}
