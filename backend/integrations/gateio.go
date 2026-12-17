package integrations

import (
	"fmt"
	"strings"
	"sync"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
)

type GateIoTickerResponse struct {
	CurrencyPair     string `json:"currency_pair"`
	Last             string `json:"last"`
	LowestAsk        string `json:"lowest_ask"`
	LowestSize       string `json:"lowest_size"`
	HighestBid       string `json:"highest_bid"`
	HighestSize      string `json:"highest_size"`
	ChangePercentage string `json:"change_percentage"`
	ChangeUtc0       string `json:"change_utc0"`
	ChangeUtc8       string `json:"change_utc8"`
	BaseVolume       string `json:"base_volume"`
	QuoteVolume      string `json:"quote_volume"`
	High24H          string `json:"high_24h"`
	Low24H           string `json:"low_24h"`
}

type GateIOSpotBookTickerResponse struct {
	CurrencyPair string `json:"currency_pair"`
	Bid          string `json:"bid"`
	BidSize      string `json:"bid_size"`
	Ask          string `json:"ask"`
	AskSize      string `json:"ask_size"`
}

type GateIoCurrencyResponse struct {
	Currency         string `json:"currency"`
	Delisted         bool   `json:"delisted"`
	WithdrawDisabled bool   `json:"withdraw_disabled"`
	WithdrawDelayed  bool   `json:"withdraw_delayed"`
	DepositDisabled  bool   `json:"deposit_disabled"`
	TradeDisabled    bool   `json:"trade_disabled"`
	Chain            string `json:"chain"`
}

func getAvailableListTickers() ([]GateIoTickerResponse, error) {
	url := "https://api.gateio.ws/api/v4/spot/tickers"
	var response []GateIoTickerResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, err
	}

	return response, nil
}

func getGateIOSpotBookTickers() (map[string]GateIOSpotBookTickerResponse, error) {
	// Gate.io does not have a global /spot/book_ticker REST endpoint for all symbols.
	// Returning an empty map causes getGateIOSpotPrices to use the volume-based fallback.
	// Real depth is fetched on-demand for profitable opportunities in process.go.
	return map[string]GateIOSpotBookTickerResponse{}, nil
}

func getCurrencyInfo() ([]GateIoCurrencyResponse, error) {
	url := "https://api.gateio.ws/api/v4/spot/currencies"
	var response []GateIoCurrencyResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, err
	}

	return response, nil
}

func remapFilterCurrencyInfo(currencyInfo []GateIoCurrencyResponse) map[string][]string {
	currencyMap := make(map[string][]string)
	for _, currency := range currencyInfo {
		if !currency.DepositDisabled && !currency.WithdrawDisabled && !currency.WithdrawDelayed {
			currencyMap[currency.Currency] = []string{currency.Chain}
		}
	}

	return currencyMap
}

func existKeyInMap(key string, currencyMap map[string][]string) bool {
	_, ok := currencyMap[key]
	return ok
}

func extractExchangePrices(tickerList []GateIoTickerResponse, currencyList map[string][]string) map[string][]float64 {
	exchangePrices := make(map[string][]float64)
	nowMs := pkg.NowMs()
	for _, ticker := range tickerList {
		currencyPair := strings.ReplaceAll(ticker.CurrencyPair, "_", "-")
		ask := pkg.ParseFloat64(ticker.LowestAsk)
		bid := pkg.ParseFloat64(ticker.HighestBid)
		volume := pkg.ParseFloat64(ticker.QuoteVolume)
		if volume > pkg.CapitalizationThreshold {
			if verifyKeyHaveQuoteSufix(currencyPair) {
				parts := strings.Split(currencyPair, "-")
				if len(parts) > 0 {
					base := parts[0]
					if existKeyInMap(base, currencyList) {
						var askQty, bidQty float64
						if bbo, ok := pkg.GetGlobalBBO(constants.GATE_IO, ticker.CurrencyPair); ok && bbo.UpdatedAt > 0 && (nowMs-bbo.UpdatedAt) <= 3000 {
							ask = bbo.AskPrice
							bid = bbo.BidPrice
							bidQty = bbo.BidQty
							askQty = bbo.AskQty
						} else if bbo, ok := pkg.GetGlobalBBO(constants.GATE_IO, currencyPair); ok && bbo.UpdatedAt > 0 && (nowMs-bbo.UpdatedAt) <= 3000 {
							ask = bbo.AskPrice
							bid = bbo.BidPrice
							bidQty = bbo.BidQty
							askQty = bbo.AskQty
						} else {
							bidQty = pkg.ParseFloat64(ticker.HighestSize)
							askQty = pkg.ParseFloat64(ticker.LowestSize)
						}
						exchangePrices[currencyPair] = []float64{ask, bid, volume, askQty, bidQty}
					}
				}
			}
		}
	}

	return exchangePrices
}

