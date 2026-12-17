package future

import (
	"fmt"
	"math"
	"strings"

	"github.com/Otavio-Emanoel/crypto-engine/integrations"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
)

type ArbitrageOpportunity struct {
	Symbol               string  `json:"symbol"`
	SpotPrice            float64 `json:"spotPrice"`
	FuturePrice          float64 `json:"futurePrice"`
	EntrySpotAsk         float64 `json:"entrySpotAsk"`
	EntryFutureBid       float64 `json:"entryFutureBid"`
	ExitSpotBid          float64 `json:"exitSpotBid"`
	ExitFutureAsk        float64 `json:"exitFutureAsk"`
	Spread               float64 `json:"spread"`
	SpreadPercentage     float64 `json:"spreadPercentage"`
	SpreadExit           float64 `json:"spreadExit"`
	SpreadExitPercentage float64 `json:"spreadExitPercentage"`
	Strategy             string  `json:"strategy"`
	FundingRate          float64 `json:"fundingRate"`
	AnnualizedROI        float64 `json:"annualizedROI"`
	IsProfitable         bool    `json:"isProfitable"`
	Volume               float64 `json:"volume"`
	VolumeBestBuy        float64 `json:"volume_best_buy"`
	VolumeBestSell       float64 `json:"volume_best_sell"`
	Volume24hBuy         float64 `json:"volume_24h_buy"`
	Volume24hSell        float64 `json:"volume_24h_sell"`
}

type FuturePairData struct {
	Symbol   string  `json:"symbol"`
	BidPrice float64 `json:"bidPrice"`
	AskPrice float64 `json:"askPrice"`
	MidPrice float64 `json:"midPrice"`
	Volume   float64 `json:"volume"`
	BidQty   float64 `json:"bidQty"`
	AskQty   float64 `json:"askQty"`
}

type spotFutureTopBook struct {
	entrySpotAsk   float64
	entryFutureBid float64
	exitSpotBid    float64
	exitFutureAsk  float64
}

const (
	NO_OPPORTUNITY       = "NO_OPPORTUNITY"
	SELL_SPOT_BUY_FUTURE = "SELL_SPOT_BUY_FUTURE"
	BUY_SPOT_SELL_FUTURE = "BUY_SPOT_SELL_FUTURE"
	SPREAD_THRESHOLD     = 0
	VOLUME_THRESHOLD     = 0
	// MAX_SPREAD_SPOT_FUTURE caps the maximum spread percentage to filter out
	// false positives from contract size mismatches (e.g. 1000PEPE vs PEPE)
	MAX_SPREAD_SPOT_FUTURE = 10000.0
	// MIN_SPOT_VOLUME_USD is the minimum 24h spot volume in USD to filter zombie coins
	MIN_SPOT_VOLUME_USD = 0
)

func isValidNumber(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
func safeDivide(numerator, denominator float64) float64 {
	if !isValidNumber(numerator) || !isValidNumber(denominator) || denominator == 0 {
		return 0
	}
	result := numerator / denominator
	if !isValidNumber(result) {
		return 0
	}
	return result
}

func isValidSpreadValue(spreadPercentage float64) bool {
	return isValidNumber(spreadPercentage) && math.Abs(spreadPercentage) < MAX_SPREAD_SPOT_FUTURE
}

func isEntryProfitable(spreadPercentage float64) bool {
	return spreadPercentage > 0
}

func identifyEquivalentPairsInFuture(spotSymbol string) (string, string, error) {
	supportedQuotes := []string{"USDC", "USDT", "BRL", "BTC", "ETH"}

	// Normaliza: remove hífens/underscores/barras e converte para uppercase
	normalized := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(spotSymbol, "-", ""), "_", ""), "/", ""))

	var base, quote string

	for _, q := range supportedQuotes {
		if strings.HasSuffix(normalized, q) {
			quote = q
			base = strings.TrimSuffix(normalized, q)
			break
		}
	}

	if quote == "" {
		return "", "", fmt.Errorf("quote não suportado ou símbolo inválido: %s", spotSymbol)
	}

	if len(normalized) < 4 {
		return "", "", fmt.Errorf("símbolo muito curto: %s", spotSymbol)
	}

	if base == "" {
		return "", "", fmt.Errorf("base vazia para símbolo: %s", spotSymbol)
	}

	futureBaseSymbol := base + "USDT"

	switch quote {
	case "USDT":
		// Caso especial: se o par já for contra USDT, o divisor é 1.
		// Retornamos um símbolo especial que será tratado na lógica de cálculo.
		return futureBaseSymbol, "IDENTITY", nil
	case "USDC":
		return futureBaseSymbol, "USDCUSDT", nil
	case "BTC":
		return futureBaseSymbol, "BTCUSDT", nil
	case "ETH":
		return futureBaseSymbol, "ETHUSDT", nil
	case "BRL":
		return futureBaseSymbol, "BRLUSDT", nil
	default:
		return "", "", fmt.Errorf("lógica para quote '%s' não implementada", quote)
	}
}

