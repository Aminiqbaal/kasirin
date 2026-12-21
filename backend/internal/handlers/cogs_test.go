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