func GetPricesGateIo() (map[string][]float64, map[string][]string, error) {
	tickerList, err := getAvailableListTickers()
	if err != nil {
		return nil, nil, err
	}

	currencyList, err := getCurrencyInfo()
	if err != nil {
		return nil, nil, err
	}

	exchangeChains := remapFilterCurrencyInfo(currencyList)
	exchangePrices := extractExchangePrices(tickerList, exchangeChains)
	return exchangePrices, exchangeChains, nil
}

func GetBookGateIo(coin string) *OrderBook {
	// Cache-first: coin is "BTC_USDT" format — matches RawSymbol written by the Gate.io spot collector.
	// Spot quantities are in base asset; contractSize = 1.0.
	if book, ok := GetOrderBookFromCache(constants.GATE_IO, coin, 1.0); ok {
		return book
	}
	fallbackCoin := strings.ReplaceAll(coin, "_", "")
	if book, ok := GetOrderBookFromCache(constants.GATE_IO, fallbackCoin, 1.0); ok {
		return book
	}
	// REST fallback
	restCoin := coin
	if !strings.Contains(restCoin, "_") && strings.HasSuffix(restCoin, "USDT") {
		restCoin = strings.TrimSuffix(restCoin, "USDT") + "_USDT"
	}
	url := fmt.Sprintf("https://api.gateio.ws/api/v4/spot/order_book?currency_pair=%s&limit=1", restCoin)
	var result struct {
		Current int        `json:"current"`
		Update  int        `json:"update"`
		Asks    [][]string `json:"asks"`
		Bids    [][]string `json:"bids"`
	}

	if err := doGet(url, nil, &result); err != nil {
		return nil
	}

	totalBuy, totalSell := CalculateTotalAvailableForOrderBook(result.Bids, result.Asks)

	return &OrderBook{
		Coin:          coin,
		AvailableBuy:  totalBuy,
		AvailableSell: totalSell,
		Bids:          result.Bids,
		Asks:          result.Asks,
	}
}

var gateioContractSizes sync.Map

func getGateIOContractSize(contract string) float64 {
	formatted := contract
	if !strings.Contains(formatted, "_") {
		if strings.HasSuffix(formatted, "USDT") {
			formatted = strings.TrimSuffix(formatted, "USDT") + "_USDT"
		}
	}

	if val, ok := gateioContractSizes.Load(formatted); ok {
		return val.(float64)
	}

	url := "https://api.gateio.ws/api/v4/futures/usdt/contracts"
	var response []struct {
		Name             string `json:"name"`
		QuantoMultiplier string `json:"quanto_multiplier"`
	}

	if err := doGet(url, nil, &response); err == nil && len(response) > 0 {
		for _, item := range response {
			size := pkg.ParseFloat64(item.QuantoMultiplier)
			if size <= 0 {
				size = 1.0
			}
			gateioContractSizes.Store(item.Name, size)
		}
		if val, ok := gateioContractSizes.Load(formatted); ok {
			return val.(float64)
		}
	}

	return 1.0
}