func findFuturePrice(symbol string, futureBookTickerList []integrations.ExchangeFutureBookTicker) (FuturePairData, error) {
	for _, ticker := range futureBookTickerList {
		if ticker.Symbol == symbol {
			vol := ticker.Volume
			if vol <= 0 {
				vol = ticker.BidQty * ((ticker.BidPrice + ticker.AskPrice) / 2)
			}
			return FuturePairData{
				Symbol:   ticker.Symbol,
				BidPrice: ticker.BidPrice,
				AskPrice: ticker.AskPrice,
				MidPrice: (ticker.BidPrice + ticker.AskPrice) / 2,
				Volume:   vol,
				BidQty:   ticker.BidQty,
				AskQty:   ticker.AskQty,
			}, nil
		}
	}
	return FuturePairData{}, fmt.Errorf("preço futuro não encontrado para %s", symbol)
}

func findFundingRate(symbol string, futureContracts []integrations.ExchangeFutureContracts) (float64, error) {
	for _, contract := range futureContracts {
		if contract.Symbol == symbol {
			return contract.LastFundingRate, nil
		}
	}
	return 0, fmt.Errorf("funding rate não encontrado para %s", symbol)
}

func calculateSyntheticFuturePrices(baseData, quoteData FuturePairData) (syntheticBid, syntheticAsk float64) {
	// Usar divisão segura para evitar NaN/Infinity
	syntheticBid = safeDivide(baseData.BidPrice, quoteData.AskPrice)
	syntheticAsk = safeDivide(baseData.AskPrice, quoteData.BidPrice)
	return syntheticBid, syntheticAsk
}

func isProfitable(spreadPercentage float64, fundingRate float64) bool {
	const minSpreadThreshold = SPREAD_THRESHOLD
	const maxFundingRate = 1

	absoluteSpread := pkg.RoundToTwoDecimalPlaces(math.Abs(spreadPercentage))
	absoluteFundingRate := math.Abs(fundingRate)

	return absoluteSpread > minSpreadThreshold && absoluteFundingRate < maxFundingRate
}

func singleNameNormalization(symbol string) string {
	currencies := []string{"USDT", "USD", "EUR", "USDC", "BTC", "ETH", "LTC", "BRL"}

	symbol = strings.ToUpper(symbol)

	// Se já está no formato correto (contém "/"), apenas limpa hífens e retorna
	if strings.Contains(symbol, "/") {
		symbol = strings.ReplaceAll(symbol, "-/", "/")
		symbol = strings.ReplaceAll(symbol, "-", "")
		// Remove barras duplicadas se houver
		symbol = strings.ReplaceAll(symbol, "//", "/")
		return symbol
	}

	// Remove hífens antes de processar (evita símbolos como "COAI-/USDT")
	symbol = strings.ReplaceAll(symbol, "-/", "/")
	symbol = strings.ReplaceAll(symbol, "-", "")

	for _, currency := range currencies {
		if strings.HasSuffix(symbol, currency) {
			base := symbol[:len(symbol)-len(currency)]
			// Remove qualquer barra que possa ter ficado na base
			base = strings.TrimSuffix(base, "/")
			base = strings.TrimPrefix(base, "/")
			return fmt.Sprintf("%s/%s", base, currency)
		}
	}

	return symbol
}

