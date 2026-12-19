package handlers

import (
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
)

type auditLog struct {
	UserName string    `firestore:"user_name" json:"user_name"`
	Role     string    `firestore:"role" json:"role"`
	Action   string    `firestore:"action" json:"action"`
	IP       string    `firestore:"ip" json:"ip"`
	At       time.Time `firestore:"at" json:"at"`
}

type loginRecord struct {
	UserName string    `firestore:"user_name" json:"user_name"`
	Role     string    `firestore:"role" json:"role"`
	IP       string    `firestore:"ip" json:"ip"`
	Device   string    `firestore:"device" json:"device"`
	At       time.Time `firestore:"at" json:"at"`
}

// RecordSession dipanggil klien setelah login berhasil. Login yang gagal terjadi di Firebase dan tidak tercatat di sini.
func (h H) RecordSession(c *gin.Context) {
	u := middleware.User(c)
	h.touchDevice(c, u)
	ua := c.GetHeader("User-Agent")
	if len(ua) > 200 {
		ua = ua[:200]
	}
	_, err := h.FB.Store.Collection("login_history").NewDoc().Create(c, map[string]interface{}{
		"cafe_id": u.CafeID, "user_uid": u.UID, "user_name": u.Name, "role": string(u.Role),
		"ip": middleware.ClientIP(c), "device": ua, "at": time.Now(),
	})
	done(c, err)
}

func newest[T any](list []T, at func(T) time.Time, n int) []T {
	sort.Slice(list, func(i, j int) bool { return at(list[i]).After(at(list[j])) })
	return list[:min(len(list), n)]
}

func (h H) AuditView(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	logs, e1 := h.FB.Store.Collection("audit_logs").Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	logins, e2 := h.FB.Store.Collection("login_history").Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat audit")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"logs":   newest(decode[auditLog](logs), func(a auditLog) time.Time { return a.At }, 100),
		"logins": newest(decode[loginRecord](logins), func(a loginRecord) time.Time { return a.At }, 50),
	})
}
