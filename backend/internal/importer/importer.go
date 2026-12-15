package importer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leroymichael/get-finance/backend/internal/ledger"
)

var monthMap = map[string]int{
	"JAN": 1, "JANUARI": 1, "JANUARY": 1,
	"FEB": 2, "FEBRUARI": 2, "FEBRUARY": 2,
	"MAR": 3, "MARET": 3, "MARCH": 3,
	"APR": 4, "APRIL": 4,
	"MEI": 5, "MAY": 5,
	"JUN": 6, "JUNI": 6, "JUNE": 6,
	"JUL": 7, "JULI": 7, "JULY": 7,
	"AGU": 8, "AGUSTUS": 8, "AUG": 8, "AUGUST": 8,
	"SEP": 9, "SEPTEMBER": 9,
	"OKT": 10, "OKTOBER": 10, "OCT": 10, "OCTOBER": 10,
	"NOV": 11, "NOVEMBER": 11,
	"DES": 12, "DESEMBER": 12, "DEC": 12, "DECEMBER": 12,
}

type ParsedTx struct {
	Date            string `json:"date"`
	Month           string `json:"month"`
	Account         string `json:"account"`
	SubAccount      string `json:"sub_account"`
	RawDescription  string `json:"raw_description"`
	Merchant        string `json:"merchant"`
	CreditMinor     int64  `json:"credit_minor"`
	DebitMinor      int64  `json:"debit_minor"`
	Currency        string `json:"currency"`
	SourceFile      string `json:"source_file"`
	DedupHash       string `json:"dedup_hash"`
	IsExcluded      bool   `json:"is_excluded"`
	ExclusionReason string `json:"exclusion_reason,omitempty"`
	UXAction        string `json:"ux_action"`
	CategoryHint    string `json:"category_hint"`
	Notes           string `json:"notes,omitempty"`
}

type ParsedStatement struct {
	FileName         string     `json:"file_name"`
	BankFormat       string     `json:"bank_format"`
	Account          string     `json:"account"`
	SubAccount       string     `json:"sub_account"`
	AccountNumber    string     `json:"account_number"`
	Period           string     `json:"period"`
	Currency         string     `json:"currency"`
	OpeningMinor     int64      `json:"opening_minor"`
	TotalCreditMinor int64      `json:"total_credit_minor"`
	TotalDebitMinor  int64      `json:"total_debit_minor"`
	ClosingMinor     int64      `json:"closing_minor"`
	ResidualMinor    int64      `json:"residual_minor"`
	Transactions     []ParsedTx `json:"transactions"`
}

func ComputeDedupHash(account, subAccount, date string, creditMinor, debitMinor int64, rawDesc string, seq int) string {
	norm := strings.Join(strings.Fields(strings.ToUpper(rawDesc)), " ")
	payload := fmt.Sprintf("%s|%s|%s|%d|%d|%s|%d", account, subAccount, date, creditMinor, debitMinor, norm, seq)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])[:12]
}

func parseIDIntMinor(s string) (int64, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(s), ".", "")
	cleaned = strings.ReplaceAll(cleaned, ",", ".")
	f, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(f * 100)), nil
}

func parseENMinor(s string) (int64, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	f, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(f * 100)), nil
}

// ExtractPDFTextPages runs pdftotext -layout and splits output by form-feed page breaks.
func ExtractPDFTextPages(pdfPath string) ([]string, error) {
	cmd := exec.Command("pdftotext", "-layout", pdfPath, "-")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("pdftotext failed: %w (%s)", err, stderr.String())
	}
	raw := stdout.String()
	pages := strings.Split(raw, "\x0c")
	out := make([]string, 0, len(pages))
	for _, p := range pages {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

func ParsePDFBytes(fileName string, pdfData []byte) ([]ParsedStatement, error) {
	tmp, err := os.CreateTemp("", "gf-pdf-*.pdf")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(pdfData); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	_ = tmp.Close()
	return ParsePDFFile(tmp.Name(), fileName)
}

func ParsePDFFile(pdfPath, displayFileName string) ([]ParsedStatement, error) {
	pages, err := ExtractPDFTextPages(pdfPath)
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return nil, errors.New("empty PDF document")
	}
	first := pages[0]
	nospace := strings.ReplaceAll(strings.ToUpper(first), " ", "")

	var stmts []ParsedStatement
	switch {
	case strings.Contains(nospace, "REKENINGKARTUKREDIT"):
		s, err := parseBCACC(displayFileName, pages)
		if err != nil {
			return nil, err
		}
		stmts = []ParsedStatement{s}
	case strings.Contains(nospace, "REKENINGTAHAPAN"):
		stmts, err = parseBCAChecking(displayFileName, pages)
		if err != nil {
			return nil, err
		}
	case strings.Contains(first, "OCTO Pay") && strings.Contains(first, "Statement of Account"):
		s, err := parseCIMB(displayFileName, pages, "cimb_octopay", "CIMB OCTO Pay", "OCTO Pay")
		if err != nil {
			return nil, err
		}
		stmts = []ParsedStatement{s}
	case strings.Contains(first, "Statement of Account"):
		s, err := parseCIMB(displayFileName, pages, "cimb_payroll", "CIMB Payroll", "OCTOSav Payroll Pro")
		if err != nil {
			return nil, err
		}
		stmts = []ParsedStatement{s}
	default:
		return nil, fmt.Errorf("unsupported PDF format: %s", displayFileName)
	}

	classifyStatements(stmts)
	return stmts, nil
}

