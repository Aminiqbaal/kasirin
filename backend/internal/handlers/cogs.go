package handlers

import (
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/models"
)

// itemCosts: HPP tiap baris pesanan. Tanpa biaya FIFO, memakai harga modal rata-rata. Dengan FIFO, biaya bahan baku
// pesanan itu dibagi ke menu beresep dan paket sesuai bobot harga modal rata-ratanya (sisa pembulatan ke baris terakhir),
// sedangkan menu tanpa resep tetap memakai harga modal manual. Jumlah semua baris selalu sama dengan biaya pesanan.
func itemCosts(o models.Order, costs map[string]int64, recipe, bundle map[string]bool) []int64 {
	out := make([]int64, len(o.Items))
	weights := make([]int64, len(o.Items))
	var ws []int
	var sum int64
	for i, it := range o.Items {
		direct := costs[it.MenuID] * int64(baseQty(it))
		if o.FifoCost > 0 && (recipe[it.MenuID] || bundle[it.MenuID]) {
			weights[i], ws = direct, append(ws, i)
			sum += direct
			continue
		}
		out[i] = direct
	}
	if o.FifoCost <= 0 {
		return out
	}
	if len(ws) == 0 {
		if len(out) > 0 {
			out[0] += o.FifoCost
		}
		return out
	}
	if sum == 0 { // harga modal rata-rata belum terisi: bagi menurut jumlah porsi
		for _, i := range ws {
			weights[i] = int64(o.Items[i].Qty)
			sum += weights[i]
		}
	}
	var assigned int64
	for k, i := range ws {
		share := o.FifoCost * weights[i] / sum
		if k == len(ws)-1 {
			share = o.FifoCost - assigned
		}
		out[i], assigned = share, assigned+share
	}
	return out
}

// orderCOGS: HPP satu pesanan (jumlah HPP semua barisnya).
func orderCOGS(o models.Order, costs map[string]int64, recipe, bundle map[string]bool) int64 {
	var total int64
	for _, c := range itemCosts(o, costs, recipe, bundle) {
		total += c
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
