package integrations

import (
	"fmt"
	"strings"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
)

const (
	bingXBaseURL       = "https://open-api.bingx.com/openApi/spot/v1"
	bingXFutureBaseURL = "https://open-api.bingx.com/openApi/swap/v2"
	maxOrderBookDepth  = 100
)

type BingXSymbol struct {
	Symbol       string  `json:"symbol"`
	MinQty       float64 `json:"minQty"`
	MaxQty       float64 `json:"maxQty"`
	MinNotional  float64 `json:"minNotional"`
	MaxNotional  float64 `json:"maxNotional"`
	Status       int     `json:"status"`
	TickSize     float64 `json:"tickSize"`
	StepSize     float64 `json:"stepSize"`
	ApiStateSell bool    `json:"apiStateSell"`
	ApiStateBuy  bool    `json:"apiStateBuy"`
	TimeOnline   int64   `json:"timeOnline"`
	OffTime      int64   `json:"offTime"`
	MaintainTime int64   `json:"maintainTime"`
	DisplayName  string  `json:"displayName"`
}

type BingXSymbolsResponse struct {
	Code      int              `json:"code"`
	Msg       string           `json:"msg"`
	DebugMsg  string           `json:"debugMsg"`
	Retryable int              `json:"retryable"`
	Data      BingXSymbolsData `json:"data"`
}

type BingXSymbolsData struct {
	Symbols []BingXSymbol `json:"symbols"`
}

type BingXTicker struct {
	Symbol             string  `json:"symbol"`
	OpenPrice          float64 `json:"openPrice"`
	HighPrice          float64 `json:"highPrice"`
	LowPrice           float64 `json:"lowPrice"`
	LastPrice          float64 `json:"lastPrice"`
	PriceChange        float64 `json:"priceChange"`
	PriceChangePercent string  `json:"priceChangePercent"`
	Volume             float64 `json:"volume"`
	QuoteVolume        float64 `json:"quoteVolume"`
	OpenTime           int64   `json:"openTime"`
	CloseTime          int64   `json:"closeTime"`
	AskPrice           float64 `json:"askPrice"`
	AskQty             float64 `json:"askQty"`
	BidPrice           float64 `json:"bidPrice"`
	BidQty             float64 `json:"bidQty"`
}

type BingXTickerResponse struct {
	Code      int           `json:"code"`
	Timestamp int64         `json:"timestamp"`
	Data      []BingXTicker `json:"data"`
}

type BingXOrderBookResponse struct {
	Code      int   `json:"code"`
	Timestamp int64 `json:"timestamp"`
	Data      struct {
		Bids         [][]string `json:"bids"`
		Asks         [][]string `json:"asks"`
		Ts           int64      `json:"ts"`
		LastUpdateId int64      `json:"lastUpdateId"`
	} `json:"data"`
}

type BingXFutureOrderBookResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Bids [][]string `json:"bids"`
		Asks [][]string `json:"asks"`
	} `json:"data"`
}

type BingXFutureTicker struct {
	Symbol             string `json:"symbol"`
	PriceChange        string `json:"priceChange"`
	PriceChangePercent string `json:"priceChangePercent"`
	LastPrice          string `json:"lastPrice"`
	LastQty            string `json:"lastQty"`
	HighPrice          string `json:"highPrice"`
	LowPrice           string `json:"lowPrice"`
	Volume             string `json:"volume"`
	QuoteVolume        string `json:"quoteVolume"`
	OpenPrice          string `json:"openPrice"`
	OpenTime           int64  `json:"openTime"`
	CloseTime          int64  `json:"closeTime"`
	AskPrice           string `json:"askPrice"`
	AskQty             string `json:"askQty"`
	BidPrice           string `json:"bidPrice"`
	BidQty             string `json:"bidQty"`
}

type BingXFutureTickerResponse struct {
	Code int                 `json:"code"`
	Msg  string              `json:"msg"`
	Data []BingXFutureTicker `json:"data"`
}

