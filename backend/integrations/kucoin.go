package integrations

import (
	"fmt"
	"strings"
	"sync"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
)

type KuCoinSymbol struct {
	Symbol               string `json:"symbol"`
	Name                 string `json:"name"`
	BaseCurrency         string `json:"baseCurrency"`
	QuoteCurrency        string `json:"quoteCurrency"`
	FeeCurrency          string `json:"feeCurrency"`
	Market               string `json:"market"`
	BaseMinSize          string `json:"baseMinSize"`
	QuoteMinSize         string `json:"quoteMinSize"`
	BaseMaxSize          string `json:"baseMaxSize"`
	QuoteMaxSize         string `json:"quoteMaxSize"`
	BaseIncrement        string `json:"baseIncrement"`
	QuoteIncrement       string `json:"quoteIncrement"`
	PriceIncrement       string `json:"priceIncrement"`
	PriceLimitRate       string `json:"priceLimitRate"`
	MinFunds             string `json:"minFunds"`
	IsMarginEnabled      bool   `json:"isMarginEnabled"`
	EnableTrading        bool   `json:"enableTrading"`
	St                   bool   `json:"st"`
	CallauctionIsEnabled bool   `json:"callauctionIsEnabled"`
	TradingStartTime     *int64 `json:"tradingStartTime"`
}

type KuCoinSymbolsResponse struct {
	Code string         `json:"code"`
	Data []KuCoinSymbol `json:"data"`
}

type KuCoinTicker struct {
	Symbol           string `json:"symbol"`
	SymbolName       string `json:"symbolName"`
	Buy              string `json:"buy"`
	BestBidSize      string `json:"bestBidSize"`
	Sell             string `json:"sell"`
	BestAskSize      string `json:"bestAskSize"`
	ChangeRate       string `json:"changeRate"`
	ChangePrice      string `json:"changePrice"`
	Open             string `json:"open"`
	High             string `json:"high"`
	Low              string `json:"low"`
	Vol              string `json:"vol"`
	VolValue         string `json:"volValue"`
	Last             string `json:"last"`
	LastSize         string `json:"lastSize"`
	AveragePrice     string `json:"averagePrice"`
	TakerFeeRate     string `json:"takerFeeRate"`
	MakerFeeRate     string `json:"makerFeeRate"`
	TakerCoefficient string `json:"takerCoefficient"`
	MakerCoefficient string `json:"makerCoefficient"`
}

type KuCoinAllTickersResponse struct {
	Code string `json:"code"`
	Data struct {
		Time   int64          `json:"time"`
		Ticker []KuCoinTicker `json:"ticker"`
	} `json:"data"`
}

type KuCoinChain struct {
	ChainName         string  `json:"chainName"`
	WithdrawalMinSize string  `json:"withdrawalMinSize"`
	DepositMinSize    *string `json:"depositMinSize"`
	WithdrawFeeRate   string  `json:"withdrawFeeRate"`
	WithdrawalMinFee  string  `json:"withdrawalMinFee"`
	IsWithdrawEnabled bool    `json:"isWithdrawEnabled"`
	IsDepositEnabled  bool    `json:"isDepositEnabled"`
	Confirms          int     `json:"confirms"`
	PreConfirms       int     `json:"preConfirms"`
	ContractAddress   *string `json:"contractAddress"`
	WithdrawPrecision int     `json:"withdrawPrecision"`
	MaxWithdraw       *string `json:"maxWithdraw"`
	MaxDeposit        *string `json:"maxDeposit"`
	NeedTag           bool    `json:"needTag"`
	ChainId           string  `json:"chainId"`
}

type KuCoinCurrency struct {
	Currency        string        `json:"currency"`
	Name            string        `json:"name"`
	FullName        string        `json:"fullName"`
	Precision       int           `json:"precision"`
	Confirms        *int          `json:"confirms"`
	ContractAddress *string       `json:"contractAddress"`
	IsMarginEnabled bool          `json:"isMarginEnabled"`
	IsDebitEnabled  bool          `json:"isDebitEnabled"`
	Chains          []KuCoinChain `json:"chains"`
}

