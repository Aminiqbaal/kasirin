package handlers

import (
	"errors"
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/gin-gonic/gin"

	"kasirin-backend/internal/middleware"
	"kasirin-backend/internal/models"
)

const colJournals = "journals"

// Bagan akun. Digit pertama: 1 aset, 2 kewajiban, 3 modal, 4 pendapatan, 5/6 beban.
var accounts = map[string]string{
	"101": "Kas", "102": "Bank", "103": "Piutang ojek online", "104": "Piutang pelanggan", "120": "Persediaan",
	"201": "Hutang supplier", "211": "Utang pajak", "301": "Modal", "302": "Laba ditahan", "401": "Penjualan",
	"402": "Pendapatan lain", "501": "Harga pokok penjualan", "601": "Beban operasional", "602": "Beban komisi",
}

type journal struct {
	CafeID string    `firestore:"cafe_id" json:"-"`
	Date   time.Time `firestore:"date" json:"date"`
	Note   string    `firestore:"note" json:"note"`
	Debit  string    `firestore:"debit" json:"debit"`
	Credit string    `firestore:"credit" json:"credit"`
	Amount int64     `firestore:"amount" json:"amount"`
	Closing string `firestore:"closing" json:"closing"` // bulan penutupan, kosong untuk jurnal biasa
}

func (h H) AddJournal(c *gin.Context) {
	var in struct {
		Debit  string `json:"debit" binding:"required"`
		Credit string `json:"credit" binding:"required,nefield=Debit"`
		Amount int64  `json:"amount" binding:"min=1"`
		Note   string `json:"note" binding:"required,max=150"`
		Date   string `json:"date" binding:"omitempty,datetime=2006-01-02"`
	}
	if c.ShouldBindJSON(&in) != nil || accounts[in.Debit] == "" || accounts[in.Credit] == "" {
		fail(c, http.StatusBadRequest, "jurnal tidak valid")
		return
	}
	at := time.Now()
	if in.Date != "" {
		d, _ := time.ParseInLocation("2006-01-02", in.Date, wibZone)
		at = d.Add(12 * time.Hour)
	}
	if h.periodClosed(c, middleware.User(c).CafeID, at.In(wibZone).Format("2006-01")) {
		fail(c, http.StatusConflict, "periode jurnal ini sudah ditutup")
		return
	}
	_, err := h.FB.Store.Collection(colJournals).NewDoc().Create(c, journal{CafeID: middleware.User(c).CafeID,
		Date: at, Note: in.Note, Debit: in.Debit, Credit: in.Credit, Amount: in.Amount})
	done(c, err)
}

func (h H) journalData(c *gin.Context, cafeID string) ([]journal, error) {
	get := func(col string) *firestoreDocs {
		docs, err := h.FB.Store.Collection(col).Where("cafe_id", "==", cafeID).Documents(c).GetAll()
		return &firestoreDocs{docs, err}
	}
	orders, entries, buys, manual := get(models.ColOrders), get(colFinance), get(colPO), get(colJournals)
	costs, cerr := h.costMap(c, cafeID)
	if orders.err != nil || entries.err != nil || buys.err != nil || manual.err != nil || cerr != nil {
		return nil, errors.New("gagal menyusun pembukuan")
	}
	lines := decode[journal](manual.docs)
	add := func(at time.Time, note, debit, credit string, amount int64) {
		if amount > 0 {
			lines = append(lines, journal{Date: at, Note: note, Debit: debit, Credit: credit, Amount: amount})
		}
	}
	for _, o := range decode[models.Order](orders.docs) {
		if o.PaymentStatus != "paid" || o.Status == "batal" || o.PaidAt == nil {
			continue
		}
		money := "102"
		switch o.PaymentMethod {
		case "tunai":
			money = "101"
		case "online":
			money = "103"
		}
		note, at := "Penjualan "+o.ID, *o.PaidAt
		net := o.Total - o.Commission
		tax := min(o.Tax, net)
		if o.PaymentMethod == "split" {
			for _, p := range o.Payments {
				acct := map[string]string{"tunai": "101", "hutang": "104"}[p.Method]
				if acct == "" {
					acct = "102"
				}
				add(at, note, acct, "401", p.Amount)
			}
			add(at, note+" (pajak)", "401", "211", tax)
		} else {
			add(at, note, money, "211", tax)
			add(at, note, money, "401", net-tax)
		}
		add(at, note+" (komisi)", "602", "401", o.Commission)
		var cost int64
		for _, it := range o.Items {
			cost += costs[it.MenuID] * int64(it.Qty)
		}
		add(at, "HPP "+o.ID, "501", "120", cost)
	}
	for _, e := range decode[entry](entries.docs) {
		money := "102"
		if e.Cash {
			money = "101"
		}
		note := e.Category + " " + e.Note
		switch {
		case e.Category == "Refund supplier":
			add(e.CreatedAt, note, money, "201", e.Amount)
		case e.Receivable:
			add(e.CreatedAt, note, money, "104", e.Amount)
		case e.Type == "pemasukan":
			add(e.CreatedAt, note, money, "402", e.Amount)
		case e.Category == "Pembayaran supplier":
			add(e.CreatedAt, note, "201", money, e.Amount)
		case e.Inventory:
			add(e.CreatedAt, note, "120", money, e.Amount)
		default:
			add(e.CreatedAt, note, "601", money, e.Amount)
		}
	}
	for _, p := range decode[purchase](buys.docs) {
		add(p.CreatedAt, "Penerimaan dari "+p.Supplier, "120", "201", p.Billed)
	}

	return lines, nil
}

// Books menyusun jurnal otomatis dari transaksi yang ada, ditambah jurnal manual.
func (h H) Books(c *gin.Context) {
	cafeID := middleware.User(c).CafeID
	from, to := c.Query("from"), c.Query("to")
	lines, jerr := h.journalData(c, cafeID)
	if jerr != nil {
		fail(c, http.StatusInternalServerError, jerr.Error())
		return
	}
	if acct := c.Query("account"); acct != "" {
		h.bankView(c, cafeID, acct, from, to, lines)
		return
	}
	wib := time.FixedZone("WIB", 7*3600)
	balance, period := map[string]int64{}, map[string]int64{}
	shown := []journal{}
	for _, l := range lines {
		day := l.Date.In(wib).Format("2006-01-02")
		if day > to {
			continue
		}
		balance[l.Debit] += l.Amount
		balance[l.Credit] -= l.Amount
		if day >= from {
			if l.Closing == "" { // jurnal penutup tidak boleh menghapus angka laba rugi periodenya
				period[l.Debit] += l.Amount
				period[l.Credit] -= l.Amount
			}
			shown = append(shown, l)
		}
	}
	sort.Slice(shown, func(i, j int) bool { return shown[i].Date.Before(shown[j].Date) })
	c.JSON(http.StatusOK, gin.H{"accounts": accounts, "lines": shown, "balance": balance, "period": period})
}

type firestoreDocs struct {
	docs []*firestore.DocumentSnapshot
	err  error
}
