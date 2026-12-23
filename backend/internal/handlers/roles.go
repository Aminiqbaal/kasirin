package handlers

import (
	"net/http"
	"slices"
	"sort"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const (
	colRoles     = "roles"
	colNotifPref = "notif_prefs"
	colSecurity  = "security_settings"
)

// Izin yang benar-benar diperiksa server. Menu hanya mengatur tampilan, bukan penghalang akses.
var allPermissions = []string{"diskon", "harga", "keuangan", "pindah", "batal"}

type roleDef struct {
	ID          string   `firestore:"id" json:"id"`
	CafeID      string   `firestore:"cafe_id" json:"-"`
	Name        string   `firestore:"name" json:"name" binding:"required,max=30"`
	Permissions []string `firestore:"permissions" json:"permissions" binding:"max=10,dive,oneof=diskon harga keuangan pindah batal"`
	Menus       []string `firestore:"menus" json:"menus" binding:"max=12,dive,oneof=pos riwayat shift piutang dapur absensi sdm permintaan"`
}

// deniedFrom: izin yang TIDAK diberikan peran. Penegakan di server tetap memakai daftar larangan per pengguna.
func deniedFrom(allowed []string) []string {
	out := []string{}
	for _, p := range allPermissions {
		if !slices.Contains(allowed, p) {
			out = append(out, p)
		}
	}
	return out
}

func (h H) Roles(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	rs, e1 := h.FB.Store.Collection(colRoles).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	us, e2 := h.FB.Store.Collection(models.ColUsers).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if e1 != nil || e2 != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat peran")
		return
	}
	staff := []gin.H{}
	for _, u := range decode[models.User](us) {
		if u.Role == models.RoleKasir {
			staff = append(staff, gin.H{"uid": u.UID, "name": u.Name, "role_id": u.RoleID, "cafe_ids": u.CafeIDs})
		}
	}
	roles := decode[roleDef](rs)
	sort.Slice(roles, func(i, j int) bool { return roles[i].Name < roles[j].Name })
	c.JSON(http.StatusOK, gin.H{"roles": roles, "staff": staff})
}

// applyRole menyalin izin dan menu sebuah peran ke semua kasir yang memakainya.
func (h H) applyRole(c *gin.Context, cafeID string, r roleDef) error {
	docs, err := h.FB.Store.Collection(models.ColUsers).Where("cafe_id", "==", cafeID).Where("role_id", "==", r.ID).Documents(c).GetAll()
	if err != nil {
		return err
	}
	w := &bulk{db: h.FB.Store}
	for _, d := range docs {
		if err := w.update(c, d.Ref, []firestore.Update{{Path: "denied", Value: deniedFrom(r.Permissions)}, {Path: "menus", Value: r.Menus}}); err != nil {
			return err
		}
	}
	return w.flush(c)
}

func (h H) SaveRole(c *gin.Context) {
	var in roleDef
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "isi nama peran (maks. 30 huruf)")
		return
	}
	cafeID, col := middleware.User(c).CafeID, h.FB.Store.Collection(colRoles)
	ref := col.NewDoc()
	if id := c.Param("id"); id != "" {
		ref = col.Doc(id)
		if snap, err := ref.Get(c); err != nil || snap.Data()["cafe_id"] != cafeID {
			fail(c, http.StatusNotFound, "peran tidak ditemukan")
			return
		}
	} else if all, err := col.Where("cafe_id", "==", cafeID).Documents(c).GetAll(); err != nil || len(all) >= 20 {
		fail(c, http.StatusConflict, "maksimal 20 peran")
		return
	}
	in.ID, in.CafeID = ref.ID, cafeID
	if in.Permissions == nil {
		in.Permissions = []string{}
	}
	if in.Menus == nil {
		in.Menus = []string{}
	}
	_, err := ref.Set(c, in)
	if err == nil {
		err = h.applyRole(c, cafeID, in)
	}
	done(c, err)
}

func (h H) DeleteRole(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	ref := h.FB.Store.Collection(colRoles).Doc(c.Param("id"))
	snap, err := ref.Get(c)
	if err != nil || snap.Data()["cafe_id"] != cafeID {
		fail(c, http.StatusNotFound, "peran tidak ditemukan")
		return
	}
	users, uerr := h.FB.Store.Collection(models.ColUsers).Where("cafe_id", "==", cafeID).Where("role_id", "==", ref.ID).Documents(c).GetAll()
	if uerr == nil {
		w := &bulk{db: h.FB.Store}
		for _, d := range users { // pengguna tetap memakai izin terakhirnya, hanya penanda peran dilepas
			_ = w.update(c, d.Ref, []firestore.Update{{Path: "role_id", Value: ""}})
		}
		_ = w.flush(c)
	}
	_, err = ref.Delete(c)
	done(c, err)
}

