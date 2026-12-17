package integrations

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
)

var mexcContractSizes sync.Map

type MexcNetworkConfig struct {
	Network        string `json:"network"`
	DepositEnable  bool   `json:"depositEnable"`
	WithdrawEnable bool   `json:"withdrawEnable"`
	WithdrawFee    string `json:"withdrawFee"`
	WithdrawMin    string `json:"withdrawMin"`
}

type MexcCoinConfig struct {
	Coin        string              `json:"coin"`
	Name        string              `json:"name"`
	NetworkList []MexcNetworkConfig `json:"networkList"`
}

// mexcDepthCacheEntry holds cached top-of-book bid/ask quantities for a MEXC future symbol.
type mexcDepthCacheEntry struct {
	bidQty    float64
	askQty    float64
	expiresAt time.Time
}

var (
	mexcDepthCache    sync.Map
	mexcDepthCacheTTL = 60 * time.Second

	mexcCapitalCache sync.RWMutex
	mexcCapitalData  map[string]MexcCoinConfig
	mexcCapitalOnce  sync.Once
)

func normalizeMexcCoinKey(coinSymbol string) string {
	return strings.ToUpper(strings.TrimSpace(coinSymbol))
}

func isMexcNetworkActive(network MexcNetworkConfig) bool {
	return network.DepositEnable && network.WithdrawEnable
}

func aggregateMexcCoinStatus(coin MexcCoinConfig) (withdrawEnabled bool, depositEnabled bool, withdrawFee string) {
	withdrawFee = "0"

	for _, network := range coin.NetworkList {
		if isMexcNetworkActive(network) {
			depositEnabled = true
			withdrawEnabled = true
		}
		if isMexcNetworkActive(network) && network.WithdrawFee != "" {
			withdrawFee = network.WithdrawFee
		}
	}

	return withdrawEnabled, depositEnabled, withdrawFee
}

// InitMexcCapitalUpdater inicia o worker em background.
// Chame esta função uma vez na inicialização do serviço.
func InitMexcCapitalUpdater() {
	mexcCapitalOnce.Do(func() {
		mexcCapitalData = make(map[string]MexcCoinConfig)

		updateMexcCapitalData()

		ticker := time.NewTicker(5 * time.Minute)
		go func() {
			for range ticker.C {
				updateMexcCapitalData()
			}
		}()
	})
}

func updateMexcCapitalData() {
	apiKey := os.Getenv("MEXC_API_KEY")
	apiSecret := os.Getenv("MEXC_API_SECRET")

	if apiKey == "" || apiSecret == "" {
		log.Println("[MEXC] Aviso: MEXC_API_KEY ou MEXC_API_SECRET não definidos. Ignorando busca de status de capital.")
		return
	}

	timestamp := time.Now().UnixMilli()
	queryString := fmt.Sprintf("recvWindow=5000&timestamp=%d", timestamp)

	mac := hmac.New(sha256.New, []byte(apiSecret))
	if _, err := mac.Write([]byte(queryString)); err != nil {
		log.Printf("[MEXC] Erro ao gerar assinatura de capital: %v\n", err)
		return
	}
	signature := hex.EncodeToString(mac.Sum(nil))

	url := fmt.Sprintf("https://api.mexc.com/api/v3/capital/config/getall?%s&signature=%s", queryString, signature)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		log.Printf("[MEXC] Erro ao criar request de capital: %v\n", err)
		return
	}

	req.Header.Set("X-MEXC-APIKEY", apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[MEXC] Erro ao buscar status de capital: %v\n", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		log.Printf("[MEXC] Falha na API de capital. Status: %d, Resposta: %s\n", resp.StatusCode, string(bodyBytes))
		return
	}

	var coins []MexcCoinConfig
	if err := json.NewDecoder(resp.Body).Decode(&coins); err != nil {
		log.Printf("[MEXC] Erro ao decodificar JSON de capital: %v\n", err)
		return
	}

	newData := make(map[string]MexcCoinConfig)
	for _, coin := range coins {
		if coin.Coin == "" {
			continue
		}
		newData[normalizeMexcCoinKey(coin.Coin)] = coin
	}

	mexcCapitalCache.Lock()
	mexcCapitalData = newData
	mexcCapitalCache.Unlock()

	log.Printf("[MEXC] Cache de capital atualizado com sucesso. Total de moedas: %d\n", len(newData))
}

