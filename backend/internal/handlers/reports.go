package handlers

import (
	"bytes"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const colSchedules = "report_schedules"

type reportSchedule struct {
	ID        string    `firestore:"id" json:"id"`
	CafeID    string    `firestore:"cafe_id" json:"-"`
	Frequency string    `firestore:"frequency" json:"frequency" binding:"oneof=harian mingguan bulanan"`
	Email     string    `firestore:"email" json:"email" binding:"required,email,max=100"`
	Enabled   bool      `firestore:"enabled" json:"enabled"`
	LastSent  string    `firestore:"last_sent" json:"last_sent"`
	CreatedAt time.Time `firestore:"created_at" json:"created_at"`
}

// reportPeriod: harian = kemarin; mingguan = 7 hari terakhir sampai kemarin; bulanan = bulan kalender sebelumnya.
func reportPeriod(freq string, now time.Time) (from, to string) {
	d := now.In(wibZone)
	yesterday := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, wibZone).AddDate(0, 0, -1)
	switch freq {
	case "mingguan":
		return yesterday.AddDate(0, 0, -6).Format("2006-01-02"), yesterday.Format("2006-01-02")
	case "bulanan":
		first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, wibZone)
		return first.AddDate(0, -1, 0).Format("2006-01-02"), first.AddDate(0, 0, -1).Format("2006-01-02")
	}
	return yesterday.Format("2006-01-02"), yesterday.Format("2006-01-02")
}

// reportDue: harian setiap hari, mingguan setiap Senin, bulanan setiap tanggal 1 (WIB).
func reportDue(freq string, now time.Time) bool {
	d := now.In(wibZone)
	return freq == "harian" || (freq == "mingguan" && d.Weekday() == time.Monday) || (freq == "bulanan" && d.Day() == 1)
}

func sendMail(to, subject, body, filename string, attach []byte) error {
	host, port, user, pass, from := os.Getenv("SMTP_HOST"), os.Getenv("SMTP_PORT"), os.Getenv("SMTP_USER"), os.Getenv("SMTP_PASS"), os.Getenv("SMTP_FROM")
	if host == "" || from == "" {
		return errors.New("SMTP belum diatur di server (SMTP_HOST dan SMTP_FROM)")
	}
	if port == "" {
		port = "587"
	}
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return errors.New("SMTP_FROM bukan alamat email yang valid")
	}
	boundary := "kasirin" + randomHex(8)
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%s\r\n\r\n", from, to, mime.QEncoding.Encode("utf-8", subject), boundary)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", boundary, body)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: application/vnd.openxmlformats-officedocument.spreadsheetml.sheet; name=%q\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=%q\r\n\r\n", boundary, filename, filename)
	enc := base64.StdEncoding.EncodeToString(attach)
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	fmt.Fprintf(&b, "%s\r\n--%s--\r\n", enc, boundary)
	var auth smtp.Auth
	if user != "" {
		auth = smtp.PlainAuth("", user, pass, host)
	}
	return smtp.SendMail(host+":"+port, auth, sender.Address, []string{to}, b.Bytes())
}

// buildReport merangkum penjualan lunas sebuah periode dan melampirkan rinciannya sebagai Excel.
func (h H) buildReport(c *gin.Context, cafeID, from, to string) (subject, body string, xlsx []byte, err error) {
	cs, err := h.FB.Store.Collection(models.ColCafes).Doc(cafeID).Get(c)
	var cafe models.Cafe
	if err != nil || cs.DataTo(&cafe) != nil {
		return "", "", nil, errors.New("cafe tidak ditemukan")
	}
	docs, err := h.FB.Store.Collection(models.ColOrders).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
	if err != nil {
		return "", "", nil, err
	}
	head := sheet{Name: "Transaksi", Rows: [][]any{{"Waktu bayar", "No. pesanan", "Metode", "Total"}}}
	items := sheet{Name: "Item", Rows: [][]any{{"No. pesanan", "Menu", "Jumlah", "Subtotal"}}}
	var total int64
	count := 0
	byItem := map[string]int{}
	for _, o := range decode[models.Order](docs) {
		if o.PaymentStatus != "paid" || o.Status == "batal" || o.PaidAt == nil {
			continue
		}
		if d := o.PaidAt.In(wibZone).Format("2006-01-02"); d < from || d > to {
			continue
		}
		total, count = total+o.Total, count+1
		head.Rows = append(head.Rows, []any{o.PaidAt.In(wibZone).Format("2006-01-02 15:04"), o.ID, o.PaymentMethod, o.Total})
		for _, it := range o.Items {
			byItem[it.Name] += it.Qty
			items.Rows = append(items.Rows, []any{o.ID, it.Name, it.Qty, it.Price*int64(it.Qty) - it.Discount})
		}
	}
	type kv struct {
		Name string
		Qty  int
	}
	top := []kv{}
	for k, v := range byItem {
		top = append(top, kv{k, v})
	}
	sort.Slice(top, func(i, j int) bool { return top[i].Qty > top[j].Qty })
	body = fmt.Sprintf("Laporan penjualan %s\nPeriode: %s s.d. %s\n\nOmzet: Rp%d\nTransaksi lunas: %d\n", cafe.Name, from, to, total, count)
	if count > 0 {
		body += fmt.Sprintf("Rata-rata per transaksi: Rp%d\n", total/int64(count))
	}
	for i, t := range top[:min(len(top), 5)] {
		body += fmt.Sprintf("Terlaris %d: %s (%d)\n", i+1, t.Name, t.Qty)
	}
	body += "\nRincian lengkap ada pada lampiran Excel. Pesan ini dikirim otomatis oleh kaSIrin."
	xlsx, err = buildXLSX([]sheet{head, items})
	return "Laporan penjualan " + cafe.Name + " " + from + " s.d. " + to, body, xlsx, err
}