func (h H) AssignRole(c *gin.Context) {
	var in struct {
		RoleID string `json:"role_id" binding:"omitempty,alphanum"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "peran tidak valid")
		return
	}
	userRef, ok := h.ownKasir(c)
	if !ok {
		return
	}
	if in.RoleID == "" {
		_, err := userRef.Update(c, []firestore.Update{{Path: "role_id", Value: ""}})
		done(c, err)
		return
	}
	snap, err := h.FB.Store.Collection(colRoles).Doc(in.RoleID).Get(c)
	var r roleDef
	if err != nil || snap.DataTo(&r) != nil || r.CafeID != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "peran tidak ditemukan")
		return
	}
	_, err = userRef.Update(c, []firestore.Update{{Path: "role_id", Value: r.ID}, {Path: "denied", Value: deniedFrom(r.Permissions)}, {Path: "menus", Value: r.Menus}})
	done(c, err)
}

// Me: menu yang boleh tampil bagi pengguna ini (kosong = semua).
func (h H) Me(c *gin.Context) {
	u := middleware.User(c)
	c.JSON(http.StatusOK, gin.H{"menus": u.Menus, "role_id": u.RoleID})
}

// ---- pengaturan notifikasi per pengguna

var alertKinds = [][2]string{{"pesanan", "Pesanan menunggu pembayaran"}, {"stok", "Stok di bawah titik pesan ulang"}, {"kedaluwarsa", "Batch bahan kedaluwarsa"},
	{"langganan", "Langganan hampir habis"}, {"permintaan", "Permintaan pembelian"}, {"cuti", "Pengajuan cuti"}, {"kontrak", "Kontrak berakhir"}, {"webhook", "Webhook gagal"}}

var linkKind = map[string]string{"/kasir/dashboard": "pesanan", "/owner/reorder": "stok", "/owner/batches": "kedaluwarsa", "/owner/subscription": "langganan",
	"/kasir/permintaan": "permintaan", "/kasir/sdm": "cuti", "/owner/hr": "kontrak", "/owner/integrations": "webhook"}

func (h H) mutedKinds(c *gin.Context, uid string) []string {
	snap, err := h.FB.Store.Collection(colNotifPref).Doc(uid).Get(c)
	var p struct {
		Muted []string `firestore:"muted"`
	}
	if err != nil || snap.DataTo(&p) != nil {
		return nil
	}
	return p.Muted
}

func (h H) filterAlerts(c *gin.Context, uid string, in []alert) []alert {
	muted := h.mutedKinds(c, uid)
	if len(muted) == 0 {
		return in
	}
	out := []alert{}
	for _, a := range in {
		if !slices.Contains(muted, linkKind[a.Link]) {
			out = append(out, a)
		}
	}
	return out
}

func (h H) NotifPrefs(c *gin.Context) {
	muted := h.mutedKinds(c, middleware.User(c).UID)
	if muted == nil {
		muted = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"muted": muted, "kinds": alertKinds})
}

func (h H) SaveNotifPrefs(c *gin.Context) {
	var in struct {
		Muted []string `json:"muted" binding:"max=10,dive,oneof=pesanan stok kedaluwarsa langganan permintaan cuti kontrak webhook"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pilihan notifikasi tidak valid")
		return
	}
	_, err := h.FB.Store.Collection(colNotifPref).Doc(middleware.User(c).UID).Set(c, map[string]interface{}{"muted": in.Muted})
	done(c, err)
}

// ---- keamanan

func (h H) minPassword(c *gin.Context, cafeID string) int {
	snap, err := h.FB.Store.Collection(colSecurity).Doc(cafeID).Get(c)
	var s struct {
		Min int `firestore:"min_password"`
	}
	if err != nil || snap.DataTo(&s) != nil || s.Min < 6 {
		return 6
	}
	return s.Min
}

func (h H) Security(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"min_password": h.minPassword(c, middleware.User(c).CafeID)})
}

func (h H) SaveSecurity(c *gin.Context) {
	var in struct {
		Min int `json:"min_password" binding:"min=6,max=32"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "panjang password minimal 6 sampai 32")
		return
	}
	_, err := h.FB.Store.Collection(colSecurity).Doc(middleware.User(c).CafeID).Set(c, map[string]interface{}{"min_password": in.Min})
	done(c, err)
}

// ForceLogout mencabut semua sesi seorang kasir; token lamanya langsung ditolak.
func (h H) ForceLogout(c *gin.Context) {
	ref, ok := h.ownKasir(c)
	if !ok {
		return
	}
	done(c, h.FB.Auth.RevokeRefreshTokens(c, ref.ID))
}