type BingXFutureContracts struct {
	Symbol          string `json:"symbol"`
	MarkPrice       string `json:"markPrice"`
	IndexPrice      string `json:"indexPrice"`
	LastFundingRate string `json:"lastFundingRate"`
	NextFundingTime int64  `json:"nextFundingTime"`
}

type BingXFutureContractsResponse struct {
	Code int                    `json:"code"`
	Msg  string                 `json:"msg"`
	Data []BingXFutureContracts `json:"data"`
}

func isSymbolActive(symbol BingXSymbol) bool {
	return symbol.ApiStateBuy && symbol.ApiStateSell && symbol.Status == 1
}

func buildSymbolsURL() string {
	return fmt.Sprintf("%s/common/symbols", bingXBaseURL)
}

func buildTickersURL() string {
	timestamp := time.Now().UnixMilli()
	return fmt.Sprintf("%s/ticker/24hr?timestamp=%d", bingXBaseURL, timestamp)
}

func buildOrderBookURL(symbol string) string {
	return fmt.Sprintf("%s/market/depth?symbol=%s&limit=%d", bingXBaseURL, symbol, maxOrderBookDepth)
}

func buildFutureOrderBookURL(symbol string) string {
	return fmt.Sprintf("%s/quote/depth?symbol=%s&limit=%d", bingXFutureBaseURL, symbol, maxOrderBookDepth)
}

func fetchActiveSymbols() ([]BingXSymbol, error) {
	url := buildSymbolsURL()

	var response BingXSymbolsResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, fmt.Errorf("failed to fetch symbols: %w", err)
	}

	if response.Code != 0 {
		return nil, fmt.Errorf("BingX API error: %s", response.Msg)
	}

	return filterActiveSymbols(response.Data.Symbols), nil
}

func filterActiveSymbols(symbols []BingXSymbol) []BingXSymbol {
	var activeSymbols []BingXSymbol
	for _, symbol := range symbols {
		if isSymbolActive(symbol) {
			activeSymbols = append(activeSymbols, symbol)
		}
	}
	return activeSymbols
}

func fetchTickers() ([]BingXTicker, error) {
	url := buildTickersURL()

	var response BingXTickerResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, fmt.Errorf("failed to fetch tickers: %w", err)
	}

	if response.Code != 0 {
		return nil, fmt.Errorf("BingX API error: code %d", response.Code)
	}

	return response.Data, nil
}

func createSymbolMap(symbols []BingXSymbol) map[string]BingXSymbol {
	symbolMap := make(map[string]BingXSymbol)
	for _, symbol := range symbols {
		symbolMap[symbol.Symbol] = symbol
	}
	return symbolMap
}

func isTickerValid(ticker BingXTicker, symbolMap map[string]BingXSymbol) bool {
	if !verifyKeyHaveQuoteSufix(ticker.Symbol) {
		return false
	}

	_, exists := symbolMap[ticker.Symbol]
	return exists
}

func meetsVolumeThreshold(volume float64) bool {
	return volume > pkg.CapitalizationThreshold
}

func createPriceData(ticker BingXTicker) []float64 {
	return []float64{
		ticker.AskPrice,
		ticker.BidPrice,
		ticker.QuoteVolume,
		ticker.AskQty,
		ticker.BidQty,
	}
}

func extractValidPrices(tickers []BingXTicker, symbolMap map[string]BingXSymbol) map[string][]float64 {
	validPrices := make(map[string][]float64)

	for _, ticker := range tickers {
		if !isTickerValid(ticker, symbolMap) {
			continue
		}

		if meetsVolumeThreshold(ticker.QuoteVolume) {
			validPrices[ticker.Symbol] = createPriceData(ticker)
		}
	}

	return validPrices
}

func buildWithdrawChains() map[string][]string {
	return map[string][]string{}
}

func fetchOrderBookData(symbol string) (*BingXOrderBookResponse, error) {
	url := buildOrderBookURL(symbol)

	var response BingXOrderBookResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, fmt.Errorf("failed to fetch order book: %w", err)
	}

	if response.Code != 0 {
		return nil, fmt.Errorf("BingX API error: code %d", response.Code)
	}

	return &response, nil
}