// GetMexcCoinStatus retorna as informações de redes, saques e depósitos de uma moeda.
// Retorna falso se a moeda não for encontrada.
func GetMexcCoinStatus(coinSymbol string) (MexcCoinConfig, bool) {
	mexcCapitalCache.RLock()
	defer mexcCapitalCache.RUnlock()

	coinData, exists := mexcCapitalData[normalizeMexcCoinKey(coinSymbol)]
	return coinData, exists
}

func snapshotMexcCapitalData() map[string]MexcCoinConfig {
	mexcCapitalCache.RLock()
	defer mexcCapitalCache.RUnlock()

	result := make(map[string]MexcCoinConfig, len(mexcCapitalData))
	for coin, config := range mexcCapitalData {
		result[coin] = config
	}

	return result
}

func mapCapitalToFeeAssetInfo(capital map[string]MexcCoinConfig) map[string]FeeAssetInfo {
	result := make(map[string]FeeAssetInfo, len(capital))

	for coin, config := range capital {
		withdrawEnabled, depositEnabled, withdrawFee, withdrawMin := aggregateMexcCoinFeeInfo(config)
		result[coin] = FeeAssetInfo{
			WithdrawFee:       withdrawFee,
			MinWithdrawAmount: withdrawMin,
			WithdrawStatus:    withdrawEnabled,
			DepositStatus:     depositEnabled,
			WithdrawEnabled:   withdrawEnabled,
			DepositEnabled:    depositEnabled,
		}
	}

	return result
}

func aggregateMexcCoinFeeInfo(coin MexcCoinConfig) (withdrawEnabled bool, depositEnabled bool, withdrawFee string, withdrawMin string) {
	withdrawFee = "0"
	withdrawMin = "0"

	for _, network := range coin.NetworkList {
		if !isMexcNetworkActive(network) {
			continue
		}

		depositEnabled = true
		withdrawEnabled = true
		if network.WithdrawFee != "" {
			withdrawFee = network.WithdrawFee
		}
		if network.WithdrawMin != "" {
			withdrawMin = network.WithdrawMin
		}
	}

	return withdrawEnabled, depositEnabled, withdrawFee, withdrawMin
}

// getMexcFutureTopOfBook fetches the best bid and ask quantities for a MEXC
// future symbol from the depth API. Results are cached for 60 seconds.
func getMexcFutureTopOfBook(symbol string) (bidQty, askQty float64) {
	if entry, ok := mexcDepthCache.Load(symbol); ok {
		e := entry.(mexcDepthCacheEntry)
		if time.Now().Before(e.expiresAt) {
			return e.bidQty, e.askQty
		}
	}

	// Get contract size to convert from contracts to base asset
	contractSize := getMexcContractSize(symbol)

	url := fmt.Sprintf("https://contract.mexc.com/api/v1/contract/depth/%s?limit=5", symbol)
	var response struct {
		Success bool `json:"success"`
		Code    int  `json:"code"`
		Data    struct {
			Bids [][]interface{} `json:"bids"`
			Asks [][]interface{} `json:"asks"`
		} `json:"data"`
	}

	if err := doGet(url, nil, &response); err != nil || !response.Success {
		return 0, 0
	}

	var totalBid, totalAsk float64
	for _, level := range response.Data.Bids {
		if len(level) >= 2 {
			qty := pkg.ParseFloat64(fmt.Sprintf("%v", level[1]))
			totalBid += qty * contractSize
		}
	}
	for _, level := range response.Data.Asks {
		if len(level) >= 2 {
			qty := pkg.ParseFloat64(fmt.Sprintf("%v", level[1]))
			totalAsk += qty * contractSize
		}
	}

	mexcDepthCache.Store(symbol, mexcDepthCacheEntry{
		bidQty:    totalBid,
		askQty:    totalAsk,
		expiresAt: time.Now().Add(mexcDepthCacheTTL),
	})

	return totalBid, totalAsk
}

