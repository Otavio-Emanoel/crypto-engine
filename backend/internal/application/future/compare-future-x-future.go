package future

import (
	"fmt"
	"math"
	"strings"

	"github.com/Otavio-Emanoel/crypto-engine/integrations"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
)

type FutureFutureOpportunity struct {
	Symbol               string
	BuyExchange          string
	SellExchange         string
	BuyFuturePrice       float64
	SellFuturePrice      float64
	EntryBuyAsk          float64
	EntrySellBid         float64
	ExitBuyBid           float64
	ExitSellAsk          float64
	Spread               float64
	SpreadPercentage     float64
	SpreadExit           float64
	SpreadExitPercentage float64
	BuyFundingRate       float64
	SellFundingRate      float64
	NetFunding           float64
	AnnualizedROI        float64
	IsProfitable         bool
	BuyVolume            float64
	SellVolume           float64
	Volume24hBuy         float64
	Volume24hSell        float64
}

type exchangeFutureData struct {
	ExchangeName string
	BookTickers  map[string]integrations.ExchangeFutureBookTicker
	FundingRates map[string]float64
}

type exchangePrice struct {
	exchangeName string
	bidPrice     float64
	askPrice     float64
	bidQty       float64
	askQty       float64
	fundingRate  float64
	volume       float64
}

type entryExitTopBook struct {
	entryBuyAsk  float64
	entrySellBid float64
	exitBuyBid   float64
	exitSellAsk  float64
}

// isPerpetualUSDT checks if a normalized symbol represents a USDT-settled perpetual contract.
// Returns false for:
//   - Quarterly/delivery contracts (e.g. BTCUSDT240628, ETHUSDT_240927)
//   - Coin-margined contracts (e.g. BTCUSD, XAUUSD)
//   - Symbols that don't end with exactly "USDT"
func isPerpetualUSDT(normalizedSymbol string) bool {
	// Must end with exactly "USDT"
	if !strings.HasSuffix(normalizedSymbol, "USDT") {
		return false
	}

	// The base (before USDT) must not be empty
	usdtIdx := strings.LastIndex(normalizedSymbol, "USDT")
	base := normalizedSymbol[:usdtIdx]
	if len(base) == 0 {
		return false
	}

	// Base must not end with digits (would indicate quarterly like BTCUSDT240628
	// which after normalization would be caught by the suffix check above,
	// but raw symbols like BTC_USDT_240628 normalize to BTCUSDT240628 which
	// doesn't end in USDT and is already filtered)

	return true
}

func buildFutureFutureOpportunity(
	symbol string,
	buy exchangePrice,
	sell exchangePrice,
) *FutureFutureOpportunity {
	topBook, ok := buildFutureFutureTopBook(buy, sell)
	if !ok {
		return nil
	}

	spread, spreadPct, spreadExit, spreadExitPct, ok := calculateEntryExitSpread(topBook)
	if !ok {
		return nil
	}

	spreadPctRounded := pkg.RoundToTwoDecimalPlaces(spreadPct)

	if !isValidNumber(spreadPctRounded) || math.Abs(spreadPctRounded) > MAX_SPREAD_PERCENT {
		return nil
	}

	netFunding := calculateNetFunding(buy.fundingRate, sell.fundingRate)
	annualizedROI := calculateAnnualizedROI(spreadPctRounded, buy.fundingRate, sell.fundingRate)

	// BBO liquidity: actual depth at best price level (0 if unavailable)
	buyLiq := buy.askQty * topBook.entryBuyAsk
	sellLiq := sell.bidQty * topBook.entrySellBid

	opp := FutureFutureOpportunity{
		Symbol:               singleNameNormalization(symbol),
		BuyExchange:          buy.exchangeName,
		SellExchange:         sell.exchangeName,
		BuyFuturePrice:       topBook.entryBuyAsk,
		SellFuturePrice:      topBook.entrySellBid,
		EntryBuyAsk:          topBook.entryBuyAsk,
		EntrySellBid:         topBook.entrySellBid,
		ExitBuyBid:           topBook.exitBuyBid,
		ExitSellAsk:          topBook.exitSellAsk,
		Spread:               pkg.RoundToTwoDecimalPlaces(spread),
		SpreadPercentage:     spreadPctRounded,
		SpreadExit:           pkg.RoundToTwoDecimalPlaces(spreadExit),
		SpreadExitPercentage: pkg.RoundToTwoDecimalPlaces(spreadExitPct),
		BuyFundingRate:       buy.fundingRate,
		SellFundingRate:      sell.fundingRate,
		NetFunding:           netFunding,
		AnnualizedROI:        annualizedROI,
		IsProfitable:         spreadPctRounded > 0,
		BuyVolume:            buyLiq,
		SellVolume:           sellLiq,
		Volume24hBuy:         buy.volume,
		Volume24hSell:        sell.volume,
	}

	return &opp
}