type KuCoinCurrenciesResponse struct {
	Code string           `json:"code"`
	Data []KuCoinCurrency `json:"data"`
}

func getKuCoinSymbols() ([]KuCoinSymbol, error) {
	url := "https://api.kucoin.com/api/v1/symbols"
	var response KuCoinSymbolsResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, err
	}

	var enabledSymbols []KuCoinSymbol
	for _, symbol := range response.Data {
		if symbol.EnableTrading {
			enabledSymbols = append(enabledSymbols, symbol)
		}
	}

	return enabledSymbols, nil
}

func getKuCoinAllTickers() ([]KuCoinTicker, error) {
	url := "https://api.kucoin.com/api/v1/market/allTickers"
	var response KuCoinAllTickersResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, err
	}

	return response.Data.Ticker, nil
}

func getKuCoinCurrencies() ([]KuCoinCurrency, error) {
	url := "https://api.kucoin.com/api/v3/currencies"
	var response KuCoinCurrenciesResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, err
	}

	return response.Data, nil
}

func filterEnabledTickers(tickers []KuCoinTicker, enabledSymbols []KuCoinSymbol) []KuCoinTicker {
	enabledSymbolMap := make(map[string]bool)
	for _, symbol := range enabledSymbols {
		enabledSymbolMap[symbol.Symbol] = true
	}

	var filteredTickers []KuCoinTicker
	for _, ticker := range tickers {
		if enabledSymbolMap[ticker.Symbol] {
			filteredTickers = append(filteredTickers, ticker)
		}
	}

	return filteredTickers
}

func getKuCoinSymbolsPriceMap(tickers []KuCoinTicker) map[string][]float64 {
	result := make(map[string][]float64)
	for _, ticker := range tickers {
		ask := pkg.ParseFloat64(ticker.Sell)
		bid := pkg.ParseFloat64(ticker.Buy)
		last := pkg.ParseFloat64(ticker.Last)
		volume := pkg.ParseFloat64(ticker.VolValue)

		if volume > pkg.CapitalizationThreshold {
			if verifyKeyHaveQuoteSufix(ticker.Symbol) {
				result[ticker.Symbol] = []float64{ask, bid, volume, last, 0.0}
			}
		}
	}
	return result
}

func GetKuCoinNetworks(currencies []KuCoinCurrency, enabledSymbols []KuCoinSymbol) map[string][]string {
	enabledBaseCurrencies := make(map[string]bool)
	for _, symbol := range enabledSymbols {
		enabledBaseCurrencies[symbol.BaseCurrency] = true
	}

	networks := make(map[string][]string)
	for _, currency := range currencies {
		if enabledBaseCurrencies[currency.Currency] {
			for _, chain := range currency.Chains {
				if chain.IsDepositEnabled && chain.IsWithdrawEnabled {
					networks[currency.Currency] = append(networks[currency.Currency], chain.ChainName)
				}
			}
		}
	}

	return networks
}

func GetPricesKuCoin() (map[string][]float64, map[string][]string, error) {
	symbols, err := getKuCoinSymbols()
	if err != nil {
		return nil, nil, err
	}

	tickers, err := getKuCoinAllTickers()
	if err != nil {
		return nil, nil, err
	}

	filteredTickers := filterEnabledTickers(tickers, symbols)
	symbolsAndPriceMapList := getKuCoinSymbolsPriceMap(filteredTickers)

	currencies, err := getKuCoinCurrencies()
	if err != nil {
		return nil, nil, err
	}

	exchangeChains := GetKuCoinNetworks(currencies, symbols)

	return symbolsAndPriceMapList, exchangeChains, nil
}

