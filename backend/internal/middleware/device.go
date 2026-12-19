package middleware

import (
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/firebase"
)

type deviceState struct {
	revoked bool
	until   time.Time
}

var deviceCache sync.Map // cache 30 detik per instance agar tidak membaca database di tiap permintaan

// deviceBlocked: true bila owner memblokir perangkat ini. Perangkat tanpa header tidak bisa diperiksa.
func deviceBlocked(c *gin.Context, fb *firebase.Client, uid, id string) bool {
	key := uid + "_" + id
	if v, ok := deviceCache.Load(key); ok && time.Now().Before(v.(deviceState).until) {
		return v.(deviceState).revoked
	}
	snap, err := fb.Store.Collection("devices").Doc(key).Get(c)
	revoked := err == nil && snap.Data()["revoked"] == true
	deviceCache.Store(key, deviceState{revoked, time.Now().Add(30 * time.Second)})
	return revoked
}
