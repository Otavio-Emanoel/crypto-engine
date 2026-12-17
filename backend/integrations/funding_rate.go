package integrations

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
)

// FundingRateInfo contém os dados normalizados de funding rate de um contrato perpétuo.
type FundingRateInfo struct {
	Symbol         string  `json:"symbol" bson:"symbol"`
	FundingRate    float64 `json:"fundingRate" bson:"fundingRate"`
	MaxFundingRate float64 `json:"maxFundingRate" bson:"maxFundingRate"`
	MinFundingRate float64 `json:"minFundingRate" bson:"minFundingRate"`
	CollectCycle   int     `json:"collectCycle" bson:"collectCycle"`     // duração do ciclo em horas
	NextSettleTime int64   `json:"nextSettleTime" bson:"nextSettleTime"` // timestamp ms do próximo settlement
	Timestamp      int64   `json:"timestamp" bson:"timestamp"`          // timestamp ms da coleta
}

// ────────────────────────────────────────────────────────────────
// MEXC — usa endpoint individual /contract/funding_rate/{symbol}
// mas primeiro obtém a lista de símbolos pelo ticker bulk.
// ────────────────────────────────────────────────────────────────

type mexcFundingRateBulkResponse struct {
	Success bool `json:"success"`
	Code    int  `json:"code"`
	Data    []struct {
		Symbol         string  `json:"symbol"`
		FundingRate    float64 `json:"fundingRate"`
		MaxFundingRate float64 `json:"maxFundingRate"`
		MinFundingRate float64 `json:"minFundingRate"`
		CollectCycle   int     `json:"collectCycle"`
		NextSettleTime int64   `json:"nextSettleTime"`
		Timestamp      int64   `json:"timestamp"`
	} `json:"data"`
}

func GetMexcFundingRates() ([]FundingRateInfo, error) {
	// A MEXC permite buscar todos os funding rates em bulk omitindo o symbol.
	// Isso evita totalmente problemas de Rate Limit (HTTP 429) e falhas concorrentes.
	url := "https://contract.mexc.com/api/v1/contract/funding_rate"
	var frResp mexcFundingRateBulkResponse
	if err := doGet(url, nil, &frResp); err != nil {
		return nil, fmt.Errorf("mexc bulk funding rate: %w", err)
	}
	if !frResp.Success || frResp.Code != 0 {
		return nil, fmt.Errorf("mexc bulk funding rate API error: code %d", frResp.Code)
	}

	var results []FundingRateInfo

	for _, data := range frResp.Data {
		if !verifyKeyHaveQuoteSufix(data.Symbol) {
			continue
		}
		if !IsPerpetualSymbol(data.Symbol) {
			continue
		}

		normalized := strings.ReplaceAll(data.Symbol, "_", "")
		results = append(results, FundingRateInfo{
			Symbol:         normalized,
			FundingRate:    data.FundingRate,
			MaxFundingRate: data.MaxFundingRate,
			MinFundingRate: data.MinFundingRate,
			CollectCycle:   data.CollectCycle,
			NextSettleTime: data.NextSettleTime,
			Timestamp:      data.Timestamp,
		})
	}

	return results, nil
}

// ────────────────────────────────────────────────────────────────
// Gate.io — usa /futures/usdt/contracts que retorna todos os dados
// ────────────────────────────────────────────────────────────────

func GetGateIOFundingRates() ([]FundingRateInfo, error) {
	url := "https://api.gateio.ws/api/v4/futures/usdt/contracts"
	var contracts []GateIOFutureContractsResponse
	if err := doGet(url, nil, &contracts); err != nil {
		return nil, fmt.Errorf("gateio contracts: %w", err)
	}

	now := time.Now().UnixMilli()
	var results []FundingRateInfo

	for _, c := range contracts {
		// Filtrar apenas perpétuos
		if c.Type != "" && c.Type != "direct" {
			continue
		}
		if !IsPerpetualSymbol(c.Name) {
			continue
		}
		symbol := strings.ReplaceAll(c.Name, "_", "")
		if !verifyKeyHaveQuoteSufix(symbol) {
			continue
		}

		cycleHours := c.FundingInterval / 3600
		if cycleHours <= 0 {
			cycleHours = 8
		}

		results = append(results, FundingRateInfo{
			Symbol:         symbol,
			FundingRate:    pkg.ParseFloat64(c.FundingRate),
			MaxFundingRate: pkg.ParseFloat64(c.FundingRateIndicative), // indicative rate como referência
			MinFundingRate: 0,
			CollectCycle:   cycleHours,
			NextSettleTime: c.FundingNextApply * 1000, // converte de segundos para ms
			Timestamp:      now,
		})
	}

	return results, nil
}

