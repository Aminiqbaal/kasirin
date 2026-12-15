package handlers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const (
	colKeys  = "api_keys"
	colHooks = "webhooks"
)

type apiKey struct {
	ID        string    `firestore:"id" json:"id"`
	CafeID    string    `firestore:"cafe_id" json:"-"`
	Name      string    `firestore:"name" json:"name"`
	Scopes    []string  `firestore:"scopes" json:"scopes"`
	Hash      string    `firestore:"hash" json:"-"`
	CreatedAt time.Time `firestore:"created_at" json:"created_at"`
}

type webhook struct {
	ID         string    `firestore:"id" json:"id"`
	CafeID     string    `firestore:"cafe_id" json:"-"`
	URL        string    `firestore:"url" json:"url"`
	Events     []string  `firestore:"events" json:"events"`
	Secret     string    `firestore:"secret" json:"-"`
	LastStatus string    `firestore:"last_status" json:"last_status"`
	LastAt     time.Time `firestore:"last_at" json:"last_at"`
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func digest(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }

// blockedIP menolak alamat internal agar webhook tidak bisa dipakai menyerang jaringan dalam (SSRF).
func blockedIP(ip net.IP) bool {
	return ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast()
}

var hookClient = &http.Client{
	Timeout: 3 * time.Second,
	Transport: &http.Transport{DialContext: (&net.Dialer{
		Timeout: 2 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, _ := net.SplitHostPort(address)
			if blockedIP(net.ParseIP(host)) {
				return errors.New("alamat tujuan tidak diizinkan")
			}
			return nil
		},
	}).DialContext},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// ---- API key

func (h H) CreateKey(c *gin.Context) {
	var in struct {
		Name   string   `json:"name" binding:"required,max=40"`
		Scopes []string `json:"scopes" binding:"required,min=1,max=2,dive,oneof=menus orders"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi nama dan pilih akses")
		return
	}
	ref := h.FB.Store.Collection(colKeys).NewDoc()
	secret := randomHex(24)
	_, err := ref.Create(c, apiKey{ID: ref.ID, CafeID: middleware.User(c).CafeID, Name: in.Name, Scopes: in.Scopes,
		Hash: digest(secret), CreatedAt: time.Now()})
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membuat kunci")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"key": "ksk_" + ref.ID + "." + secret}) // hanya tampil sekali
}

func (h H) ListIntegrations(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	k, e1 := h.FB.Store.Collection(colKeys).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	w, e2 := h.FB.Store.Collection(colHooks).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat integrasi")
		return
	}
	c.JSON(http.StatusOK, gin.H{"keys": decode[apiKey](k), "webhooks": decode[webhook](w)})
}

// Remove menghapus kunci atau webhook milik cafe ini. col dipilih oleh route, bukan oleh pengguna.
func (h H) Remove(col string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ref := h.FB.Store.Collection(col).Doc(c.Param("id"))
		snap, err := ref.Get(c)
		if err != nil || snap.Data()["cafe_id"] != middleware.User(c).CafeID {
			fail(c, http.StatusNotFound, "tidak ditemukan")
			return
		}
		_, err = ref.Delete(c)
		done(c, err)
	}
}

// APIKeyAuth melindungi /api/v1 (hanya baca). Format kunci: ksk_<id>.<rahasia>.
func (h H) APIKeyAuth(scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := strings.CutPrefix(c.GetHeader("X-API-Key"), "ksk_")
		id, secret, found := strings.Cut(raw, ".")
		if !ok || !found || id == "" || strings.Contains(id, "/") {
			fail(c, http.StatusUnauthorized, "kunci API tidak valid")
			c.Abort()
			return
		}
		snap, err := h.FB.Store.Collection(colKeys).Doc(id).Get(c)
		var k apiKey
		if err != nil || snap.DataTo(&k) != nil || subtle.ConstantTimeCompare([]byte(k.Hash), []byte(digest(secret))) != 1 ||
			!slices.Contains(k.Scopes, scope) {
			fail(c, http.StatusUnauthorized, "kunci API tidak valid")
			c.Abort()
			return
		}
		cs, err := h.FB.Store.Collection(models.ColCafes).Doc(k.CafeID).Get(c)
		var cafe models.Cafe
		if err != nil || cs.DataTo(&cafe) != nil || !cafe.HasAccess(time.Now()) {
			fail(c, http.StatusPaymentRequired, "langganan tidak aktif")
			c.Abort()
			return
		}
		c.Set("api_cafe", k.CafeID)
		c.Next()
	}
}

func (h H) V1Menus(c *gin.Context) {
	docs, err := h.FB.Store.Collection(models.ColMenus).Where("cafe_id", "==", c.GetString("api_cafe")).Documents(c).GetAll()
	list := []gin.H{}
	for _, m := range decode[models.Menu](docs) {
		list = append(list, gin.H{"id": m.ID, "name": m.Name, "category": m.Category, "price": m.Price, "available": m.Available, "sku": m.SKU})
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat menu")
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h H) V1Orders(c *gin.Context) {
	docs, err := h.FB.Store.Collection(models.ColOrders).Where("cafe_id", "==", c.GetString("api_cafe")).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat pesanan")
		return
	}
	from := time.Now().AddDate(0, 0, -31)
	list := []gin.H{}
	for _, o := range decode[models.Order](docs) {
		if o.PaymentStatus == "paid" && o.PaidAt != nil && o.PaidAt.After(from) && len(list) < 500 {
			list = append(list, gin.H{"id": o.ID, "total": o.Total, "payment_method": o.PaymentMethod, "status": o.Status,
				"paid_at": o.PaidAt, "items": o.Items}) // tanpa data pelanggan
		}
	}
	c.JSON(http.StatusOK, list)
}

// ---- Webhook

func (h H) CreateHook(c *gin.Context) {
	var in struct {
		URL    string   `json:"url" binding:"required,max=300"`
		Events []string `json:"events" binding:"required,min=1,max=2,dive,oneof=order.paid order.refunded"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi URL dan pilih kejadian")
		return
	}
	u, perr := url.Parse(in.URL)
	if perr != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		fail(c, http.StatusBadRequest, "URL harus https tanpa nama pengguna")
		return
	}
	ref := h.FB.Store.Collection(colHooks).NewDoc()
	secret := randomHex(24)
	_, err := ref.Create(c, webhook{ID: ref.ID, CafeID: middleware.User(c).CafeID, URL: in.URL, Events: in.Events, Secret: secret})
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal menyimpan webhook")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"secret": secret}) // hanya tampil sekali
}

