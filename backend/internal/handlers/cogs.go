package handlers

import (
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/models"
)

// orderCOGS: HPP satu pesanan. Bila biaya FIFO tercatat, bahan baku memakai biaya batch sebenarnya,
// sedangkan menu tanpa resep tetap memakai harga modal manual. Menu paket dihitung dari komponennya,
// jadi komponen tanpa resep di dalam paket tidak terhitung pada mode FIFO.
func orderCOGS(o models.Order, costs map[string]int64, recipe, bundle map[string]bool) int64 {
	var total int64
	if o.FifoCost <= 0 {
		for _, it := range o.Items {
			total += costs[it.MenuID] * int64(it.Qty)
		}
		return total
	}
	total = o.FifoCost
	for _, it := range o.Items {
		if !recipe[it.MenuID] && !bundle[it.MenuID] {
			total += costs[it.MenuID] * int64(it.Qty)
		}
	}
	return total
}

func (h H) cogsSets(c *gin.Context, cafeID string) (recipe, bundle map[string]bool, err error) {
	recipe, bundle = map[string]bool{}, map[string]bool{}
	_, recs, err := h.kitchenData(c, cafeID)
	for _, r := range recs {
		if len(r.Items) > 0 {
			recipe[r.MenuID] = true
		}
	}
	docs, merr := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	for _, m := range decode[models.Menu](docs) {
		if len(m.Bundle) > 0 {
			bundle[m.ID] = true
		}
	}
	if err == nil {
		err = merr
	}
	return recipe, bundle, err
}