func GetGateIOFutureBook(contract string) *OrderBook {
	// Gate.io futures WS reports BidQty/AskQty in contract units.
	// getGateIOContractSize returns the quanto_multiplier (contracts → base asset),
	// memoised in a sync.Map — O(1) after first REST warm-up.
	formattedContract := contract
	if !strings.Contains(formattedContract, "_") {
		if strings.HasSuffix(formattedContract, "USDT") {
			formattedContract = strings.TrimSuffix(formattedContract, "USDT") + "_USDT"
		}
	}
	contractSize := getGateIOContractSize(formattedContract)
	if book, ok := GetOrderBookFromCache(constants.GATE_IO, formattedContract, contractSize); ok {
		return book
	}
	// REST fallback
	url := fmt.Sprintf("https://api.gateio.ws/api/v4/futures/usdt/order_book?contract=%s&limit=1", formattedContract)
	var result struct {
		Id   int64 `json:"id"`
		Asks []struct {
			P string  `json:"p"`
			S float64 `json:"s"`
		} `json:"asks"`
		Bids []struct {
			P string  `json:"p"`
			S float64 `json:"s"`
		} `json:"bids"`
	}

	if err := doGet(url, nil, &result); err != nil {
		return nil
	}

	bidsStr := make([][]string, len(result.Bids))
	for i, bid := range result.Bids {
		price := pkg.ParseFloat64(bid.P)
		qty := bid.S * contractSize
		bidsStr[i] = []string{
			fmt.Sprintf("%f", price),
			fmt.Sprintf("%f", qty),
		}
	}

	asksStr := make([][]string, len(result.Asks))
	for i, ask := range result.Asks {
		price := pkg.ParseFloat64(ask.P)
		qty := ask.S * contractSize
		asksStr[i] = []string{
			fmt.Sprintf("%f", price),
			fmt.Sprintf("%f", qty),
		}
	}

	totalBuy, totalSell := CalculateTotalAvailableForOrderBook(bidsStr, asksStr)

	return &OrderBook{
		Coin:          contract,
		AvailableBuy:  totalBuy,
		AvailableSell: totalSell,
		Bids:          bidsStr,
		Asks:          asksStr,
	}
}

func GetGateIOWithdrawFees() map[string]FeeAssetInfo {
	fees := map[string]FeeAssetInfo{
		"BTC": {
			WithdrawFee:       "0.001",
			MinWithdrawAmount: "0.002",
			WithdrawStatus:    true,
			DepositStatus:     true,
		},
		"ETH": {
			WithdrawFee:       "0.005",
			MinWithdrawAmount: "0.01",
			WithdrawStatus:    true,
			DepositStatus:     true,
		},
		"USDT": {
			WithdrawFee:       "1",
			MinWithdrawAmount: "10",
			WithdrawStatus:    true,
			DepositStatus:     true,
		},
		"XRP": {
			WithdrawFee:       "0.25",
			MinWithdrawAmount: "20",
			WithdrawStatus:    true,
			DepositStatus:     true,
		},
		"SOL": {
			WithdrawFee:       "0.01",
			MinWithdrawAmount: "0.05",
			WithdrawStatus:    true,
			DepositStatus:     true,
		},
	}

	if currencies, err := getCurrencyInfo(); err == nil {
		seen := make(map[string]bool)
		for _, cur := range currencies {
			coin := strings.ToUpper(cur.Currency)
			withdrawStatus := !cur.WithdrawDisabled && !cur.WithdrawDelayed
			depositStatus := !cur.DepositDisabled

			if f, ok := fees[coin]; ok {
				if !seen[coin] {
					f.WithdrawStatus = withdrawStatus
					f.DepositStatus = depositStatus
					seen[coin] = true
				} else {
					f.WithdrawStatus = f.WithdrawStatus || withdrawStatus
					f.DepositStatus = f.DepositStatus || depositStatus
				}
				fees[coin] = f
			} else {
				if !seen[coin] {
					fees[coin] = FeeAssetInfo{
						WithdrawFee:       "0",
						MinWithdrawAmount: "0",
						WithdrawStatus:    withdrawStatus,
						DepositStatus:     depositStatus,
					}
					seen[coin] = true
				} else {
					f := fees[coin]
					f.WithdrawStatus = f.WithdrawStatus || withdrawStatus
					f.DepositStatus = f.DepositStatus || depositStatus
					fees[coin] = f
				}
			}
		}
	}

	return fees
}

type GateIOFutureTickerResponse struct {
	Contract              string `json:"contract"`
	Last                  string `json:"last"`
	ChangePercentage      string `json:"change_percentage"`
	FundingRate           string `json:"funding_rate"`
	MarkPrice             string `json:"mark_price"`
	IndexPrice            string `json:"index_price"`
	TotalSize             string `json:"total_size"`
	Volume24H             string `json:"volume_24h"`
	Volume24HBase         string `json:"volume_24h_base"`
	Volume24HQuote        string `json:"volume_24h_quote"`
	Volume24HSettle       string `json:"volume_24h_settle"`
	HighestBid            string `json:"highest_bid"`
	HighestSize           string `json:"highest_size"`
	LowestAsk             string `json:"lowest_ask"`
	LowestSize            string `json:"lowest_size"`
	Low24H                string `json:"low_24h"`
	High24H               string `json:"high_24h"`
	ChangePrice           string `json:"change_price"`
	FundingRateIndicative string `json:"funding_rate_indicative"`
	QuantoMultiplier      string `json:"quanto_multiplier"`
}