// fireWebhook mengirim kejadian ke semua webhook cafe dan menunggu paling lama 3 detik.
// Penerima harus memverifikasi header X-Kasirin-Signature = HMAC-SHA256(secret, isi).
func (h H) fireWebhook(ctx context.Context, cafeID, event string, data gin.H) {
	docs, err := h.FB.Store.Collection(colHooks).Where("cafe_id", "==", cafeID).Documents(ctx).GetAll()
	if err != nil {
		return
	}
	body, _ := json.Marshal(gin.H{"event": event, "data": data, "at": time.Now().UTC()})
	var wg sync.WaitGroup
	for _, hook := range decode[webhook](docs) {
		if !slices.Contains(hook.Events, event) {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			mac := hmac.New(sha256.New, []byte(hook.Secret))
			mac.Write(body)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook.URL, bytes.NewReader(body))
			result := "gagal"
			if err == nil {
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-Kasirin-Signature", hex.EncodeToString(mac.Sum(nil)))
				if res, err := hookClient.Do(req); err == nil {
					result = res.Status
					res.Body.Close()
				}
			}
			_, _ = h.FB.Store.Collection(colHooks).Doc(hook.ID).Update(ctx, hookResult(result))
		}()
	}
	wg.Wait()
}

// ---- Backup

func (h H) Backup(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	out := gin.H{"exported_at": time.Now().UTC(), "cafe_id": cafeID}
	for _, col := range []string{models.ColMenus, models.ColTables, models.ColOrders, colIngredients, colRecipes, colSuppliers,
		colPO, colCustomers, colPromos, colFinance, colJournals, colMutations} {
		docs, err := h.FB.Store.Collection(col).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
		if err != nil {
			fail(c, http.StatusInternalServerError, "gagal membuat backup")
			return
		}
		rows := make([]map[string]interface{}, 0, len(docs))
		for _, d := range docs {
			row := d.Data()
			row["_id"] = d.Ref.ID
			rows = append(rows, row)
		}
		out[col] = rows
	}
	c.Header("Content-Disposition", `attachment; filename="backup-kasirin-`+time.Now().Format("2006-01-02")+`.json"`)
	c.JSON(http.StatusOK, out)
}

func hookResult(result string) []firestore.Update {
	return []firestore.Update{{Path: "last_status", Value: result}, {Path: "last_at", Value: time.Now()}}
}
