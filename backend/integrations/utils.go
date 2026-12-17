package integrations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
)

type ExchangeSpotPrice struct {
	Symbol   string
	BidPrice float64
	AskPrice float64
	BidQty   float64
	AskQty   float64
	Volume   float64
}

type ExchangeFutureBookTicker struct {
	Symbol   string
	BidPrice float64
	AskPrice float64
	BidQty   float64
	AskQty   float64
	Volume   float64
}

type ExchangeFutureContracts struct {
	Symbol               string
	MarkPrice            float64
	IndexPrice           float64
	EstimatedSettlePrice float64
	LastFundingRate      float64
}

type ExchangeFutureInfo struct {
	SpotPrices           []ExchangeSpotPrice
	FutureBookTickerList []ExchangeFutureBookTicker
	FutureContracts      []ExchangeFutureContracts
}

type FeeAssetInfo struct {
	WithdrawFee       string `json:"withdrawFee"`
	MinWithdrawAmount string `json:"minWithdrawAmount"`
	WithdrawStatus    bool   `json:"withdrawStatus"`
	DepositStatus     bool   `json:"depositStatus"`
	DepositEnabled    bool   `json:"depositEnabled,omitempty"`
	WithdrawEnabled   bool   `json:"withdrawEnabled,omitempty"`
}

type OrderBook struct {
	Coin          string     `json:"coin"`
	AvailableBuy  float64    `json:"availableBuy"`
	AvailableSell float64    `json:"availableSell"`
	Bids          [][]string `json:"bids"`
	Asks          [][]string `json:"asks"`
}

// BRL Somente para dar match com exchanges do Brasil
func verifyKeyHaveQuoteSufix(key string) bool {
	if strings.HasSuffix(key, "USD") ||
		strings.HasSuffix(key, "BRL") ||
		strings.HasSuffix(key, "USDT") ||
		strings.HasSuffix(key, "EUR") ||
		strings.HasSuffix(key, "USDC") {
		return true
	}

	return false
}

// IsPerpetualSymbol verifica se um símbolo de contrato futuro é perpétuo.
// Rejeita contratos trimestrais/delivery que possuam datas (ex: BTCUSDT_240628,
// BTC_USDT_240927) ou keywords de vencimento (QUARTER, CW, NW).
// Todos as integrações devem usar este filtro ao coletar dados de futuros.
func IsPerpetualSymbol(rawSymbol string) bool {
	upper := strings.ToUpper(rawSymbol)

	// Rejeitar se contiver keywords de contratos com vencimento
	quarterlyKeywords := []string{"QUARTER", "_CW", "_NW", "_NEXT"}
	for _, kw := range quarterlyKeywords {
		if strings.Contains(upper, kw) {
			return false
		}
	}

	// Rejeitar se houver um underscore seguido de dígitos (ex: _240628)
	parts := strings.Split(upper, "_")
	if len(parts) > 1 {
		for _, part := range parts[1:] {
			if len(part) > 0 && isAllDigits(part) {
				return false
			}
		}
	}

	// Limpar separadores e verificar se após o USDT/USDC há dígitos
	clean := strings.ReplaceAll(strings.ReplaceAll(upper, "-", ""), "_", "")
	for _, quote := range []string{"USDT", "USDC"} {
		idx := strings.LastIndex(clean, quote)
		if idx > 0 && idx+len(quote) < len(clean) {
			after := clean[idx+len(quote):]
			if isAllDigits(after) {
				return false
			}
		}
	}

	return true
}

func isAllDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func nameNormalizationSingle(symbol string) string {
	currencies := []string{"USDT", "USD", "EUR", "USDC", "BTC", "ETH", "LTC", "BNB", "DOGE", "GBP", "BUSD", "BRL"}

	for _, currency := range currencies {
		if strings.HasSuffix(symbol, currency) {
			return symbol[:len(symbol)-len(currency)]
		}
	}

	return symbol
}

func killValidate(symbol string) {
	hyphenCount := strings.Count(symbol, "-")
	if hyphenCount > 1 {
		panic(fmt.Sprintf("invalid symbol '%s': contains more than one hyphen", symbol))
	}

	if strings.Contains(symbol, "/") {
		panic(fmt.Sprintf("invalid symbol '%s': contains forward slash", symbol))
	}
}

func nameNormalization(symbolsPrices map[string][]float64) map[string][]float64 {
	updatedSymbolsPrices := make(map[string][]float64)
	currencies := []string{"USDT", "USD", "EUR", "USDC", "BTC", "ETH", "LTC", "BNB", "DOGE", "GBP", "BUSD", "BRL"}

	for symbol, price := range symbolsPrices {
		baseCurrency := ""
		quoteCurrency := ""
		for _, currency := range currencies {
			if strings.HasSuffix(symbol, currency) {
				baseCurrency = symbol[:len(symbol)-len(currency)]
				quoteCurrency = currency
				break
			}
		}

		if baseCurrency != "" && quoteCurrency != "" {
			baseCurrency = strings.ReplaceAll(baseCurrency, "_", "")
			baseCurrency = strings.TrimSuffix(baseCurrency, "-")
			updatedSymbol := fmt.Sprintf("%s-%s", baseCurrency, quoteCurrency)
			updatedSymbolsPrices[updatedSymbol] = price

			killValidate(updatedSymbol)
		}

	}

	return updatedSymbolsPrices
}

func doGet(url string, headers map[string]string, result any) error {
	pkg.LogV("GET %s", ExtractDomainUrl(url))
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	client := &http.Client{Timeout: 10 * time.Second}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("requisição falhou com status: " + resp.Status)
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	err = json.Unmarshal(respBody, result)
	if err != nil {
		return err
	}

	return nil
}

