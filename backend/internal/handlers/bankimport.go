package handlers

import (
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
)

type stmtLine struct {
	Date   time.Time `json:"date"`
	Desc   string    `json:"desc"`
	Amount int64     `json:"amount"` // positif = uang masuk
}

// parseAmount membaca angka gaya Indonesia (1.500.000,00) maupun gaya internasional (1,500,000.00).
func parseAmount(raw string) (int64, bool) {
	s := strings.NewReplacer("Rp", "", "rp", "", " ", "", "IDR", "").Replace(strings.TrimSpace(raw))
	neg := strings.HasPrefix(s, "-") || (strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"))
	s = strings.Trim(s, "-+()")
	if s == "" {
		return 0, false
	}
	dot, comma := strings.LastIndex(s, "."), strings.LastIndex(s, ",")
	dec := -1
	switch {
	case dot >= 0 && comma >= 0:
		dec = max(dot, comma)
	case comma >= 0 && strings.Count(s, ",") == 1 && len(s)-comma-1 == 2:
		dec = comma
	case dot >= 0 && strings.Count(s, ".") == 1 && len(s)-dot-1 == 2:
		dec = dot
	}
	whole, frac := s, ""
	if dec >= 0 {
		whole, frac = s[:dec], s[dec+1:]
	}
	whole = strings.NewReplacer(".", "", ",", "").Replace(whole)
	n, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, false
	}
	if frac != "" && frac[0] >= '5' {
		n++
	}
	if neg {
		n = -n
	}
	return n, true
}

func parseStmtDate(s string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02", "02/01/2006", "02-01-2006", "2/1/2006"} {
		if t, err := time.ParseInLocation(layout, strings.TrimSpace(s), wibZone); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// parseStatement: kolom (tanggal, keterangan, jumlah bertanda) atau (tanggal, keterangan, keluar, masuk).
func parseStatement(text string) ([]stmtLine, error) {
	first, _, _ := strings.Cut(text, "\n")
	r := csv.NewReader(strings.NewReader(text))
	r.LazyQuotes, r.FieldsPerRecord = true, -1
	if strings.Count(first, ";") > strings.Count(first, ",") {
		r.Comma = ';'
	}
	rows, err := r.ReadAll()
	if err != nil || len(rows) > 2001 {
		return nil, errors.New("berkas CSV tidak terbaca atau lebih dari 2000 baris")
	}
	out := []stmtLine{}
	for i, row := range rows {
		if len(row) < 3 {
			continue
		}
		date, ok := parseStmtDate(row[0])
		if !ok {
			if i == 0 {
				continue // baris judul
			}
			return nil, fmt.Errorf("tanggal di baris %d tidak dikenali: %q", i+1, row[0])
		}
		var amount int64
		if len(row) >= 4 {
			outAmt, _ := parseAmount(row[2])
			inAmt, _ := parseAmount(row[3])
			amount = inAmt - outAmt
		} else if amount, ok = parseAmount(row[2]); !ok {
			return nil, fmt.Errorf("jumlah di baris %d tidak dikenali: %q", i+1, row[2])
		}
		out = append(out, stmtLine{Date: date, Desc: row[1], Amount: amount})
	}
	if len(out) == 0 {
		return nil, errors.New("tidak ada baris mutasi yang bisa dibaca")
	}
	return out, nil
}

// matchStatement mencocokkan mutasi bank dengan baris buku yang belum dicocokkan: jumlah sama dan selisih tanggal paling kecil (maks. 3 hari).
func matchStatement(stmts []stmtLine, book []bankLine) (keys []string, unmatched []stmtLine) {
	used := map[string]bool{}
	day := func(t time.Time) time.Time { y, m, d := t.In(wibZone).Date(); return time.Date(y, m, d, 0, 0, 0, 0, wibZone) }
	for _, s := range stmts {
		best, bestGap := "", 4.0
		for _, b := range book {
			if b.Cleared || used[b.Key] || b.Amount != s.Amount {
				continue
			}
			if gap := math.Abs(day(s.Date).Sub(day(b.Date)).Hours() / 24); gap < bestGap {
				best, bestGap = b.Key, gap
			}
		}
		if best == "" {
			unmatched = append(unmatched, s)
			continue
		}
		used[best] = true
		keys = append(keys, best)
	}
	return keys, unmatched
}

// allBankLines memberi kunci yang sama seperti tampilan rekonsiliasi, untuk semua baris akun bank.
func allBankLines(lines []journal, acct string, cleared map[string]bool) []bankLine {
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		if !a.Date.Equal(b.Date) {
			return a.Date.Before(b.Date)
		}
		return a.Note+a.Debit+a.Credit < b.Note+b.Debit+b.Credit
	})
	seen, out := map[string]int{}, []bankLine{}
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
		out = append(out, bankLine{Key: key, Date: l.Date, Note: l.Note, Amount: signed, Cleared: cleared[key]})
	}
	return out
}

func (h H) ImportBank(c *gin.Context) {
	var in struct {
		CSV string `json:"csv" binding:"required,max=1000000"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "tempel isi CSV rekening koran")
		return
	}
	stmts, err := parseStatement(in.CSV)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	cafeID := middleware.User(c).CafeID
	lines, jerr := h.journalData(c, cafeID)
	docs, cerr := h.FB.Store.Collection(colClears).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if jerr != nil || cerr != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca pembukuan")
		return
	}
	cleared := map[string]bool{}
	for _, d := range docs {
		if k, ok := d.Data()["key"].(string); ok {
			cleared[k] = true
		}
	}
	keys, unmatched := matchStatement(stmts, allBankLines(lines, "102", cleared))
	w := &bulk{db: h.FB.Store}
	for _, k := range keys {
		if err := w.set(c, h.FB.Store.Collection(colClears).Doc(cafeID+"_"+k), map[string]interface{}{"cafe_id": cafeID, "key": k}); err != nil {
			fail(c, http.StatusInternalServerError, "gagal menyimpan hasil pencocokan")
			return
		}
	}
	if err := w.flush(c); err != nil {
		fail(c, http.StatusInternalServerError, "gagal menyimpan hasil pencocokan")
		return
	}
	c.JSON(http.StatusOK, gin.H{"rows": len(stmts), "matched": len(keys), "unmatched": unmatched})
}
