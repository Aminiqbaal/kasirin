package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/config"
	"kasirin-backend/internal/firebase"
	"kasirin-backend/internal/handlers"
	mw "kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

func main() {
	cfg := config.Load()
	fb, err := firebase.New(context.Background(), cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer fb.Close()

	r := gin.Default()
	r.Use(cors.New(cors.Config{
		AllowOrigins: []string{cfg.AllowedOrigin},
		AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Authorization", "Content-Type"},
	}))
	r.GET("/api/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"app": "kaSIrin", "project": cfg.ProjectID, "status": "ok"})
	})

	if err := r.SetTrustedProxies(nil); err != nil {
		log.Fatal(err)
	}
	h := handlers.H{FB: fb}
	api := r.Group("/api")
	api.POST("/auth/login", mw.RateLimit(10, time.Minute), h.Login)
	api.GET("/public/orders/:id/qris", h.OrderQRIS)

	api.GET("/public/cafes/:cafe", h.PublicMenu)
	api.POST("/public/cafes/:cafe/orders", mw.RateLimit(20, time.Minute), h.CreateOrder)

	private := api.Group("", mw.Auth(fb))
	admin := private.Group("/superadmin", mw.Roles(models.RoleSuperadmin))
	admin.POST("/password", h.ChangeSuperadminPassword)
	admin.POST("/owners", mw.PasswordChanged(fb), h.CreateOwner)

	owner := private.Group("/owner", mw.Roles(models.RoleOwner), mw.SubscriptionGuard(fb))
	owner.POST("/kasir", h.CreateKasir)
	owner.PUT("/kasir/:uid", h.UpdateKasir)
	owner.DELETE("/kasir/:uid", h.DeleteKasir)

	pos := private.Group("/pos", mw.Roles(models.RoleOwner, models.RoleKasir), mw.SubscriptionGuard(fb))
	pos.GET("/orders/:id/receipt", h.Receipt)

	pos.POST("/orders/:id/:action", h.OrderAction)
	pos.POST("/tables/:number/reset", h.ResetTable)

	log.Fatal(r.Run(":" + cfg.Port))
}