func GetKuCoinOrderBook(coinPair string) *OrderBook {
	// Cache-first: coinPair is "BTC-USDT" format — matches RawSymbol written by the KuCoin spot collector.
	// Spot quantities from KuCoin WS are in base asset; contractSize = 1.0.
	if book, ok := GetOrderBookFromCache(constants.KUCOIN, coinPair, 1.0); ok {
		return book
	}
	// REST fallback
	url := fmt.Sprintf("https://api.kucoin.com/api/v1/market/orderbook/level2_20?symbol=%s", coinPair)

	var response struct {
		Code string `json:"code"`
		Data struct {
			Time int64      `json:"time"`
			Bids [][]string `json:"bids"`
			Asks [][]string `json:"asks"`
		} `json:"data"`
	}

	if err := doGet(url, nil, &response); err != nil {
		return nil
	}

	totalBuy, totalSell := CalculateTotalAvailableForOrderBook(response.Data.Bids, response.Data.Asks)

	return &OrderBook{
		Coin:          coinPair,
		AvailableBuy:  totalBuy,
		AvailableSell: totalSell,
		Bids:          response.Data.Bids,
		Asks:          response.Data.Asks,
	}
}

var kucoinContractMultipliers sync.Map

func getKucoinContractMultiplier(symbol string) float64 {
	if val, ok := kucoinContractMultipliers.Load(symbol); ok {
		return val.(float64)
	}

	url := fmt.Sprintf("https://api-futures.kucoin.com/api/v1/contracts/%s", symbol)
	var response struct {
		Code string `json:"code"`
		Data struct {
			Multiplier interface{} `json:"multiplier"`
		} `json:"data"`
	}

	if err := doGet(url, nil, &response); err == nil && response.Code == "200000" {
		mult := parseKuCoinNumeric(response.Data.Multiplier)
		if mult <= 0 {
			mult = 1.0
		}
		kucoinContractMultipliers.Store(symbol, mult)
		return mult
	}

	return 1.0
}

func GetKuCoinFutureOrderBook(symbol string) *OrderBook {
	// KuCoin futures WS reports quantities in lots (contract units).
	// getKucoinContractMultiplier is memoised via kucoinContractMultipliers sync.Map — O(1) after first REST warm-up.
	formattedSymbol := strings.ReplaceAll(symbol, "-", "")
	if !strings.HasSuffix(formattedSymbol, "M") {
		if strings.HasSuffix(formattedSymbol, "USDT") {
			formattedSymbol += "M"
		}
	}
	multiplier := getKucoinContractMultiplier(formattedSymbol)
	if book, ok := GetOrderBookFromCache(constants.KUCOIN, formattedSymbol, multiplier); ok {
		return book
	}
	// REST fallback
	url := fmt.Sprintf("https://api-futures.kucoin.com/api/v1/level2/depth100?symbol=%s", symbol)

	var response struct {
		Code string `json:"code"`
		Data struct {
			Bids [][]interface{} `json:"bids"`
			Asks [][]interface{} `json:"asks"`
		} `json:"data"`
	}

	if err := doGet(url, nil, &response); err != nil {
		return nil
	}

	if response.Code != "200000" {
		return nil
	}


	bidsStr := make([][]string, len(response.Data.Bids))
	for i, bid := range response.Data.Bids {
		if len(bid) >= 2 {
			price := parseKuCoinNumeric(bid[0])
			qty := parseKuCoinNumeric(bid[1])
			bidsStr[i] = []string{
				fmt.Sprintf("%f", price),
				fmt.Sprintf("%f", qty*multiplier),
			}
		}
	}

	asksStr := make([][]string, len(response.Data.Asks))
	for i, ask := range response.Data.Asks {
		if len(ask) >= 2 {
			price := parseKuCoinNumeric(ask[0])
			qty := parseKuCoinNumeric(ask[1])
			asksStr[i] = []string{
				fmt.Sprintf("%f", price),
				fmt.Sprintf("%f", qty*multiplier),
			}
		}
	}

	totalBuy, totalSell := CalculateTotalAvailableForOrderBook(bidsStr, asksStr)

	return &OrderBook{
		Coin:          symbol,
		AvailableBuy:  totalBuy,
		AvailableSell: totalSell,
		Bids:          bidsStr,
		Asks:          asksStr,
	}
}