func buildFutureFutureTopBook(buy exchangePrice, sell exchangePrice) (entryExitTopBook, bool) {
	top := entryExitTopBook{
		entryBuyAsk:  buy.askPrice,
		entrySellBid: sell.bidPrice,
		exitBuyBid:   buy.bidPrice,
		exitSellAsk:  sell.askPrice,
	}

	if !isValidNumber(top.entryBuyAsk) || !isValidNumber(top.entrySellBid) || !isValidNumber(top.exitBuyBid) || !isValidNumber(top.exitSellAsk) {
		return entryExitTopBook{}, false
	}

	if top.entryBuyAsk <= 0 || top.entrySellBid <= 0 || top.exitBuyBid <= 0 || top.exitSellAsk <= 0 {
		return entryExitTopBook{}, false
	}

	return top, true
}

func calculateEntryExitSpread(top entryExitTopBook) (spread float64, spreadPct float64, spreadExit float64, spreadExitPct float64, ok bool) {
	spread = top.entrySellBid - top.entryBuyAsk
	spreadPct = (spread / top.entryBuyAsk) * 100

	spreadExit = top.exitBuyBid - top.exitSellAsk
	spreadExitPct = (spreadExit / top.exitBuyBid) * 100

	if !isValidNumber(spread) || !isValidNumber(spreadPct) || !isValidNumber(spreadExit) || !isValidNumber(spreadExitPct) {
		return 0, 0, 0, 0, false
	}

	return spread, spreadPct, spreadExit, spreadExitPct, true
}

// hasDateSuffix checks if a raw symbol contains a date/expiry suffix
// that indicates a quarterly/delivery contract (e.g. _240628, _250328, _QUARTER).
func hasDateSuffix(rawSymbol string) bool {
	rawSymbol = strings.ToUpper(rawSymbol)

	// Common quarterly/delivery indicators
	quarterlyPatterns := []string{"_QUARTER", "QUARTER", "_CW", "_NW"}
	for _, p := range quarterlyPatterns {
		if strings.Contains(rawSymbol, p) {
			return true
		}
	}

	// Check for date patterns after USDT (e.g. BTCUSDT_240628, BTCUSDT240928)
	// Remove separators first
	clean := strings.ReplaceAll(strings.ReplaceAll(rawSymbol, "-", ""), "_", "")
	idx := strings.Index(clean, "USDT")
	if idx > 0 && idx+4 < len(clean) {
		afterUsdt := clean[idx+4:]
		// If there are digits after USDT, it's a quarterly contract
		if len(afterUsdt) > 0 {
			allDigits := true
			for _, c := range afterUsdt {
				if c < '0' || c > '9' {
					allDigits = false
					break
				}
			}
			if allDigits {
				return true
			}
		}
	}

	return false
}

func buildExchangeFutureData(info *integrations.ExchangeFutureInfo, exchangeName string) exchangeFutureData {
	data := exchangeFutureData{
		ExchangeName: exchangeName,
		BookTickers:  make(map[string]integrations.ExchangeFutureBookTicker),
		FundingRates: make(map[string]float64),
	}

	for _, ticker := range info.FutureBookTickerList {
		// FILTRO RÍGIDO: ignorar contratos trimestrais/com data de expiração
		if hasDateSuffix(ticker.Symbol) {
			continue
		}

		normalizedSymbol := normalizeFutureSymbol(ticker.Symbol)

		// FILTRO RÍGIDO: aceitar apenas contratos perpétuos lastreados em USDT
		if !isPerpetualUSDT(normalizedSymbol) {
			continue
		}

		// Ajustar preço pelo multiplicador do contrato.
		// Ex: Binance 1000PEPEUSDT preço = 0.008 -> preço real de 1 PEPE = 0.008/1000 = 0.000008
		_, multiplier := getContractMultiplier(strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(ticker.Symbol, "-", ""), "_", "")))
		if multiplier > 1 {
			ticker.BidPrice = ticker.BidPrice / multiplier
			ticker.AskPrice = ticker.AskPrice / multiplier
			// Ajustar quantidade pelo multiplicador (1 contrato = multiplier unidades)
			ticker.BidQty = ticker.BidQty * multiplier
		}

		data.BookTickers[normalizedSymbol] = ticker
	}

	for _, contract := range info.FutureContracts {
		// Mesmo filtro para funding rates
		if hasDateSuffix(contract.Symbol) {
			continue
		}
		normalizedSymbol := normalizeFutureSymbol(contract.Symbol)
		if !isPerpetualUSDT(normalizedSymbol) {
			continue
		}
		data.FundingRates[normalizedSymbol] = contract.LastFundingRate
	}

	return data
}

