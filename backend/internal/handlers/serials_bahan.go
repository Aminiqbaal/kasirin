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
)

// takeSerials memilih nomor seri bahan yang paling lama masuk (FIFO) dan menandainya terpakai oleh pesanan ini.
// Bila nomor seri tersedia lebih sedikit dari kebutuhan, yang ada saja yang diambil: stok bahan tetap sumber kebenaran jumlah.
func (h H) takeSerials(tx *firestore.Transaction, cafeID, orderID, ingredientID string, n int) (func() error, error) {
	docs, err := tx.Documents(h.FB.Store.Collection(colSerials).Where("cafe_id", "==", cafeID).Where("menu_id", "==", ingredientID).Where("status", "==", "tersedia")).GetAll()
	if err != nil {
		return nil, err
	}
	sort.Slice(docs, func(i, j int) bool {
		var a, b serial
		_ = docs[i].DataTo(&a)
		_ = docs[j].DataTo(&b)
		return a.ReceivedAt.Before(b.ReceivedAt)
	})
	docs = docs[:min(len(docs), n)]
	return func() error {
		for _, d := range docs {
			if err := tx.Update(d.Ref, []firestore.Update{{Path: "status", Value: "terpakai"}, {Path: "order_id", Value: orderID}, {Path: "sold_at", Value: time.Now()}}); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

func (h H) ToggleBahanSerial(c *gin.Context) {
	var in struct {
		IngredientID string `json:"ingredient_id" binding:"required,alphanum"`
		Enabled      bool   `json:"enabled"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pilih bahan")
		return
	}
	ref := h.FB.Store.Collection(colIngredients).Doc(in.IngredientID)
	snap, err := ref.Get(c)
	var ing ingredient
	if err != nil || snap.DataTo(&ing) != nil || ing.CafeID != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "bahan tidak ditemukan")
		return
	}
	if in.Enabled && ing.Unit != "pcs" {
		fail(c, http.StatusConflict, "nomor seri hanya untuk bahan bersatuan pcs (mis. tabung gas, galon)")
		return
	}
	_, err = ref.Update(c, []firestore.Update{{Path: "track_serial", Value: in.Enabled}})
	done(c, err)
}

// AddBahanSerials memasukkan unit bahan bernomor seri: stok, batch, dan riwayat mutasi ikut bertambah.
func (h H) AddBahanSerials(c *gin.Context) {
	var in struct {
		IngredientID string   `json:"ingredient_id" binding:"required,alphanum"`
		Serials      []string `json:"serials" binding:"required,min=1,max=200"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi nomor seri (maksimal 200)")
		return
	}
	if err := validSerials(in.Serials); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	u, db := middleware.User(c), h.FB.Store
	ref := db.Collection(colIngredients).Doc(in.IngredientID)
	err := db.RunTransaction(c, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		var ing ingredient
		if err != nil || snap.DataTo(&ing) != nil || ing.CafeID != u.CafeID || !ing.TrackSerial {
			return errors.New("aktifkan nomor seri pada bahan ini dulu")
		}
		refs := make([]*firestore.DocumentRef, len(in.Serials))
		for i, sn := range in.Serials {
			refs[i] = db.Collection(colSerials).Doc(u.CafeID + "_" + in.IngredientID + "_" + sn)
			if _, err := tx.Get(refs[i]); err == nil {
				return errors.New("nomor seri sudah terdaftar: " + sn)
			}
		}
		for i, sn := range in.Serials {
			if err := tx.Create(refs[i], serial{CafeID: u.CafeID, MenuID: in.IngredientID, Kind: "bahan", Serial: sn, Status: "tersedia", ReceivedAt: time.Now()}); err != nil {
				return err
			}
		}
		n := len(in.Serials)
		nb := db.Collection(colBatches).NewDoc()
		if err := tx.Create(nb, stockBatch{ID: nb.ID, CafeID: u.CafeID, IngredientID: in.IngredientID, Name: ing.Name, Qty: n, UnitCost: ing.UnitCost, ReceivedAt: time.Now()}); err != nil {
			return err
		}
		left := ing.Stock + n
		if err := tx.Update(ref, []firestore.Update{{Path: "stock", Value: left}}); err != nil {
			return err
		}
		log := db.Collection(colMutations).NewDoc()
		return tx.Create(log, mutation{ID: log.ID, CafeID: u.CafeID, MenuName: ing.Name, Type: "serial masuk", Delta: n, Balance: left, CreatedAt: time.Now()})
	})
	if err != nil {
		fail(c, http.StatusConflict, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

// serialLookup mencari satu nomor seri (menu atau bahan) untuk pelacakan.
func (h H) serialLookup(c *gin.Context, cafeID, q string, names map[string]string) ([]gin.H, error) {
	docs, err := h.FB.Store.Collection(colSerials).Where("cafe_id", "==", cafeID).Where("serial", "==", q).Documents(c).GetAll()
	found := []gin.H{}
	for _, s := range decode[serial](docs) {
		kind := "menu"
		if s.Kind == "bahan" {
			kind = "bahan"
		}
		found = append(found, gin.H{"menu": names[s.MenuID], "kind": kind, "serial": s.Serial, "status": s.Status, "order_id": s.OrderID, "sold_at": s.SoldAt})
	}
	return found, err
}