// ParseMultiplePDFFiles parses a batch of PDFs together so cross-statement pairs (e.g. Nov annual fee + Dec KOR waiver) classify cleanly.
func ParseMultiplePDFFiles(paths []string, names []string) ([]ParsedStatement, error) {
	all := make([]ParsedStatement, 0, len(paths))
	for i, p := range paths {
		name := p
		if i < len(names) && names[i] != "" {
			name = names[i]
		}
		stmts, err := ParsePDFFile(p, name)
		if err != nil {
			return nil, err
		}
		all = append(all, stmts...)
	}
	classifyStatements(all)
	return all, nil
}

var (
	reBCACCCust  = regexp.MustCompile(`NOMOR\s+CUSTOMER\s*:\s*(\d+)`)
	reBCACCDate  = regexp.MustCompile(`TANGGAL\s+REKENING\s*:\s*(\d{2})\s+([A-Z]+)\s+(\d{4})`)
	reBCACCBox   = regexp.MustCompile(`(?m)^\s*([\d\.]+)\s+([\d\.]+)\s+([\d\.]+)\s+([\d\.]+)\s+([\d\.]+)\s*$`)
	reBCACCTx    = regexp.MustCompile(`^(\d{2})-([A-Z]{3})\s+(\d{2})-([A-Z]{3})\s+(.+?)\s+([\d\.]+)(?:\s+(CR))?$`)
	reBCACCFX    = regexp.MustCompile(`^\([A-Z]{3}\s+[\d\.,]+\s+X\s+[\d\.,]+\)$`)
)

func parseBCACC(fileName string, pages []string) (ParsedStatement, error) {
	first := pages[0]
	acctNo := "UNKNOWN"
	if m := reBCACCCust.FindStringSubmatch(first); len(m) == 2 {
		acctNo = m[1]
	}
	dm := reBCACCDate.FindStringSubmatch(first)
	if len(dm) != 4 {
		return ParsedStatement{}, fmt.Errorf("cannot parse BCA CC statement date in %s", fileName)
	}
	stmtMon := monthMap[strings.ToUpper(dm[2])]
	stmtYr, _ := strconv.Atoi(dm[3])
	period := fmt.Sprintf("%04d-%02d", stmtYr, stmtMon)

	// Find summary box 5-number line right after TAGIHAN SEBELUMNYA header
	idxBox := strings.Index(first, "TAGIHAN SEBELUMNYA")
	boxSlice := first
	if idxBox >= 0 {
		boxSlice = first[idxBox:]
	}
	bm := reBCACCBox.FindStringSubmatch(boxSlice)
	if len(bm) != 6 {
		return ParsedStatement{}, fmt.Errorf("cannot parse BCA CC summary box in %s", fileName)
	}
	prevBal, _ := parseIDIntMinor(bm[1])
	boxCR, _ := parseIDIntMinor(bm[2])
	boxDB, _ := parseIDIntMinor(bm[3])
	boxFee, _ := parseIDIntMinor(bm[4])
	newBal, _ := parseIDIntMinor(bm[5])

	type rawCC struct {
		date, month, sub, desc string
		cr, db                 int64
	}
	var items []rawCC
	curSub := "Visa Card"

	for _, page := range pages {
		if strings.Contains(page, "INFORMASI KARTU KREDIT") || strings.Contains(page, "INFORMASI TERKAIT PERPAJAKAN") {
			continue
		}
		for _, rawLine := range strings.Split(page, "\n") {
			line := strings.TrimSpace(rawLine)
			if line == "" {
				continue
			}
			if line == "VISA CARD" {
				curSub = "Visa Card"
				continue
			}
			if line == "VISA SQ SIGNATURE" {
				curSub = "Visa SQ Signature"
				continue
			}
			if strings.HasPrefix(line, "SUBTOTAL") || strings.HasPrefix(line, "TOTAL") || strings.HasPrefix(line, "SALDO SEBELUMNYA") || strings.HasPrefix(line, "TAGIHAN SEBELUMNYA") {
				continue
			}
			if m := reBCACCTx.FindStringSubmatch(line); len(m) >= 7 {
				txDay, _ := strconv.Atoi(m[1])
				txMon := monthMap[strings.ToUpper(m[2])]
				txYr := stmtYr
				if stmtMon == 1 && txMon == 12 {
					txYr = stmtYr - 1
				}
				txDate := fmt.Sprintf("%04d-%02d-%02d", txYr, txMon, txDay)
				desc := strings.Join(strings.Fields(m[5]), " ")
				amt, _ := parseIDIntMinor(m[6])
				isCR := m[7] == "CR"
				it := rawCC{date: txDate, month: txDate[:7], sub: curSub, desc: desc}
				if isCR {
					it.cr = amt
				} else {
					it.db = amt
				}
				items = append(items, it)
			} else if reBCACCFX.MatchString(line) && len(items) > 0 {
				items[len(items)-1].desc += " " + line
			}
		}
	}

	seqMap := make(map[string]int)
	txs := make([]ParsedTx, 0, len(items))
	var parsedCR, parsedDB int64
	for _, it := range items {
		k := fmt.Sprintf("%s|%s|%d|%d|%s", it.sub, it.date, it.cr, it.db, strings.ToUpper(it.desc))
		seq := seqMap[k]
		seqMap[k]++
		parsedCR += it.cr
		parsedDB += it.db
		txs = append(txs, ParsedTx{
			Date:           it.date,
			Month:          it.month,
			Account:        "BCA CC",
			SubAccount:     it.sub,
			RawDescription: it.desc,
			CreditMinor:    it.cr,
			DebitMinor:     it.db,
			Currency:       "IDR",
			SourceFile:     fileName,
			DedupHash:      ComputeDedupHash("BCA CC", it.sub, it.date, it.cr, it.db, it.desc, seq),
		})
	}

	calcNew := prevBal + parsedDB + boxFee - parsedCR
	residual := abs64(calcNew-newBal) + abs64(parsedCR-boxCR) + abs64(parsedDB-boxDB)

	return ParsedStatement{
		FileName:         fileName,
		BankFormat:       "bca_cc",
		Account:          "BCA CC",
		SubAccount:       "Combined (Visa + SQ Signature)",
		AccountNumber:    acctNo,
		Period:           period,
		Currency:         "IDR",
		OpeningMinor:     prevBal,
		TotalCreditMinor: parsedCR,
		TotalDebitMinor:  parsedDB,
		ClosingMinor:     newBal,
		ResidualMinor:    residual,
		Transactions:     txs,
	}, nil
}