// ────────────────────────────────────────────────────────────────
// Bitget — usa endpoint individual current-fund-rate por símbolo
// ────────────────────────────────────────────────────────────────

type bitgetFundingRateData struct {
	Symbol              string `json:"symbol"`
	FundingRate         string `json:"fundingRate"`
	FundingRateInterval string `json:"fundingRateInterval"`
	NextUpdate          string `json:"nextUpdate"`
	MinFundingRate      string `json:"minFundingRate"`
	MaxFundingRate      string `json:"maxFundingRate"`
}

type bitgetFundingRateResponse struct {
	Code string                  `json:"code"`
	Msg  string                  `json:"msg"`
	Data []bitgetFundingRateData `json:"data"`
}

func GetBitgetFundingRates() ([]FundingRateInfo, error) {
	// 1. Obter lista de símbolos via tickers
	tickerURL := "https://api.bitget.com/api/v2/mix/market/tickers?productType=USDT-FUTURES"
	var tickerResp BitgetFutureMarketResponse
	if err := doGet(tickerURL, nil, &tickerResp); err != nil {
		return nil, fmt.Errorf("bitget tickers: %w", err)
	}
	if tickerResp.Code != "00000" {
		return nil, fmt.Errorf("bitget tickers error: %s", tickerResp.Msg)
	}

	// 2. Extrair símbolos perpétuos
	var symbols []string
	for _, item := range tickerResp.Data {
		sym := normalizeBitgetMarketSymbol(item.Symbol)
		if !verifyKeyHaveQuoteSufix(sym) {
			continue
		}
		symbols = append(symbols, item.Symbol) // usar o símbolo original para a API
	}

	// 3. Buscar funding rate individual em paralelo (max 10 concorrentes)
	sem := make(chan struct{}, 10)
	var mu sync.Mutex
	var results []FundingRateInfo
	var wg sync.WaitGroup
	now := time.Now().UnixMilli()

	for _, sym := range symbols {
		wg.Add(1)
		go func(symbol string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			frURL := fmt.Sprintf(
				"https://api.bitget.com/api/v2/mix/market/current-fund-rate?symbol=%s&productType=USDT-FUTURES",
				symbol,
			)
			var frResp bitgetFundingRateResponse
			if err := doGet(frURL, nil, &frResp); err != nil {
				return
			}
			if frResp.Code != "00000" || len(frResp.Data) == 0 {
				return
			}

			d := frResp.Data[0]
			normalized := normalizeBitgetMarketSymbol(d.Symbol)
			cycleHours := int(pkg.ParseFloat64(d.FundingRateInterval))
			if cycleHours <= 0 {
				cycleHours = 8
			}

			info := FundingRateInfo{
				Symbol:         normalized,
				FundingRate:    pkg.ParseFloat64(d.FundingRate),
				MaxFundingRate: pkg.ParseFloat64(d.MaxFundingRate),
				MinFundingRate: pkg.ParseFloat64(d.MinFundingRate),
				CollectCycle:   cycleHours,
				NextSettleTime: int64(pkg.ParseFloat64(d.NextUpdate)),
				Timestamp:      now,
			}

			mu.Lock()
			results = append(results, info)
			mu.Unlock()
		}(sym)
	}

	wg.Wait()
	return results, nil
}

// ────────────────────────────────────────────────────────────────
// BingX — usa /quote/premiumIndex que retorna todos os dados
// ────────────────────────────────────────────────────────────────

type bingxPremiumIndexItem struct {
	Symbol               string `json:"symbol"`
	MarkPrice            string `json:"markPrice"`
	IndexPrice           string `json:"indexPrice"`
	LastFundingRate      string `json:"lastFundingRate"`
	NextFundingTime      int64  `json:"nextFundingTime"`
	FundingIntervalHours int    `json:"fundingIntervalHours"`
	MinFundingRate       string `json:"minFundingRate"`
	MaxFundingRate       string `json:"maxFundingRate"`
}

