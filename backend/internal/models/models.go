package models

import "time"

const (
	ColSettings      = "superadmin_settings"
	ColCafes         = "cafes"
	ColSubscriptions = "subscriptions"
	ColUsers         = "users"
	ColTables        = "tables"
	ColMenus         = "menus"
	ColOrders        = "orders"

	DocPayment     = "payment"
	DocCredentials = "credentials"
)

type Role string

const (
	RoleSuperadmin Role = "superadmin"
	RoleOwner      Role = "owner"
	RoleKasir      Role = "kasir"
)

type CafeStatus string

const (
	CafeActive         CafeStatus = "Active"
	CafePendingPayment CafeStatus = "Pending Payment"
	CafeSuspended      CafeStatus = "Suspended"
	CafeExpired        CafeStatus = "Expired"
)

type BankAccount struct {
	BankName      string `firestore:"bank_name" json:"bank_name"`
	AccountNumber string `firestore:"account_number" json:"account_number"`
	AccountName   string `firestore:"account_name" json:"account_name"`
}

type Plan struct {
	ID             string `firestore:"id" json:"id"`
	Name           string `firestore:"name" json:"name"`
	Price          int64  `firestore:"price" json:"price"` // Rupiah
	DurationMonths int    `firestore:"duration_months" json:"duration_months"`
}

// superadmin_settings/payment
type PaymentSettings struct {
	Bank        BankAccount `firestore:"bank" json:"bank"`
	QRISPayload string      `firestore:"qris_payload" json:"qris_payload"`
	Plans       []Plan      `firestore:"plans" json:"plans"`
}

// superadmin_settings/credentials (hanya backend)
type SuperadminCredentials struct {
	UID                string    `firestore:"uid"`
	Email              string    `firestore:"email"`
	PasswordHash       string    `firestore:"password_hash"`
	MustChangePassword bool      `firestore:"must_change_password"`
	UpdatedAt          time.Time `firestore:"updated_at"`
}

// cafes/{cafeId}
type Cafe struct {
	ID                  string      `firestore:"id" json:"id"`
	Name                string      `firestore:"name" json:"name"`
	OwnerUID            string      `firestore:"owner_uid" json:"owner_uid"`
	Address             string      `firestore:"address" json:"address"`
	LogoURL             string      `firestore:"logo_url" json:"logo_url"`
	ReceiptFooter       string      `firestore:"receipt_footer" json:"receipt_footer"`
	TaxPercent          int64       `firestore:"tax_percent" json:"tax_percent"`
	ServicePercent      int64       `firestore:"service_percent" json:"service_percent"`
	OnlineEnabled       bool        `firestore:"online_enabled" json:"online_enabled"`
	KitchenDisabled     bool        `firestore:"kitchen_disabled" json:"kitchen_disabled"`
	ReceiptWidth        int         `firestore:"receipt_width" json:"receipt_width"`
	WifiSSID            string      `firestore:"wifi_ssid" json:"wifi_ssid"`
	WifiPassword        string      `firestore:"wifi_password" json:"wifi_password"`
	GofoodFee           int64       `firestore:"gofood_fee" json:"gofood_fee"`
	GrabfoodFee         int64       `firestore:"grabfood_fee" json:"grabfood_fee"`
	ShopeefoodFee       int64       `firestore:"shopeefood_fee" json:"shopeefood_fee"`
	Lat                 float64     `firestore:"lat" json:"lat"`
	Lng                 float64     `firestore:"lng" json:"lng"`
	Radius              int         `firestore:"radius" json:"radius"`
	WorkStart           string      `firestore:"work_start" json:"work_start"`
	WorkEnd             string      `firestore:"work_end" json:"work_end"`
	Bank                BankAccount `firestore:"bank" json:"bank"`
	QRISPayload         string      `firestore:"qris_payload" json:"qris_payload"`
	Status              CafeStatus  `firestore:"status" json:"status"`
	PlanID              string      `firestore:"plan_id" json:"plan_id"`
	SubscriptionStart   time.Time   `firestore:"subscription_start_date" json:"subscription_start_date"`
	SubscriptionEndDate time.Time   `firestore:"subscription_end_date" json:"subscription_end_date"`
	CreatedAt           time.Time   `firestore:"created_at" json:"created_at"`
}

