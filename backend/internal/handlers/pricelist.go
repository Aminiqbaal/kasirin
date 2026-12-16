package handlers

import (
	"net/http"
	"sort"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const colPriceLists = "price_lists"

type priceList struct {
	CafeID string           `firestore:"cafe_id" json:"-"`
	Prices map[string]int64 `firestore:"prices" json:"prices"` // menu_id -> harga dasar khusus
}

// priceTarget memilih daftar harga yang berlaku: platform ojek online lebih dulu, lalu harga member.
func priceTarget(channel string, member bool) string {
	switch {
	case channel != "":
		return channel
	case member:
		return "member"
	}
	return ""
}

// applyPrice mengganti harga dasar tetapi mempertahankan selisih varian yang dipilih.
func applyPrice(prices map[string]int64, menuID string, menuBase, picked int64) int64 {
	if p, ok := prices[menuID]; ok {
		return max(1, p+(picked-menuBase))
	}
	return picked
}

func (h H) PriceLists(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	docs, err := h.FB.Store.Collection(colPriceLists).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	menuDocs, merr := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil || merr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat daftar harga")
		return
	}
	lists := map[string]map[string]int64{}
	for _, d := range docs {
		var pl priceList
		if d.DataTo(&pl) == nil {
			lists[d.Ref.ID[len(cafeID)+1:]] = pl.Prices
		}
	}
	menus := []gin.H{}
	for _, m := range decode[models.Menu](menuDocs) {
		menus = append(menus, gin.H{"id": m.ID, "name": m.Name, "price": m.Price})
	}
	sort.Slice(menus, func(i, j int) bool { return menus[i]["name"].(string) < menus[j]["name"].(string) })
	c.JSON(http.StatusOK, gin.H{"menus": menus, "lists": lists})
}

func (h H) SavePriceList(c *gin.Context) {
	target := c.Param("target")
	var in struct {
		Prices map[string]int64 `json:"prices" binding:"required,max=300"`
	}
	if c.ShouldBindJSON(&in) != nil || !map[string]bool{"member": true, "gofood": true, "grabfood": true, "shopeefood": true}[target] {
		fail(c, http.StatusBadRequest, "daftar harga tidak valid")
		return
	}
	cafeID := middleware.User(c).CafeID
	menuDocs, err := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca menu")
		return
	}
	known := map[string]bool{}
	for _, m := range decode[models.Menu](menuDocs) {
		known[m.ID] = true
	}
	clean := map[string]int64{}
	for id, p := range in.Prices {
		if known[id] && p >= 1 && p <= 100_000_000 {
			clean[id] = p
		}
	}
	_, err = h.FB.Store.Collection(colPriceLists).Doc(cafeID+"_"+target).Set(c, priceList{CafeID: cafeID, Prices: clean})
	done(c, err)
}