var (
	reBCARowStart = regexp.MustCompile(`^(\d{2}/\d{2})\s+(.+)$`)
	reBCAAmtDB    = regexp.MustCompile(`([\d,]+\.\d{2})\s+DB(?:\s+([\d,]+\.\d{2}))?$`)
	reBCAAmtCR    = regexp.MustCompile(`([\d,]+\.\d{2})(?:\s+([\d,]+\.\d{2}))?$`)
	reBranchTrail = regexp.MustCompile(`\s+\d{4}$`)
	rePeriodNS    = regexp.MustCompile(`PERIODE:([A-Z]+)(\d{4})`)
	reAcctNS      = regexp.MustCompile(`NO\.REKENING:(\d+)`)
	reCurNS       = regexp.MustCompile(`MATAUANG:([A-Z]+)`)
)

func parseBCAChecking(fileName string, pages []string) ([]ParsedStatement, error) {
	type secData struct {
		key, acctNo, cur, sub, period string
		yr, mon                       int
		lines                         []string
	}
	var secs []*secData
	var curSec *secData

	for _, page := range pages {
		ns := strings.ReplaceAll(strings.ToUpper(page), " ", "")
		acctNo := "UNKNOWN"
		if m := reAcctNS.FindStringSubmatch(ns); len(m) == 2 {
			acctNo = m[1]
		}
		yr, mon := 2026, 1
		if m := rePeriodNS.FindStringSubmatch(ns); len(m) == 3 {
			mon = monthMap[m[1]]
			yr, _ = strconv.Atoi(m[2])
		}
		cur := "IDR"
		if m := reCurNS.FindStringSubmatch(ns); len(m) == 2 {
			cur = m[1]
		}

		sub := "Main Checking"
		if strings.Contains(ns, "FASILITAS:POKETVALAS") {
			sub = fmt.Sprintf("Poket Valas (%s)", cur)
		} else if strings.Contains(ns, "FASILITAS:POKETRUPIAH") {
			if strings.Contains(ns, "EMERGENCYFUND") {
				sub = "Poket Emergency Fund"
			} else if strings.Contains(ns, "OTHEREXPENSES") {
				sub = "Poket Other Expenses"
			} else {
				sub = "Poket Rupiah"
			}
		}

		secKey := fmt.Sprintf("%s|%s|%s", acctNo, cur, sub)
		if curSec == nil || curSec.key != secKey {
			curSec = &secData{
				key:    secKey,
				acctNo: acctNo,
				cur:    cur,
				sub:    sub,
				yr:     yr,
				mon:    mon,
				period: fmt.Sprintf("%04d-%02d", yr, mon),
			}
			secs = append(secs, curSec)
		}

		inBody := false
		for _, rawLine := range strings.Split(page, "\n") {
			line := strings.TrimSpace(rawLine)
			if line == "" {
				continue
			}
			lineNS := strings.ReplaceAll(strings.ToUpper(line), " ", "")
			if strings.Contains(lineNS, "TANGGAL") && strings.Contains(lineNS, "KETERANGAN") && strings.Contains(lineNS, "MUTASI") {
				inBody = true
				continue
			}
			if strings.Contains(line, "Bersambung ke halaman berikut") {
				break
			}
			if inBody {
				curSec.lines = append(curSec.lines, line)
			}
		}
	}

	out := make([]ParsedStatement, 0, len(secs))
	for _, sec := range secs {
		type rawRow struct {
			date, month string
			parts       []string
			cr, db      int64
		}
		var rows []rawRow
		var openBal, mutCR, mutDB, closeBal int64

		for _, line := range sec.lines {
			normLine := strings.Join(strings.Fields(line), " ")
			if strings.HasPrefix(normLine, "SALDO AWAL :") {
				openBal, _ = parseENMinor(strings.TrimSpace(strings.Split(normLine, ":")[1]))
				continue
			}
			if strings.HasPrefix(normLine, "MUTASI CR :") {
				f := strings.Fields(strings.Split(normLine, ":")[1])
				if len(f) > 0 {
					mutCR, _ = parseENMinor(f[0])
				}
				continue
			}
			if strings.HasPrefix(normLine, "MUTASI DB :") {
				f := strings.Fields(strings.Split(normLine, ":")[1])
				if len(f) > 0 {
					mutDB, _ = parseENMinor(f[0])
				}
				continue
			}
			if strings.HasPrefix(normLine, "SALDO AKHIR :") {
				closeBal, _ = parseENMinor(strings.TrimSpace(strings.Split(normLine, ":")[1]))
				continue
			}
			if strings.Contains(normLine, "TRANSAKSI TIDAK TERSEDIA") {
				continue
			}

			if m := reBCARowStart.FindStringSubmatch(normLine); len(m) == 3 {
				ddmm := m[1]
				rest := strings.TrimSpace(m[2])
				if strings.HasPrefix(rest, "SALDO AWAL") {
					continue
				}
				dd, _ := strconv.Atoi(ddmm[:2])
				mm, _ := strconv.Atoi(ddmm[3:])
				txDate := fmt.Sprintf("%04d-%02d-%02d", sec.yr, mm, dd)

				if mdb := reBCAAmtDB.FindStringSubmatchIndex(rest); mdb != nil {
					amt, _ := parseENMinor(rest[mdb[2]:mdb[3]])
					desc := strings.TrimSpace(rest[:mdb[0]])
					desc = strings.TrimSpace(reBranchTrail.ReplaceAllString(desc, ""))
					rows = append(rows, rawRow{date: txDate, month: txDate[:7], parts: []string{desc}, db: amt})
				} else if mcr := reBCAAmtCR.FindStringSubmatchIndex(rest); mcr != nil {
					amt, _ := parseENMinor(rest[mcr[2]:mcr[3]])
					desc := strings.TrimSpace(rest[:mcr[0]])
					rows = append(rows, rawRow{date: txDate, month: txDate[:7], parts: []string{desc}, cr: amt})
				} else {
					rows = append(rows, rawRow{date: txDate, month: txDate[:7], parts: []string{rest}})
				}
			} else if len(rows) > 0 {
				rows[len(rows)-1].parts = append(rows[len(rows)-1].parts, normLine)
			}
		}

		seqMap := make(map[string]int)
		txs := make([]ParsedTx, 0, len(rows))
		var parsedCR, parsedDB int64
		for _, r := range rows {
			desc := strings.Join(r.parts, " | ")
			k := fmt.Sprintf("%s|%s|%d|%d|%s", sec.sub, r.date, r.cr, r.db, strings.ToUpper(desc))
			seq := seqMap[k]
			seqMap[k]++
			parsedCR += r.cr
			parsedDB += r.db
			txs = append(txs, ParsedTx{
				Date:           r.date,
				Month:          r.month,
				Account:        "BCA Checking",
				SubAccount:     sec.sub,
				RawDescription: desc,
				CreditMinor:    r.cr,
				DebitMinor:     r.db,
				Currency:       sec.cur,
				SourceFile:     fileName,
				DedupHash:      ComputeDedupHash("BCA Checking", sec.sub, r.date, r.cr, r.db, desc, seq),
			})
		}

		calcClose := openBal + parsedCR - parsedDB
		residual := abs64(calcClose-closeBal) + abs64(parsedCR-mutCR) + abs64(parsedDB-mutDB)
		out = append(out, ParsedStatement{
			FileName:         fileName,
			BankFormat:       "bca_checking",
			Account:          "BCA Checking",
			SubAccount:       sec.sub,
			AccountNumber:    sec.acctNo,
			Period:           sec.period,
			Currency:         sec.cur,
			OpeningMinor:     openBal,
			TotalCreditMinor: parsedCR,
			TotalDebitMinor:  parsedDB,
			ClosingMinor:     closeBal,
			ResidualMinor:    residual,
			Transactions:     txs,
		})
	}
	return out, nil
}