type bingxPremiumIndexResponse struct {
	Code int                     `json:"code"`
	Msg  string                  `json:"msg"`
	Data []bingxPremiumIndexItem `json:"data"`
}

func GetBingXFundingRates() ([]FundingRateInfo, error) {
	url := "https://open-api.bingx.com/openApi/swap/v2/quote/premiumIndex"
	var resp bingxPremiumIndexResponse
	if err := doGet(url, nil, &resp); err != nil {
		return nil, fmt.Errorf("bingx premiumIndex: %w", err)
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("bingx API error: %s", resp.Msg)
	}

	now := time.Now().UnixMilli()
	var results []FundingRateInfo

	for _, item := range resp.Data {
		if !verifyKeyHaveQuoteSufix(item.Symbol) {
			continue
		}
		if !IsPerpetualSymbol(item.Symbol) {
			continue
		}

		symbol := strings.ReplaceAll(item.Symbol, "-", "")

		cycleHours := item.FundingIntervalHours
		if cycleHours <= 0 {
			cycleHours = 8
		}

		results = append(results, FundingRateInfo{
			Symbol:         symbol,
			FundingRate:    pkg.ParseFloat64(item.LastFundingRate),
			MaxFundingRate: pkg.ParseFloat64(item.MaxFundingRate),
			MinFundingRate: pkg.ParseFloat64(item.MinFundingRate),
			CollectCycle:   cycleHours,
			NextSettleTime: item.NextFundingTime,
			Timestamp:      now,
		})
	}

	return results, nil
}

// ────────────────────────────────────────────────────────────────
// KuCoin — usa /contracts/active que já inclui funding info,
// e complement com /funding-rate/{symbol}/current quando possível.
// ────────────────────────────────────────────────────────────────

type kucoinContractFundingData struct {
	Symbol              string      `json:"symbol"`
	BaseCurrency        string      `json:"baseCurrency"`
	FundingFeeRate      interface{} `json:"fundingFeeRate"`
	NextFundingRateTime interface{} `json:"nextFundingRateTime"`
	FundingRateSymbol   string      `json:"fundingRateSymbol"`
	Granularity         interface{} `json:"granularity"` // ms
	MaxFundingRate      interface{} `json:"maxFundingRate"`
}

type kucoinContractFundingResponse struct {
	Code string                      `json:"code"`
	Data []kucoinContractFundingData `json:"data"`
}

type kucoinFundingRateCurrentData struct {
	Symbol          string      `json:"symbol"`
	Granularity     interface{} `json:"granularity"`
	TimePoint       interface{} `json:"timePoint"`
	Value           interface{} `json:"value"`
	FundingRateCap  interface{} `json:"fundingRateCap"`
	FundingRateFloor interface{} `json:"fundingRateFloor"`
	FundingTime     interface{} `json:"fundingTime"`
}

type kucoinFundingRateCurrentResponse struct {
	Code string                       `json:"code"`
	Data kucoinFundingRateCurrentData `json:"data"`
}

