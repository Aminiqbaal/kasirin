package handlers

import (
	"net/http"
	"strings"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

// SyncPrices menyalin harga menu dan daftar harga khusus cafe ini ke cafe lain milik owner yang sama.
// Menu dicocokkan lewat nama (tidak peduli huruf besar/kecil); menu yang tidak ada di cafe tujuan dilewati.
func (h H) SyncPrices(c *gin.Context) {
	var in struct {
		CafeIDs []string `json:"cafe_ids" binding:"required,min=1,max=20,dive,alphanum"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pilih cafe tujuan")
		return
	}
	u, db := middleware.User(c), h.FB.Store
	owned, err := h.ownedCafes(c, u.UID)
	mine := map[string]bool{}
	for _, x := range owned {
		mine[x.ID] = true
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca cafe")
		return
	}
	srcDocs, err := db.Collection(models.ColMenus).Where("cafe_id", "==", u.CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca menu")
		return
	}
	nameOf, price := map[string]string{}, map[string]int64{}
	for _, m := range decode[models.Menu](srcDocs) {
		key := strings.ToLower(strings.TrimSpace(m.Name))
		nameOf[m.ID], price[key] = key, m.Price
	}
	lists := map[string]map[string]int64{} // target daftar harga -> nama menu -> harga
	for _, t := range []string{"member", "gofood", "grabfood", "shopeefood"} {
		snap, err := db.Collection(colPriceLists).Doc(u.CafeID + "_" + t).Get(c)
		var pl priceList
		if err != nil || snap.DataTo(&pl) != nil {
			continue
		}
		lists[t] = map[string]int64{}
		for id, p := range pl.Prices {
			if n := nameOf[id]; n != "" {
				lists[t][n] = p
			}
		}
	}

	w, changed := &bulk{db: db}, 0
	for _, target := range in.CafeIDs {
		if !mine[target] || target == u.CafeID {
			fail(c, http.StatusForbidden, "cafe tujuan bukan milik Anda")
			return
		}
		docs, err := db.Collection(models.ColMenus).Where("cafe_id", "==", target).Documents(c).GetAll()
		if err != nil {
			fail(c, http.StatusInternalServerError, "gagal membaca menu tujuan")
			return
		}
		idOf := map[string]string{}
		for _, m := range decode[models.Menu](docs) {
			key := strings.ToLower(strings.TrimSpace(m.Name))
			idOf[key] = m.ID
			if p, ok := price[key]; ok && p != m.Price {
				if err := w.update(c, db.Collection(models.ColMenus).Doc(m.ID), []firestore.Update{{Path: "price", Value: p}}); err != nil {
					fail(c, http.StatusInternalServerError, "gagal menyalin harga")
					return
				}
				changed++
			}
		}
		for t, byName := range lists {
			prices := map[string]int64{}
			for n, p := range byName {
				if id := idOf[n]; id != "" {
					prices[id] = p
				}
			}
			if err := w.set(c, db.Collection(colPriceLists).Doc(target+"_"+t), priceList{CafeID: target, Prices: prices}); err != nil {
				fail(c, http.StatusInternalServerError, "gagal menyalin daftar harga")
				return
			}
		}
	}
	if err := w.flush(c); err != nil {
		fail(c, http.StatusInternalServerError, "gagal menyimpan")
		return
	}
	c.JSON(http.StatusOK, gin.H{"menus_changed": changed, "cafes": len(in.CafeIDs)})
}