type GateIOFutureBookTickerResponse struct {
	Contract string `json:"contract"`
	BidPrice string `json:"bid"`
	BidSize  string `json:"bid_size"`
	AskPrice string `json:"ask"`
	AskSize  string `json:"ask_size"`
}

type GateIOFutureContractsResponse struct {
	Name                  string `json:"name"`
	Type                  string `json:"type"`
	QuantoMultiplier      string `json:"quanto_multiplier"`
	RefDiscountRate       string `json:"ref_discount_rate"`
	OrderPriceDeviate     string `json:"order_price_deviate"`
	MaintenanceRate       string `json:"maintenance_rate"`
	MarkType              string `json:"mark_type"`
	LastPrice             string `json:"last_price"`
	MarkPrice             string `json:"mark_price"`
	IndexPrice            string `json:"index_price"`
	FundingRate           string `json:"funding_rate"`
	FundingRateIndicative string `json:"funding_rate_indicative"`
	FundingOffset         int    `json:"funding_offset"`
	FundingNextApply      int64  `json:"funding_next_apply"`
	FundingInterval       int    `json:"funding_interval"`
	Status                string `json:"status"`
}

func getGateIOSpotPrices() ([]ExchangeSpotPrice, error) {
	tickerList, err := getAvailableListTickers()
	if err != nil {
		return nil, err
	}

	currencyList, err := getCurrencyInfo()
	if err != nil {
		return nil, err
	}

	currencyMap := remapFilterCurrencyInfo(currencyList)
	var spotPrices []ExchangeSpotPrice

	for _, ticker := range tickerList {
		currencyPair := strings.ReplaceAll(ticker.CurrencyPair, "_", "-")

		if !verifyKeyHaveQuoteSufix(currencyPair) {
			continue
		}

		quoteVolume := pkg.ParseFloat64(ticker.QuoteVolume)
		if quoteVolume < pkg.CapitalizationThreshold {
			continue
		}

		parts := strings.Split(currencyPair, "-")
		if len(parts) == 0 {
			continue
		}
		base := parts[0]
		if !existKeyInMap(base, currencyMap) {
			continue
		}

		symbol := strings.ReplaceAll(ticker.CurrencyPair, "_", "")

		// Use REST ticker prices as the base — they are always current BBO.
		bidPrice := pkg.ParseFloat64(ticker.HighestBid)
		askPrice := pkg.ParseFloat64(ticker.LowestAsk)

		// Override with WS BBO cache only if the entry is fresh (≤3 s).
		nowMs := pkg.NowMs()
		if bbo, ok := pkg.GetGlobalBBO(constants.GATE_IO, ticker.CurrencyPair); ok && bbo.UpdatedAt > 0 && (nowMs-bbo.UpdatedAt) <= 3000 {
			bidPrice = bbo.BidPrice
			askPrice = bbo.AskPrice
		} else if bbo, ok := pkg.GetGlobalBBO(constants.GATE_IO, currencyPair); ok && bbo.UpdatedAt > 0 && (nowMs-bbo.UpdatedAt) <= 3000 {
			bidPrice = bbo.BidPrice
			askPrice = bbo.AskPrice
		}

		// Quantities: BBO cache is the fast path; fall back to REST ticker sizes.
		var bidQty, askQty float64
		if bbo, ok := pkg.GetGlobalBBO(constants.GATE_IO, ticker.CurrencyPair); ok && bbo.UpdatedAt > 0 && (nowMs-bbo.UpdatedAt) <= 3000 {
			bidQty = bbo.BidQty
			askQty = bbo.AskQty
		} else if bbo, ok := pkg.GetGlobalBBO(constants.GATE_IO, currencyPair); ok && bbo.UpdatedAt > 0 && (nowMs-bbo.UpdatedAt) <= 3000 {
			bidQty = bbo.BidQty
			askQty = bbo.AskQty
		} else {
			bidQty = pkg.ParseFloat64(ticker.HighestSize)
			askQty = pkg.ParseFloat64(ticker.LowestSize)
		}

		spotPrices = append(spotPrices, ExchangeSpotPrice{
			Symbol:   symbol,
			BidPrice: bidPrice,
			AskPrice: askPrice,
			BidQty:   bidQty,
			AskQty:   askQty,
			Volume:   quoteVolume,
		})
	}

	return spotPrices, nil
}