func fetchFutureOrderBookData(symbol string) (*BingXFutureOrderBookResponse, error) {
	url := buildFutureOrderBookURL(symbol)

	var response BingXFutureOrderBookResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, fmt.Errorf("failed to fetch future order book: %w", err)
	}

	if response.Code != 0 {
		return nil, fmt.Errorf("BingX Future API error: %s", response.Msg)
	}

	return &response, nil
}

func limitOrderBookDepth(bids, asks [][]string) ([][]string, [][]string) {
	if len(bids) > maxOrderBookDepth {
		bids = bids[:maxOrderBookDepth]
	}
	if len(asks) > maxOrderBookDepth {
		asks = asks[:maxOrderBookDepth]
	}
	return bids, asks
}

func createOrderBook(symbol string, bids, asks [][]string) *OrderBook {
	totalBuy, totalSell := CalculateTotalAvailableForOrderBook(bids, asks)

	return &OrderBook{
		Coin:          symbol,
		AvailableBuy:  totalBuy,
		AvailableSell: totalSell,
		Bids:          bids,
		Asks:          asks,
	}
}

func GetPricesBingX() (map[string][]float64, map[string][]string, error) {
	symbols, err := fetchActiveSymbols()
	if err != nil {
		return nil, nil, err
	}

	tickers, err := fetchTickers()
	if err != nil {
		return nil, nil, err
	}

	symbolMap := createSymbolMap(symbols)
	validPrices := extractValidPrices(tickers, symbolMap)
	withdrawChains := buildWithdrawChains()
	normalizedPrices := nameNormalization(validPrices)

	return normalizedPrices, withdrawChains, nil
}

func GetBingXBook(symbol string) *OrderBook {
	// Cache-first: symbol is "BTC-USDT" format — matches RawSymbol written by the BingX spot collector.
	// BingX WS reports base-asset quantities; contractSize = 1.0.
	if book, ok := GetOrderBookFromCache(constants.BINGX, symbol, 1.0); ok {
		return book
	}
	// REST fallback
	response, err := fetchOrderBookData(symbol)
	if err != nil {
		return nil
	}

	bids, asks := limitOrderBookDepth(response.Data.Bids, response.Data.Asks)
	return createOrderBook(symbol, bids, asks)
}

func GetBingXFutureBook(symbol string) *OrderBook {
	// Cache-first: symbol is "BTC-USDT" format — matches RawSymbol written by the BingX futures collector.
	// BingX perpetual swaps WS reports base-asset quantities; contractSize = 1.0.
	if book, ok := GetOrderBookFromCache(constants.BINGX, symbol, 1.0); ok {
		return book
	}
	// REST fallback
	response, err := fetchFutureOrderBookData(symbol)
	if err != nil {
		return nil
	}

	bids, asks := limitOrderBookDepth(response.Data.Bids, response.Data.Asks)
	return createOrderBook(symbol, bids, asks)
}

func GetBingXWithdrawFees() map[string]FeeAssetInfo {
	return map[string]FeeAssetInfo{
		"BTC": {
			WithdrawFee:       "0.0005",
			MinWithdrawAmount: "0.001",
		},
		"ETH": {
			WithdrawFee:       "0.003",
			MinWithdrawAmount: "0.01",
		},
		"USDT": {
			WithdrawFee:       "1",
			MinWithdrawAmount: "10",
		},
		"SOL": {
			WithdrawFee:       "0.01",
			MinWithdrawAmount: "0.05",
		},
	}
}

func buildFutureTickerURL() string {
	return fmt.Sprintf("%s/quote/ticker", bingXFutureBaseURL)
}

func buildFutureContractsURL() string {
	return fmt.Sprintf("%s/quote/premiumIndex", bingXFutureBaseURL)
}

