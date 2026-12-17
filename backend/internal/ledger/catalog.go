package ledger

// systemCatalog is the built-in list of supported currencies and investment instruments.
// Ledgers can add or override entries with custom instruments.
var systemCatalog = []Instrument{
	{Code: "IDR", Name: "Indonesian Rupiah", Kind: "fiat", UnitLabel: "Rp", Decimals: 2},
	{Code: "USD", Name: "US Dollar", Kind: "fiat", UnitLabel: "US$", Decimals: 2},
	{Code: "SGD", Name: "Singapore Dollar", Kind: "fiat", UnitLabel: "S$", Decimals: 2},
	{Code: "EUR", Name: "Euro", Kind: "fiat", UnitLabel: "EUR", Decimals: 2},
	{Code: "JPY", Name: "Japanese Yen", Kind: "fiat", UnitLabel: "JPY", Decimals: 2},
	{Code: "AUD", Name: "Australian Dollar", Kind: "fiat", UnitLabel: "A$", Decimals: 2},
	{Code: "GBP", Name: "British Pound", Kind: "fiat", UnitLabel: "GBP", Decimals: 2},
	{Code: "MYR", Name: "Malaysian Ringgit", Kind: "fiat", UnitLabel: "MYR", Decimals: 2},
	{Code: "CNY", Name: "Chinese Yuan", Kind: "fiat", UnitLabel: "CNY", Decimals: 2},
	{Code: "HKD", Name: "Hong Kong Dollar", Kind: "fiat", UnitLabel: "HK$", Decimals: 2},
	{Code: "SAR", Name: "Saudi Riyal", Kind: "fiat", UnitLabel: "SAR", Decimals: 2},
	{Code: "BTC", Name: "Bitcoin", Kind: "crypto", UnitLabel: "BTC", Decimals: 8},
	{Code: "ETH", Name: "Ethereum", Kind: "crypto", UnitLabel: "ETH", Decimals: 8},
	{Code: "ETHW", Name: "Ethereum PoW", Kind: "crypto", UnitLabel: "ETHW", Decimals: 8},
	{Code: "USDT", Name: "Tether", Kind: "crypto", UnitLabel: "USDT", Decimals: 8},
	{Code: "USDC", Name: "USD Coin", Kind: "crypto", UnitLabel: "USDC", Decimals: 8},
	{Code: "FDUSD", Name: "First Digital USD", Kind: "crypto", UnitLabel: "FDUSD", Decimals: 8},
	{Code: "SOL", Name: "Solana", Kind: "crypto", UnitLabel: "SOL", Decimals: 8},
	{Code: "BNB", Name: "BNB", Kind: "crypto", UnitLabel: "BNB", Decimals: 8},
	{Code: "XRP", Name: "XRP", Kind: "crypto", UnitLabel: "XRP", Decimals: 8},
	{Code: "TKO", Name: "Tokocrypto", Kind: "crypto", UnitLabel: "TKO", Decimals: 8},
	{Code: "GOLD", Name: "Gold", Kind: "metal", UnitLabel: "gr", Decimals: 4},
	{Code: "SILVER", Name: "Silver", Kind: "metal", UnitLabel: "gr", Decimals: 4},
	{Code: "BBCA", Name: "Bank Central Asia", Kind: "stock_idx", UnitLabel: "lot", Decimals: 0},
	{Code: "BBRI", Name: "Bank Rakyat Indonesia", Kind: "stock_idx", UnitLabel: "lot", Decimals: 0},
	{Code: "BMRI", Name: "Bank Mandiri", Kind: "stock_idx", UnitLabel: "lot", Decimals: 0},
	{Code: "BBNI", Name: "Bank Negara Indonesia", Kind: "stock_idx", UnitLabel: "lot", Decimals: 0},
	{Code: "TLKM", Name: "Telkom Indonesia", Kind: "stock_idx", UnitLabel: "lot", Decimals: 0},
	{Code: "GOTO", Name: "GoTo Gojek Tokopedia", Kind: "stock_idx", UnitLabel: "lot", Decimals: 0},
	{Code: "ASII", Name: "Astra International", Kind: "stock_idx", UnitLabel: "lot", Decimals: 0},
	{Code: "UNVR", Name: "Unilever Indonesia", Kind: "stock_idx", UnitLabel: "lot", Decimals: 0},
	{Code: "AAPL", Name: "Apple", Kind: "stock_foreign", UnitLabel: "share", Decimals: 4},
	{Code: "NVDA", Name: "NVIDIA", Kind: "stock_foreign", UnitLabel: "share", Decimals: 4},
	{Code: "MSFT", Name: "Microsoft", Kind: "stock_foreign", UnitLabel: "share", Decimals: 4},
	{Code: "RDPU", Name: "Money market fund unit", Kind: "fund", UnitLabel: "unit", Decimals: 4},
	{Code: "RDPT", Name: "Fixed income fund unit", Kind: "fund", UnitLabel: "unit", Decimals: 4},
	{Code: "RDPS", Name: "Equity fund unit", Kind: "fund", UnitLabel: "unit", Decimals: 4},
}

func systemInstrument(code string) (Instrument, bool) {
	for _, i := range systemCatalog {
		if i.Code == code {
			return i, true
		}
	}
	return Instrument{}, false
}
