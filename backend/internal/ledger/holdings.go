package ledger

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Instrument describes how a currency/asset code is stored and displayed.
type Instrument struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	UnitLabel string `json:"unit_label"`
	Decimals  int    `json:"decimals"`
	Custom    bool   `json:"custom"`
}

// Holding is one asset account valued in its own unit with a Rp market value.
type Holding struct {
	AccountID        uuid.UUID `json:"account_id"`
	Name             string    `json:"name"`
	Code             string    `json:"code"`
	Kind             string    `json:"kind"`
	UnitLabel        string    `json:"unit_label"`
	Decimals         int       `json:"decimals"`
	QuantityMinor    int64     `json:"quantity_minor"`
	Quantity         string    `json:"quantity"`
	PriceMicros      int64     `json:"price_micros"` // Rp per 1 display unit x 1e6, 0 = no price
	PriceDate        string    `json:"price_date,omitempty"`
	PriceStale       bool      `json:"price_stale"`
	BookValueMinor   int64     `json:"book_value_minor"`   // Rp minor as booked in the ledger
	MarketValueMinor int64     `json:"market_value_minor"` // Rp minor at latest price (= book when no price)
}

var codeRe = regexp.MustCompile(`^[A-Z0-9]{2,10}$`)

const staleAfterDays = 7

// QuantityToValueMinor converts a quantity in smallest units to Rp minor (2 decimals) at a price in micros per display unit.
func QuantityToValueMinor(qtyMinor int64, decimals int, priceMicros int64) int64 {
	num := new(big.Int).Mul(big.NewInt(qtyMinor), big.NewInt(priceMicros))
	num.Mul(num, big.NewInt(100))
	den := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)
	den.Mul(den, big.NewInt(FXScale))
	half := new(big.Int).Rsh(den, 1)
	if num.Sign() >= 0 {
		num.Add(num, half)
	} else {
		num.Sub(num, half)
	}
	return new(big.Int).Quo(num, den).Int64()
}