// HasAccess: "Pending Payment" tetap boleh beroperasi selama masa aktif belum lewat.
func (c Cafe) HasAccess(now time.Time) bool {
	return c.Status != CafeSuspended && c.Status != CafeExpired && c.SubscriptionEndDate.After(now)
}

// subscriptions/{id}: riwayat pembayaran langganan
type Subscription struct {
	ID         string     `firestore:"id" json:"id"`
	CafeID     string     `firestore:"cafe_id" json:"cafe_id"`
	Plan       Plan       `firestore:"plan" json:"plan"` // snapshot harga saat transaksi
	ProofURL   string     `firestore:"proof_url" json:"proof_url"`
	Status     string     `firestore:"status" json:"status"` // pending | approved | rejected
	Note       string     `firestore:"note" json:"note"`
	CreatedAt  time.Time  `firestore:"created_at" json:"created_at"`
	VerifiedAt *time.Time `firestore:"verified_at" json:"verified_at"`
}

// users/{uid}
type User struct {
	UID       string    `firestore:"uid" json:"uid"`
	Email     string    `firestore:"email" json:"email"`
	Name      string    `firestore:"name" json:"name"`
	Role      Role      `firestore:"role" json:"role"`
	Denied    []string  `firestore:"denied" json:"denied"`
	RoleID    string    `firestore:"role_id" json:"role_id"`
	CafeIDs   []string  `firestore:"cafe_ids" json:"cafe_ids"` // outlet tambahan yang boleh dipilih kasir
	Menus     []string  `firestore:"menus" json:"menus"`
	CafeID    string    `firestore:"cafe_id" json:"cafe_id"` // kosong untuk superadmin
	Active    bool      `firestore:"active" json:"active"`
	CreatedAt time.Time `firestore:"created_at" json:"created_at"`
}

// tables/{id}
type Table struct {
	ID             string `firestore:"id" json:"id"`
	CafeID         string `firestore:"cafe_id" json:"cafe_id"`
	Number         string `firestore:"number" json:"number"`
	Status         string `firestore:"status" json:"status"` // kosong | menunggu_pembayaran | terisi | selesai
	CurrentOrderID string `firestore:"current_order_id" json:"current_order_id"`
}

// menus/{id}
type Menu struct {
	ID        string `firestore:"id" json:"id"`
	CafeID    string `firestore:"cafe_id" json:"cafe_id"`
	Name      string `firestore:"name" json:"name"`
	Category  string `firestore:"category" json:"category"`
	Price     int64  `firestore:"price" json:"price"`
	PhotoURL  string `firestore:"photo_url" json:"photo_url"`
	Description string `firestore:"description" json:"description"`
	Available bool   `firestore:"available" json:"available"`
	TrackStock bool   `firestore:"track_stock" json:"track_stock"`
	Stock      int    `firestore:"stock" json:"stock"`
	MinStock   int    `firestore:"min_stock" json:"min_stock"`
	Unit       string `firestore:"unit" json:"unit"`
	SKU        string `firestore:"sku" json:"sku"`
	Variants []Variant `firestore:"variants" json:"variants"`
	Subcategory string `firestore:"subcategory" json:"subcategory"`
	Units []SaleUnit `firestore:"units" json:"units"`
	TrackSerial bool `firestore:"track_serial" json:"track_serial"`
	ReorderPoint int `firestore:"reorder_point" json:"reorder_point"`
	MaxStock int `firestore:"max_stock" json:"max_stock"`
	Bundle []BundleItem `firestore:"bundle" json:"bundle"`
}