func GetKuCoinWithdrawFees() map[string]FeeAssetInfo {
	fees := map[string]FeeAssetInfo{
		"BTC": {
			WithdrawFee:    "0.0005",
			WithdrawStatus: true,
			DepositStatus:  true,
		},
		"ETH": {
			WithdrawFee:    "0.005",
			WithdrawStatus: true,
			DepositStatus:  true,
		},
		"USDT": {
			WithdrawFee:    "1",
			WithdrawStatus: true,
			DepositStatus:  true,
		},
	}

	if currencies, err := getKuCoinCurrencies(); err == nil {
		for _, cur := range currencies {
			coin := strings.ToUpper(cur.Currency)
			var withdrawEnabled, depositEnabled bool
			var withdrawFee, minWithdraw string
			for _, chain := range cur.Chains {
				if chain.IsWithdrawEnabled {
					withdrawEnabled = true
				}
				if chain.IsDepositEnabled {
					depositEnabled = true
				}
				if chain.WithdrawalMinFee != "" {
					withdrawFee = chain.WithdrawalMinFee
				}
				if chain.WithdrawalMinSize != "" {
					minWithdraw = chain.WithdrawalMinSize
				}
			}

			if withdrawFee == "" {
				withdrawFee = "0"
			}
			if minWithdraw == "" {
				minWithdraw = "0"
			}

			if f, ok := fees[coin]; ok {
				f.WithdrawStatus = withdrawEnabled
				f.DepositStatus = depositEnabled
				if withdrawFee != "0" {
					f.WithdrawFee = withdrawFee
				}
				fees[coin] = f
			} else {
				fees[coin] = FeeAssetInfo{
					WithdrawFee:       withdrawFee,
					MinWithdrawAmount: minWithdraw,
					WithdrawStatus:    withdrawEnabled,
					DepositStatus:     depositEnabled,
				}
			}
		}
	}

	return fees
}

func getKucoinSpotPrices() ([]ExchangeSpotPrice, error) {
	symbols, err := getKuCoinSymbols()
	if err != nil {
		return nil, err
	}

	tickers, err := getKuCoinAllTickers()
	if err != nil {
		return nil, err
	}

	filteredTickers := filterEnabledTickers(tickers, symbols)

	var spotPrices []ExchangeSpotPrice
	for _, ticker := range filteredTickers {
		ask := pkg.ParseFloat64(ticker.Sell)
		bid := pkg.ParseFloat64(ticker.Buy)
		volume := pkg.ParseFloat64(ticker.VolValue)

		if volume > pkg.CapitalizationThreshold {
			if verifyKeyHaveQuoteSufix(ticker.Symbol) {
				spotPrices = append(spotPrices, ExchangeSpotPrice{
					Symbol:   strings.ReplaceAll(ticker.Symbol, "-", ""),
					BidPrice: bid,
					AskPrice: ask,
					BidQty:   pkg.ParseFloat64(ticker.BestBidSize),
					AskQty:   pkg.ParseFloat64(ticker.BestAskSize),
					Volume:   volume,
				})
			}
		}
	}

	return spotPrices, nil
}

type KuCoinFutureContractsResponse struct {
	Code string `json:"code"`
	Data []struct {
		Symbol         string      `json:"symbol"`
		BaseCurrency   string      `json:"baseCurrency"`
		QuoteCurrency  string      `json:"quoteCurrency"`
		Multiplier     interface{} `json:"multiplier"`
		MarkPrice      interface{} `json:"markPrice"`
		IndexPrice     interface{} `json:"indexPrice"`
		FundingFeeRate interface{} `json:"fundingFeeRate"`
		TurnoverOf24h  interface{} `json:"turnoverOf24h"`
	} `json:"data"`
}