// contractSizePrefixes maps known contract size multipliers.
// Binance uses 1000PEPEUSDT (1 contract = 1000 PEPE), while other exchanges use PEPEUSDT.
// Comparing prices directly would result in ~99,900% false positive spreads.
var contractSizePrefixes = []struct {
	Prefix     string
	Multiplier float64
}{
	{"1000000", 1000000},
	{"100000", 100000},
	{"10000", 10000},
	{"1000", 1000},
	{"100", 100},
	{"10", 10},
}

// getContractMultiplier extracts the numeric multiplier prefix from a symbol.
// Returns (baseSymbol, multiplier). E.g. "1000PEPEUSDT" -> ("PEPEUSDT", 1000)
func getContractMultiplier(symbol string) (string, float64) {
	for _, p := range contractSizePrefixes {
		if strings.HasPrefix(symbol, p.Prefix) {
			return symbol[len(p.Prefix):], p.Multiplier
		}
	}
	return symbol, 1
}

func normalizeFutureSymbol(symbol string) string {
	symbol = strings.ToUpper(symbol)
	symbol = strings.ReplaceAll(symbol, "-", "")
	symbol = strings.ReplaceAll(symbol, "_", "")

	// Remover sufixos de contratos perpétuos comuns
	suffixes := []string{"_PERP", "PERP", "_SWAP", "SWAP"}
	for _, suffix := range suffixes {
		symbol = strings.TrimSuffix(symbol, suffix)
	}

	// Remover prefixo de tamanho de contrato para normalizar
	// "1000PEPEUSDT" -> "PEPEUSDT"
	base, _ := getContractMultiplier(symbol)
	return base
}

func CompareFutureXFuture(allExchangeData map[string]*integrations.ExchangeFutureInfo) ([]FutureFutureOpportunity, error) {
	var opportunities []FutureFutureOpportunity

	// Construir dados indexados por exchange
	exchangeDataList := make([]exchangeFutureData, 0, len(allExchangeData))
	for exchangeName, info := range allExchangeData {
		if info == nil {
			continue
		}
		exchangeDataList = append(exchangeDataList, buildExchangeFutureData(info, exchangeName))
	}

	if len(exchangeDataList) < 1 {
		return opportunities, nil
	}

	// Coletar todos os símbolos únicos
	allSymbols := make(map[string]bool)
	for _, data := range exchangeDataList {
		for symbol := range data.BookTickers {
			allSymbols[symbol] = true
		}
	}

	// Para cada símbolo, comparar entre todas as exchanges
	for symbol := range allSymbols {
		symbolOpps := compareSymbolAcrossExchanges(symbol, exchangeDataList)
		opportunities = append(opportunities, symbolOpps...)
	}

	// DEDUPLICAÇÃO: manter apenas o melhor spread para cada combinação
	// uniqueKey = "FUTFUT" + ticker + buyExchange + sellExchange
	// Se duas oportunidades têm a mesma chave, mantém a com maior spread.
	bestOpps := make(map[string]FutureFutureOpportunity)
	for _, opp := range opportunities {
		key := fmt.Sprintf("FUTFUT_%s_%s_%s", opp.Symbol, opp.BuyExchange, opp.SellExchange)
		existing, exists := bestOpps[key]
		if !exists || opp.SpreadPercentage > existing.SpreadPercentage {
			bestOpps[key] = opp
		}
	}

	deduplicated := make([]FutureFutureOpportunity, 0, len(bestOpps))
	for _, opp := range bestOpps {
		deduplicated = append(deduplicated, opp)
	}

	return deduplicated, nil
}

// MIN_VOLUME_24H_USD is the minimum 24h volume in USD-equivalent
// to consider a trading pair as "alive" (not a zombie coin).
// BidQty * BidPrice gives an approximation of available liquidity.
const MIN_VOLUME_24H_USD = 0

// MAX_SPREAD_PERCENT caps the maximum spread percentage to filter out
// obvious false positives caused by data issues (stale prices, contract size mismatches).
const MAX_SPREAD_PERCENT = 10000.0

