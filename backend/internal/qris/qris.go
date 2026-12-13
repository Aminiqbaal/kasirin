// Package qris mengubah QRIS statis menjadi QRIS dinamis bernominal.
package qris

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var ErrInvalid = errors.New("payload QRIS tidak valid")

// CRC16 memakai varian CCITT-FALSE (poly 0x1021, init 0xFFFF).
func CRC16(s string) string {
	crc := uint16(0xFFFF)
	for _, b := range []byte(s) {
		crc ^= uint16(b) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return fmt.Sprintf("%04X", crc)
}

func field(tag, val string) string { return fmt.Sprintf("%s%02d%s", tag, len(val), val) }

func Dynamic(static string, amount int64) (string, error) {
	s := strings.TrimSpace(static)
	n := len(s)
	if amount <= 0 || n < 12 || s[n-8:n-4] != "6304" || !strings.EqualFold(CRC16(s[:n-4]), s[n-4:]) {
		return "", ErrInvalid
	}
	body := s[:n-8]
	var out strings.Builder
	inserted := false
	for i := 0; i < len(body); {
		if i+4 > len(body) {
			return "", ErrInvalid
		}
		tag := body[i : i+2]
		size, err := strconv.Atoi(body[i+2 : i+4])
		if err != nil || size < 0 || i+4+size > len(body) {
			return "", ErrInvalid
		}
		val := body[i+4 : i+4+size]
		i += 4 + size
		if tag == "54" {
			continue // nominal lama dibuang
		}
		if tag == "01" {
			val = "12" // 12 = dinamis
		}
		if !inserted && tag > "54" {
			out.WriteString(field("54", strconv.FormatInt(amount, 10)))
			inserted = true
		}
		out.WriteString(field(tag, val))
	}
	if !inserted {
		out.WriteString(field("54", strconv.FormatInt(amount, 10)))
	}
	result := out.String() + "6304"
	return result + CRC16(result), nil
}