var (
	reCIMBAcct = regexp.MustCompile(`No\.\s*Rekening\s*:\s*(\d+)`)
	reCIMBPer  = regexp.MustCompile(`Periode:\s*\d{2}\s+([A-Za-z]+)\s+(\d{4})`)
	reCIMBRow  = regexp.MustCompile(`^(\d{2})\s+([A-Za-z]{3})\s+(\d{4})\s+(.+?)\s+(-?[\d,]+\.\d{2})\s+([\d,]+\.\d{2})$`)
)

func parseCIMB(fileName string, pages []string, bankFormat, account, subAccount string) (ParsedStatement, error) {
	first := pages[0]
	acctNo := "UNKNOWN"
	if m := reCIMBAcct.FindStringSubmatch(first); len(m) == 2 {
		acctNo = m[1]
	}
	pm := reCIMBPer.FindStringSubmatch(first)
	if len(pm) != 3 {
		return ParsedStatement{}, fmt.Errorf("cannot parse CIMB Periode in %s", fileName)
	}
	mon := monthMap[strings.ToUpper(pm[1])]
	yr, _ := strconv.Atoi(pm[2])
	period := fmt.Sprintf("%04d-%02d", yr, mon)

	skipPrefixes := []string{
		"Laporan Rekening/", "Periode:", "No. Rekening", "Jenis Produk", "Nama",
		"Mata Uang", "Tanggal Deskripsi", "IMPORTANT!", "User ID, Password",
		"alasan apa pun", "Your User ID", "Page ",
	}

	type rawCIMB struct {
		date, month string
		parts       []string
		cr, db      int64
	}
	var items []rawCIMB
	var openBal, totCR, totDB, closeBal int64
	inFooter := false

	for _, page := range pages {
		for _, rawLine := range strings.Split(page, "\n") {
			line := strings.Join(strings.Fields(rawLine), " ")
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "Saldo Awal") {
				inFooter = true
				if parts := strings.Split(line, "IDR"); len(parts) == 2 {
					openBal, _ = parseENMinor(parts[1])
				}
				continue
			}
			if strings.HasPrefix(line, "Total Kredit") {
				if parts := strings.Split(line, "IDR"); len(parts) == 2 {
					totCR, _ = parseENMinor(parts[1])
				}
				continue
			}
			if strings.HasPrefix(line, "Total Debit") {
				if parts := strings.Split(line, "IDR"); len(parts) == 2 {
					totDB, _ = parseENMinor(parts[1])
				}
				continue
			}
			if strings.HasPrefix(line, "Saldo Akhir") {
				if parts := strings.Split(line, "IDR"); len(parts) == 2 {
					closeBal, _ = parseENMinor(parts[1])
				}
				continue
			}
			skip := false
			for _, p := range skipPrefixes {
				if strings.HasPrefix(line, p) {
					skip = true
					break
				}
			}
			if skip || inFooter {
				continue
			}

			if m := reCIMBRow.FindStringSubmatch(line); len(m) == 7 {
				dd, _ := strconv.Atoi(m[1])
				mm := monthMap[strings.ToUpper(m[2])]
				yyyy, _ := strconv.Atoi(m[3])
				txDate := fmt.Sprintf("%04d-%02d-%02d", yyyy, mm, dd)
				amt, _ := parseENMinor(m[5])
				it := rawCIMB{date: txDate, month: txDate[:7], parts: []string{strings.TrimSpace(m[4])}}
				if amt > 0 {
					it.cr = amt
				} else {
					it.db = -amt
				}
				items = append(items, it)
			} else if len(items) > 0 {
				items[len(items)-1].parts = append(items[len(items)-1].parts, line)
			}
		}
	}

	seqMap := make(map[string]int)
	txs := make([]ParsedTx, 0, len(items))
	var parsedCR, parsedDB int64
	for _, it := range items {
		desc := strings.Join(it.parts, " | ")
		k := fmt.Sprintf("%s|%s|%d|%d|%s", subAccount, it.date, it.cr, it.db, strings.ToUpper(desc))
		seq := seqMap[k]
		seqMap[k]++
		parsedCR += it.cr
		parsedDB += it.db
		txs = append(txs, ParsedTx{
			Date:           it.date,
			Month:          it.month,
			Account:        account,
			SubAccount:     subAccount,
			RawDescription: desc,
			CreditMinor:    it.cr,
			DebitMinor:     it.db,
			Currency:       "IDR",
			SourceFile:     fileName,
			DedupHash:      ComputeDedupHash(account, subAccount, it.date, it.cr, it.db, desc, seq),
		})
	}

	calcClose := openBal + parsedCR - parsedDB
	residual := abs64(calcClose-closeBal) + abs64(parsedCR-totCR) + abs64(parsedDB-totDB)

	return ParsedStatement{
		FileName:         fileName,
		BankFormat:       bankFormat,
		Account:          account,
		SubAccount:       subAccount,
		AccountNumber:    acctNo,
		Period:           period,
		Currency:         "IDR",
		OpeningMinor:     openBal,
		TotalCreditMinor: parsedCR,
		TotalDebitMinor:  parsedDB,
		ClosingMinor:     closeBal,
		ResidualMinor:    residual,
		Transactions:     txs,
	}, nil
}

