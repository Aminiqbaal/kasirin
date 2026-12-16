package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

var started = time.Now()
var idPattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,80}$`)

type backupFile struct {
	CafeID      string            `json:"cafe_id"`
	Menus       []json.RawMessage `json:"menus"`
	Tables      []json.RawMessage `json:"tables"`
	Ingredients []json.RawMessage `json:"ingredients"`
	Recipes     []json.RawMessage `json:"recipes"`
	Suppliers   []json.RawMessage `json:"suppliers"`
	Promos      []json.RawMessage `json:"promos"`
}

type staged struct {
	col, id string
	data    interface{}
}

// stage memvalidasi dan mengetik ulang tiap dokumen. cafe_id selalu dipaksa ke cafe ini, jadi file tidak bisa menyusupkan data ke cafe lain.
func stage[T any](raws []json.RawMessage, col, cafeID string, prefixed bool, fix func(*T, string)) ([]staged, error) {
	out := make([]staged, 0, len(raws))
	for _, raw := range raws {
		var head struct {
			ID string `json:"_id"`
		}
		var v T
		if json.Unmarshal(raw, &head) != nil || json.Unmarshal(raw, &v) != nil || !idPattern.MatchString(head.ID) ||
			(prefixed && !strings.HasPrefix(head.ID, cafeID+"_")) {
			return nil, errors.New("file backup rusak atau berasal dari cafe lain (" + col + ")")
		}
		fix(&v, head.ID)
		out = append(out, staged{col, head.ID, v})
	}
	return out, nil
}

// bulk menulis dalam kelompok agar tidak melewati batas 500 operasi Firestore.
type bulk struct {
	db *firestore.Client
	b  *firestore.WriteBatch
	n  int
}

func (w *bulk) set(ctx context.Context, ref *firestore.DocumentRef, data interface{}) error {
	if w.b == nil {
		w.b = w.db.Batch()
	}
	w.b.Set(ref, data)
	if w.n++; w.n >= 400 {
		return w.flush(ctx)
	}
	return nil
}

func (w *bulk) update(ctx context.Context, ref *firestore.DocumentRef, up []firestore.Update) error {
	if w.b == nil {
		w.b = w.db.Batch()
	}
	w.b.Update(ref, up)
	if w.n++; w.n >= 400 {
		return w.flush(ctx)
	}
	return nil
}

func (w *bulk) flush(ctx context.Context) error {
	if w.b == nil || w.n == 0 {
		return nil
	}
	_, err := w.b.Commit(ctx)
	w.b, w.n = nil, 0
	return err
}

// Restore memulihkan data induk (menu, meja, bahan, resep, supplier, promo) dari file backup. Riwayat transaksi tidak dipulihkan.
func (h H) Restore(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
	var f backupFile
	cafeID := middleware.User(c).CafeID
	if json.NewDecoder(c.Request.Body).Decode(&f) != nil || f.CafeID != cafeID {
		fail(c, http.StatusBadRequest, "file bukan backup cafe ini, atau ukurannya lebih dari 4 MB")
		return
	}
	var all []staged
	parts := []func() ([]staged, error){
		func() ([]staged, error) {
			return stage(f.Menus, models.ColMenus, cafeID, false, func(m *models.Menu, id string) { m.CafeID, m.ID = cafeID, id })
		},
		func() ([]staged, error) {
			return stage(f.Tables, models.ColTables, cafeID, true, func(t *models.Table, id string) { t.CafeID, t.ID = cafeID, id })
		},
		func() ([]staged, error) {
			return stage(f.Ingredients, colIngredients, cafeID, false, func(i *ingredient, id string) { i.CafeID, i.ID = cafeID, id })
		},
		func() ([]staged, error) {
			return stage(f.Recipes, colRecipes, cafeID, false, func(r *recipe, id string) { r.CafeID, r.MenuID = cafeID, id })
		},
		func() ([]staged, error) {
			return stage(f.Suppliers, colSuppliers, cafeID, false, func(s *supplier, id string) { s.CafeID, s.ID = cafeID, id })
		},
		func() ([]staged, error) {
			return stage(f.Promos, colPromos, cafeID, false, func(p *promo, id string) { p.CafeID, p.ID = cafeID, id })
		},
	}
	for _, part := range parts {
		docs, err := part()
		if err != nil {
			fail(c, http.StatusBadRequest, err.Error())
			return
		}
		all = append(all, docs...)
	}
	w := &bulk{db: h.FB.Store}
	for _, d := range all {
		if err := w.set(c, h.FB.Store.Collection(d.col).Doc(d.id), d.data); err != nil {
			fail(c, http.StatusInternalServerError, "pemulihan berhenti di tengah jalan; ulangi dengan file yang sama")
			return
		}
	}
	if err := w.flush(c); err != nil {
		fail(c, http.StatusInternalServerError, "pemulihan berhenti di tengah jalan; ulangi dengan file yang sama")
		return
	}
	c.JSON(http.StatusOK, gin.H{"restored": len(all)})
}

// Monitor: kesehatan layanan dan hal-hal yang perlu perhatian owner.
func (h H) Monitor(c *gin.Context) {
	u := middleware.User(c)
	t0 := time.Now()
	_, ferr := h.FB.Store.Collection(models.ColCafes).Doc(u.CafeID).Get(c)
	latency := time.Since(t0).Milliseconds()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	orders, e1 := h.FB.Store.Collection(models.ColOrders).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	hooks, e2 := h.FB.Store.Collection(colHooks).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	batches, e3 := h.FB.Store.Collection(colBatches).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil || e3 != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca status")
		return
	}
	stuck := 0
	for _, o := range decode[models.Order](orders) {
		if o.Status == "menunggu_pembayaran" && time.Since(o.CreatedAt) > 30*time.Minute {
			stuck++
		}
	}
	badHooks := []string{}
	for _, w := range decode[webhook](hooks) {
		if w.LastStatus != "" && !strings.HasPrefix(w.LastStatus, "2") {
			badHooks = append(badHooks, w.URL+" ("+w.LastStatus+")")
		}
	}
	soon, expired := 0, 0
	today, week := time.Now().In(wibZone).Format("2006-01-02"), time.Now().In(wibZone).AddDate(0, 0, 7).Format("2006-01-02")
	for _, b := range decode[stockBatch](batches) {
		switch {
		case b.Expiry != "" && b.Expiry < today:
			expired++
		case b.Expiry != "" && b.Expiry <= week:
			soon++
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"database_ok": ferr == nil, "database_ms": latency, "uptime_minutes": int(time.Since(started).Minutes()),
		"goroutines": runtime.NumGoroutine(), "memory_mb": mem.Alloc / 1024 / 1024, "go_version": runtime.Version(),
		"stuck_orders": stuck, "failing_webhooks": badHooks, "batches_expired": expired, "batches_soon": soon,
	})
}
