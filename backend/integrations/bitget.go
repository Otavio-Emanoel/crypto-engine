package integrations

import (
	"errors"
	"strings"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
)

func normalizeBitgetMarketSymbol(symbol string) string {
	clean := strings.ToUpper(strings.TrimSpace(symbol))
	if clean == "" {
		return ""
	}
	if idx := strings.Index(clean, "_"); idx > 0 {
		clean = clean[:idx]
	}
	clean = strings.ReplaceAll(clean, "-", "")
	return clean
}

type FormatedBitgetCoinData struct {
	Base       string
	ChainsName []string
}

type BitgetCoinReponse struct {
	Code        string `json:"code"`
	Msg         string `json:"msg"`
	RequestTime int64  `json:"requestTime"`
	Data        []struct {
		CoinID   string `json:"coinId"`
		Coin     string `json:"coin"`
		Transfer string `json:"transfer"`
		Chains   []struct {
			Chain             string `json:"chain"`
			NeedTag           string `json:"needTag"`
			Withdrawable      string `json:"withdrawable"`
			Rechargeable      string `json:"rechargeable"`
			WithdrawFee       string `json:"withdrawFee"`
			ExtraWithdrawFee  string `json:"extraWithdrawFee"`
			DepositConfirm    string `json:"depositConfirm"`
			WithdrawConfirm   string `json:"withdrawConfirm"`
			MinDepositAmount  string `json:"minDepositAmount"`
			MinWithdrawAmount string `json:"minWithdrawAmount"`
			BrowserURL        string `json:"browserUrl"`
			ContractAddress   string `json:"contractAddress"`
			WithdrawStep      string `json:"withdrawStep"`
			WithdrawMinScale  string `json:"withdrawMinScale"`
			Congestion        string `json:"congestion"`
		} `json:"chains"`
		AreaCoin string `json:"areaCoin"`
	} `json:"data"`
}

type BitgetMarketResponse struct {
	Code        string `json:"code"`
	Msg         string `json:"msg"`
	RequestTime int64  `json:"requestTime"`
	Data        []struct {
		Symbol       string `json:"symbol"`
		LastPr       string `json:"lastPr"`
		AskPr        string `json:"askPr"`
		BidPr        string `json:"bidPr"`
		BidSz        string `json:"bidSz"`
		AskSz        string `json:"askSz"`
		High24H      string `json:"high24h"`
		Low24H       string `json:"low24h"`
		Ts           string `json:"ts"`
		Change24H    string `json:"change24h"`
		BaseVolume   string `json:"baseVolume"`
		QuoteVolume  string `json:"quoteVolume"`
		UsdtVolume   string `json:"usdtVolume"`
		Open         string `json:"open"`
		OpenUtc      string `json:"openUtc"`
		ChangeUtc24H string `json:"changeUtc24h"`
	} `json:"data"`
}

func fetchMarketDataBitget() (*BitgetMarketResponse, error) {
	url := "https://api.bitget.com/api/v2/spot/market/tickers"
	var result BitgetMarketResponse
	if err := doGet(url, nil, &result); err != nil {
		return nil, err
	}

	if result.Code != "00000" || result.Msg != "success" {
		return nil, errors.New(result.Msg)
	}

	return &result, nil
}

func fetchCoinDataBitget() (*BitgetCoinReponse, error) {
	url := "https://api.bitget.com/api/v2/spot/public/coins"
	var result BitgetCoinReponse
	if err := doGet(url, nil, &result); err != nil {
		return nil, err
	}

	if result.Code != "00000" || result.Msg != "success" {
		return nil, errors.New(result.Msg)
	}

	return &result, nil
}

func filterCoindData(coinData *BitgetCoinReponse) []FormatedBitgetCoinData {
	result := make([]FormatedBitgetCoinData, 0)
	for _, item := range coinData.Data {
		chainsName := make([]string, 0)

		for _, chain := range item.Chains {

			if chain.Withdrawable == "true" && chain.Rechargeable == "true" {
				if chain.Chain != "" {
					chainsName = append(chainsName, chain.Chain)
				}
			}
		}

		result = append(result, FormatedBitgetCoinData{
			Base:       item.Coin,
			ChainsName: chainsName,
		})
	}

	return result
}

func getPricesResult(marketData *BitgetMarketResponse) map[string][]float64 {
	result := make(map[string][]float64)
	for _, item := range marketData.Data {
		symbol := item.Symbol

		if pkg.ParseFloat64(item.QuoteVolume) > pkg.CapitalizationThreshold {
			if verifyKeyHaveQuoteSufix(symbol) {
				result[symbol] = []float64{
					pkg.ParseFloat64(item.AskPr),
					pkg.ParseFloat64(item.BidPr),
					pkg.ParseFloat64(item.QuoteVolume),
					pkg.ParseFloat64(item.AskSz),
					pkg.ParseFloat64(item.BidSz),
				}
			}
		}

	}

	return nameNormalization(result)
}