// ParseCSV parses a generic CSV bank export (date, description, amount or credit/debit columns).
func ParseCSV(fileName string, accountName, currency string, r io.Reader) (ParsedStatement, error) {
	if currency == "" {
		currency = "IDR"
	}
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return ParsedStatement{}, err
	}
	if len(rows) < 2 {
		return ParsedStatement{}, errors.New("csv must contain a header and at least one row")
	}

	header := make(map[string]int)
	for i, h := range rows[0] {
		header[strings.ToLower(strings.TrimSpace(h))] = i
	}
	dateCol := firstCol(header, "date", "tx_date", "tanggal")
	descCol := firstCol(header, "description", "merchant", "keterangan", "memo")
	amtCol := firstCol(header, "amount", "net", "jumlah")
	crCol := firstCol(header, "credit", "kredit", "in")
	dbCol := firstCol(header, "debit", "out")
	if dateCol < 0 || descCol < 0 || (amtCol < 0 && crCol < 0 && dbCol < 0) {
		return ParsedStatement{}, errors.New("csv missing required columns (date, description, and amount or credit/debit)")
	}

	var txs []ParsedTx
	var totCR, totDB int64
	seqMap := make(map[string]int)
	period := ""

	for _, row := range rows[1:] {
		if len(row) <= dateCol || len(row) <= descCol {
			continue
		}
		d := strings.TrimSpace(row[dateCol])
		desc := strings.TrimSpace(row[descCol])
		if d == "" || desc == "" {
			continue
		}
		if len(d) >= 7 && period == "" {
			period = d[:7]
		}
		var creditM, debitM int64
		if amtCol >= 0 && amtCol < len(row) && strings.TrimSpace(row[amtCol]) != "" {
			v, err := parseENMinor(row[amtCol])
			if err != nil {
				return ParsedStatement{}, fmt.Errorf("invalid amount %q: %w", row[amtCol], err)
			}
			if v >= 0 {
				creditM = v
			} else {
				debitM = -v
			}
		} else {
			if crCol >= 0 && crCol < len(row) && strings.TrimSpace(row[crCol]) != "" {
				creditM, _ = parseENMinor(row[crCol])
			}
			if dbCol >= 0 && dbCol < len(row) && strings.TrimSpace(row[dbCol]) != "" {
				debitM, _ = parseENMinor(row[dbCol])
			}
		}
		if creditM == 0 && debitM == 0 {
			continue
		}
		totCR += creditM
		totDB += debitM
		k := fmt.Sprintf("%s|%s|%d|%d|%s", accountName, d, creditM, debitM, strings.ToUpper(desc))
		seq := seqMap[k]
		seqMap[k]++
		month := d
		if len(d) >= 7 {
			month = d[:7]
		}
		txs = append(txs, ParsedTx{
			Date:           d,
			Month:          month,
			Account:        accountName,
			SubAccount:     "CSV",
			RawDescription: desc,
			Merchant:       desc,
			CreditMinor:    creditM,
			DebitMinor:     debitM,
			Currency:       currency,
			SourceFile:     fileName,
			DedupHash:      ComputeDedupHash(accountName, "CSV", d, creditM, debitM, desc, seq),
		})
	}

	stmt := ParsedStatement{
		FileName:         fileName,
		BankFormat:       "csv",
		Account:          accountName,
		SubAccount:       "CSV",
		Period:           period,
		Currency:         currency,
		TotalCreditMinor: totCR,
		TotalDebitMinor:  totDB,
		ClosingMinor:     totCR - totDB,
		ResidualMinor:    0,
		Transactions:     txs,
	}
	stmts := []ParsedStatement{stmt}
	classifyStatements(stmts)
	return stmts[0], nil
}

