package app

import (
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

func NewRouter(cfg config.Config, fb *firebase.Client) (*gin.Engine, error) {
	r := gin.Default()

	if err := r.SetTrustedProxies(nil); err != nil {
		return nil, err
	}

	r.Use(cors.New(cors.Config{
		AllowOrigins: []string{cfg.AllowedOrigin},
		AllowMethods: []string{
			"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS",
		},
		AllowHeaders: []string{
			"Authorization", "Content-Type",
		},
	}))

	r.GET("/api/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"app":     "kaSIrin",
			"project": cfg.ProjectID,
			"status":  "ok",
		})
	})

	h := handlers.H{FB: fb}

	api := r.Group("/api")
	api.POST("/auth/login", mw.RateLimit(10, time.Minute), h.Login)
	api.GET("/public/orders/:id/qris", h.OrderQRIS)

	api.GET("/public/cafes/:cafe", h.PublicMenu)
	api.POST(
		"/public/cafes/:cafe/orders",
		mw.RateLimit(20, time.Minute),
		h.CreateOrder,
	)

	api.GET("/cron/reports", h.CronReports)
	v1 := api.Group("/v1", mw.RateLimit(60, time.Minute))
	v1.GET("/menus", h.APIKeyAuth("menus"), h.V1Menus)
	v1.GET("/orders", h.APIKeyAuth("orders"), h.V1Orders)

	private := api.Group("", mw.Auth(fb), mw.Audit(fb))
	private.POST("/session", h.RecordSession)

	admin := private.Group(
		"/superadmin",
		mw.Roles(models.RoleSuperadmin),
	)
	admin.POST("/password", h.ChangeSuperadminPassword)
	admin.POST("/owners", mw.PasswordChanged(fb), h.CreateOwner)

	admin.GET("/overview", mw.PasswordChanged(fb), h.Overview)
	admin.PUT("/payment-settings", mw.PasswordChanged(fb), h.SavePaymentSettings)
	admin.POST("/subscriptions/:id/:decision", mw.PasswordChanged(fb), h.DecideSubscription)
	admin.PUT("/cafes/:cafe/status", mw.PasswordChanged(fb), h.SetCafeStatus)

	admin.POST("/branches", mw.PasswordChanged(fb), h.CreateBranch)

	staff := private.Group("/staff", mw.Roles(models.RoleKasir)) // tanpa SubscriptionGuard agar kasir di outlet nonaktif tetap bisa pindah
	staff.GET("/outlets", h.MyOutlets)
	staff.POST("/switch", h.SwitchOutlet)

	billing := private.Group("/billing", mw.Roles(models.RoleOwner))
	billing.GET("", h.Billing)
	billing.GET("/branches", h.Branches)
	billing.POST("/branches", h.AddMyCafe)
	billing.POST("/switch", h.SwitchBranch)
	billing.POST("", h.RequestRenewal)

	owner := private.Group(
		"/owner",
		mw.Roles(models.RoleOwner),
		mw.SubscriptionGuard(fb),
	)
	owner.PUT("/profile", h.UpdateProfile)
	owner.POST("/menus", h.SaveMenu)
	owner.PUT("/menus/:id", h.SaveMenu)
	owner.DELETE("/menus/:id", h.DeleteMenu)
	owner.GET("/customers", h.ListCustomers)
	owner.GET("/customers/:phone/orders", h.CustomerOrders)
	owner.PUT("/settings", h.SaveSettings)
	owner.PUT("/wifi", h.SaveWifi)
	owner.PUT("/kasir/:uid/access", h.SaveAccess)
	owner.PUT("/logo", h.SaveLogo)
	owner.GET("/ingredients", h.ListIngredients)
	owner.POST("/ingredients", h.BuyIngredient)
	owner.PUT("/recipes/:id", h.SaveRecipe)
	owner.PUT("/fees", h.SaveFees)
	owner.GET("/dashboard", h.Dashboard)
	owner.GET("/purchasing", h.Purchasing)
	owner.POST("/suppliers", h.CreateSupplier)
	owner.POST("/po", h.CreatePO)
	owner.POST("/po/:id/:action", h.PurchaseAction)
	owner.GET("/books", h.Books)
	owner.POST("/journal", h.AddJournal)
	owner.GET("/opname", h.OpnameData)
	owner.POST("/opname", h.SaveOpname)
	owner.POST("/transfer", h.Transfer)
	owner.GET("/promos", h.ListPromos)
	owner.POST("/promos", h.CreatePromo)
	owner.POST("/promos/:id", h.ChangePromo)
	owner.DELETE("/promos/:id", h.ChangePromo)
	owner.PUT("/workplace", h.Workplace)
	owner.GET("/audit", h.AuditView)
	owner.POST("/leave/:id/:decision", h.DecideLeave)
	owner.GET("/payroll", h.PayrollData)
	owner.PUT("/payroll/profile/:uid", h.SaveProfile)
	owner.POST("/payroll/run", h.RunPayroll)
	owner.POST("/payroll/pay/:id", h.PaySlip)
	owner.GET("/insights", h.Insights)
	owner.GET("/integrations", h.ListIntegrations)
	owner.POST("/apikeys", h.CreateKey)
	owner.DELETE("/apikeys/:id", h.Remove("api_keys"))
	owner.POST("/webhooks", h.CreateHook)
	owner.DELETE("/webhooks/:id", h.Remove("webhooks"))
	owner.GET("/backup", h.Backup)
	owner.GET("/periods", h.Periods)
	owner.POST("/periods/:month/:action", h.PeriodAction)
	owner.POST("/bank/clear", h.ClearBank)
	owner.POST("/bank/import", h.ImportBank)
	owner.GET("/batches", h.Batches)
	owner.POST("/batches/:id/expiry", h.SetExpiry)
	owner.POST("/batches/:id/discard", h.DiscardBatch)
	owner.PUT("/tiers", h.SaveTiers)
	owner.POST("/rewards", h.SaveReward)
	owner.DELETE("/rewards/:id", h.DeleteReward)
	owner.GET("/prices", h.PriceLists)
	owner.PUT("/prices/:target", h.SavePriceList)
	owner.GET("/schedule", h.ScheduleView)
	owner.PUT("/schedule", h.SaveSchedule)
	owner.PUT("/shifts", h.SaveShiftDefs)
	owner.POST("/restore", h.Restore)
	owner.GET("/monitor", h.Monitor)
	owner.POST("/prices/sync", h.SyncPrices)
	owner.GET("/warehouses", h.Warehouses)
	owner.POST("/warehouses", h.CreateWarehouse)
	owner.POST("/warehouses/:id/receive", h.ReceiveToWarehouse)
	owner.POST("/wh-transfers", h.RequestTransfer)
	owner.POST("/wh-transfers/:id/:decision", h.DecideTransfer)
	owner.POST("/pr/:id/:decision", h.DecidePR)
	owner.POST("/po-return/:id", h.ReturnPurchase)
	owner.POST("/po-refund/:id", h.SupplierRefund)
	owner.GET("/hr", h.HRData)
	owner.PUT("/hr/profile/:uid", h.SaveHRProfile)
	owner.PUT("/hr/lists", h.SaveHRLists)
	owner.POST("/hr/contracts", h.SaveContract)
	owner.POST("/hr/contracts/:id/end", h.EndContract)
	owner.POST("/hr/reviews", h.SaveReview)
	owner.GET("/reorder", h.Reorder)
	owner.POST("/reorder/request", h.ReorderRequest)
	owner.PUT("/limits", h.SaveLimits)
	owner.GET("/serials", h.SerialsData)
	owner.POST("/serials/toggle", h.ToggleSerial)
	owner.POST("/serials", h.AddSerials)
	owner.POST("/serials/bahan/toggle", h.ToggleBahanSerial)
	owner.POST("/serials/bahan", h.AddBahanSerials)
	owner.GET("/export", h.Export)
	owner.GET("/devices", h.Devices)
	owner.POST("/devices/:id/:action", h.SetDevice)
	owner.GET("/campaigns", h.Campaigns)
	owner.GET("/roles", h.Roles)
	owner.POST("/roles", h.SaveRole)
	owner.PUT("/roles/:id", h.SaveRole)
	owner.DELETE("/roles/:id", h.DeleteRole)
	owner.PUT("/staff/:uid/role", h.AssignRole)
	owner.POST("/staff/:uid/logout", h.ForceLogout)
	owner.PUT("/staff/:uid/outlets", h.AssignOutlets)
	owner.GET("/security", h.Security)
	owner.PUT("/security", h.SaveSecurity)
	owner.GET("/quotes", h.Quotes)
	owner.POST("/quotes", h.CreateQuote)
	owner.POST("/quotes/:id/po", h.QuoteToPO)
	owner.DELETE("/quotes/:id", h.DeleteQuote)
	owner.GET("/stock-all", h.StockAll)
	owner.GET("/report-schedules", h.Schedules)
	owner.POST("/report-schedules", h.CreateSchedule)
	owner.POST("/report-schedules/:id/:action", h.ChangeSchedule)
	owner.DELETE("/report-schedules/:id", h.ChangeSchedule)
	owner.GET("/costs", h.ListCosts)
	owner.PUT("/costs/:id", h.SaveCost)
	owner.GET("/finance", h.CashFlow)
	owner.GET("/stock", h.StockHistory)
	owner.POST("/stock/:id", h.AdjustStock)
	owner.POST("/tables", h.CreateTable)
	owner.DELETE("/tables/:number", h.DeleteTable)
	owner.POST("/kasir", h.CreateKasir)
	owner.PUT("/kasir/:uid", h.UpdateKasir)
	owner.DELETE("/kasir/:uid", h.DeleteKasir)

	pos := private.Group(
		"/pos",
		mw.Roles(models.RoleOwner, models.RoleKasir),
		mw.SubscriptionGuard(fb),
	)
	pos.GET("/shift", h.Shifts)
	pos.POST("/shift/open", h.OpenShift)
	pos.POST("/shift/close", h.CloseShift)
	pos.POST("/finance", h.AddEntry)
	pos.GET("/customers/:phone", h.FindCustomer)
	pos.POST("/customers", h.CreateCustomer)
	pos.PUT("/customers/:phone/birthday", h.SaveBirthday)
	pos.GET("/history", h.History)
	pos.POST("/void", h.VoidOrder)
	pos.POST("/quote", h.Quote)
	pos.GET("/debts", h.Debts)
	pos.GET("/rewards", h.Rewards)
	pos.GET("/alerts", h.Alerts)
	pos.GET("/me", h.Me)
	pos.GET("/notif-prefs", h.NotifPrefs)
	pos.PUT("/notif-prefs", h.SaveNotifPrefs)
	pos.GET("/hr/me", h.MyHR)
	pos.GET("/pr", h.ListPR)
	pos.POST("/pr", h.CreatePR)
	pos.GET("/schedule", h.MySchedule)
	pos.POST("/customers/:phone/debt", h.PayDebt)
	pos.GET("/leave", h.Leaves)
	pos.POST("/leave", h.RequestLeave)
	pos.GET("/payslips", h.MySlips)
	pos.GET("/attendance", h.Attendance)
	pos.POST("/attendance/:action", h.Clock)
	pos.POST("/move", h.MoveTable)
	pos.POST("/orders", h.CreateWalkIn)
	pos.GET("/orders/:id/receipt", h.Receipt)
	pos.POST("/orders/:id/:action", h.OrderAction)
	pos.POST("/tables/:number/reset", h.ResetTable)

	return r, nil
}