func CompareSpotXFuture(exchangeFutureInfo *integrations.ExchangeFutureInfo) ([]ArbitrageOpportunity, error) {
	var opportunities []ArbitrageOpportunity

	for _, spotData := range exchangeFutureInfo.SpotPrices {
		symbolOpportunities := processSpotSymbol(spotData, exchangeFutureInfo)
		opportunities = append(opportunities, symbolOpportunities...)
	}

	// Deduplicação: quando múltiplos pares spot (ENSOUSDT, ENSOUSDC, ENSOBTC)
	// mapeiam para o mesmo contrato futuro (ENSOUSDT), manter apenas
	// a oportunidade com maior volume para cada base+strategy.
	deduped := deduplicateSpotFutureOpportunities(opportunities)
	return deduped, nil
}

// deduplicateSpotFutureOpportunities mantém apenas a melhor oportunidade
// (maior volume) para cada combinação de base normalizada + strategy.
// Isso evita que ENSOUSDT e ENSOUSDC apareçam como oportunidades separadas.
func deduplicateSpotFutureOpportunities(opps []ArbitrageOpportunity) []ArbitrageOpportunity {
	best := make(map[string]ArbitrageOpportunity)
	for _, opp := range opps {
		// Extrair a base do símbolo normalizado (ex: "ENSO/USDT" -> "ENSO")
		base := opp.Symbol
		if idx := strings.Index(opp.Symbol, "/"); idx > 0 {
			base = opp.Symbol[:idx]
		}
		key := base + "_" + opp.Strategy
		existing, exists := best[key]
		if !exists || opp.Volume > existing.Volume {
			best[key] = opp
		}
	}

	result := make([]ArbitrageOpportunity, 0, len(best))
	for _, opp := range best {
		result = append(result, opp)
	}
	return result
}

func processSpotSymbol(spotData integrations.ExchangeSpotPrice, exchangeFutureInfo *integrations.ExchangeFutureInfo) []ArbitrageOpportunity {
	// Filtro de moeda zumbi: ignorar pares com volume muito baixo
	if spotData.Volume < MIN_SPOT_VOLUME_USD {
		return nil
	}

	baseSymbol, quoteSymbol, err := identifyEquivalentPairsInFuture(spotData.Symbol)
	if err != nil {
		return nil
	}

	futurePrices, err := calculateFuturePrices(baseSymbol, quoteSymbol, exchangeFutureInfo.FutureBookTickerList)
	if err != nil {
		pkg.LogV("Failed to calculate future prices for %s: %v", spotData.Symbol, err)
		return nil
	}

	if !areValidPrices(futurePrices) {
		pkg.LogV("Invalid synthetic prices for %s: Bid=%.8f, Ask=%.8f", spotData.Symbol, futurePrices.BidPrice, futurePrices.AskPrice)
		return nil
	}

	logPriceCalculation(spotData.Symbol, baseSymbol, quoteSymbol, futurePrices)
	fundingRate := getFundingRate(baseSymbol, exchangeFutureInfo.FutureContracts)

	return evaluateArbitrageOpportunities(spotData, futurePrices, fundingRate)
}

func calculateFuturePrices(baseSymbol, quoteSymbol string, futureBookTickerList []integrations.ExchangeFutureBookTicker) (FuturePairData, error) {
	baseData, err := findFuturePrice(baseSymbol, futureBookTickerList)
	if err != nil {
		return FuturePairData{}, fmt.Errorf("base price not found for %s: %v", baseSymbol, err)
	}

	if quoteSymbol == "IDENTITY" {
		return FuturePairData{
			Symbol:   baseSymbol,
			BidPrice: baseData.BidPrice,
			AskPrice: baseData.AskPrice,
			MidPrice: baseData.MidPrice,
			Volume:   baseData.Volume,
			BidQty:   baseData.BidQty,
			AskQty:   baseData.AskQty,
		}, nil
	}

	quoteData, err := findFuturePrice(quoteSymbol, futureBookTickerList)
	if err != nil {
		return FuturePairData{}, fmt.Errorf("quote price not found for %s: %v", quoteSymbol, err)
	}

	syntheticBid, syntheticAsk := calculateSyntheticFuturePrices(baseData, quoteData)
	syntheticVolume := baseData.Volume
	if syntheticVolume <= 0 {
		syntheticVolume = baseData.BidQty * baseData.MidPrice
	}
	return FuturePairData{
		Symbol:   baseSymbol,
		BidPrice: syntheticBid,
		AskPrice: syntheticAsk,
		MidPrice: (syntheticBid + syntheticAsk) / 2,
		Volume:   syntheticVolume,
		BidQty:   baseData.BidQty,
		AskQty:   baseData.AskQty,
	}, nil
}