func getGateIOFutureBookTickerList() ([]ExchangeFutureBookTicker, error) {
	url := "https://api.gateio.ws/api/v4/futures/usdt/tickers"
	var response []GateIOFutureTickerResponse

	if err := doGet(url, nil, &response); err != nil {
		return nil, err
	}

	var futureBookTickers []ExchangeFutureBookTicker
	nowMs := pkg.NowMs()
	for _, ticker := range response {
		// Filtrar contratos não-perpétuos
		if !IsPerpetualSymbol(ticker.Contract) {
			continue
		}

		symbol := strings.ReplaceAll(ticker.Contract, "_", "")

		if !verifyKeyHaveQuoteSufix(symbol) {
			continue
		}

		// Use REST ticker as the base price source — always current BBO.
		bidPrice := pkg.ParseFloat64(ticker.HighestBid)
		askPrice := pkg.ParseFloat64(ticker.LowestAsk)

		if bidPrice == 0 || askPrice == 0 {
			continue
		}

		// Gate.io futures sizes are in contracts; multiply by quanto_multiplier
		// to convert to base asset quantity.
		quantoMultiplier := pkg.ParseFloat64(ticker.QuantoMultiplier)
		if quantoMultiplier <= 0 {
			quantoMultiplier = 1.0
		}

		// Override prices with fresh WS BBO disabled to prevent price corruption from spot key collisions.

		// Quantities: BBO cache is the fast path; fall back to REST ticker sizes.
		var bidQty, askQty float64
		if bbo, ok := pkg.GetGlobalBBO(constants.GATE_IO, ticker.Contract); ok && bbo.UpdatedAt > 0 && (nowMs-bbo.UpdatedAt) <= 3000 {
			bidQty = bbo.BidQty * quantoMultiplier
			askQty = bbo.AskQty * quantoMultiplier
		} else if bbo, ok := pkg.GetGlobalBBO(constants.GATE_IO, symbol); ok && bbo.UpdatedAt > 0 && (nowMs-bbo.UpdatedAt) <= 3000 {
			bidQty = bbo.BidQty * quantoMultiplier
			askQty = bbo.AskQty * quantoMultiplier
		} else {
			bidQty = pkg.ParseFloat64(ticker.HighestSize) * quantoMultiplier
			askQty = pkg.ParseFloat64(ticker.LowestSize) * quantoMultiplier
		}

		futureBookTickers = append(futureBookTickers, ExchangeFutureBookTicker{
			Symbol:   symbol,
			BidPrice: bidPrice,
			AskPrice: askPrice,
			BidQty:   bidQty,
			AskQty:   askQty,
			Volume:   pkg.ParseFloat64(ticker.Volume24HQuote),
		})
	}

	return futureBookTickers, nil
}

func getGateIOFutureContracts() ([]ExchangeFutureContracts, error) {
	url := "https://api.gateio.ws/api/v4/futures/usdt/contracts"
	var response []GateIOFutureContractsResponse

	if err := doGet(url, nil, &response); err != nil {
		return nil, err
	}

	var futureContracts []ExchangeFutureContracts
	for _, contract := range response {
		// Filtrar contratos não-perpétuos (aceitar apenas type=direct)
		if contract.Type != "" && contract.Type != "direct" {
			continue
		}

		// Filtrar por padrões de data/vencimento
		if !IsPerpetualSymbol(contract.Name) {
			continue
		}

		symbol := strings.ReplaceAll(contract.Name, "_", "")

		if !verifyKeyHaveQuoteSufix(symbol) {
			continue
		}

		futureContracts = append(futureContracts, ExchangeFutureContracts{
			Symbol:               symbol,
			MarkPrice:            pkg.ParseFloat64(contract.MarkPrice),
			IndexPrice:           pkg.ParseFloat64(contract.IndexPrice),
			EstimatedSettlePrice: 0,
			LastFundingRate:      pkg.ParseFloat64(contract.FundingRate),
		})
	}

	return futureContracts, nil
}

func GetGateIOFuture() (*ExchangeFutureInfo, error) {
	spotPrices, err := getGateIOSpotPrices()
	if err != nil {
		return nil, err
	}

	futureBookTickerList, err := getGateIOFutureBookTickerList()
	if err != nil {
		return nil, err
	}

	futureContracts, err := getGateIOFutureContracts()
	if err != nil {
		return nil, err
	}

	return &ExchangeFutureInfo{
		SpotPrices:           spotPrices,
		FutureBookTickerList: futureBookTickerList,
		FutureContracts:      futureContracts,
	}, nil
}