type KuCoinFutureTickersResponse struct {
	Code string `json:"code"`
	Data []struct {
		Symbol       string      `json:"symbol"`
		BestBidPrice string      `json:"bestBidPrice"`
		BestBidSize  interface{} `json:"bestBidSize"`
		BestAskPrice string      `json:"bestAskPrice"`
		BestAskSize  interface{} `json:"bestAskSize"`
	} `json:"data"`
}

func parseKuCoinNumeric(value interface{}) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case string:
		return pkg.ParseFloat64(v)
	default:
		return 0
	}
}

func GetKuCoinFuture() (*ExchangeFutureInfo, error) {
	spotPrices, err := getKucoinSpotPrices()
	if err != nil {
		return nil, err
	}

	contractsUrl := "https://api-futures.kucoin.com/api/v1/contracts/active"
	var contractsResponse KuCoinFutureContractsResponse
	if err := doGet(contractsUrl, nil, &contractsResponse); err != nil {
		return nil, err
	}

	tickersUrl := "https://api-futures.kucoin.com/api/v1/allTickers"
	var tickersResponse KuCoinFutureTickersResponse
	if err := doGet(tickersUrl, nil, &tickersResponse); err != nil {
		return nil, err
	}

	tickerMap := make(map[string]struct {
		Symbol       string      `json:"symbol"`
		BestBidPrice string      `json:"bestBidPrice"`
		BestBidSize  interface{} `json:"bestBidSize"`
		BestAskPrice string      `json:"bestAskPrice"`
		BestAskSize  interface{} `json:"bestAskSize"`
	})
	for _, t := range tickersResponse.Data {
		tickerMap[t.Symbol] = t
	}

	var futureBookTickerList []ExchangeFutureBookTicker
	var futureContracts []ExchangeFutureContracts

	for _, contract := range contractsResponse.Data {
		if !strings.HasSuffix(contract.Symbol, "USDTM") {
			continue
		}

		t, ok := tickerMap[contract.Symbol]
		if !ok {
			continue
		}

		volume := parseKuCoinNumeric(contract.TurnoverOf24h)
		if volume < pkg.CapitalizationThreshold {
			continue
		}

		ask := pkg.ParseFloat64(t.BestAskPrice)
		bid := pkg.ParseFloat64(t.BestBidPrice)
		rawBidQty := parseKuCoinNumeric(t.BestBidSize)
		rawAskQty := parseKuCoinNumeric(t.BestAskSize)

		// KuCoin futures sizes are in contracts; apply multiplier to get base asset qty.
		multiplier := parseKuCoinNumeric(contract.Multiplier)
		if multiplier <= 0 {
			multiplier = 1.0
		}
		bidQty := rawBidQty * multiplier
		askQty := rawAskQty * multiplier

		markPrice := parseKuCoinNumeric(contract.MarkPrice)
		indexPrice := parseKuCoinNumeric(contract.IndexPrice)
		fundingFeeRate := parseKuCoinNumeric(contract.FundingFeeRate)

		if ask > 0 && bid > 0 {

			base := contract.BaseCurrency
			if base == "XBT" {
				base = "BTC"
			}

			symbol := base + "USDT"

			futureBookTickerList = append(futureBookTickerList, ExchangeFutureBookTicker{
				Symbol:   symbol,
				BidPrice: bid,
				AskPrice: ask,
				BidQty:   bidQty,
				AskQty:   askQty,
				Volume:   volume,
			})

			futureContracts = append(futureContracts, ExchangeFutureContracts{
				Symbol:          symbol,
				MarkPrice:       markPrice,
				IndexPrice:      indexPrice,
				LastFundingRate: fundingFeeRate,
			})
		}
	}

	return &ExchangeFutureInfo{
		SpotPrices:           spotPrices,
		FutureBookTickerList: futureBookTickerList,
		FutureContracts:      futureContracts,
	}, nil
}