// DoGetPublic é um wrapper exportado de doGet para uso por outros pacotes (ex: ws).
func DoGetPublic(url string, headers map[string]string, result any) error {
	return doGet(url, headers, result)
}

func ExtractDomainUrl(rawURL string) string {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	domain := parsedURL.Host + parsedURL.Path
	domain = strings.TrimPrefix(domain, "www.")

	return domain
}

func CalculateTotalAvailableForOrderBook(bids, asks [][]string) (float64, float64) {
	var totalBuyQty, totalSellQty float64
	for _, bid := range bids {
		qty, _ := strconv.ParseFloat(bid[1], 64)
		totalBuyQty += qty
	}

	for _, ask := range asks {
		qty, _ := strconv.ParseFloat(ask[1], 64)
		totalSellQty += qty
	}

	return totalBuyQty, totalSellQty
}

func NormalizePairForBook(base, quote, exchange string) string {
	base = strings.ToUpper(base)
	quote = strings.ToUpper(quote)

	switch exchange {
	case constants.BINANCE:
		return base + quote

	case constants.BITSTAMP, constants.HTX:
		return strings.ToLower(base + quote)

	case constants.BITFINEX:
		return "t" + base + quote

	case constants.BIDGET:
		return base + quote

	case constants.GATE_IO, constants.CRYPTO_PONTO_COM:
		return base + "_" + quote

	case constants.KRAKEN:
		if base == "BTC" {
			base = "XBT"
		}
		return base + quote

	case constants.MERCADO_BITCOIN:
		return strings.ToUpper(base) + "-" + strings.ToUpper(quote)

	case constants.BYBIT:
		return base + quote

	case constants.KUCOIN:
		return base + "-" + quote

	case constants.MEXC:
		return base + "_" + quote

	default:
		return base + quote
	}
}

func NormalizePairForFutureBook(base, quote, exchange string) string {
	base = strings.ToUpper(base)
	quote = strings.ToUpper(quote)

	switch exchange {
	case constants.BINGX:
		return base + "-" + quote
	case constants.GATE_IO, constants.MEXC:
		return base + "_" + quote
	case constants.BIDGET:
		return base + quote
	case constants.KUCOIN:
		if base == "BTC" {
			base = "XBT"
		}
		return base + quote + "M"
	default:
		return base + quote
	}
}

func doRequest(method, url string, headers map[string]string, body any, result any) error {
	pkg.LogV("%s %s", method, ExtractDomainUrl(url))
	var bodyReader io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(jsonBody)
	}

	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		return err
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("request failed with status: %s", resp.Status)
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	return json.Unmarshal(respBody, result)
}

func doPost(url string, body any, result any) error {
	headers := map[string]string{
		"Content-Type": "application/json",
	}
	return doRequest("POST", url, headers, body, result)
}

// bboCacheMaxAgeMs is the maximum acceptable age of a BBO cache entry in milliseconds.
// The realtime WebSocket pipeline delivers ticks every ~100-500ms per symbol.
// 3 000 ms gives 6-30× margin before we consider the entry stale, safely covering
// brief network hiccups without serving dangerously stale liquidity data.
const bboCacheMaxAgeMs = int64(3000)

// exchangeToCollectorKey maps integration-layer exchange name constants to the exact
// string keys used by the realtime collectors when writing to pkg.GlobalBBOCache.
// Collectors use constants.XXX values (e.g. "Gate.io", "BingX") and we must match
// them exactly — any case mismatch produces a 100% cache miss.
var exchangeToCollectorKey = map[string]string{
	constants.GATE_IO: constants.GATE_IO, // "Gate.io"
	constants.BINGX:   constants.BINGX,   // "BingX"
	constants.KUCOIN:  constants.KUCOIN,  // "KuCoin"
	constants.MEXC:    constants.MEXC,    // "MEXC"
	constants.BIDGET:  constants.BIDGET,  // "Bitget"
}

func GetOrderBookFromCache(exchange, symbol string, contractSize float64) (*OrderBook, bool) {
	collectorKey, ok := exchangeToCollectorKey[exchange]
	if !ok {
		return nil, false
	}

	var bbo pkg.BBOData
	var found bool
	variations := []string{
		symbol,
		strings.ToUpper(symbol),
		strings.ReplaceAll(symbol, "-", ""),
		strings.ReplaceAll(symbol, "_", ""),
		strings.ReplaceAll(strings.ReplaceAll(symbol, "-", ""), "_", ""),
	}
	for _, variant := range variations {
		bbo, found = pkg.GetGlobalBBO(collectorKey, variant)
		if found {
			break
		}
	}
	if !found {
		return nil, false
	}

	now := time.Now().UnixMilli()
	if bbo.UpdatedAt <= 0 || (now-bbo.UpdatedAt) > bboCacheMaxAgeMs {
		return nil, false
	}

	if bbo.BidPrice <= 0 || bbo.AskPrice <= 0 {
		return nil, false
	}

	if contractSize <= 0 {
		contractSize = 1.0
	}

	bidQtyBase := bbo.BidQty * contractSize
	askQtyBase := bbo.AskQty * contractSize

	bidPriceStr := strconv.FormatFloat(bbo.BidPrice, 'f', -1, 64)
	askPriceStr := strconv.FormatFloat(bbo.AskPrice, 'f', -1, 64)
	bidQtyStr := strconv.FormatFloat(bidQtyBase, 'f', -1, 64)
	askQtyStr := strconv.FormatFloat(askQtyBase, 'f', -1, 64)

	return &OrderBook{
		Coin:          symbol,
		AvailableBuy:  bidQtyBase,
		AvailableSell: askQtyBase,
		Bids:          [][]string{{bidPriceStr, bidQtyStr}},
		Asks:          [][]string{{askPriceStr, askQtyStr}},
	}, true
}
