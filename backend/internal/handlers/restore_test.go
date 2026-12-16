package handlers

import (
	"encoding/json"
	"testing"

	"kasirin-backend/internal/models"
)

func TestStageRejectsForeignAndBadIDs(t *testing.T) {
	fix := func(t *models.Table, id string) { t.ID = id }
	ok := []json.RawMessage{json.RawMessage(`{"_id":"cafeA_01","number":"01","status":"kosong"}`)}
	if docs, err := stage(ok, "tables", "cafeA", true, fix); err != nil || len(docs) != 1 {
		t.Fatalf("meja sah ditolak: %v", err)
	}
	foreign := []json.RawMessage{json.RawMessage(`{"_id":"cafeB_01"}`)}
	if _, err := stage(foreign, "tables", "cafeA", true, fix); err == nil {
		t.Fatal("meja cafe lain harus ditolak")
	}
	bad := []json.RawMessage{json.RawMessage(`{"_id":"../../users/x"}`)}
	if _, err := stage(bad, "menus", "cafeA", false, func(m *models.Menu, id string) {}); err == nil {
		t.Fatal("id berbahaya harus ditolak")
	}
}
