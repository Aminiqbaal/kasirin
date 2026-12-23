package handlers

import (
	"errors"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/models"
)

// pickVariant mengembalikan nama dan harga akhir; varian kosong berarti harga dasar.
func pickVariant(m models.Menu, variant string) (string, int64, error) {
	if variant == "" {
		return m.Name, m.Price, nil
	}
	for _, v := range m.Variants {
		if v.Name == variant {
			return m.Name + " (" + v.Name + ")", max(1, m.Price+v.Delta), nil
		}
	}
	return "", 0, errors.New("varian tidak tersedia untuk " + m.Name)
}

// expandBundles mengganti menu paket dengan komponennya (satu tingkat) sebelum stok dihitung.
func (h H) expandBundles(tx *firestore.Transaction, qty map[string]int) error {
	ids := make([]string, 0, len(qty))
	for id := range qty {
		ids = append(ids, id)
	}
	for _, id := range ids {
		snap, err := tx.Get(h.FB.Store.Collection(models.ColMenus).Doc(id))
		if err != nil {
			continue
		}
		var m models.Menu
		if snap.DataTo(&m) != nil || len(m.Bundle) == 0 {
			continue
		}
		n := qty[id]
		delete(qty, id)
		for _, b := range m.Bundle {
			qty[b.MenuID] += b.Qty * n
		}
	}
	return nil
}

// bundleCosts: harga modal paket = jumlah harga modal komponennya.
func (h H) bundleCosts(c *gin.Context, cafeID string, costs map[string]int64) error {
	docs, err := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	for _, m := range decode[models.Menu](docs) {
		if len(m.Bundle) == 0 {
			continue
		}
		var total int64
		for _, b := range m.Bundle {
			total += costs[b.MenuID] * int64(b.Qty)
		}
		costs[m.ID] = total
	}
	return err
}

// checkExtras memeriksa varian dan isi paket sebelum menu disimpan.
func (h H) checkExtras(c *gin.Context, cafeID, selfID string, m models.Menu) error {
	if len(m.Variants) > 10 || len(m.Bundle) > 10 {
		return errors.New("maksimal 10 varian atau 10 isi paket")
	}
	for _, v := range m.Variants {
		if v.Name == "" || len([]rune(v.Name)) > 30 || v.Delta < -1_000_000 || v.Delta > 1_000_000 {
			return errors.New("nama varian (maks. 30 huruf) atau selisih harganya tidak valid")
		}
	}
	if len(m.Units) > 6 {
		return errors.New("maksimal 6 satuan jual")
	}
	for _, u := range m.Units {
		if u.Name == "" || len([]rune(u.Name)) > 20 || u.Factor < 2 || u.Factor > 10000 || u.Price < 0 {
			return errors.New("satuan jual: nama maks. 20 huruf, faktor 2-10000, harga tidak boleh negatif")
		}
	}
	if len(m.Bundle) == 0 {
		return nil
	}
	docs, err := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil {
		return err
	}
	known := map[string]models.Menu{}
	for _, x := range decode[models.Menu](docs) {
		known[x.ID] = x
	}
	for _, b := range m.Bundle {
		part, ok := known[b.MenuID]
		if !ok || b.MenuID == selfID || len(part.Bundle) > 0 || b.Qty < 1 || b.Qty > 99 {
			return errors.New("isi paket harus menu lain yang bukan paket, jumlah 1-99")
		}
	}
	return nil
}

// applyUnit memilih satuan jual: harga = harga satuan (atau harga dasar x faktor) ditambah selisih varian,
// dan jumlah dasar = jumlah x faktor untuk pemotongan stok. Daftar harga khusus tidak berlaku untuk satuan jual.
func applyUnit(m models.Menu, unit string, picked int64, qty int) (price int64, baseQty int, err error) {
	for _, u := range m.Units {
		if u.Name == unit {
			p := u.Price
			if p == 0 {
				p = m.Price * int64(u.Factor)
			}
			return p + (picked - m.Price), qty * u.Factor, nil
		}
	}
	return 0, 0, errors.New("satuan " + unit + " tidak tersedia untuk " + m.Name)
}

// baseQty: jumlah dalam satuan dasar (dipakai stok dan HPP).
func baseQty(it models.OrderItem) int {
	if it.BaseQty != 0 {
		return it.BaseQty
	}
	return it.Qty
}
