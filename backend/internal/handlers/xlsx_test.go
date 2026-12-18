package handlers

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestBuildXLSX(t *testing.T) {
	data, err := buildXLSX([]sheet{{Name: "Penjualan/2026", Rows: [][]any{{"Nama", "Total"}, {"=CMD()", int64(50000)}, {"A & B <x>", 12.5}}}})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("bukan zip yang valid: %v", err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/styles.xml", "xl/worksheets/sheet1.xml"} {
		if files[name] == "" {
			t.Fatalf("berkas %s tidak ada", name)
		}
	}
	sheet1 := files["xl/worksheets/sheet1.xml"]
	if !strings.Contains(sheet1, `t="inlineStr"`) || !strings.Contains(sheet1, "A &amp; B &lt;x&gt;") || !strings.Contains(sheet1, "<v>50000</v>") {
		t.Fatalf("isi sheet salah: %s", sheet1)
	}
	if strings.Contains(files["xl/workbook.xml"], "/") && strings.Contains(files["xl/workbook.xml"], `name="Penjualan/`) {
		t.Fatal("nama sheet tidak boleh memuat garis miring")
	}
	if colName(0) != "A" || colName(25) != "Z" || colName(26) != "AA" {
		t.Fatal("nama kolom salah")
	}
}
