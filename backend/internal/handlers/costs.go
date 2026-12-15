package handlers

import (
	"net/http"
	"sort"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

// Harga modal disimpan terpisah agar tidak ikut terkirim ke pelanggan atau kasir.
const colCosts = "menu_costs"

type menuCost struct {
	ID     string `firestore:"id" json:"id"`
	CafeID string `firestore:"cafe_id" json:"-"`
	Cost   int64  `firestore:"cost" json:"cost"`
	Name   string `firestore:"-" json:"name"`
}

func (h H) costMap(c *gin.Context, cafeID string) (map[string]int64, error) {
	docs, err := h.FB.Store.Collection(colCosts).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	costs := map[string]int64{}
	for _, v := range decode[menuCost](docs) {
		costs[v.ID] = v.Cost
	}
	if err == nil {
		err = h.recipeCosts(c, cafeID, costs)
	}
	if err == nil {
		err = h.bundleCosts(c, cafeID, costs)
	}
	return costs, err
}

func (h H) ListCosts(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	costs, err := h.costMap(c, cafeID)
	docs, merr := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil || merr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat harga modal")
		return
	}
	list := []menuCost{}
	for _, m := range decode[models.Menu](docs) {
		list = append(list, menuCost{ID: m.ID, Name: m.Name, Cost: costs[m.ID]})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	c.JSON(http.StatusOK, list)
}

func (h H) SaveCost(c *gin.Context) {
	var in struct {
		Cost int64 `json:"cost" binding:"min=0"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "harga modal tidak valid")
		return
	}
	ref := h.FB.Store.Collection(models.ColMenus).Doc(c.Param("id"))
	if !h.ownMenu(c, ref) {
		return
	}
	_, err := h.FB.Store.Collection(colCosts).Doc(ref.ID).Set(c, menuCost{ID: ref.ID, CafeID: middleware.User(c).CafeID, Cost: in.Cost})
	done(c, err)
}
