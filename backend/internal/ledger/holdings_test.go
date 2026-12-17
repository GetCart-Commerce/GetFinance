package ledger

import "testing"

func TestQuantityToValueMinor(t *testing.T) {
	cases := []struct {
		name        string
		qty         int64
		decimals    int
		priceMicros int64
		want        int64
	}{
		{"11 lot BBCA at Rp 570,000", 11, 0, 570_000_000_000, 627_000_000},
		{"2 lot TLKM at Rp 214,000", 2, 0, 214_000_000_000, 42_800_000},
		{"39 lot GOTO at Rp 2,300", 39, 0, 2_300_000_000, 8_970_000},
		{"BTC 8 decimals", 205_380, 8, 790_971_824_959_000, 162_449_793},
		{"13 gr gold (4 decimals)", 130_000, 4, 2_192_307_692_308, 2_850_000_000},
		{"USD 1100.00 at Rp 16,500", 110_000, 2, 16_500_000_000, 1_815_000_000},
		{"zero price", 205_380, 8, 0, 0},
		{"negative quantity rounds symmetrically", -205_380, 8, 790_971_824_959_000, -162_449_793},
	}
	for _, c := range cases {
		if got := QuantityToValueMinor(c.qty, c.decimals, c.priceMicros); got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
}

func TestFormatQuantity(t *testing.T) {
	cases := []struct {
		qty      int64
		decimals int
		want     string
	}{
		{205_380, 8, "0.00205380"},
		{11, 0, "11"},
		{130_000, 4, "13.0000"},
		{110_000, 2, "1100.00"},
		{5, 4, "0.0005"},
		{-250, 2, "-2.50"},
		{0, 8, "0.00000000"},
	}
	for _, c := range cases {
		if got := FormatQuantity(c.qty, c.decimals); got != c.want {
			t.Errorf("FormatQuantity(%d,%d)=%q want %q", c.qty, c.decimals, got, c.want)
		}
	}
}
