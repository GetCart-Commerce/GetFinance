package advisor

import (
	"math"
	"testing"
)

func TestFinancialFormulasWorkedExamples(t *testing.T) {
	// 1. PMT: Rp 1.2B loan at 9.5% p.a. over 20 years -> Rp 11,185,574/mo
	pmt95 := math.Round(CalcPMT(1_200_000_000, 0.095, 20))
	if pmt95 != 11_185_574 {
		t.Fatalf("CalcPMT(1.2B, 9.5%%, 20y) = %.0f, want 11185574", pmt95)
	}

	// 2. PMT: Rp 1.2B loan at 11.0% p.a. over 20 years -> Rp 12,386,261/mo
	pmt11 := math.Round(CalcPMT(1_200_000_000, 0.11, 20))
	if pmt11 != 12_386_261 {
		t.Fatalf("CalcPMT(1.2B, 11.0%%, 20y) = %.0f, want 12386261", pmt11)
	}

	// 3. FV: Rp 5M/mo at 7.5% p.a. (r=0.00625/mo) for 36 months starting from Rp 10M -> Rp 213,671,370
	fv := math.Round(CalcFV(0.075, 36, 5_000_000, 10_000_000))
	if fv != 213_671_370 {
		t.Fatalf("CalcFV(7.5%%, 36m, 5M/mo, 10M) = %.0f, want 213671370", fv)
	}

	// 4. NPER: Reaching Rp 655M from Rp 55M with Rp 15M/mo at 5.5% p.a. -> ~36.4 months
	nper := CalcNPER(0.055, 15_000_000, 55_000_000, 655_000_000)
	if nper < 35.0 || nper > 37.5 {
		t.Fatalf("CalcNPER(5.5%%, 15M/mo, 55M -> 655M) = %.2f, want ~36.4", nper)
	}

	// 5. NPER unfundable (0 monthly contribution) -> returns -1
	if bad := CalcNPER(0.055, 0, 10_000_000, 100_000_000); bad != -1 {
		t.Fatalf("CalcNPER with 0 contribution = %.2f, want -1", bad)
	}
}