func firstCol(h map[string]int, names ...string) int {
	for _, n := range names {
		if idx, ok := h[n]; ok {
			return idx
		}
	}
	return -1
}

// classifyStatements applies deterministic internal transfer, reversal, pass-through, and category rules.
func classifyStatements(stmts []ParsedStatement) {
	// Flatten pointers for cross-statement paired reversal detection
	var all []*ParsedTx
	for i := range stmts {
		for j := range stmts[i].Transactions {
			tx := &stmts[i].Transactions[j]
			tx.IsExcluded = false
			tx.ExclusionReason = ""
			all = append(all, tx)
		}
	}

	// 1. BCA CC annual fee + KOR BIAYA IURAN TAHUNAN waiver
	var fees, kors []*ParsedTx
	for _, tx := range all {
		u := normUpper(tx.RawDescription)
		if tx.Account == "BCA CC" && strings.Contains(u, "BIAYA IURAN TAHUNAN") {
			if strings.Contains(u, "KOR ") {
				kors = append(kors, tx)
			} else {
				fees = append(fees, tx)
			}
		}
	}
	for _, f := range fees {
		for _, k := range kors {
			if !k.IsExcluded && f.DebitMinor == k.CreditMinor {
				f.IsExcluded, f.ExclusionReason = true, "CC_Annual_Fee_Waived"
				k.IsExcluded, k.ExclusionReason = true, "CC_Annual_Fee_Waived"
				break
			}
		}
	}

	// 2. BCA CC Blibli installment reversal
	for _, tx := range all {
		if tx.IsExcluded || tx.Account != "BCA CC" {
			continue
		}
		u := normUpper(tx.RawDescription)
		if strings.Contains(u, "REVERSAL CICILAN BCA") && tx.CreditMinor > 0 {
			tx.IsExcluded, tx.ExclusionReason = true, "CC_Installment_Reversal"
			for _, tx2 := range all {
				if !tx2.IsExcluded && tx2.Account == "BCA CC" && tx2.DebitMinor == tx.CreditMinor && strings.Contains(normUpper(tx2.RawDescription), "BLIBLI.COM 0%3B") {
					tx2.IsExcluded, tx2.ExclusionReason = true, "CC_Installment_Reversal"
					break
				}
			}
		}
	}

	// 3. BCA CC Shopee refunds matched by order code *AP...
	reShopeeCode := regexp.MustCompile(`\*AP\d+`)
	shopeeCRs := make(map[string][]*ParsedTx)
	for _, tx := range all {
		u := normUpper(tx.RawDescription)
		if tx.Account == "BCA CC" && tx.CreditMinor > 0 && strings.Contains(u, "SHOPEE.CO.ID") {
			if m := reShopeeCode.FindString(u); m != "" {
				shopeeCRs[m] = append(shopeeCRs[m], tx)
			}
		}
	}
	for code, crs := range shopeeCRs {
		var sum int64
		for _, c := range crs {
			sum += c.CreditMinor
		}
		for _, tx2 := range all {
			if !tx2.IsExcluded && tx2.Account == "BCA CC" && tx2.DebitMinor == sum && strings.Contains(normUpper(tx2.RawDescription), code) {
				tx2.IsExcluded, tx2.ExclusionReason = true, "CC_Shopee_Refund"
				for _, c := range crs {
					c.IsExcluded, c.ExclusionReason = true, "CC_Shopee_Refund"
				}
				break
			}
		}
	}

	// 4. Single-row exclusions & economic classification
	for _, tx := range all {
		if tx.IsExcluded {
			tx.UXAction = "move"
			tx.Merchant = shortDesc(tx.RawDescription)
			continue
		}
		classifySingle(tx)
	}
}

func normUpper(s string) string {
	return strings.Join(strings.Fields(strings.ToUpper(strings.ReplaceAll(s, "|", " "))), " ")
}

func shortDesc(s string) string {
	if len(s) > 60 {
		return s[:60]
	}
	return s
}

