package handlers

import (
	"sort"
	"fmt"
	"math"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const (
	colIngredients = "ingredients"
	colRecipes     = "recipes"
)

// Semua stok disimpan dalam satuan dasar: g, ml, atau pcs.
var units = map[string]struct {
	base   string
	factor float64
}{"g": {"g", 1}, "kg": {"g", 1000}, "ml": {"ml", 1}, "l": {"ml", 1000}, "pcs": {"pcs", 1}}

type ingredient struct {
	ID       string  `firestore:"id" json:"id"`
	CafeID   string  `firestore:"cafe_id" json:"-"`
	Name     string  `firestore:"name" json:"name"`
	Unit     string  `firestore:"unit" json:"unit"`
	Stock    int     `firestore:"stock" json:"stock"`
	UnitCost float64 `firestore:"unit_cost" json:"unit_cost"`
	ReorderPoint int `firestore:"reorder_point" json:"reorder_point"`
	MaxStock int `firestore:"max_stock" json:"max_stock"`
	TrackSerial bool `firestore:"track_serial" json:"track_serial"`
}

type recipeItem struct {
	IngredientID string `firestore:"ingredient_id" json:"ingredient_id" binding:"required,alphanum"`
	Qty          int    `firestore:"qty" json:"qty" binding:"min=1,max=1000000"`
}

type recipe struct {
	MenuID string       `firestore:"menu_id" json:"menu_id"`
	CafeID string       `firestore:"cafe_id" json:"-"`
	Items  []recipeItem `firestore:"items" json:"items"`
}

func (h H) kitchenData(c *gin.Context, cafeID string) ([]ingredient, []recipe, error) {
	a, err := h.FB.Store.Collection(colIngredients).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil {
		return nil, nil, err
	}
	b, err := h.FB.Store.Collection(colRecipes).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	return decode[ingredient](a), decode[recipe](b), err
}

func (h H) ListIngredients(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	list, recipes, err := h.kitchenData(c, cafeID)
	docs, merr := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil || merr != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat bahan")
		return
	}
	menus := []gin.H{}
	for _, m := range decode[models.Menu](docs) {
		menus = append(menus, gin.H{"id": m.ID, "name": m.Name})
	}
	c.JSON(http.StatusOK, gin.H{"ingredients": list, "recipes": recipes, "menus": menus})
}

// BuyIngredient: jumlah x isi per kemasan x satuan. Harga modal dirata-rata tertimbang.
func (h H) BuyIngredient(c *gin.Context) {
	var in struct {
		ID    string  `json:"id" binding:"omitempty,alphanum"`
		Name  string  `json:"name" binding:"max=60"`
		Qty   float64 `json:"qty" binding:"gt=0,max=100000"`
		Pack  float64 `json:"pack" binding:"gt=0,max=100000"`
		Unit  string  `json:"unit" binding:"required,oneof=g kg ml l pcs"`
		Price int64   `json:"price" binding:"min=0"`
		Expiry string `json:"expiry" binding:"omitempty,datetime=2006-01-02"`
	}
	if c.ShouldBindJSON(&in) != nil || (in.ID == "" && in.Name == "") {
		fail(c, http.StatusBadRequest, "data pembelian bahan belum lengkap")
		return
	}
	u := units[in.Unit]
	added := int(math.Round(in.Qty * in.Pack * u.factor))
	if added < 1 {
		fail(c, http.StatusBadRequest, "jumlah terlalu kecil")
		return
	}
	cafeID := middleware.User(c).CafeID
	col := h.FB.Store.Collection(colIngredients)
	item := ingredient{CafeID: cafeID, Name: in.Name, Unit: u.base}
	ref := col.NewDoc()
	if in.ID != "" {
		ref = col.Doc(in.ID)
		snap, err := ref.Get(c)
		if err != nil || snap.DataTo(&item) != nil || item.CafeID != cafeID || item.Unit != u.base {
			fail(c, http.StatusBadRequest, "bahan tidak ditemukan atau satuannya tidak cocok")
			return
		}
	}
	old := math.Max(0, float64(item.Stock))
	if in.Price > 0 {
		item.UnitCost = (old*item.UnitCost + float64(in.Price)) / (old + float64(added))
	}
	item.ID, item.Stock = ref.ID, item.Stock+added
	batch := h.FB.Store.Batch()
	batch.Set(ref, item)
	bref := h.FB.Store.Collection(colBatches).NewDoc()
	cost := item.UnitCost
	if in.Price > 0 {
		cost = float64(in.Price) / float64(added)
	}
	batch.Create(bref, stockBatch{ID: bref.ID, CafeID: cafeID, IngredientID: ref.ID, Name: item.Name, Qty: added,
		UnitCost: cost, ReceivedAt: time.Now(), Expiry: in.Expiry})
	if in.Price > 0 {
		e := h.FB.Store.Collection(colFinance).NewDoc()
		batch.Create(e, entry{ID: e.ID, CafeID: cafeID, Type: "pengeluaran", Category: "Pembelian bahan",
			Amount: in.Price, Inventory: true, Note: item.Name, CreatedBy: middleware.User(c).UID, CreatedAt: time.Now()})
	}
	_, err := batch.Commit(c)
	done(c, err)
}