func getBingXSpotPrices() ([]ExchangeSpotPrice, error) {
	tickers, err := fetchTickers()
	if err != nil {
		return nil, err
	}

	var spotPrices []ExchangeSpotPrice
	for _, ticker := range tickers {
		if !verifyKeyHaveQuoteSufix(ticker.Symbol) {
			continue
		}

		if ticker.QuoteVolume < pkg.CapitalizationThreshold {
			continue
		}

		spotPrices = append(spotPrices, ExchangeSpotPrice{
			Symbol:   ticker.Symbol,
			BidPrice: ticker.BidPrice,
			AskPrice: ticker.AskPrice,
			BidQty:   ticker.BidQty,
			AskQty:   ticker.AskQty,
			Volume:   ticker.QuoteVolume,
		})
	}

	return spotPrices, nil
}

func getBingXFutureBookTickerList() ([]ExchangeFutureBookTicker, error) {
	url := buildFutureTickerURL()

	var response BingXFutureTickerResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, fmt.Errorf("failed to fetch future tickers: %w", err)
	}

	if response.Code != 0 {
		return nil, fmt.Errorf("BingX Future API error: %s", response.Msg)
	}

	var futureBookTickers []ExchangeFutureBookTicker
	for _, ticker := range response.Data {
		if !verifyKeyHaveQuoteSufix(ticker.Symbol) {
			continue
		}

		// Filtrar contratos não-perpétuos
		if !IsPerpetualSymbol(ticker.Symbol) {
			continue
		}

		bidPrice := pkg.ParseFloat64(ticker.BidPrice)
		askPrice := pkg.ParseFloat64(ticker.AskPrice)
		bidQty := pkg.ParseFloat64(ticker.BidQty)
		askQty := pkg.ParseFloat64(ticker.AskQty)

		symbol := strings.ReplaceAll(ticker.Symbol, "-", "")

		volume := pkg.ParseFloat64(ticker.QuoteVolume)
		if volume <= 0 {
			volume = pkg.ParseFloat64(ticker.Volume) * ((bidPrice + askPrice) / 2)
		}

		futureBookTickers = append(futureBookTickers, ExchangeFutureBookTicker{
			Symbol:   symbol,
			BidPrice: bidPrice,
			AskPrice: askPrice,
			BidQty:   bidQty,
			AskQty:   askQty,
			Volume:   volume,
		})
	}

	return futureBookTickers, nil
}

func getBingXFutureContracts() ([]ExchangeFutureContracts, error) {
	url := buildFutureContractsURL()

	var response BingXFutureContractsResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, fmt.Errorf("failed to fetch future contracts: %w", err)
	}

	if response.Code != 0 {
		return nil, fmt.Errorf("BingX Future Contracts API error: %s", response.Msg)
	}

	var futureContracts []ExchangeFutureContracts
	for _, contract := range response.Data {
		if !verifyKeyHaveQuoteSufix(contract.Symbol) {
			continue
		}

		// Filtrar contratos não-perpétuos
		if !IsPerpetualSymbol(contract.Symbol) {
			continue
		}

		symbol := strings.ReplaceAll(contract.Symbol, "-", "")

		futureContracts = append(futureContracts, ExchangeFutureContracts{
			Symbol:               symbol,
			MarkPrice:            pkg.ParseFloat64(contract.MarkPrice),
			IndexPrice:           pkg.ParseFloat64(contract.IndexPrice),
			EstimatedSettlePrice: 0,
			LastFundingRate:      pkg.ParseFloat64(contract.LastFundingRate),
		})
	}

	return futureContracts, nil
}

func GetBingXFuture() (*ExchangeFutureInfo, error) {
	spotPrices, err := getBingXSpotPrices()
	if err != nil {
		return nil, err
	}

	futureBookTickerList, err := getBingXFutureBookTickerList()
	if err != nil {
		return nil, err
	}

	futureContracts, err := getBingXFutureContracts()
	if err != nil {
		return nil, err
	}

	return &ExchangeFutureInfo{
		SpotPrices:           spotPrices,
		FutureBookTickerList: futureBookTickerList,
		FutureContracts:      futureContracts,
	}, nil
}