// FormatQuantity renders a minor-unit quantity with exactly `decimals` decimals (no grouping).
func FormatQuantity(qtyMinor int64, decimals int) string {
	neg := qtyMinor < 0
	if neg {
		qtyMinor = -qtyMinor
	}
	s := fmt.Sprintf("%d", qtyMinor)
	if decimals > 0 {
		for len(s) <= decimals {
			s = "0" + s
		}
		s = s[:len(s)-decimals] + "." + s[len(s)-decimals:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

func (s *Service) customInstruments(ctx context.Context, ledgerID uuid.UUID) (map[string]Instrument, error) {
	rows, err := s.pool.Query(ctx, `SELECT code, name, kind, unit_label, decimals FROM instruments WHERE ledger_id = $1`, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Instrument{}
	for rows.Next() {
		var i Instrument
		if err := rows.Scan(&i.Code, &i.Name, &i.Kind, &i.UnitLabel, &i.Decimals); err != nil {
			return nil, err
		}
		i.Custom = true
		out[i.Code] = i
	}
	return out, rows.Err()
}

// ListInstruments returns the built-in catalog merged with the ledger's custom instruments.
func (s *Service) ListInstruments(ctx context.Context, ledgerID uuid.UUID) ([]Instrument, error) {
	custom, err := s.customInstruments(ctx, ledgerID)
	if err != nil {
		return nil, err
	}
	out := make([]Instrument, 0, len(systemCatalog)+len(custom))
	for _, i := range systemCatalog {
		if c, ok := custom[i.Code]; ok {
			out = append(out, c)
			delete(custom, i.Code)
			continue
		}
		out = append(out, i)
	}
	extra := make([]Instrument, 0, len(custom))
	for _, c := range custom {
		extra = append(extra, c)
	}
	sort.Slice(extra, func(a, b int) bool { return extra[a].Code < extra[b].Code })
	return append(out, extra...), nil
}

func (s *Service) UpsertInstrument(ctx context.Context, ledgerID uuid.UUID, in Instrument) (Instrument, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	in.UnitLabel = strings.TrimSpace(in.UnitLabel)
	if !codeRe.MatchString(in.Code) {
		return Instrument{}, errors.New("code must be 2-10 letters or digits")
	}
	switch in.Kind {
	case "fiat", "crypto", "metal", "stock_idx", "stock_foreign", "fund", "bond", "other":
	default:
		return Instrument{}, errors.New("invalid kind")
	}
	if in.Name == "" {
		in.Name = in.Code
	}
	if in.UnitLabel == "" {
		in.UnitLabel = in.Code
	}
	if in.Decimals < 0 || in.Decimals > 10 {
		return Instrument{}, errors.New("decimals must be between 0 and 10")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO instruments (ledger_id, code, name, kind, unit_label, decimals)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (ledger_id, code)
		DO UPDATE SET name = EXCLUDED.name, kind = EXCLUDED.kind, unit_label = EXCLUDED.unit_label, decimals = EXCLUDED.decimals
	`, ledgerID, in.Code, in.Name, in.Kind, in.UnitLabel, in.Decimals)
	if err != nil {
		return Instrument{}, err
	}
	in.Custom = true
	return in, nil
}

// SetPrice stores the Rp price per 1 display unit (price_micros = Rp x 1e6) for a date.
func (s *Service) SetPrice(ctx context.Context, ledgerID uuid.UUID, code string, priceMicros int64, date, source string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	if !codeRe.MatchString(code) {
		return errors.New("invalid instrument code")
	}
	if priceMicros < 0 {
		return errors.New("price must be zero or positive")
	}
	if code == "IDR" {
		return errors.New("IDR is the base currency and has no price")
	}
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return errors.New("invalid date (expected YYYY-MM-DD)")
	}
	if source == "" {
		source = "manual"
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO prices (ledger_id, code, price_date, price_micros, source)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (ledger_id, code, price_date) DO UPDATE SET price_micros = EXCLUDED.price_micros, source = EXCLUDED.source
	`, ledgerID, code, date, priceMicros, source)
	return err
}

// ListHoldings returns every non-base-currency asset account as a quantity with its latest Rp price.
func (s *Service) ListHoldings(ctx context.Context, ledgerID uuid.UUID) ([]Holding, error) {
	var base string
	if err := s.pool.QueryRow(ctx, `SELECT base_currency FROM ledgers WHERE id = $1`, ledgerID).Scan(&base); err != nil {
		return nil, ErrNotFound
	}
	custom, err := s.customInstruments(ctx, ledgerID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.name, a.currency,
		       COALESCE(SUM(jl.amount_minor), 0), COALESCE(SUM(jl.base_amount_minor), 0),
		       COALESCE(p.price_micros, 0), COALESCE(to_char(p.price_date, 'YYYY-MM-DD'), '')
		FROM accounts a
		LEFT JOIN journal_lines jl ON jl.account_id = a.id
		LEFT JOIN LATERAL (
			SELECT price_micros, price_date FROM prices
			WHERE ledger_id = a.ledger_id AND code = a.currency AND price_date <= CURRENT_DATE
			ORDER BY price_date DESC LIMIT 1
		) p ON TRUE
		WHERE a.ledger_id = $1 AND a.account_type = 'asset' AND a.is_archived = FALSE AND a.currency <> $2
		GROUP BY a.id, p.price_micros, p.price_date
		ORDER BY CASE WHEN a.sort_order > 0 THEN 0 ELSE 1 END, a.sort_order ASC, a.name
	`, ledgerID, base)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Holding{}
	today := time.Now()
	for rows.Next() {
		var h Holding
		if err := rows.Scan(&h.AccountID, &h.Name, &h.Code,
			&h.QuantityMinor, &h.BookValueMinor, &h.PriceMicros, &h.PriceDate); err != nil {
			return nil, err
		}
		inst, ok := custom[h.Code]
		if !ok {
			inst, ok = systemInstrument(h.Code)
		}
		if !ok {
			inst = Instrument{Code: h.Code, Kind: "other", UnitLabel: h.Code, Decimals: 2}
		}
		h.Kind, h.UnitLabel, h.Decimals = inst.Kind, inst.UnitLabel, inst.Decimals
		h.Quantity = FormatQuantity(h.QuantityMinor, h.Decimals)
		h.MarketValueMinor = h.BookValueMinor
		if h.PriceDate != "" {
			h.MarketValueMinor = QuantityToValueMinor(h.QuantityMinor, h.Decimals, h.PriceMicros)
			if d, err := time.Parse("2006-01-02", h.PriceDate); err == nil {
				h.PriceStale = today.Sub(d) > staleAfterDays*24*time.Hour
			}
		} else {
			h.PriceStale = true
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Service) ensureUnrealizedAccount(ctx context.Context, ledgerID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.pool.QueryRow(ctx, `
		INSERT INTO accounts (ledger_id, name, account_type, subtype, currency)
		VALUES ($1, 'Unrealized Gain/Loss', 'equity', 'unrealized', 'IDR')
		ON CONFLICT (ledger_id, name, account_type) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`, ledgerID).Scan(&id)
	return id, err
}

// Revalue posts valuation entries so each priced holding's booked Rp value equals quantity x latest price.
// Gains and losses go to the equity account 'Unrealized Gain/Loss' and never touch income or expense.
func (s *Service) Revalue(ctx context.Context, ledgerID, actorUserID uuid.UUID, date string) ([]JournalEntry, error) {
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	holdings, err := s.ListHoldings(ctx, ledgerID)
	if err != nil {
		return nil, err
	}
	var unrealized uuid.UUID
	posted := []JournalEntry{}
	for _, h := range holdings {
		if h.PriceDate == "" {
			continue
		}
		delta := h.MarketValueMinor - h.BookValueMinor
		if delta == 0 {
			continue
		}
		if unrealized == uuid.Nil {
			if unrealized, err = s.ensureUnrealizedAccount(ctx, ledgerID); err != nil {
				return nil, err
			}
		}
		e, err := s.RecordAction(ctx, ledgerID, actorUserID, RecordActionInput{
			TxDate:      date,
			UXAction:    "sync",
			Currency:    "IDR",
			Merchant:    "Revaluation " + h.Code,
			Description: fmt.Sprintf("Revalue %s %s at price date %s", h.Quantity, h.UnitLabel, h.PriceDate),
			Source:      "manual",
			Notes:       "[REVALUATION] unrealized gain/loss, not income or expense",
			Lines: []JournalLineInput{
				{AccountID: h.AccountID, AmountMinor: 0, Currency: h.Code, FXRateMicros: FXScale, BaseAmountMinor: delta},
				{AccountID: unrealized, AmountMinor: -delta, Currency: "IDR", FXRateMicros: FXScale, BaseAmountMinor: -delta},
			},
		})
		if err != nil {
			return nil, err
		}
		posted = append(posted, e)
	}
	return posted, nil
}

// ArchiveAccount hides an account, only when both native and Rp balances are exactly zero.
func (s *Service) ArchiveAccount(ctx context.Context, ledgerID, accountID uuid.UUID) error {
	var bal, base int64
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.amount_minor),0), COALESCE(SUM(jl.base_amount_minor),0)
		FROM accounts a LEFT JOIN journal_lines jl ON jl.account_id = a.id
		WHERE a.id = $1 AND a.ledger_id = $2
	`, accountID, ledgerID).Scan(&bal, &base)
	if err != nil {
		return ErrNotFound
	}
	if bal != 0 || base != 0 {
		return errors.New("account balance must be exactly zero before archiving")
	}
	tag, err := s.pool.Exec(ctx, `UPDATE accounts SET is_archived = TRUE WHERE id = $1 AND ledger_id = $2`, accountID, ledgerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, _ = s.pool.Exec(ctx, `UPDATE goals SET linked_account_ids = array_remove(linked_account_ids, $1) WHERE ledger_id = $2`, accountID, ledgerID)
	return nil
}
