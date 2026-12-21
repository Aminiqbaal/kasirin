package handlers

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const colSerials = "serials"

var serialPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,40}$`)

type serial struct {
	CafeID     string    `firestore:"cafe_id" json:"-"`
	MenuID     string    `firestore:"menu_id" json:"menu_id"`
	Serial     string    `firestore:"serial" json:"serial"`
	Kind       string    `firestore:"kind" json:"kind"` // kosong = menu, "bahan" = bahan baku
	Status     string    `firestore:"status" json:"status"` // tersedia | terjual
	OrderID    string    `firestore:"order_id" json:"order_id"`
	ReceivedAt time.Time `firestore:"received_at" json:"received_at"`
	SoldAt     time.Time `firestore:"sold_at" json:"sold_at"`
}

// validSerials: tiap nomor harus sah dan tidak kembar dalam satu permintaan.
func validSerials(list []string) error {
	seen := map[string]bool{}
	for _, s := range list {
		if !serialPattern.MatchString(s) {
			return errors.New("nomor seri hanya huruf, angka, - dan _ (3-40 karakter): " + s)
		}
		if seen[s] {
			return errors.New("nomor seri kembar: " + s)
		}
		seen[s] = true
	}
	return nil
}

func (h H) SerialsData(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	menus, e1 := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	materials, _, e2 := h.kitchenData(c, cafeID)
	if e1 != nil || e2 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat data")
		return
	}
	out, ings, names := []gin.H{}, []gin.H{}, map[string]string{}
	for _, m := range decode[models.Menu](menus) {
		out = append(out, gin.H{"id": m.ID, "name": m.Name, "track_serial": m.TrackSerial, "stock": m.Stock})
		names[m.ID] = m.Name
	}
	for _, m := range materials {
		names[m.ID] = m.Name
		if m.Unit == "pcs" {
			ings = append(ings, gin.H{"id": m.ID, "name": m.Name, "track_serial": m.TrackSerial, "stock": m.Stock})
		}
	}
	result := gin.H{"menus": out, "ingredients": ings}
	if q := c.Query("q"); q != "" {
		found, err := h.serialLookup(c, cafeID, q, names)
		if err != nil {
			fail(c, http.StatusInternalServerError, "gagal mencari nomor seri")
			return
		}
		result["found"] = found
	}
	c.JSON(http.StatusOK, result)
}

func (h H) ToggleSerial(c *gin.Context) {
	var in struct {
		MenuID  string `json:"menu_id" binding:"required,alphanum"`
		Enabled bool   `json:"enabled"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pilih menu")
		return
	}
	ref := h.FB.Store.Collection(models.ColMenus).Doc(in.MenuID)
	snap, err := ref.Get(c)
	var m models.Menu
	if err != nil || snap.DataTo(&m) != nil || m.CafeID != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "menu tidak ditemukan")
		return
	}
	if in.Enabled && m.Stock != 0 {
		fail(c, http.StatusConflict, "kosongkan stok menu ini dulu (opname ke 0), lalu masukkan unit lewat nomor seri")
		return
	}
	_, err = ref.Update(c, []firestore.Update{{Path: "track_serial", Value: in.Enabled}})
	done(c, err)
}

// AddSerials memasukkan unit baru; stok menu bertambah sebanyak nomor seri yang masuk.
func (h H) AddSerials(c *gin.Context) {
	var in struct {
		MenuID  string   `json:"menu_id" binding:"required,alphanum"`
		Serials []string `json:"serials" binding:"required,min=1,max=200"`
	}
	if c.ShouldBindJSON(&in) != nil || validSerials(in.Serials) != nil {
		msg := "isi nomor seri (maksimal 200)"
		if err := validSerials(in.Serials); err != nil {
			msg = err.Error()
		}
		fail(c, http.StatusBadRequest, msg)
		return
	}
	u, db := middleware.User(c), h.FB.Store
	ref := db.Collection(models.ColMenus).Doc(in.MenuID)
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var m models.Menu
		if err != nil || snap.DataTo(&m) != nil || m.CafeID != u.CafeID || !m.TrackSerial {
			return errors.New("aktifkan nomor seri pada menu ini dulu")
		}
		refs := make([]*firestore.DocumentRef, len(in.Serials))
		for i, sn := range in.Serials {
			refs[i] = db.Collection(colSerials).Doc(u.CafeID + "_" + in.MenuID + "_" + sn)
			if _, err := tx.Get(refs[i]); err == nil {
				return errors.New("nomor seri sudah terdaftar: " + sn)
			}
		}
		for i, sn := range in.Serials {
			if err := tx.Create(refs[i], serial{CafeID: u.CafeID, MenuID: in.MenuID, Serial: sn, Status: "tersedia", ReceivedAt: time.Now()}); err != nil {
				return err
			}
		}
		return h.writeStock(tx, ref, m, "serial masuk", len(in.Serials), "")
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
