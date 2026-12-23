package handlers

import (
	"testing"

	"kasirin-backend/internal/models"
)

func TestOrderCOGS(t *testing.T) {
	items := []models.OrderItem{{MenuID: "a", Qty: 2}, {MenuID: "b", Qty: 1}, {MenuID: "c", Qty: 1}}
	costs := map[string]int64{"a": 3000, "b": 700, "c": 9000}
	recipe, bundle := map[string]bool{"a": true}, map[string]bool{"c": true}
	if got := orderCOGS(models.Order{Items: items}, costs, recipe, bundle); got != 6000+700+9000 {
		t.Fatalf("tanpa FIFO = %d", got)
	}
	if got := orderCOGS(models.Order{Items: items, FifoCost: 5000}, costs, recipe, bundle); got != 5000+700 {
		t.Fatalf("dengan FIFO = %d, mau 5700", got)
	}
}

func TestItemCostsAllocation(t *testing.T) {
	items := []models.OrderItem{{MenuID: "a", Qty: 2}, {MenuID: "b", Qty: 1}, {MenuID: "c", Qty: 1}}
	costs := map[string]int64{"a": 3000, "b": 700, "c": 9000}
	recipe, bundle := map[string]bool{"a": true}, map[string]bool{"c": true}
	got := itemCosts(models.Order{Items: items, FifoCost: 5000}, costs, recipe, bundle)
	if got[0] != 2000 || got[1] != 700 || got[2] != 3000 { // 5000 dibagi 6000:9000
		t.Fatalf("alokasi = %v", got)
	}
	zero := itemCosts(models.Order{Items: []models.OrderItem{{MenuID: "a", Qty: 1}, {MenuID: "d", Qty: 3}}, FifoCost: 1000}, map[string]int64{}, map[string]bool{"a": true, "d": true}, nil)
	if zero[0]+zero[1] != 1000 || zero[0] != 250 {
		t.Fatalf("tanpa harga modal dibagi menurut porsi = %v", zero)
	}
}