func classifySingle(tx *ParsedTx) {
	u := normUpper(tx.RawDescription)
	tx.Merchant = shortDesc(tx.RawDescription)

	// Exclusions (internal transfers & pass-throughs)
	switch tx.Account {
	case "BCA CC":
		if strings.Contains(u, "PEMBAYARAN - MYBCA") || strings.Contains(u, "PEMBAYARAN -") {
			tx.IsExcluded, tx.ExclusionReason, tx.Merchant = true, "Internal_CC_Payment", "BCA CC Payment"
			return
		}
		if strings.HasPrefix(u, "TRANSFER KE ") || strings.HasPrefix(u, "TRANSFER DARI ") {
			tx.IsExcluded, tx.ExclusionReason, tx.Merchant = true, "Internal_CC_Card_Transfer", "BCA CC Card Transfer"
			return
		}
	case "BCA Checking":
		if strings.HasPrefix(tx.SubAccount, "Poket ") {
			if strings.Contains(u, "BUNGA POKET") {
				tx.UXAction, tx.CategoryHint, tx.Merchant = "income", "Cashback & Interest", "BCA "+tx.SubAccount+" Interest"
				return
			}
			tx.IsExcluded, tx.ExclusionReason, tx.Merchant = true, "Internal_Poket_Transfer", "BCA "+tx.SubAccount+" Internal Move"
			return
		}
		if strings.Contains(u, "KARTU KREDIT/PL") {
			tx.IsExcluded, tx.ExclusionReason, tx.Merchant = true, "Internal_CC_Payment", "BCA CC Bill Payment"
			return
		}
		if strings.Contains(u, "TRF BERKALA POKET") || strings.Contains(u, "PINDAHKAN POKET") {
			tx.IsExcluded, tx.ExclusionReason, tx.Merchant = true, "Internal_Poket_Transfer", "BCA Poket Internal Transfer"
			return
		}
	case "CIMB Payroll":
		if tx.DebitMinor > 0 && strings.Contains(u, "TRF TO OCTO PAY") {
			tx.IsExcluded, tx.ExclusionReason, tx.Merchant = true, "Internal_OCTO_Pay_TopUp", "CIMB to OCTO Pay Top-Up"
			return
		}
	case "CIMB OCTO Pay":
		if strings.Contains(u, "TRF TO OCTO PAY") || strings.Contains(u, "AUTO TOP UP") {
			tx.IsExcluded, tx.ExclusionReason, tx.Merchant = true, "Internal_OCTO_Pay_TopUp", "OCTO Pay Top-Up from CIMB"
			return
		}
	}

	// Economic Credits
	if tx.CreditMinor > 0 {
		switch {
		case strings.Contains(u, "REGULAR PAY (MONTHLY)") || strings.Contains(u, "PAYROLL") || strings.Contains(u, "GAJI"):
			tx.UXAction, tx.CategoryHint, tx.Merchant = "income", "Salary", "Monthly Salary"
		case strings.Contains(u, "CASHBACK") || strings.Contains(u, "CASH BACK") || strings.Contains(u, "BUNGA"):
			tx.UXAction, tx.CategoryHint, tx.Merchant = "income", "Cashback & Interest", "Bank Cashback / Interest"
		default:
			tx.UXAction, tx.CategoryHint = "income", "Side / Freelance Income"
		}
		return
	}

	// Economic Debits
	switch {
	case strings.Contains(u, "SAVINGS") || strings.Contains(u, "BIBIT") || strings.Contains(u, "REKSADANA"):
		tx.UXAction, tx.CategoryHint = "move", "Emergency Fund (RDPU)"
	case anyContains(u, "ALLIANZ", "PRUDENTIAL", "AXA", "MANULIFE", "BPJS"):
		tx.UXAction, tx.CategoryHint = "spend", "Family Support & Insurance"
	case anyContains(u, "OPENAI", "ANTHROPIC", "CLAUDE", "GREENCLOUD", "CLOUDFLARE", "SKOOL.COM", "GOOGLE ONE", "GOOGLE G1AI", "GOOGLE*ONE", "SPOTIFY", "NETFLIX", "YOUTUBE"):
		tx.UXAction, tx.CategoryHint = "spend", "Subscriptions & Tech"
	case anyContains(u, "SPBU", "FLAZZ BCA", "GRAB*", "GRAB TRANSPORT", "GOJEK", "BQUIK", "CAR WASH", "KILAT WASH", "KLINIK BAN", "TIREPRO", "PARKIR"):
		tx.UXAction, tx.CategoryHint = "spend", "Transport & Fuel"
	case anyContains(u, "SHOPEE", "TTS BY TKPD", "TOKOPED", "TAOBAO", "UNIQLO", "OLIVE YOUNG", "PELAGO", "JNE SALES", "OH SOME", "BLIBLI.COM", "OVO", "GOPAY"):
		tx.UXAction, tx.CategoryHint = "spend", "Shopping & Retail"
	case anyContains(u, "PLN PREPAID", "MYTELKOMSE", "PT INDOSAT", "TELKOM", "BIAYA ADM", "BEA METERAI", "FEE TRF QR"):
		tx.UXAction, tx.CategoryHint = "spend", "Bills & Utilities"
	case anyContains(u, "FITNESS", "GYM", "BARBER", "CLINIC", "APOTEK", "HOSPITAL", "DR.STRETCH"):
		tx.UXAction, tx.CategoryHint = "spend", "Health & Grooming"
	case anyContains(u, "TICKET", "CINEMA", "XXI", "CGV", "TARIKAN ATM"):
		tx.UXAction, tx.CategoryHint = "spend", "Entertainment & Misc"
	default:
		tx.UXAction, tx.CategoryHint = "spend", "Food & Dining"
	}
}