func areValidPrices(prices FuturePairData) bool {
	return prices.BidPrice != 0 && prices.AskPrice != 0
}

func logPriceCalculation(symbol, baseSymbol, quoteSymbol string, futurePrices FuturePairData) {
	if quoteSymbol == "IDENTITY" {
		pkg.LogV("Processing Symbol: %s -> Decomposed to BaseFuture: %s, QuoteFuture: IDENTITY (USDT pair)",
			symbol, baseSymbol)
	} else {
		pkg.LogV("Processing Symbol: %s -> Decomposed to BaseFuture: %s, QuoteFuture: %s",
			symbol, baseSymbol, quoteSymbol)
	}
	pkg.LogV("Base Prices (%s): Bid=%.8f, Ask=%.8f", baseSymbol, futurePrices.BidPrice, futurePrices.AskPrice)
	pkg.LogV("Calculated Synthetic Prices: Bid=%.8f, Ask=%.8f", futurePrices.BidPrice, futurePrices.AskPrice)
}

func getFundingRate(baseSymbol string, futureContracts []integrations.ExchangeFutureContracts) float64 {
	fundingRate, _ := findFundingRate(baseSymbol, futureContracts)
	return fundingRate
}

func evaluateArbitrageOpportunities(spotData integrations.ExchangeSpotPrice, futurePrices FuturePairData, fundingRate float64) []ArbitrageOpportunity {
	var opportunities []ArbitrageOpportunity

	buySpotSellFuture := evaluateBuySpotSellFuture(spotData, futurePrices, fundingRate)
	if buySpotSellFuture != nil {
		opportunities = append(opportunities, *buySpotSellFuture)
	}

	return opportunities
}

func evaluateBuySpotSellFuture(spotData integrations.ExchangeSpotPrice, futurePrices FuturePairData, fundingRate float64) *ArbitrageOpportunity {
	topBook, ok := buildSpotFutureTopBook(spotData, futurePrices)
	if !ok {
		return nil
	}

	spread, spreadPercentage, spreadExit, spreadExitPercentage, ok := calculateSpotFutureEntryExit(topBook)
	if !ok {
		return nil
	}

	spreadPercentageRounded := pkg.RoundToTwoDecimalPlaces(spreadPercentage)

	if !isValidSpreadValue(spreadPercentageRounded) {
		return nil
	}

	profitable := isEntryProfitable(spreadPercentageRounded)

	// BBO liquidity: actual depth at best price level (0 if unavailable)
	bestBuyLiquidity := spotData.AskQty * topBook.entrySpotAsk
	bestSellLiquidity := futurePrices.BidQty * topBook.entryFutureBid

	// 24h volumes from exchange
	volume24hBuy := spotData.Volume
	volume24hSell := futurePrices.Volume

	opportunity := createArbitrageOpportunity(
		spotData.Symbol,
		topBook.entrySpotAsk,
		topBook.entryFutureBid,
		topBook.entrySpotAsk,
		topBook.entryFutureBid,
		topBook.exitSpotBid,
		topBook.exitFutureAsk,
		pkg.RoundToTwoDecimalPlaces(spread),
		spreadPercentageRounded,
		pkg.RoundToTwoDecimalPlaces(spreadExit),
		pkg.RoundToTwoDecimalPlaces(spreadExitPercentage),
		BUY_SPOT_SELL_FUTURE,
		fundingRate,
		profitable,
		bestBuyLiquidity,
		bestSellLiquidity,
		volume24hBuy,
		volume24hSell,
	)

	return &opportunity
}

