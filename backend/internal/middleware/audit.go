package middleware

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/firebase"
)

// skip: permintaan yang tidak mengubah data atau terlalu berisik untuk dicatat.
var skip = map[string]bool{"/api/pos/quote": true, "/api/session": true}

// ClientIP membaca alamat asli dari header proxy (Vercel). Jika server dibuka langsung, header ini bisa dipalsukan.
func ClientIP(c *gin.Context) string {
	for _, h := range []string{"X-Real-Ip", "X-Forwarded-For"} {
		if v := c.GetHeader(h); v != "" {
			return v
		}
	}
	return c.ClientIP()
}

// Audit mencatat setiap perubahan data yang berhasil. Ditulis sebelum handler selesai agar tidak hilang di serverless.
func Audit(fb *firebase.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			return
		}
		raw, ok := c.Get("user")
		if !ok || c.Writer.Status() >= 400 || skip[c.FullPath()] {
			return
		}
		u := raw.(interface{ AuditFields() (string, string, string, string) })
		uid, name, role, cafe := u.AuditFields()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, err := fb.Store.Collection("audit_logs").NewDoc().Create(ctx, map[string]interface{}{
			"cafe_id": cafe, "user_uid": uid, "user_name": name, "role": role,
			"action": c.Request.Method + " " + c.FullPath(), "status": c.Writer.Status(),
			"ip": ClientIP(c), "at": time.Now(),
		})
		if err != nil {
			log.Printf("audit gagal: %v", err)
		}
	}
}
