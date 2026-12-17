package collector

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// SymbolDiscovery handles fetching all active trading pairs from exchanges
type SymbolDiscovery struct {
	client *http.Client
}

func NewSymbolDiscovery() *SymbolDiscovery {
	return &SymbolDiscovery{
		// Endpoints de descoberta podem demorar alguns segundos em horários de pico.
		client: &http.Client{Timeout: 20 * time.Second},
	}
}

// BingXSpotSymbols fetches all active SPOT pairs from BingX
func (s *SymbolDiscovery) BingXSpotSymbols() ([]string, error) {
	resp, err := s.client.Get("https://open-api.bingx.com/openApi/spot/v1/common/symbols")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch BingX spot symbols: %v", err)
	}
	defer resp.Body.Close()

	var result struct {
		Code int `json:"code"`
		Data struct {
			Symbols []struct {
				Symbol string `json:"symbol"`
				Status int    `json:"status"` // 1 = TRADING, 0 = not trading
			} `json:"symbols"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode BingX spot response: %v", err)
	}

	var symbols []string
	for _, item := range result.Data.Symbols {
		if item.Status == 1 { // 1 = TRADING
			symbols = append(symbols, item.Symbol)
		}
	}
	return symbols, nil
}

// BingXFuturesSymbols fetches all active FUTURES pairs from BingX
func (s *SymbolDiscovery) BingXFuturesSymbols() ([]string, error) {
	url := fmt.Sprintf("https://open-api.bingx.com/openApi/cswap/v1/market/contracts?timestamp=%d", time.Now().UnixMilli())
	resp, err := s.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch BingX futures symbols: %v", err)
	}
	defer resp.Body.Close()

	var result struct {
		Code int `json:"code"`
		Data []struct {
			Symbol string `json:"symbol"`
			Status int    `json:"status"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode BingX futures response: %v", err)
	}

	var symbols []string
	for _, item := range result.Data {
		if item.Status == 1 {
			symbols = append(symbols, item.Symbol)
		}
	}
	return symbols, nil
}

// BitgetSpotSymbols fetches all active SPOT pairs from Bitget
func (s *SymbolDiscovery) BitgetSpotSymbols() ([]string, error) {
	resp, err := s.client.Get("https://api.bitget.com/api/v2/spot/public/symbols")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch Bitget spot symbols: %v", err)
	}
	defer resp.Body.Close()

	var result struct {
		Code string `json:"code"`
		Data []struct {
			Symbol string `json:"symbol"`
			Status string `json:"status"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode Bitget spot response: %v", err)
	}

	var symbols []string
	for _, item := range result.Data {
		if item.Status == "online" {
			symbols = append(symbols, item.Symbol)
		}
	}
	return symbols, nil
}

// BitgetFuturesSymbols fetches all active FUTURES pairs from Bitget
func (s *SymbolDiscovery) BitgetFuturesSymbols() ([]string, error) {
	resp, err := s.client.Get("https://api.bitget.com/api/v2/mix/market/tickers?productType=USDT-FUTURES")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch Bitget futures symbols: %v", err)
	}
	defer resp.Body.Close()

	var result struct {
		Code string `json:"code"`
		Data []struct {
			Symbol string `json:"symbol"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode Bitget futures response: %v", err)
	}

	var symbols []string
	for _, item := range result.Data {
		if item.Symbol != "" {
			symbols = append(symbols, item.Symbol)
		}
	}
	return symbols, nil
}