func extractExcahngeChains(exchangeChains []FormatedBitgetCoinData) map[string][]string {
	coinData := make(map[string][]string)
	for _, item := range exchangeChains {
		if len(item.ChainsName) > 0 {
			coinData[item.Base] = item.ChainsName
		}
	}

	return coinData
}

func GetPricesBitget() (map[string][]float64, map[string][]string, error) {
	marketData, err := fetchMarketDataBitget()
	if err != nil {
		return nil, nil, err
	}

	coinData, err := fetchCoinDataBitget()
	if err != nil {
		return nil, nil, err
	}

	filteredCoinData := filterCoindData(coinData)
	pricesResult := getPricesResult(marketData)
	exchangeChains := extractExcahngeChains(filteredCoinData)

	return pricesResult, exchangeChains, nil
}

func GetBookBitget(coin string) *OrderBook {
	// Cache-first: coin is "BTCUSDT" format — matches RawSymbol written by the Bitget spot collector.
	// Bitget WS reports base-asset quantities; contractSize = 1.0.
	cacheCoin := coin
	if idx := strings.Index(cacheCoin, "_"); idx > 0 {
		cacheCoin = cacheCoin[:idx]
	}
	cacheCoin = strings.ReplaceAll(cacheCoin, "-", "")
	if book, ok := GetOrderBookFromCache(constants.BIDGET, cacheCoin, 1.0); ok {
		return book
	}
	// REST fallback
	url := "https://api.bitget.com/api/v2/spot/market/orderbook?symbol=" + coin + "&limit=10"
	response := make(map[string]interface{})

	if err := doGet(url, nil, &response); err != nil {
		return nil
	}

	if response["code"] != "00000" || response["msg"] != "success" {
		return nil
	}

	data, ok := response["data"].(map[string]interface{})
	if !ok {
		return nil
	}

	asks := parseOrderBookEntries(data["asks"])
	bids := parseOrderBookEntries(data["bids"])

	totalBuyQty, totalSellQty := CalculateTotalAvailableForOrderBook(bids, asks)

	return &OrderBook{
		Coin:          coin,
		AvailableBuy:  totalBuyQty,
		AvailableSell: totalSellQty,
		Bids:          bids,
		Asks:          asks,
	}
}

func parseOrderBookEntries(entries interface{}) [][]string {
	if entriesSlice, ok := entries.([]interface{}); ok {
		return convertToStringSlices(entriesSlice)
	}
	return nil
}

func convertToStringSlices(data []interface{}) [][]string {
	result := make([][]string, 0)
	for _, item := range data {
		if slice, ok := item.([]interface{}); ok {
			strSlice := make([]string, 0)
			for _, val := range slice {
				strSlice = append(strSlice, val.(string))
			}
			result = append(result, strSlice)
		}
	}
	return result
}

func GetBitgetWithdrawFees() (map[string]FeeAssetInfo, error) {
	coinData, err := fetchCoinDataBitget()
	if err != nil {
		return nil, err
	}

	fees := make(map[string]FeeAssetInfo)
	for _, item := range coinData.Data {
		var withdrawEnabled, depositEnabled bool
		var withdrawFee, minWithdraw string

		for _, chain := range item.Chains {
			if chain.Withdrawable == "true" {
				withdrawEnabled = true
			}
			if chain.Rechargeable == "true" {
				depositEnabled = true
			}
			if chain.WithdrawFee != "" {
				withdrawFee = chain.WithdrawFee
			}
			if chain.MinWithdrawAmount != "" {
				minWithdraw = chain.MinWithdrawAmount
			}
		}

		fees[item.Coin] = FeeAssetInfo{
			WithdrawFee:       withdrawFee,
			MinWithdrawAmount: minWithdraw,
			WithdrawStatus:    withdrawEnabled,
			DepositStatus:     depositEnabled,
		}
	}

	if len(fees) == 0 {
		return nil, errors.New("no withdraw fees found")
	}

	return fees, nil
}

func getBitgetSpotPrices() ([]ExchangeSpotPrice, error) {
	marketData, err := fetchMarketDataBitget()
	if err != nil {
		return nil, err
	}

	var spotPrices []ExchangeSpotPrice
	for _, item := range marketData.Data {
		symbol := normalizeBitgetMarketSymbol(item.Symbol)
		quoteVolume := pkg.ParseFloat64(item.QuoteVolume)

		if quoteVolume > pkg.CapitalizationThreshold {
			if verifyKeyHaveQuoteSufix(symbol) {
				spotPrices = append(spotPrices, ExchangeSpotPrice{
					Symbol:   symbol,
					BidPrice: pkg.ParseFloat64(item.BidPr),
					AskPrice: pkg.ParseFloat64(item.AskPr),
					BidQty:   pkg.ParseFloat64(item.BidSz),
					AskQty:   pkg.ParseFloat64(item.AskSz),
					Volume:   quoteVolume,
				})
			}
		}
	}

	return spotPrices, nil
}