func (h H) SaveRecipe(c *gin.Context) {
	var in struct {
		Items []recipeItem `json:"items" binding:"max=20,dive"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "resep tidak valid")
		return
	}
	menu := h.FB.Store.Collection(models.ColMenus).Doc(c.Param("id"))
	if !h.ownMenu(c, menu) {
		return
	}
	cafeID := middleware.User(c).CafeID
	list, _, err := h.kitchenData(c, cafeID)
	known := map[string]bool{}
	for _, i := range list {
		known[i.ID] = true
	}
	for _, i := range in.Items {
		if err != nil || !known[i.IngredientID] {
			fail(c, http.StatusBadRequest, "bahan tidak dikenal")
			return
		}
	}
	_, err = h.FB.Store.Collection(colRecipes).Doc(menu.ID).Set(c, recipe{MenuID: menu.ID, CafeID: cafeID, Items: in.Items})
	done(c, err)
}

func (h H) ingredientSale(tx *firestore.Transaction, cafeID, orderID string, sold map[string]int, strict bool) (func() error, error) {
	w, _, err := h.ingredientSaleCost(tx, cafeID, orderID, sold, strict)
	return w, err
}

// ingredientSaleCost membaca resep dan stok bahan, memotong batch (FIFO) serta nomor seri bila bahan dilacak,
// lalu mengembalikan penulisnya dan biaya bahan baku menurut batch yang terpakai.
func (h H) ingredientSaleCost(tx *firestore.Transaction, cafeID, orderID string, sold map[string]int, strict bool) (func() error, int64, error) {
	need := map[string]int{}
	for menuID, n := range sold {
		snap, err := tx.Get(h.FB.Store.Collection(colRecipes).Doc(menuID))
		if status.Code(err) == codes.NotFound {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		var r recipe
		if err := snap.DataTo(&r); err != nil {
			return nil, 0, err
		}
		for _, it := range r.Items {
			if r.CafeID == cafeID {
				need[it.IngredientID] += it.Qty * n
			}
		}
	}
	ids := make([]string, 0, len(need))
	for id := range need {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	found := []ingredient{}
	takes := []func() error{}
	var cost int64
	for _, id := range ids {
		snap, err := tx.Get(h.FB.Store.Collection(colIngredients).Doc(id))
		if err != nil {
			return nil, 0, err
		}
		var i ingredient
		if err := snap.DataTo(&i); err != nil {
			return nil, 0, err
		}
		if strict && i.Stock < need[id] {
			return nil, 0, fmt.Errorf("bahan %s tidak cukup", i.Name)
		}
		found = append(found, i)
		if need[id] <= 0 {
			continue
		}
		take, c, err := h.takeFIFOCost(tx, cafeID, id, need[id], i.UnitCost)
		if err != nil {
			return nil, 0, err
		}
		cost += c
		takes = append(takes, take)
		if i.TrackSerial {
			st, err := h.takeSerials(tx, cafeID, orderID, id, need[id])
			if err != nil {
				return nil, 0, err
			}
			takes = append(takes, st)
		}
	}
	return func() error {
		for _, take := range takes {
			if err := take(); err != nil {
				return err
			}
		}
		for _, i := range found {
			left := i.Stock - need[i.ID]
			if err := tx.Update(h.FB.Store.Collection(colIngredients).Doc(i.ID), []firestore.Update{{Path: "stock", Value: left}}); err != nil {
				return err
			}
			log := h.FB.Store.Collection(colMutations).NewDoc()
			if err := tx.Create(log, mutation{ID: log.ID, CafeID: cafeID, MenuName: i.Name, Type: "resep",
				Delta: -need[i.ID], Balance: left, Note: orderID, CreatedAt: time.Now()}); err != nil {
				return err
			}
		}
		return nil
	}, cost, nil
}

// recipeCosts menimpa harga modal manual dengan hitungan dari resep.
func (h H) recipeCosts(c *gin.Context, cafeID string, costs map[string]int64) error {
	list, recipes, err := h.kitchenData(c, cafeID)
	price := map[string]float64{}
	for _, i := range list {
		price[i.ID] = i.UnitCost
	}
	for _, r := range recipes {
		var total float64
		for _, it := range r.Items {
			total += price[it.IngredientID] * float64(it.Qty)
		}
		if len(r.Items) > 0 {
			costs[r.MenuID] = int64(math.Round(total))
		}
	}
	return err
}

func (h H) SaveFees(c *gin.Context) {
	var in struct {
		Go     int64 `json:"gofood_fee" binding:"min=0,max=90"`
		Grab   int64 `json:"grabfood_fee" binding:"min=0,max=90"`
		Shopee int64 `json:"shopeefood_fee" binding:"min=0,max=90"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "komisi tidak valid")
		return
	}
	_, err := h.FB.Store.Collection(models.ColCafes).Doc(middleware.User(c).CafeID).Update(c, []firestore.Update{
		{Path: "gofood_fee", Value: in.Go}, {Path: "grabfood_fee", Value: in.Grab}, {Path: "shopeefood_fee", Value: in.Shopee},
	})
	done(c, err)
}
