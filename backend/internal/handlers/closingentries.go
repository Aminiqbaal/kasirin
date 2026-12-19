package handlers

import (
	"context"
	"sort"
	"time"

)

// closingEntries membuat jurnal penutup sebuah bulan: saldo akun pendapatan dan beban dipindahkan ke 302 Laba ditahan.
func closingEntries(lines []journal, month string) []journal {
	net := map[string]int64{}
	for _, l := range lines {
		if l.Closing != "" || l.Date.In(wibZone).Format("2006-01") != month {
			continue
		}
		net[l.Debit] += l.Amount
		net[l.Credit] -= l.Amount
	}
	first, err := time.ParseInLocation("2006-01", month, wibZone)
	if err != nil {
		return nil
	}
	at := first.AddDate(0, 1, 0).Add(-time.Hour) // 23:00 hari terakhir bulan itu
	codes := make([]string, 0, len(net))
	for code := range net {
		if code[0] == '4' || code[0] == '5' || code[0] == '6' {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	out := []journal{}
	for _, code := range codes {
		note := "Jurnal penutup " + month
		switch n := net[code]; {
		case n < 0:
			out = append(out, journal{Date: at, Note: note, Debit: code, Credit: "302", Amount: -n, Closing: month})
		case n > 0:
			out = append(out, journal{Date: at, Note: note, Debit: "302", Credit: code, Amount: n, Closing: month})
		}
	}
	return out
}

func (h H) writeClosing(ctx context.Context, cafeID, month string, lines []journal) error {
	w := &bulk{db: h.FB.Store}
	for _, e := range closingEntries(lines, month) {
		e.CafeID = cafeID
		if err := w.set(ctx, h.FB.Store.Collection(colJournals).NewDoc(), e); err != nil {
			return err
		}
	}
	return w.flush(ctx)
}

func (h H) deleteClosing(ctx context.Context, cafeID, month string) error {
	docs, err := h.FB.Store.Collection(colJournals).Where("cafe_id", "==", cafeID).Where("closing", "==", month).Documents(ctx).GetAll()
	if err != nil {
		return err
	}
	batch := h.FB.Store.Batch()
	for _, d := range docs {
		batch.Delete(d.Ref)
	}
	_, err = batch.Commit(ctx)
	return err
}

