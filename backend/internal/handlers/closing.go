package handlers

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
)

const (
	colPeriods = "periods"
	colClears  = "bank_clears"
)

var wibZone = time.FixedZone("WIB", 7*3600)

type period struct {
	CafeID   string           `firestore:"cafe_id" json:"-"`
	Month    string           `firestore:"month" json:"month"`
	Closed   bool             `firestore:"closed" json:"closed"`
	ClosedBy string           `firestore:"closed_by" json:"closed_by"`
	ClosedAt time.Time        `firestore:"closed_at" json:"closed_at"`
	Revenue  int64            `firestore:"revenue" json:"revenue"`
	Expense  int64            `firestore:"expense" json:"expense"`
	Profit   int64            `firestore:"profit" json:"profit"`
	Balances map[string]int64 `firestore:"balances" json:"balances"`
}

// periodClosed true bila bulan itu sudah ditutup. Dipakai untuk menolak perubahan ke masa lalu.
func (h H) periodClosed(ctx context.Context, cafeID, month string) bool {
	snap, err := h.FB.Store.Collection(colPeriods).Doc(cafeID + "_" + month).Get(ctx)
	var p period
	return err == nil && snap.DataTo(&p) == nil && p.Closed
}

func (h H) Periods(c *gin.Context) {
	docs, err := h.FB.Store.Collection(colPeriods).Where("cafe_id", "==", middleware.User(c).CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat periode")
		return
	}
	list := decode[period](docs)
	sort.Slice(list, func(i, j int) bool { return list[i].Month > list[j].Month })
	c.JSON(http.StatusOK, list)
}

// PeriodAction: close menyimpan ringkasan bulan itu dan mengunci perubahan; reopen membukanya kembali (tercatat di audit log).
func (h H) PeriodAction(c *gin.Context) {
	month, action, u := c.Param("month"), c.Param("action"), middleware.User(c)
	if _, err := time.Parse("2006-01", month); err != nil || (action != "close" && action != "reopen") {
		fail(c, http.StatusBadRequest, "bulan atau aksi tidak valid")
		return
	}
	ref := h.FB.Store.Collection(colPeriods).Doc(u.CafeID + "_" + month)
	if action == "reopen" {
		_, err := ref.Update(c, []firestore.Update{{Path: "closed", Value: false}})
		if err == nil {
			err = h.deleteClosing(c, u.CafeID, month) // jurnal penutup dihapus agar periode bisa dikoreksi
		}
		done(c, err)
		return
	}
	if h.periodClosed(c, u.CafeID, month) {
		fail(c, http.StatusConflict, "periode ini sudah ditutup")
		return
	}
	if month >= time.Now().In(wibZone).Format("2006-01") {
		fail(c, http.StatusConflict, "hanya bulan yang sudah lewat yang bisa ditutup")
		return
	}
	lines, err := h.journalData(c, u.CafeID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal menyusun pembukuan")
		return
	}
	p := period{CafeID: u.CafeID, Month: month, Closed: true, ClosedBy: u.Name, ClosedAt: time.Now(), Balances: map[string]int64{}}
	for _, l := range lines {
		if l.Closing != "" {
			continue
		}
		m := l.Date.In(wibZone).Format("2006-01")
		if m > month {
			continue
		}
		p.Balances[l.Debit] += l.Amount
		p.Balances[l.Credit] -= l.Amount
		if m == month {
			for acct, sign := range map[string]int64{l.Debit: 1, l.Credit: -1} {
				switch acct[0] {
				case '4':
					p.Revenue -= sign * l.Amount
				case '5', '6':
					p.Expense += sign * l.Amount
				}
			}
		}
	}
	p.Profit = p.Revenue - p.Expense
	_, err = ref.Set(c, p)
	if err == nil {
		err = h.writeClosing(c, u.CafeID, month, lines)
	}
	done(c, err)
}

// journalKey memberi kunci stabil untuk satu baris jurnal; n membedakan baris yang persis sama.
func journalKey(l journal, n int) string {
	sum := sha1.Sum([]byte(l.Date.UTC().Format(time.RFC3339Nano) + "|" + l.Note + "|" + l.Debit + "|" + l.Credit + "|" + strconv.FormatInt(l.Amount, 10)))
	return hex.EncodeToString(sum[:8]) + "x" + strconv.Itoa(n)
}

type bankLine struct {
	Key     string    `json:"key"`
	Date    time.Time `json:"date"`
	Note    string    `json:"note"`
	Amount  int64     `json:"amount"` // positif = uang masuk
	Cleared bool      `json:"cleared"`
}

// bankView menampilkan mutasi satu akun (mis. 102 Bank) beserta status cocok dengan rekening koran.
func (h H) bankView(c *gin.Context, cafeID, acct, from, to string, lines []journal) {
	docs, err := h.FB.Store.Collection(colClears).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil || accounts[acct] == "" {
		fail(c, http.StatusInternalServerError, "gagal memuat rekonsiliasi")
		return
	}
	cleared := map[string]bool{}
	for _, d := range docs {
		if k, ok := d.Data()["key"].(string); ok {
			cleared[k] = true
		}
	}
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		if !a.Date.Equal(b.Date) {
			return a.Date.Before(b.Date)
		}
		return a.Note+a.Debit+a.Credit < b.Note+b.Debit+b.Credit
	})
	seen := map[string]int{}
	out := []bankLine{}
	var book, matched int64
	for _, l := range lines {
		if l.Debit != acct && l.Credit != acct {
			continue
		}
		base := journalKey(l, 0)
		seen[base]++
		key := journalKey(l, seen[base])
		signed := l.Amount
		if l.Credit == acct {
			signed = -l.Amount
		}
		day := l.Date.In(wibZone).Format("2006-01-02")
		if day > to {
			continue
		}
		book += signed
		if cleared[key] {
			matched += signed
		}
		if !cleared[key] || day >= from {
			out = append(out, bankLine{Key: key, Date: l.Date, Note: l.Note, Amount: signed, Cleared: cleared[key]})
		}
	}
	c.JSON(http.StatusOK, gin.H{"lines": out, "book": book, "cleared": matched, "account": accounts[acct]})
}

func (h H) ClearBank(c *gin.Context) {
	var in struct {
		Keys    []string `json:"keys" binding:"required,min=1,max=200,dive,alphanum,max=40"`
		Cleared bool     `json:"cleared"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pilih baris yang valid")
		return
	}
	cafeID := middleware.User(c).CafeID
	batch := h.FB.Store.Batch()
	for _, k := range in.Keys {
		ref := h.FB.Store.Collection(colClears).Doc(cafeID + "_" + k)
		if in.Cleared {
			batch.Set(ref, map[string]interface{}{"cafe_id": cafeID, "key": k})
		} else {
			batch.Delete(ref)
		}
	}
	_, err := batch.Commit(c)
	if err != nil {
		err = errors.New("gagal menyimpan")
	}
	done(c, err)
}