func compareSymbolAcrossExchanges(symbol string, exchangeDataList []exchangeFutureData) []FutureFutureOpportunity {
	var opportunities []FutureFutureOpportunity

	// Encontrar quais exchanges têm este símbolo
	var availableExchanges []exchangePrice

	for _, data := range exchangeDataList {
		ticker, exists := data.BookTickers[symbol]
		if !exists {
			continue
		}

		if ticker.BidPrice <= 0 || ticker.AskPrice <= 0 {
			continue
		}

		// Filtro de Liquidez: ignorar moedas com pouca liquidez (moedas zumbis)
		// BidQty * midPrice é uma aproximação do volume disponível
		midPrice := (ticker.BidPrice + ticker.AskPrice) / 2
		approxVolume := ticker.BidQty * midPrice
		if approxVolume < MIN_VOLUME_24H_USD {
			continue
		}

		fundingRate := data.FundingRates[symbol]

		vol := ticker.Volume
		if vol <= 0 {
			vol = ticker.BidQty * midPrice
		}

		availableExchanges = append(availableExchanges, exchangePrice{
			exchangeName: data.ExchangeName,
			bidPrice:     ticker.BidPrice,
			askPrice:     ticker.AskPrice,
			bidQty:       ticker.BidQty,
			askQty:       ticker.AskQty,
			fundingRate:  fundingRate,
			volume:       vol,
		})
	}

	if len(availableExchanges) < 2 {
		return opportunities
	}

	// Comparar cada par de exchanges
	for i := 0; i < len(availableExchanges); i++ {
		for j := i + 1; j < len(availableExchanges); j++ {
			exA := availableExchanges[i]
			exB := availableExchanges[j]

			if opp := buildFutureFutureOpportunity(symbol, exA, exB); opp != nil {
				opportunities = append(opportunities, *opp)
			}

			if opp := buildFutureFutureOpportunity(symbol, exB, exA); opp != nil {
				opportunities = append(opportunities, *opp)
			}
		}
	}

	return opportunities
}

// calculateNetFunding calcula o funding líquido da operação FF.
// Ao vender em uma exchange e comprar em outra, você recebe o FR da sell exchange
// e paga o FR da buy exchange. Net = sellFR - buyFR.
// Positivo = lucro líquido de funding; Negativo = custo.
func calculateNetFunding(buyFundingRate float64, sellFundingRate float64) float64 {
	return (sellFundingRate - buyFundingRate) * 100
}

// calculateAnnualizedROI calcula o ROI anualizado baseado no spread + funding diferencial.
// Funding rate é cobrado a cada 8h (3x/dia), 365 dias/ano.
// ROI = spreadPercentage + (netFundingRate * 3 * 365)
func calculateAnnualizedROI(spreadPercentage float64, buyFundingRate float64, sellFundingRate float64) float64 {
	netFundingRate := sellFundingRate - buyFundingRate
	annualFunding := netFundingRate * 3 * 365 * 100 // converter para percentual
	roi := spreadPercentage + annualFunding
	return pkg.RoundToTwoDecimalPlaces(roi)
}

// calculateSpotFutureAnnualizedROI calcula o ROI anualizado para Spot x Future.
// Para BUY_SPOT_SELL_FUTURE: recebe FR quando positivo.
// ROI = spreadPercentage + (fundingRate * 3 * 365 * 100)
func calculateSpotFutureAnnualizedROI(spreadPercentage float64, fundingRate float64, strategy string) float64 {
	var fundingContribution float64
	if strategy == BUY_SPOT_SELL_FUTURE {
		fundingContribution = fundingRate * 3 * 365 * 100
	} else {
		fundingContribution = -fundingRate * 3 * 365 * 100
	}
	roi := spreadPercentage + fundingContribution
	return pkg.RoundToTwoDecimalPlaces(roi)
}

func isFutureFutureProfitable(spreadPercentage float64, buyFundingRate float64, sellFundingRate float64) bool {
	const minSpreadThreshold = 0.10
	const maxAbsFunding = 0.1

	absoluteSpread := math.Abs(spreadPercentage)
	if absoluteSpread < minSpreadThreshold {
		return false
	}

	// Verificar que as funding rates não anulam o spread
	netFunding := math.Abs(buyFundingRate) + math.Abs(sellFundingRate)
	if netFunding > absoluteSpread*0.5 {
		return false
	}

	return true
}

func formatFutureFutureSymbol(symbol string) string {
	return fmt.Sprintf("%s", singleNameNormalization(symbol))
}