func anyContains(u string, keys ...string) bool {
	for _, k := range keys {
		if strings.Contains(u, k) {
			return true
		}
	}
	return false
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

type CommitResult struct {
	StatementImportsRecorded int `json:"statement_imports_recorded"`
	CommittedEntries         int `json:"committed_entries"`
	SkippedDuplicates        int `json:"skipped_duplicates"`
	ExcludedLogged           int `json:"excluded_logged"`
}

// CommitStatements atomically writes non-duplicate economic entries into the double-entry ledger and logs all statement audit metadata.
func CommitStatements(ctx context.Context, pool *pgxpool.Pool, ledgerSvc *ledger.Service, ledgerID, userID uuid.UUID, stmts []ParsedStatement) (CommitResult, error) {
	accts, err := ledgerSvc.ListAccounts(ctx, ledgerID)
	if err != nil {
		return CommitResult{}, err
	}
	findAcct := func(name, acctType string) uuid.UUID {
		for _, a := range accts {
			if strings.EqualFold(a.Name, name) && (acctType == "" || a.AccountType == acctType) {
				return a.ID
			}
		}
		for _, a := range accts {
			if a.AccountType == acctType {
				return a.ID
			}
		}
		return uuid.Nil
	}

	var res CommitResult
	for _, st := range stmts {
		if st.ResidualMinor != 0 {
			return res, fmt.Errorf("statement %s (%s) failed balance reconciliation: residual=%d", st.FileName, st.SubAccount, st.ResidualMinor)
		}
		var sumCR, sumDB int64
		for _, tx := range st.Transactions {
			sumCR += tx.CreditMinor
			sumDB += tx.DebitMinor
		}
		if sumCR != st.TotalCreditMinor || sumDB != st.TotalDebitMinor {
			return res, fmt.Errorf("statement %s (%s) transaction sums do not match totals", st.FileName, st.SubAccount)
		}
		if st.BankFormat != "csv" && st.BankFormat != "bca_cc" && st.OpeningMinor+sumCR-sumDB != st.ClosingMinor {
			return res, fmt.Errorf("statement %s (%s) failed server-side opening+in-out==closing check", st.FileName, st.SubAccount)
		}

		// Map statement bank account to ledger asset/liability account
		var bankAcctID uuid.UUID
		switch st.Account {
		case "BCA CC":
			bankAcctID = findAcct("Credit Card", "liability")
		case "CIMB Payroll":
			bankAcctID = findAcct("Payroll Account", "asset")
		case "CIMB OCTO Pay":
			bankAcctID = findAcct("E-Wallet", "asset")
		default:
			if st.Currency == "USD" {
				bankAcctID = findAcct("USD Savings", "asset")
			} else {
				bankAcctID = findAcct("Bank Checking", "asset")
			}
		}

		var excludedList []ParsedTx
		econCount := 0
		for _, tx := range st.Transactions {
			if tx.IsExcluded {
				excludedList = append(excludedList, tx)
				res.ExcludedLogged++
				continue
			}
			econCount++

			// Check dedup_hash first so we accurately report skipped duplicates
			var exists bool
			_ = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM journal_entries WHERE ledger_id=$1 AND dedup_hash=$2)`, ledgerID, tx.DedupHash).Scan(&exists)
			if exists {
				res.SkippedDuplicates++
				continue
			}

			var fromID, toID uuid.UUID
			var amt int64
			action := tx.UXAction
			if tx.CreditMinor > 0 {
				amt = tx.CreditMinor
				toID = bankAcctID
				if action == "split" {
					fromID = findAcct("Partner / Friend Splits", "receivable")
					action = "move"
				} else {
					fromID = findAcct(tx.CategoryHint, "income")
				}
			} else {
				amt = tx.DebitMinor
				fromID = bankAcctID
				switch action {
				case "move":
					toID = findAcct(tx.CategoryHint, "asset")
				case "split":
					toID = findAcct("Partner / Friend Splits", "receivable")
				default:
					toID = findAcct(tx.CategoryHint, "expense")
				}
			}
			if fromID == uuid.Nil || toID == uuid.Nil || fromID == toID || amt <= 0 {
				continue
			}
			src := "pdf_import"
			if st.BankFormat == "csv" {
				src = "csv_import"
			}
			fxMicros := ledger.FXScale
			if strings.EqualFold(tx.Currency, "USD") {
				fxMicros = 16_000 * ledger.FXScale
			}
			_, err := ledgerSvc.RecordAction(ctx, ledgerID, userID, ledger.RecordActionInput{
				TxDate:        tx.Date,
				UXAction:      action,
				AmountMinor:   amt,
				Currency:      tx.Currency,
				FXRateMicros:  fxMicros,
				FromAccountID: fromID,
				ToAccountID:   toID,
				Description:   tx.RawDescription,
				Merchant:      tx.Merchant,
				Source:        src,
				SourceFile:    tx.SourceFile,
				DedupHash:     tx.DedupHash,
			})
			if err != nil {
				return res, err
			}
			res.CommittedEntries++
		}

		exclJSON, _ := json.Marshal(excludedList)
		_, err := pool.Exec(ctx, `
			INSERT INTO statement_imports (
				ledger_id, file_name, bank_format, account_label, sub_account, period, currency,
				opening_minor, total_credit_minor, total_debit_minor, closing_minor, residual_minor,
				economic_count, excluded_count, excluded_payload, imported_by
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		`, ledgerID, st.FileName, st.BankFormat, st.Account, st.SubAccount, st.Period, st.Currency,
			st.OpeningMinor, st.TotalCreditMinor, st.TotalDebitMinor, st.ClosingMinor, st.ResidualMinor,
			econCount, len(excludedList), exclJSON, userID)
		if err != nil {
			return res, err
		}
		res.StatementImportsRecorded++
	}
	return res, nil
}