func (h H) deliver(c *gin.Context, s reportSchedule) error {
	from, to := reportPeriod(s.Frequency, time.Now())
	subject, body, xlsx, err := h.buildReport(c, s.CafeID, from, to)
	if err != nil {
		return err
	}
	return sendMail(s.Email, subject, body, "laporan-"+from+"-"+to+".xlsx", xlsx)
}

func (h H) Schedules(c *gin.Context) {
	docs, err := h.FB.Store.Collection(colSchedules).Where("cafe_id", "==", middleware.User(c).CafeID).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal memuat jadwal")
		return
	}
	c.JSON(http.StatusOK, gin.H{"schedules": decode[reportSchedule](docs), "smtp": os.Getenv("SMTP_HOST") != "", "cron": os.Getenv("CRON_SECRET") != ""})
}

func (h H) CreateSchedule(c *gin.Context) {
	var in reportSchedule
	cafeID := middleware.User(c).CafeID
	if c.ShouldBindJSON(&in) != nil {
		fail(c, http.StatusBadRequest, "pilih frekuensi dan isi email yang valid")
		return
	}
	if docs, err := h.FB.Store.Collection(colSchedules).Where("cafe_id", "==", cafeID).Documents(c).GetAll(); err != nil || len(docs) >= 10 {
		fail(c, http.StatusConflict, "maksimal 10 jadwal")
		return
	}
	ref := h.FB.Store.Collection(colSchedules).NewDoc()
	in.ID, in.CafeID, in.Enabled, in.LastSent, in.CreatedAt = ref.ID, cafeID, true, "", time.Now()
	_, err := ref.Create(c, in)
	done(c, err)
}

// ChangeSchedule: DELETE menghapus, POST /:id/test mengirim sekarang, POST /:id/toggle mengaktifkan atau menonaktifkan.
func (h H) ChangeSchedule(c *gin.Context) {
	ref := h.FB.Store.Collection(colSchedules).Doc(c.Param("id"))
	snap, err := ref.Get(c)
	var s reportSchedule
	if err != nil || snap.DataTo(&s) != nil || s.CafeID != middleware.User(c).CafeID {
		fail(c, http.StatusNotFound, "jadwal tidak ditemukan")
		return
	}
	switch {
	case c.Request.Method == http.MethodDelete:
		_, err = ref.Delete(c)
	case c.Param("action") == "test":
		if err = h.deliver(c, s); err != nil {
			fail(c, http.StatusBadGateway, "gagal mengirim: "+err.Error())
			return
		}
	default:
		_, err = ref.Update(c, []firestore.Update{{Path: "enabled", Value: !s.Enabled}})
	}
	done(c, err)
}

// CronReports dipanggil Vercel Cron setiap hari (header Authorization: Bearer CRON_SECRET).
func (h H) CronReports(c *gin.Context) {
	secret := os.Getenv("CRON_SECRET")
	if secret == "" || subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+secret)) != 1 {
		fail(c, http.StatusUnauthorized, "tidak diizinkan")
		return
	}
	docs, err := h.FB.Store.Collection(colSchedules).Where("enabled", "==", true).Documents(c).GetAll()
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membaca jadwal")
		return
	}
	now := time.Now()
	today := now.In(wibZone).Format("2006-01-02")
	sent, failed := 0, 0
	for _, s := range decode[reportSchedule](docs) {
		if !reportDue(s.Frequency, now) || s.LastSent == today {
			continue
		}
		if err := h.deliver(c, s); err != nil {
			failed++
			continue
		}
		_, _ = h.FB.Store.Collection(colSchedules).Doc(s.ID).Update(c, []firestore.Update{{Path: "last_sent", Value: today}})
		sent++
	}
	c.JSON(http.StatusOK, gin.H{"sent": sent, "failed": failed})
}