type BitgetFutureMarketResponse struct {
	Code string `json:"code"`
	Msg  string `json:"msg"`
	Data []struct {
		Symbol      string `json:"symbol"`
		AskPr       string `json:"askPr"`
		BidPr       string `json:"bidPr"`
		BidSz       string `json:"bidSz"`
		AskSz       string `json:"askSz"`
		UsdtVolume  string `json:"usdtVolume"`
		QuoteVolume string `json:"quoteVolume"`
		BaseVolume  string `json:"baseVolume"`
		IndexPrice  string `json:"indexPrice"`
		FundingRate string `json:"fundingRate"`
		MarkPrice   string `json:"markPrice"`
	} `json:"data"`
}

type BitgetFutureDepthResponse struct {
	Code string `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Asks [][]string `json:"asks"`
		Bids [][]string `json:"bids"`
	} `json:"data"`
}

func GetBitgetFutureBook(symbol string) *OrderBook {
	// Cache-first: symbol is "BTCUSDT" format — matches RawSymbol written by the Bitget futures collector.
	// Bitget WS reports base-asset quantities; contractSize = 1.0.
	if book, ok := GetOrderBookFromCache(constants.BIDGET, symbol, 1.0); ok {
		return book
	}
	// REST fallback
	url := "https://api.bitget.com/api/v2/mix/market/merge-depth?symbol=" + symbol + "&productType=USDT-FUTURES&precision=scale0&limit=100"
	var response BitgetFutureDepthResponse

	if err := doGet(url, nil, &response); err != nil {
		return nil
	}

	if response.Code != "00000" || response.Msg != "success" {
		return nil
	}

	totalBuyQty, totalSellQty := CalculateTotalAvailableForOrderBook(response.Data.Bids, response.Data.Asks)

	return &OrderBook{
		Coin:          symbol,
		AvailableBuy:  totalBuyQty,
		AvailableSell: totalSellQty,
		Bids:          response.Data.Bids,
		Asks:          response.Data.Asks,
	}
}

func GetBitgetFuture() (*ExchangeFutureInfo, error) {
	spotPrices, err := getBitgetSpotPrices()
	if err != nil {
		return nil, err
	}

	url := "https://api.bitget.com/api/v2/mix/market/tickers?productType=USDT-FUTURES"
	var response BitgetFutureMarketResponse

	if err := doGet(url, nil, &response); err != nil {
		return nil, err
	}
	if response.Code != "00000" {
		return nil, errors.New(response.Msg)
	}

	var futureBookTickerList []ExchangeFutureBookTicker
	var futureContracts []ExchangeFutureContracts

	for _, item := range response.Data {
		ask := pkg.ParseFloat64(item.AskPr)
		bid := pkg.ParseFloat64(item.BidPr)
		volume := pkg.ParseFloat64(item.UsdtVolume)
		if volume == 0 {
			volume = pkg.ParseFloat64(item.QuoteVolume)
		}
		if volume == 0 {
			baseVolume := pkg.ParseFloat64(item.BaseVolume)
			mid := (ask + bid) / 2
			if baseVolume > 0 && mid > 0 {
				volume = baseVolume * mid
			}
		}

		if volume < pkg.CapitalizationThreshold {
			continue
		}

		symbol := normalizeBitgetMarketSymbol(item.Symbol)
		if !verifyKeyHaveQuoteSufix(symbol) {
			continue
		}

		if ask > 0 && bid > 0 {
			futureBookTickerList = append(futureBookTickerList, ExchangeFutureBookTicker{
				Symbol:   symbol,
				BidPrice: bid,
				AskPrice: ask,
				BidQty:   pkg.ParseFloat64(item.BidSz),
				AskQty:   pkg.ParseFloat64(item.AskSz),
				Volume:   volume,
			})

			futureContracts = append(futureContracts, ExchangeFutureContracts{
				Symbol:          symbol,
				MarkPrice:       pkg.ParseFloat64(item.MarkPrice),
				IndexPrice:      pkg.ParseFloat64(item.IndexPrice),
				LastFundingRate: pkg.ParseFloat64(item.FundingRate),
			})
		}
	}

	return &ExchangeFutureInfo{
		SpotPrices:           spotPrices,
		FutureBookTickerList: futureBookTickerList,
		FutureContracts:      futureContracts,
	}, nil
}