func getMexcContractSize(symbol string) float64 {
	formatted := symbol
	if !strings.Contains(formatted, "_") {
		if strings.HasSuffix(formatted, "USDT") {
			formatted = strings.TrimSuffix(formatted, "USDT") + "_USDT"
		}
	}

	if val, ok := mexcContractSizes.Load(formatted); ok {
		return val.(float64)
	}

	// Fetch via API
	url := fmt.Sprintf("https://contract.mexc.com/api/v1/contract/detail?symbol=%s", formatted)
	var response struct {
		Success bool `json:"success"`
		Code    int  `json:"code"`
		Data    struct {
			ContractSize float64 `json:"contractSize"`
		} `json:"data"`
	}

	if err := doGet(url, nil, &response); err == nil && response.Success && response.Code == 0 {
		size := response.Data.ContractSize
		if size <= 0 {
			size = 1.0
		}
		mexcContractSizes.Store(formatted, size)
		return size
	}

	return 1.0
}

type MexcSymbolResponse struct {
	Timezone        string `json:"timezone"`
	ServerTime      int64  `json:"serverTime"`
	RateLimits      []any  `json:"rateLimits"`
	ExchangeFilters []any  `json:"exchangeFilters"`
	Symbols         []struct {
		Symbol                     string   `json:"symbol"`
		Status                     string   `json:"status"`
		BaseAsset                  string   `json:"baseAsset"`
		BaseAssetPrecision         int      `json:"baseAssetPrecision"`
		QuoteAsset                 string   `json:"quoteAsset"`
		QuotePrecision             int      `json:"quotePrecision"`
		QuoteAssetPrecision        int      `json:"quoteAssetPrecision"`
		BaseCommissionPrecision    int      `json:"baseCommissionPrecision"`
		QuoteCommissionPrecision   int      `json:"quoteCommissionPrecision"`
		OrderTypes                 []string `json:"orderTypes"`
		IsSpotTradingAllowed       bool     `json:"isSpotTradingAllowed"`
		IsMarginTradingAllowed     bool     `json:"isMarginTradingAllowed"`
		QuoteAmountPrecision       string   `json:"quoteAmountPrecision"`
		BaseSizePrecision          string   `json:"baseSizePrecision"`
		Permissions                []string `json:"permissions"`
		Filters                    []any    `json:"filters"`
		MaxQuoteAmount             string   `json:"maxQuoteAmount"`
		MakerCommission            string   `json:"makerCommission"`
		TakerCommission            string   `json:"takerCommission"`
		QuoteAmountPrecisionMarket string   `json:"quoteAmountPrecisionMarket"`
		MaxQuoteAmountMarket       string   `json:"maxQuoteAmountMarket"`
		FullName                   string   `json:"fullName"`
		TradeSideType              int      `json:"tradeSideType"`
		ContractAddress            string   `json:"contractAddress"`
		St                         bool     `json:"st"`
	} `json:"symbols"`
}

type MexcTickerResponse []struct {
	Symbol             string `json:"symbol"`
	PriceChange        string `json:"priceChange"`
	PriceChangePercent string `json:"priceChangePercent"`
	PrevClosePrice     string `json:"prevClosePrice"`
	LastPrice          string `json:"lastPrice"`
	BidPrice           string `json:"bidPrice"`
	BidQty             string `json:"bidQty"`
	AskPrice           string `json:"askPrice"`
	AskQty             string `json:"askQty"`
	OpenPrice          string `json:"openPrice"`
	HighPrice          string `json:"highPrice"`
	LowPrice           string `json:"lowPrice"`
	Volume             string `json:"volume"`
	QuoteVolume        string `json:"quoteVolume"`
	OpenTime           int64  `json:"openTime"`
	CloseTime          int64  `json:"closeTime"`
	Count              *int   `json:"count"`
}

type MexcDepthResponse struct {
	LastUpdateId int64      `json:"lastUpdateId"`
	Bids         [][]string `json:"bids"`
	Asks         [][]string `json:"asks"`
}

