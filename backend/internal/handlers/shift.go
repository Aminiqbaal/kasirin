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
	"kasirin-backend/internal/models"
)

const (
	colShifts  = "shifts"
	colFinance = "finance_entries"
)

type shift struct {
	ID       string     `firestore:"id" json:"id"`
	CafeID   string     `firestore:"cafe_id" json:"cafe_id"`
	UserUID  string     `firestore:"user_uid" json:"user_uid"`
	UserName string     `firestore:"user_name" json:"user_name"`
	Status   string     `firestore:"status" json:"status"`
	OpenedAt time.Time  `firestore:"opened_at" json:"opened_at"`
	ClosedAt *time.Time `firestore:"closed_at" json:"closed_at"`
	Opening  int64      `firestore:"opening_cash" json:"opening_cash"`
	Expected int64      `firestore:"expected_cash" json:"expected_cash"`
	Actual   int64      `firestore:"actual_cash" json:"actual_cash"`
	Note     string     `firestore:"note" json:"note"`
}

type entry struct {
	ID        string    `firestore:"id" json:"id"`
	CafeID    string    `firestore:"cafe_id" json:"cafe_id"`
	Type      string    `firestore:"type" json:"type"`
	Category  string    `firestore:"category" json:"category"`
	Amount    int64     `firestore:"amount" json:"amount"`
	Cash      bool      `firestore:"cash" json:"cash"`
	Inventory bool      `firestore:"inventory" json:"inventory"`
	Receivable bool `firestore:"receivable" json:"receivable"`
	Note      string    `firestore:"note" json:"note"`
	CreatedBy string    `firestore:"created_by" json:"created_by"`
	CreatedAt time.Time `firestore:"created_at" json:"created_at"`
}

func decode[T any](docs []*firestore.DocumentSnapshot) []T {
	list := []T{}
	for _, d := range docs {
		var v T
		if d.DataTo(&v) == nil {
			list = append(list, v)
		}
	}
	return list
}

// Shifts: owner melihat semua shift kafenya, kasir hanya miliknya.
func (h H) Shifts(c *gin.Context) {
	u := middleware.User(c)
	docs, err := h.FB.Store.Collection(colShifts).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat shift")
		return
	}
	var open *shift
	history := []shift{}
	for _, s := range decode[shift](docs) {
		if s.UserUID == u.UID && s.Status == "open" {
			open = &s
		}
		if s.Status == "closed" && (u.Role == models.RoleOwner || s.UserUID == u.UID) {
			history = append(history, s)
		}
	}
	sort.Slice(history, func(i, j int) bool { return history[i].OpenedAt.After(history[j].OpenedAt) })
	c.JSON(http.StatusOK, gin.H{"open": open, "history": history[:min(len(history), 30)]})
}

func (h H) OpenShift(c *gin.Context) {
	var in struct {
		Opening int64 `json:"opening_cash" binding:"min=0"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "modal awal tidak valid")
		return
	}
	u := middleware.User(c)
	col := h.FB.Store.Collection(colShifts)
	err := h.FB.Store.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		open, err := tx.Documents(col.Where("user_uid", "==", u.UID).Where("status", "==", "open")).GetAll()
		if err != nil {
			return err
		}
		if len(open) > 0 {
			return errors.New("shift sudah dibuka")
		}
		ref := col.NewDoc()
		return tx.Create(ref, shift{ID: ref.ID, CafeID: u.CafeID, UserUID: u.UID, UserName: u.Name,
			Status: "open", OpenedAt: time.Now(), Opening: in.Opening})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

// CloseShift menghitung kas seharusnya: modal + penjualan tunai + kas masuk - kas keluar.
func (h H) CloseShift(c *gin.Context) {
	var in struct {
		Actual int64  `json:"actual_cash" binding:"min=0"`
		Note   string `json:"note" binding:"max=200"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "data tidak valid")
		return
	}
	u := middleware.User(c)
	db := h.FB.Store
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		open, err := tx.Documents(db.Collection(colShifts).Where("user_uid", "==", u.UID).Where("status", "==", "open")).GetAll()
		if err != nil || len(open) == 0 {
			return errors.New("belum ada shift terbuka")
		}
		var s shift
		if err := open[0].DataTo(&s); err != nil {
			return err
		}
		orders, err := tx.Documents(db.Collection(models.ColOrders).Where("paid_by", "==", u.UID)).GetAll()
		if err != nil {
			return err
		}
		entries, err := tx.Documents(db.Collection(colFinance).Where("created_by", "==", u.UID)).GetAll()
		if err != nil {
			return err
		}
		expected := s.Opening
		for _, o := range decode[models.Order](orders) {
			if cashOf(o) > 0 && o.PaymentStatus == "paid" && o.PaidAt != nil && !o.PaidAt.Before(s.OpenedAt) {
				expected += cashOf(o)
			}
		}
		for _, e := range decode[entry](entries) {
			if e.Cash && !e.CreatedAt.Before(s.OpenedAt) {
				if e.Type == "pengeluaran" {
					expected -= e.Amount
				} else {
					expected += e.Amount
				}
			}
		}
		return tx.Update(open[0].Ref, []firestore.Update{{Path: "status", Value: "closed"}, {Path: "closed_at", Value: time.Now()},
			{Path: "expected_cash", Value: expected}, {Path: "actual_cash", Value: in.Actual}, {Path: "note", Value: in.Note}})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