func buildSpotFutureTopBook(spotData integrations.ExchangeSpotPrice, futurePrices FuturePairData) (spotFutureTopBook, bool) {
	top := spotFutureTopBook{
		entrySpotAsk:   spotData.AskPrice,
		entryFutureBid: futurePrices.BidPrice,
		exitSpotBid:    spotData.BidPrice,
		exitFutureAsk:  futurePrices.AskPrice,
	}

	if !isValidNumber(top.entrySpotAsk) || !isValidNumber(top.entryFutureBid) || !isValidNumber(top.exitSpotBid) || !isValidNumber(top.exitFutureAsk) {
		return spotFutureTopBook{}, false
	}

	if top.entrySpotAsk <= 0 || top.entryFutureBid <= 0 || top.exitSpotBid <= 0 || top.exitFutureAsk <= 0 {
		return spotFutureTopBook{}, false
	}

	return top, true
}

func calculateSpotFutureEntryExit(top spotFutureTopBook) (spread float64, spreadPct float64, spreadExit float64, spreadExitPct float64, ok bool) {
	spread = top.entryFutureBid - top.entrySpotAsk
	spreadPct = (spread / top.entrySpotAsk) * 100

	spreadExit = top.exitSpotBid - top.exitFutureAsk
	spreadExitPct = (spreadExit / top.exitSpotBid) * 100

	if !isValidNumber(spread) || !isValidNumber(spreadPct) || !isValidNumber(spreadExit) || !isValidNumber(spreadExitPct) {
		return 0, 0, 0, 0, false
	}

	return spread, spreadPct, spreadExit, spreadExitPct, true
}

func calculateSpreadPercentage(numerator, denominator float64) float64 {
	return safeDivide(numerator-denominator, denominator) * 100
}

func isValidSpread(spreadPercentage float64) bool {
	return isValidNumber(spreadPercentage) && spreadPercentage > SPREAD_THRESHOLD && spreadPercentage < MAX_SPREAD_SPOT_FUTURE
}

func areValidOpportunityValues(spotPrice, futurePrice, spread float64) bool {
	return isValidNumber(spotPrice) && isValidNumber(futurePrice) && isValidNumber(spread)
}

func createArbitrageOpportunity(
	symbol string,
	spotPrice float64,
	futurePrice float64,
	entrySpotAsk float64,
	entryFutureBid float64,
	exitSpotBid float64,
	exitFutureAsk float64,
	spread float64,
	spreadPercentage float64,
	spreadExit float64,
	spreadExitPercentage float64,
	strategy string,
	fundingRate float64,
	isProfitable bool,
	volumeBestBuy float64,
	volumeBestSell float64,
	volume24hBuy float64,
	volume24hSell float64,
) ArbitrageOpportunity {
	annualizedROI := calculateSpotFutureAnnualizedROI(spreadPercentage, fundingRate, strategy)
	return ArbitrageOpportunity{
		Symbol:               singleNameNormalization(symbol),
		SpotPrice:            spotPrice,
		FuturePrice:          futurePrice,
		EntrySpotAsk:         entrySpotAsk,
		EntryFutureBid:       entryFutureBid,
		ExitSpotBid:          exitSpotBid,
		ExitFutureAsk:        exitFutureAsk,
		Spread:               spread,
		SpreadPercentage:     spreadPercentage,
		SpreadExit:           spreadExit,
		SpreadExitPercentage: spreadExitPercentage,
		Strategy:             strategy,
		FundingRate:          fundingRate,
		AnnualizedROI:        annualizedROI,
		IsProfitable:         isProfitable,
		Volume:               volume24hBuy,
		VolumeBestBuy:        volumeBestBuy,
		VolumeBestSell:       volumeBestSell,
		Volume24hBuy:         volume24hBuy,
		Volume24hSell:        volume24hSell,
	}
}
