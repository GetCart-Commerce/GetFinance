package importer_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/GetCart-Commerce/GetFinance/backend/internal/importer"
)

func TestAllRealBankPDFsReconcileToZero(t *testing.T) {
	realPDFDir := os.Getenv("GETFINANCE_TEST_PDF_DIR")
	if realPDFDir == "" {
		t.Skip("GETFINANCE_TEST_PDF_DIR not set; skipping local bank statement PDF fixtures")
	}
	entries, err := os.ReadDir(realPDFDir)
	if err != nil {
		t.Skipf("real PDF fixture directory not present: %v", err)
	}
	var paths, names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".pdf") {
			paths = append(paths, filepath.Join(realPDFDir, e.Name()))
			names = append(names, e.Name())
		}
	}
	sort.Strings(paths)
	sort.Strings(names)
	if len(paths) == 0 {
		t.Fatalf("expected at least 1 PDF in %s", realPDFDir)
	}

	stmts, err := importer.ParseMultiplePDFFiles(paths, names)
	if err != nil {
		t.Fatalf("ParseMultiplePDFFiles failed: %v", err)
	}
	if len(stmts) < len(paths) {
		t.Fatalf("expected at least %d statement sections, got %d", len(paths), len(stmts))
	}

	totalTx := 0
	hashes := make(map[string]bool)
	for _, s := range stmts {
		if s.ResidualMinor != 0 {
			t.Errorf("statement %s (%s) residual=%d (want 0)", s.FileName, s.SubAccount, s.ResidualMinor)
		}
		for _, tx := range s.Transactions {
			if hashes[tx.DedupHash] {
				t.Errorf("duplicate dedup_hash %s on %s %s", tx.DedupHash, tx.Date, tx.RawDescription)
			}
			hashes[tx.DedupHash] = true
			totalTx++
		}
	}
	if totalTx == 0 {
		t.Fatalf("expected parsed transactions > 0")
	}
}

func TestGenericCSVParser(t *testing.T) {
	csvBody := "date,description,amount\n2026-12-01,Kopi Kenangan,-35000\n2026-12-02,Client Invoice,2500000\n"
	stmt, err := importer.ParseCSV("sample.csv", "Bank Checking", "IDR", strings.NewReader(csvBody))
	if err != nil {
		t.Fatalf("ParseCSV failed: %v", err)
	}
	if stmt.ResidualMinor != 0 {
		t.Fatalf("expected residual 0, got %d", stmt.ResidualMinor)
	}
	if len(stmt.Transactions) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(stmt.Transactions))
	}
	if stmt.TotalDebitMinor != 3500000 || stmt.TotalCreditMinor != 250000000 {
		t.Fatalf("unexpected totals: cr=%d db=%d", stmt.TotalCreditMinor, stmt.TotalDebitMinor)
	}
}