type OrderItem struct {
	MenuID string `firestore:"menu_id" json:"menu_id"`
	Name   string `firestore:"name" json:"name"`
	Price  int64  `firestore:"price" json:"price"`
	Qty    int    `firestore:"qty" json:"qty"`
	Note   string `firestore:"note" json:"note"`
	Serials []string `firestore:"serials" json:"serials"`
	ListPrice int64 `firestore:"list_price" json:"list_price"` // harga sebelum diubah kasir, 0 bila tidak diubah
	Discount int64 `firestore:"discount" json:"discount"` // potongan baris ini (Rp)
	Unit string `firestore:"unit" json:"unit"` // satuan jual yang dipilih, kosong = satuan dasar
	BaseQty int `firestore:"base_qty" json:"base_qty"` // jumlah dalam satuan dasar bila memakai satuan jual
}

// orders/{id}
type Order struct {
	ID            string      `firestore:"id" json:"id"`
	CafeID        string      `firestore:"cafe_id" json:"cafe_id"`
	TableNumber   string      `firestore:"table_number" json:"table_number"`
	Items         []OrderItem `firestore:"items" json:"items"`
	Total         int64       `firestore:"total" json:"total"`
	Discount      int64       `firestore:"discount" json:"discount"`
	CashReceived  int64       `firestore:"cash_received" json:"cash_received"`
	PaidBy        string      `firestore:"paid_by" json:"paid_by"`
	CustomerPhone string      `firestore:"customer_phone" json:"customer_phone"`
	CustomerName  string      `firestore:"customer_name" json:"customer_name"`
	Contact       string      `firestore:"contact" json:"contact"`
	Channel       string      `firestore:"channel" json:"channel"`
	ChannelRef    string      `firestore:"channel_ref" json:"channel_ref"`
	Commission    int64       `firestore:"commission" json:"commission"`
	Promo         string      `firestore:"promo" json:"promo"`
	PromoOff int64 `firestore:"promo_off" json:"promo_off"`
	FifoCost int64 `firestore:"fifo_cost" json:"fifo_cost"` // biaya bahan baku menurut batch FIFO saat pesanan dibayar
	Payments []Payment `firestore:"payments" json:"payments"`
	Credit int64 `firestore:"credit" json:"credit"`
	Points int64 `firestore:"points_earned" json:"points_earned"`
	Service       int64       `firestore:"service" json:"service"`
	Tax           int64       `firestore:"tax" json:"tax"`
	PaymentMethod string      `firestore:"payment_method" json:"payment_method"` // qris | tunai | debit
	PaymentStatus string      `firestore:"payment_status" json:"payment_status"` // unpaid | paid
	Status        string      `firestore:"status" json:"status"`                 // menunggu_pembayaran | diproses | selesai | batal
	Source        string      `firestore:"source" json:"source"`                 // qr | kasir
	CreatedAt     time.Time   `firestore:"created_at" json:"created_at"`
	PaidAt        *time.Time  `firestore:"paid_at" json:"paid_at"`
}

// AuditFields dipakai middleware audit tanpa membuat paket saling bergantung.
func (u User) AuditFields() (string, string, string, string) {
	return u.UID, u.Name, string(u.Role), u.CafeID
}

// Variant mengubah harga menu (mis. Large +5000). Stok dan resep tidak berubah.
type Variant struct {
	Name  string `firestore:"name" json:"name"`
	Delta int64  `firestore:"price_delta" json:"price_delta"`
}

// BundleItem: isi sebuah paket. Menjual paket mengurangi stok komponennya.
type BundleItem struct {
	MenuID string `firestore:"menu_id" json:"menu_id"`
	Qty    int    `firestore:"qty" json:"qty"`
}

// Payment: satu bagian dari pembayaran terbagi (tunai, debit, qris, atau hutang).
type Payment struct {
	Method string `firestore:"method" json:"method" binding:"oneof=tunai debit qris hutang"`
	Amount int64  `firestore:"amount" json:"amount"`
}

// SaleUnit: satuan jual alternatif (mis. Dus = 24 satuan dasar). Price 0 berarti harga dasar x faktor.
type SaleUnit struct {
	Name   string `firestore:"name" json:"name"`
	Factor int    `firestore:"factor" json:"factor"`
	Price  int64  `firestore:"price" json:"price"`
}