func GetKuCoinFundingRates() ([]FundingRateInfo, error) {
	// 1. Obter todos os contratos ativos
	contractsURL := "https://api-futures.kucoin.com/api/v1/contracts/active"
	var contractsResp kucoinContractFundingResponse
	if err := doGet(contractsURL, nil, &contractsResp); err != nil {
		return nil, fmt.Errorf("kucoin contracts: %w", err)
	}
	if contractsResp.Code != "200000" {
		return nil, fmt.Errorf("kucoin contracts error: code %s", contractsResp.Code)
	}

	// 2. Filtrar USDTM e buscar funding rate individual
	sem := make(chan struct{}, 5)
	var mu sync.Mutex
	var results []FundingRateInfo
	var wg sync.WaitGroup
	now := time.Now().UnixMilli()

	for _, contract := range contractsResp.Data {
		if !strings.HasSuffix(contract.Symbol, "USDTM") {
			continue
		}

		wg.Add(1)
		go func(c kucoinContractFundingData) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			// Tentar buscar dados detalhados via endpoint individual
			frURL := fmt.Sprintf("https://api-futures.kucoin.com/api/v1/funding-rate/%s/current", c.Symbol)
			var frResp kucoinFundingRateCurrentResponse
			if err := doGet(frURL, nil, &frResp); err != nil || frResp.Code != "200000" {
				// Fallback: usar dados do contrato
				base := c.BaseCurrency
				if base == "XBT" {
					base = "BTC"
				}
				symbol := base + "USDT"

				granMs := parseKuCoinNumeric(c.Granularity)
				cycleHours := int(granMs / 3600000)
				if cycleHours <= 0 {
					cycleHours = 8
				}

				info := FundingRateInfo{
					Symbol:         symbol,
					FundingRate:    parseKuCoinNumeric(c.FundingFeeRate),
					MaxFundingRate: parseKuCoinNumeric(c.MaxFundingRate),
					MinFundingRate: 0,
					CollectCycle:   cycleHours,
					NextSettleTime: int64(parseKuCoinNumeric(c.NextFundingRateTime)),
					Timestamp:      now,
				}

				mu.Lock()
				results = append(results, info)
				mu.Unlock()
				return
			}

			// Dados do endpoint individual
			base := c.BaseCurrency
			if base == "XBT" {
				base = "BTC"
			}
			symbol := base + "USDT"

			granMs := parseKuCoinNumeric(frResp.Data.Granularity)
			cycleHours := int(granMs / 3600000)
			if cycleHours <= 0 {
				cycleHours = 8
			}

			info := FundingRateInfo{
				Symbol:         symbol,
				FundingRate:    parseKuCoinNumeric(frResp.Data.Value),
				MaxFundingRate: parseKuCoinNumeric(frResp.Data.FundingRateCap),
				MinFundingRate: parseKuCoinNumeric(frResp.Data.FundingRateFloor),
				CollectCycle:   cycleHours,
				NextSettleTime: int64(parseKuCoinNumeric(frResp.Data.FundingTime)),
				Timestamp:      now,
			}

			mu.Lock()
			results = append(results, info)
			mu.Unlock()
		}(contract)
	}

	wg.Wait()
	return results, nil
}

// ────────────────────────────────────────────────────────────────
// Aggregator — busca funding rates de TODAS as exchanges em paralelo
// ────────────────────────────────────────────────────────────────

type fundingRateFetcher struct {
	Name    string
	GetFunc func() ([]FundingRateInfo, error)
}

// FetchAllFundingRates busca funding rates de todas as exchanges em paralelo.
// Cada exchange tem um timeout de 45s para não bloquear o ciclo de 60s.
// Retorna um mapa exchange → []FundingRateInfo.
func FetchAllFundingRates() map[string][]FundingRateInfo {
	fetchers := []fundingRateFetcher{
		{"MEXC", GetMexcFundingRates},
		{"Gate.io", GetGateIOFundingRates},
		{"Bitget", GetBitgetFundingRates},
		{"BingX", GetBingXFundingRates},
		{"KuCoin", GetKuCoinFundingRates},
	}

	result := make(map[string][]FundingRateInfo)
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, f := range fetchers {
		wg.Add(1)
		go func(fetcher fundingRateFetcher) {
			defer wg.Done()

			// Canal para receber resultado com timeout
			type fetchResult struct {
				rates []FundingRateInfo
				err   error
			}
			ch := make(chan fetchResult, 1)

			go func() {
				rates, err := fetcher.GetFunc()
				ch <- fetchResult{rates, err}
			}()

			// Timeout de 45s por exchange
			select {
			case res := <-ch:
				if res.err != nil {
					pkg.LogE("[FundingRate] Erro ao buscar %s: %v", fetcher.Name, res.err)
					return
				}
				if len(res.rates) == 0 {
					return
				}
				pkg.LogV("[FundingRate] %s: %d símbolos coletados", fetcher.Name, len(res.rates))
				mu.Lock()
				result[fetcher.Name] = res.rates
				mu.Unlock()

			case <-time.After(45 * time.Second):
				pkg.LogE("[FundingRate] Timeout (45s) ao buscar %s", fetcher.Name)
			}
		}(f)
	}

	wg.Wait()
	return result
}
