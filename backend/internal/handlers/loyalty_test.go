package handlers

import (
	"testing"

	"kasirin-backend/internal/models"
)

func TestTierAndReward(t *testing.T) {
	if got := tierFor(defaultTiers, 0).Name; got != "Bronze" {
		t.Fatalf("0 = %s", got)
	}
	if got := tierFor(defaultTiers, 1_000_000).Name; got != "Silver" {
		t.Fatalf("1 juta = %s", got)
	}
	if got := tierFor(defaultTiers, 9_000_000).Name; got != "Gold" {
		t.Fatalf("9 juta = %s", got)
	}
	items := []models.OrderItem{{MenuID: "kopi", Price: 18000, Qty: 1}}
	if v, err := rewardValue(reward{Type: "menu", MenuID: "kopi"}, items); err != nil || v != 18000 {
		t.Fatalf("hadiah menu = %d %v", v, err)
	}
	if _, err := rewardValue(reward{Type: "menu", MenuID: "roti"}, items); err == nil {
		t.Fatal("menu hadiah tidak ada di keranjang harus ditolak")
	}
	if pointsOf(models.Order{Total: 55000}) != 5 || pointsOf(models.Order{Total: 55000, Points: 7}) != 7 {
		t.Fatal("pointsOf salah")
	}
}