func getMexcSymbols() (*MexcSymbolResponse, error) {
	url := "https://api.mexc.com/api/v3/exchangeInfo"
	var result MexcSymbolResponse
	if err := doGet(url, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func getMexcTickers() (*MexcTickerResponse, error) {
	url := "https://api.mexc.com/api/v3/ticker/24hr"
	var result MexcTickerResponse
	if err := doGet(url, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func filterMexcSymbols(symbols *MexcSymbolResponse) map[string]bool {
	availableSymbols := make(map[string]bool)
	for _, symbol := range symbols.Symbols {
		if !symbol.IsSpotTradingAllowed {
			continue
		}

		hasSpotPermission := slices.Contains(symbol.Permissions, "SPOT")

		if hasSpotPermission {
			availableSymbols[symbol.Symbol] = true
		}
	}
	return availableSymbols
}

func buildMexcResult(tickers *MexcTickerResponse, availableSymbols map[string]bool) map[string][]float64 {
	result := make(map[string][]float64)

	for _, ticker := range *tickers {
		if !availableSymbols[ticker.Symbol] {
			continue
		}

		if !verifyKeyHaveQuoteSufix(ticker.Symbol) {
			continue
		}

		volume := pkg.ParseFloat64(ticker.Volume)
		if volume <= pkg.CapitalizationThreshold {
			continue
		}

		askPrice := pkg.ParseFloat64(ticker.AskPrice)
		bidPrice := pkg.ParseFloat64(ticker.BidPrice)
		askQty := pkg.ParseFloat64(ticker.AskQty)
		bidQty := pkg.ParseFloat64(ticker.BidQty)

		result[ticker.Symbol] = []float64{askPrice, bidPrice, volume, askQty, bidQty}
	}

	return nameNormalization(result)
}

func GetPricesMexc() (map[string][]float64, map[string][]string, error) {
	symbols, err := getMexcSymbols()
	if err != nil {
		return nil, nil, err
	}

	tickers, err := getMexcTickers()
	if err != nil {
		return nil, nil, err
	}

	availableSymbols := filterMexcSymbols(symbols)
	mexcResult := buildMexcResult(tickers, availableSymbols)

	return mexcResult, map[string][]string{}, nil
}

func GetMexcBook(coin string) *OrderBook {
	// Cache-first: coin is "BTC_USDT" format — matches RawSymbol written by the MEXC spot collector.
	// Spot quantities from MEXC WS are in base asset; contractSize = 1.0.
	if book, ok := GetOrderBookFromCache(constants.MEXC, coin, 1.0); ok {
		return book
	}
	// REST fallback
	url := fmt.Sprintf("https://api.mexc.com/api/v3/depth?symbol=%s&limit=50", coin)
	var result MexcDepthResponse
	if err := doGet(url, nil, &result); err != nil {
		return nil
	}

	bids := make([][]string, 0, len(result.Bids))
	asks := make([][]string, 0, len(result.Asks))

	for i := 0; i < len(result.Bids) && i < 50; i++ {
		bid := result.Bids[i]
		if len(bid) >= 2 {
			bids = append(bids, []string{bid[0], bid[1]})
		}
	}

	for i := 0; i < len(result.Asks) && i < 50; i++ {
		ask := result.Asks[i]
		if len(ask) >= 2 {
			asks = append(asks, []string{ask[0], ask[1]})
		}
	}

	totalBuy, totalSell := CalculateTotalAvailableForOrderBook(bids, asks)

	return &OrderBook{
		Coin:          coin,
		AvailableBuy:  totalBuy,
		AvailableSell: totalSell,
		Bids:          bids,
		Asks:          asks,
	}
}

func mapSymbolsToFeeAssetInfo(symbols *MexcSymbolResponse) map[string]FeeAssetInfo {
	result := make(map[string]FeeAssetInfo)
	for _, symbol := range symbols.Symbols {
		name := symbol.BaseAsset
		if name == "" {
			name = nameNormalizationSingle(symbol.Symbol)
		}
		if name == "" {
			name, _ = pkg.SplitSymbol(symbol.Symbol)
		}
		name = normalizeMexcCoinKey(name)
		takerFeeRate := symbol.TakerCommission
		minAmountMarket := symbol.MaxQuoteAmountMarket
		feeInfo := FeeAssetInfo{
			WithdrawFee:       takerFeeRate,
			MinWithdrawAmount: minAmountMarket,
			WithdrawStatus:    true,
			DepositStatus:     true,
			WithdrawEnabled:   true,
			DepositEnabled:    true,
		}

		if coinStatus, ok := GetMexcCoinStatus(name); ok {
			withdrawEnabled, depositEnabled, withdrawFee, withdrawMin := aggregateMexcCoinFeeInfo(coinStatus)
			feeInfo.WithdrawEnabled = withdrawEnabled
			feeInfo.DepositEnabled = depositEnabled
			feeInfo.WithdrawStatus = withdrawEnabled
			feeInfo.DepositStatus = depositEnabled
			if withdrawFee != "" {
				feeInfo.WithdrawFee = withdrawFee
			}
			if withdrawMin != "" {
				feeInfo.MinWithdrawAmount = withdrawMin
			}
		}

		result[name] = feeInfo
	}
	return result
}

func GetMexcWithdrawFees() map[string]FeeAssetInfo {
	InitMexcCapitalUpdater()

	capital := snapshotMexcCapitalData()
	if len(capital) == 0 {
		updateMexcCapitalData()
		capital = snapshotMexcCapitalData()
	}
	if len(capital) > 0 {
		return mapCapitalToFeeAssetInfo(capital)
	}

	symbols, err := getMexcSymbols()
	if err != nil {
		return map[string]FeeAssetInfo{}
	}

	return mapSymbolsToFeeAssetInfo(symbols)
}

type MexcFutureTickerData struct {
	ContractId    int     `json:"contractId"`
	Symbol        string  `json:"symbol"`
	LastPrice     float64 `json:"lastPrice"`
	Bid1          float64 `json:"bid1"`
	Ask1          float64 `json:"ask1"`
	Volume24      float64 `json:"volume24"`
	Amount24      float64 `json:"amount24"`
	HoldVol       float64 `json:"holdVol"`
	Lower24Price  float64 `json:"lower24Price"`
	High24Price   float64 `json:"high24Price"`
	RiseFallRate  float64 `json:"riseFallRate"`
	RiseFallValue float64 `json:"riseFallValue"`
	IndexPrice    float64 `json:"indexPrice"`
	FairPrice     float64 `json:"fairPrice"`
	FundingRate   float64 `json:"fundingRate"`
	MaxBidPrice   float64 `json:"maxBidPrice"`
	MinAskPrice   float64 `json:"minAskPrice"`
	Timestamp     int64   `json:"timestamp"`
}

type MexcFutureTickerResponse struct {
	Success bool                   `json:"success"`
	Code    int                    `json:"code"`
	Message string                 `json:"message,omitempty"`
	Data    []MexcFutureTickerData `json:"data"`
}

type MexcFutureDepthResponse struct {
	Success bool `json:"success"`
	Code    int  `json:"code"`
	Data    struct {
		Bids [][]interface{} `json:"bids"`
		Asks [][]interface{} `json:"asks"`
	} `json:"data"`
}

func GetMexcFutureBook(symbol string) *OrderBook {
	// MEXC futures WS reports quantities in contract units.
	// getMexcContractSize is memoised via mexcContractSizes sync.Map — O(1) after first REST warm-up.
	formattedSymbol := symbol
	if !strings.Contains(formattedSymbol, "_") {
		if strings.HasSuffix(formattedSymbol, "USDT") {
			formattedSymbol = strings.TrimSuffix(formattedSymbol, "USDT") + "_USDT"
		}
	}
	contractSize := getMexcContractSize(formattedSymbol)
	if book, ok := GetOrderBookFromCache(constants.MEXC, formattedSymbol, contractSize); ok {
		return book
	}
	// REST fallback
	url := fmt.Sprintf("https://contract.mexc.com/api/v1/contract/depth/%s?limit=100", symbol)
	var response MexcFutureDepthResponse

	if err := doGet(url, nil, &response); err != nil {
		return nil
	}

	if !response.Success || response.Code != 0 {
		return nil
	}

	bidsStr := make([][]string, len(response.Data.Bids))
	for i, bid := range response.Data.Bids {
		if len(bid) >= 2 {
			price := pkg.ParseFloat64(fmt.Sprintf("%v", bid[0]))
			qty := pkg.ParseFloat64(fmt.Sprintf("%v", bid[1]))
			bidsStr[i] = []string{
				fmt.Sprintf("%f", price),
				fmt.Sprintf("%f", qty*contractSize),
			}
		}
	}

	asksStr := make([][]string, len(response.Data.Asks))
	for i, ask := range response.Data.Asks {
		if len(ask) >= 2 {
			price := pkg.ParseFloat64(fmt.Sprintf("%v", ask[0]))
			qty := pkg.ParseFloat64(fmt.Sprintf("%v", ask[1]))
			asksStr[i] = []string{
				fmt.Sprintf("%f", price),
				fmt.Sprintf("%f", qty*contractSize),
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

func getMexcSpotPrices() ([]ExchangeSpotPrice, error) {
	tickers, err := getMexcTickers()
	if err != nil {
		return nil, err
	}

	var spotPrices []ExchangeSpotPrice
	for _, ticker := range *tickers {
		if !verifyKeyHaveQuoteSufix(ticker.Symbol) {
			continue
		}

		volume := pkg.ParseFloat64(ticker.Volume)
		if volume <= pkg.CapitalizationThreshold {
			continue
		}

		spotPrices = append(spotPrices, ExchangeSpotPrice{
			Symbol:   ticker.Symbol,
			BidPrice: pkg.ParseFloat64(ticker.BidPrice),
			AskPrice: pkg.ParseFloat64(ticker.AskPrice),
			BidQty:   pkg.ParseFloat64(ticker.BidQty),
			AskQty:   pkg.ParseFloat64(ticker.AskQty),
			Volume:   volume,
		})
	}

	return spotPrices, nil
}

func getMexcFutureBookTickerList() ([]ExchangeFutureBookTicker, error) {
	url := "https://contract.mexc.com/api/v1/contract/ticker"
	var response MexcFutureTickerResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, err
	}

	if !response.Success || response.Code != 0 {
		return nil, fmt.Errorf("API error: code %d, message: %s", response.Code, response.Message)
	}

	var futureTickers []ExchangeFutureBookTicker

	for _, ticker := range response.Data {
		if !verifyKeyHaveQuoteSufix(ticker.Symbol) {
			continue
		}
		if !IsPerpetualSymbol(ticker.Symbol) {
			continue
		}
		normalizedSymbol := normalizeMexcFutureSymbol(ticker.Symbol)
		bid := ticker.Bid1
		ask := ticker.Ask1
		volume := ticker.Amount24

		var bidQty, askQty float64
		if bid > 0 {
			bidQty = (volume * 0.0001) / bid
		}
		if ask > 0 {
			askQty = (volume * 0.0001) / ask
		}

		futureTickers = append(futureTickers, ExchangeFutureBookTicker{
			Symbol:   normalizedSymbol,
			BidPrice: bid,
			AskPrice: ask,
			BidQty:   bidQty,
			AskQty:   askQty,
			Volume:   volume,
		})
	}

	return futureTickers, nil
}

func getMexcFutureContracts() ([]ExchangeFutureContracts, error) {
	url := "https://contract.mexc.com/api/v1/contract/ticker"
	var response MexcFutureTickerResponse
	if err := doGet(url, nil, &response); err != nil {
		return nil, err
	}

	if !response.Success || response.Code != 0 {
		return nil, fmt.Errorf("API error: code %d, message: %s", response.Code, response.Message)
	}

	var contracts []ExchangeFutureContracts
	for _, ticker := range response.Data {
		if !verifyKeyHaveQuoteSufix(ticker.Symbol) {
			continue
		}

		// Filtrar contratos não-perpétuos (trimestrais/delivery)
		if !IsPerpetualSymbol(ticker.Symbol) {
			continue
		}

		normalizedSymbol := normalizeMexcFutureSymbol(ticker.Symbol)
		contracts = append(contracts, ExchangeFutureContracts{
			Symbol:               normalizedSymbol,
			MarkPrice:            ticker.FairPrice,
			IndexPrice:           ticker.IndexPrice,
			EstimatedSettlePrice: ticker.FairPrice,
			LastFundingRate:      ticker.FundingRate,
		})
	}

	return contracts, nil
}

func normalizeMexcFutureSymbol(symbol string) string {
	return strings.ReplaceAll(symbol, "_", "")
}

func GetMexcFuture() (*ExchangeFutureInfo, error) {
	spotPrices, err := getMexcSpotPrices()
	if err != nil {
		return nil, err
	}

	futureBookTickerList, err := getMexcFutureBookTickerList()
	if err != nil {
		return nil, err
	}

	futureContracts, err := getMexcFutureContracts()
	if err != nil {
		return nil, err
	}

	return &ExchangeFutureInfo{
		SpotPrices:           spotPrices,
		FutureBookTickerList: futureBookTickerList,
		FutureContracts:      futureContracts,
	}, nil
}