// GateIOSpotSymbols fetches all active SPOT pairs from Gate.io
func (s *SymbolDiscovery) GateIOSpotSymbols() ([]string, error) {
	resp, err := s.client.Get("https://api.gateio.ws/api/v4/spot/currency_pairs")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch Gate.io spot symbols: %v", err)
	}
	defer resp.Body.Close()

	var result []struct {
		ID          string `json:"id"`
		TradeStatus string `json:"trade_status"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode Gate.io spot response: %v", err)
	}

	var symbols []string
	for _, item := range result {
		if item.TradeStatus != "tradable" {
			continue
		}
		// Gate.io uses underscore format: BTC_USDT
		symbols = append(symbols, strings.ReplaceAll(item.ID, "_", "_"))
	}
	return symbols, nil
}

// GateIOFuturesSymbols fetches all active FUTURES pairs from Gate.io
func (s *SymbolDiscovery) GateIOFuturesSymbols() ([]string, error) {
	resp, err := s.client.Get("https://api.gateio.ws/api/v4/futures/usdt/contracts")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch Gate.io futures symbols: %v", err)
	}
	defer resp.Body.Close()

	var result []struct {
		Name        string `json:"name"`
		Status      string `json:"status"`
		InDelisting bool   `json:"in_delisting"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode Gate.io futures response: %v", err)
	}

	var symbols []string
	for _, item := range result {
		if item.Status != "trading" || item.InDelisting {
			continue
		}
		symbols = append(symbols, item.Name)
	}
	return symbols, nil
}

// KuCoinSpotSymbols fetches all active SPOT pairs from KuCoin
func (s *SymbolDiscovery) KuCoinSpotSymbols() ([]string, error) {
	resp, err := s.client.Get("https://api.kucoin.com/api/v1/symbols")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch KuCoin spot symbols: %v", err)
	}
	defer resp.Body.Close()

	var result struct {
		Code string `json:"code"`
		Data []struct {
			Symbol        string `json:"symbol"`
			Name          string `json:"name"`
			Parent        string `json:"parent"` // Legacy field: pode não vir mais
			EnableTrading bool   `json:"enableTrading"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode KuCoin spot response: %v", err)
	}

	var symbols []string
	for _, item := range result.Data {
		// Include apenas pares de spot realmente negociáveis.
		if item.Symbol != "" && item.EnableTrading {
			symbols = append(symbols, item.Symbol)
		}
	}
	return symbols, nil
}

// KuCoinFuturesSymbols fetches all active FUTURES pairs from KuCoin
func (s *SymbolDiscovery) KuCoinFuturesSymbols() ([]string, error) {
	resp, err := s.client.Get("https://api-futures.kucoin.com/api/v1/contracts/active")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch KuCoin futures symbols: %v", err)
	}
	defer resp.Body.Close()

	var result struct {
		Code string `json:"code"`
		Data []struct {
			Symbol string `json:"symbol"`
			Status string `json:"status"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode KuCoin futures response: %v", err)
	}

	var symbols []string
	for _, item := range result.Data {
		if item.Symbol != "" && item.Status == "Open" && IsPerpetualContract(item.Symbol, "KuCoin") {
			symbols = append(symbols, item.Symbol)
		}
	}
	return symbols, nil
}

// MEXCSpotSymbols fetches all active SPOT pairs from MEXC
func (s *SymbolDiscovery) MEXCSpotSymbols() ([]string, error) {
	resp, err := s.client.Get("https://api.mexc.com/api/v3/defaultSymbols")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch MEXC spot symbols: %v", err)
	}
	defer resp.Body.Close()

	var result struct {
		Code int      `json:"code"`
		Data []string `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode MEXC spot response: %v", err)
	}

	var symbols []string
	for _, symbol := range result.Data {
		if symbol != "" {
			symbols = append(symbols, symbol)
		}
	}
	return symbols, nil
}

// MEXCFuturesSymbols: MEXC futures uses broadcast (push.ticker covers all)
// but we can fetch from API alternatively
func (s *SymbolDiscovery) MEXCFuturesSymbols() ([]string, error) {
	resp, err := s.client.Get("https://api.mexc.com/api/v1/contract/detail")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch MEXC futures symbols: %v", err)
	}
	defer resp.Body.Close()

	var result struct {
		Code    int  `json:"code"`
		Success bool `json:"success"`
		Data    []struct {
			Symbol        string `json:"symbol"`
			FutureType    int    `json:"futureType"`
			DisplayNameEn string `json:"displayNameEn"`
			State         int    `json:"state"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode MEXC futures response: %v", err)
	}

	var symbols []string
	for _, item := range result.Data {
		if item.Symbol != "" && item.FutureType == 1 && item.State == 0 && strings.Contains(strings.ToUpper(item.DisplayNameEn), "PERPETUAL") {
			symbols = append(symbols, item.Symbol)
		}
	}
	return symbols, nil
}
