package pdf

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"kasirin-backend/internal/models"
)

// loadLogo hanya menerima URL Firebase Storage (mencegah SSRF) dan mengubahnya ke JPEG.
func loadLogo(ctx context.Context, url string) []byte {
	if b64, ok := strings.CutPrefix(url, "data:image/jpeg;base64,"); ok {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil
		}
		if _, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil {
			return nil
		}
		return raw
	}
	if !strings.HasPrefix(url, "https://firebasestorage.googleapis.com/") {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width > 2000 || cfg.Height > 2000 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	flat := image.NewRGBA(src.Bounds()) // latar putih untuk PNG transparan
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), src, src.Bounds().Min, draw.Over)
	var out bytes.Buffer
	if jpeg.Encode(&out, flat, nil) != nil {
		return nil
	}
	return out.Bytes()
}

func rupiah(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return "Rp" + s
}

// Receipt membuat struk thermal 58 atau 80 mm.
func Receipt(ctx context.Context, cafe models.Cafe, o models.Order, width float64) ([]byte, error) {
	logo := loadLogo(ctx, cafe.LogoURL)
	render := func(height float64) (*fpdf.Fpdf, float64) {
		p := fpdf.NewCustom(&fpdf.InitType{UnitStr: "mm", Size: fpdf.SizeType{Wd: width, Ht: height}})
		p.SetMargins(3, 3, 3)
		p.SetAutoPageBreak(false, 0)
		p.AddPage()
		tr := p.UnicodeTranslatorFromDescriptor("")
		w := width - 6
		text := func(s, style, align string) {
			p.SetFont("Courier", style, 8)
			p.MultiCell(w, 3.5, tr(s), "", align, false)
		}
		line := func() { text(strings.Repeat("-", int(w/1.7)), "", "C") }

		if logo != nil {
			opt := fpdf.ImageOptions{ImageType: "JPG"}
			info := p.RegisterImageOptionsReader("logo", opt, bytes.NewReader(logo))
			lw, lh := 20.0, 20.0*info.Height()/info.Width()
			if lh > 20 {
				lw, lh = 20*info.Width()/info.Height(), 20
			}
			p.ImageOptions("logo", (width-lw)/2, p.GetY(), lw, lh, false, opt, 0, "")
			p.SetY(p.GetY() + lh + 2)
		}
		text(cafe.Name, "B", "C")
		text(cafe.Address, "", "C")
		line()
		wib := time.FixedZone("WIB", 7*3600)
		text("No: "+o.ID, "", "L")
		text(o.CreatedAt.In(wib).Format("02/01/2006 15:04 WIB")+"  Meja "+o.TableNumber, "", "L")
		line()
		for _, it := range o.Items {
			text(it.Name, "", "L")
			if it.Note != "" {
				text("  * "+it.Note, "I", "L")
			}
			text(strconv.Itoa(it.Qty)+" x "+rupiah(it.Price)+" = "+rupiah(it.Price*int64(it.Qty)), "", "R")
			if it.Discount > 0 {
				text("  diskon -"+rupiah(it.Discount), "I", "R")
			}
		}
		line()
		if o.Discount > 0 {
			text("Diskon -"+rupiah(o.Discount), "", "R")
		}
		if o.Service > 0 {
			text("Layanan "+rupiah(o.Service), "", "R")
		}
		if o.Tax > 0 {
			text("Pajak "+rupiah(o.Tax), "", "R")
		}
		text("TOTAL "+rupiah(o.Total), "B", "R")
		status := "BELUM LUNAS"
		if o.PaymentStatus == "paid" {
			status = "LUNAS"
		}
		text("Bayar: "+strings.ToUpper(o.PaymentMethod)+" ("+status+")", "", "L")
		for _, p := range o.Payments {
			text("  "+strings.ToUpper(p.Method)+" "+rupiah(p.Amount), "", "L")
		}
		if o.CashReceived > 0 {
			text("Tunai "+rupiah(o.CashReceived)+"  Kembali "+rupiah(o.CashReceived-o.Total), "", "L")
		}
		line()
		if cafe.WifiSSID != "" {
			text("WiFi: "+cafe.WifiSSID, "B", "C")
			if cafe.WifiPassword != "" {
				text("Password: "+cafe.WifiPassword, "", "C")
			}
			line()
		}
		text(cafe.ReceiptFooter, "", "C")
		return p, p.GetY()
	}

	_, used := render(2000) // ukur tinggi isi, lalu render ulang
	p, _ := render(max(used+5, width+1))
	var buf bytes.Buffer
	err := p.Output(&buf)
	return buf.Bytes(), err
}