func (h H) AddEntry(c *gin.Context) {
	var in struct {
		Type     string `json:"type" binding:"required,oneof=pemasukan pengeluaran"`
		Category string `json:"category" binding:"required,max=50"`
		Amount   int64  `json:"amount" binding:"min=1"`
		Cash     bool   `json:"cash"`
		Inventory bool  `json:"inventory"`
		Note     string `json:"note" binding:"max=200"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "kategori dan jumlah wajib diisi")
		return
	}
	if denied(c, "keuangan") {
		fail(c, http.StatusForbidden, "Anda tidak diizinkan mencatat keuangan")
		return
	}
	u := middleware.User(c)
	ref := h.FB.Store.Collection(colFinance).NewDoc()
	_, err := ref.Create(c, entry{ID: ref.ID, CafeID: u.CafeID, Type: in.Type, Category: in.Category,
		Amount: in.Amount, Cash: in.Cash, Inventory: in.Inventory, Note: in.Note, CreatedBy: u.UID, CreatedAt: time.Now()})
	done(c, err)
}

// CashFlow merangkum arus kas per rentang tanggal (WIB). Bukan laba rugi.
func (h H) CashFlow(c *gin.Context) {
	cafe := middleware.User(c).CafeID
	from, to := c.Query("from"), c.Query("to")
	orders, err := h.FB.Store.Collection(models.ColOrders).Where("cafe_id", "==", cafe).Documents(c).GetAll()
	docs, ferr := h.FB.Store.Collection(colFinance).Where("cafe_id", "==", cafe).Documents(c).GetAll()
	if err != nil || ferr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat arus kas")
		return
	}
	wib := time.FixedZone("WIB", 7*3600)
	inRange := func(t time.Time) bool {
		d := t.In(wib).Format("2006-01-02")
		return d >= from && d <= to
	}
	costs, cerr := h.costMap(c, cafe)
	recipe, bundle, _ := h.cogsSets(c, cafe)
	if cerr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat harga modal")
		return
	}
	var sales, income, expense, tax, cogs, inventory, commission, credit, receipts int64
	for _, o := range decode[models.Order](orders) {
		if o.PaymentStatus == "paid" && o.Status != "batal" && o.PaidAt != nil && inRange(*o.PaidAt) {
			sales += o.Total
			tax += o.Tax
			commission += o.Commission
			credit += o.Credit
			cogs += orderCOGS(o, costs, recipe, bundle)
		}
	}
	entries := []entry{}
	for _, e := range decode[entry](docs) {
		if !inRange(e.CreatedAt) {
			continue
		}
		entries = append(entries, e)
		if e.Type == "pengeluaran" {
			expense += e.Amount
			if e.Inventory {
				inventory += e.Amount
			}
		} else {
			income += e.Amount
			if e.Receivable {
				receipts += e.Amount
			}
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].CreatedAt.After(entries[j].CreatedAt) })
	c.JSON(http.StatusOK, gin.H{"sales": sales, "income": income, "expense": expense,
		"net": sales - credit - commission + income - expense, "commission": commission, "tax": tax, "cogs": cogs,
		"profit": sales - tax - cogs - commission + (income - receipts) - (expense - inventory), "entries": entries})
}
