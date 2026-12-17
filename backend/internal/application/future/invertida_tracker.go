package future

import (
	"math"
	"strings"
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/integrations"
	"github.com/Otavio-Emanoel/crypto-engine/internal/entity"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
)

const (
	invertidaRetentionWindow = 4 * time.Hour
	invertidaPriceDecimals   = 8
)

func roundWithPrecision(v float64, decimals int) float64 {
	pow := math.Pow10(decimals)
	return math.Round(v*pow) / pow
}

func spotFutureOpportunityKey(op entity.FutureOperationEntity) string {
	return strings.ToUpper(strings.TrimSpace(op.Ticker)) + "|" +
		strings.ToLower(strings.TrimSpace(op.Exchange)) + "|" +
		strings.ToUpper(strings.TrimSpace(op.Strategy)) + "|SPOT_FUTURE"
}

func futureFutureOpportunityKey(op entity.FutureFutureOperationEntity) string {
	return strings.ToUpper(strings.TrimSpace(op.Ticker)) + "|" +
		strings.ToLower(strings.TrimSpace(op.BuyExchange)) + "|" +
		strings.ToLower(strings.TrimSpace(op.SellExchange)) + "|FUTURE_FUTURE"
}

type invertidaObservation struct {
	OpportunityKey string
	EventType      string
	Ticker         string
	Exchange       string
	Strategy       string
	BuyExchange    string
	SellExchange   string
	BuyPrice       float64
	SellPrice      float64
	Inverted       bool
}

type invertidaTransitionTracker struct {
	mu                    sync.Mutex
	states                map[string]bool
	pending               []*entity.InvertidaEventEntity
	spotFutureSummary     map[string]*scannerWindowCounter
	futureFutureSummary   map[string]*scannerWindowCounter
	lastInvertidaStart    map[string]time.Time
	lastInvertidaDuration map[string]time.Duration
}

var globalInvertidaTracker = &invertidaTransitionTracker{
	states:                make(map[string]bool),
	spotFutureSummary:     make(map[string]*scannerWindowCounter),
	futureFutureSummary:   make(map[string]*scannerWindowCounter),
	lastInvertidaStart:    make(map[string]time.Time),
	lastInvertidaDuration: make(map[string]time.Duration),
}

func observeInvertidaTransitions(allExchangeData map[string]*integrations.ExchangeFutureInfo) {
	observations := collectInvertidaObservations(allExchangeData)
	globalInvertidaTracker.Observe(observations)
}

func drainPendingInvertidaEvents() []*entity.InvertidaEventEntity {
	return globalInvertidaTracker.Drain()
}

func SnapshotInvertidaSummary(eventType string, keys []string, now time.Time) map[string]ScannerInvertidaSummary {
	return globalInvertidaTracker.SnapshotSummary(eventType, keys, now)
}

func (t *invertidaTransitionTracker) Observe(observations map[string]invertidaObservation) {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := pkg.GetNowInSaoPaulo()
	expiresAt := now.Add(invertidaRetentionWindow)
	seen := make(map[string]struct{}, len(observations))

	for key, obs := range observations {
		seen[key] = struct{}{}

		prevInverted := t.states[key]
		if obs.Inverted && !prevInverted {
			t.pending = append(t.pending, entity.NewInvertidaEventEntity(
				obs.OpportunityKey,
				obs.EventType,
				obs.Ticker,
				obs.Exchange,
				obs.Strategy,
				obs.BuyExchange,
				obs.SellExchange,
				obs.BuyPrice,
				obs.SellPrice,
				now,
				expiresAt,
			))

			t.lastInvertidaStart[key] = now

			if obs.EventType == entity.InvertidaEventTypeSpotFuture {
				recordScannerWindowHit(t.spotFutureSummary, key, now)
			} else if obs.EventType == entity.InvertidaEventTypeFutureFuture {
				recordScannerWindowHit(t.futureFutureSummary, key, now)
			}
		} else if !obs.Inverted && prevInverted {
			if start, ok := t.lastInvertidaStart[key]; ok {
				t.lastInvertidaDuration[key] = now.Sub(start)
			}
		}

		t.states[key] = obs.Inverted
	}

	for key := range t.states {
		if _, ok := seen[key]; !ok {
			delete(t.states, key)
			delete(t.lastInvertidaStart, key)
			delete(t.lastInvertidaDuration, key)
		}
	}
}

func (t *invertidaTransitionTracker) Drain() []*entity.InvertidaEventEntity {
	t.mu.Lock()
	defer t.mu.Unlock()

	if len(t.pending) == 0 {
		return nil
	}

	out := make([]*entity.InvertidaEventEntity, len(t.pending))
	copy(out, t.pending)
	t.pending = t.pending[:0]
	return out
}

func (t *invertidaTransitionTracker) SnapshotSummary(eventType string, keys []string, now time.Time) map[string]ScannerInvertidaSummary {
	if now.IsZero() {
		now = time.Now()
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	result := make(map[string]ScannerInvertidaSummary, len(keys))
	var source map[string]*scannerWindowCounter
	switch eventType {
	case entity.InvertidaEventTypeSpotFuture:
		source = t.spotFutureSummary
	case entity.InvertidaEventTypeFutureFuture:
		source = t.futureFutureSummary
	default:
		return result
	}

	for _, key := range keys {
		counter, ok := source[key]
		if !ok {
			continue
		}
		pruneScannerWindowCounter(counter, now)
		summary := snapshotScannerWindowCounter(counter, now)

		if start, hasStart := t.lastInvertidaStart[key]; hasStart {
			if t.states[key] { // currently inverted
				summary.LastDurationSec = int(now.Sub(start).Seconds())
			} else if dur, hasDur := t.lastInvertidaDuration[key]; hasDur {
				summary.LastDurationSec = int(dur.Seconds())
			}
		}

		result[key] = summary
	}

	return result
}

func collectInvertidaObservations(allExchangeData map[string]*integrations.ExchangeFutureInfo) map[string]invertidaObservation {
	observations := make(map[string]invertidaObservation)

	for exchange, info := range allExchangeData {
		if info == nil || len(info.SpotPrices) == 0 || len(info.FutureBookTickerList) == 0 {
			continue
		}
		collectSpotFutureObservations(observations, info, exchange)
	}

	collectCrossExchangeSpotFutureObservations(observations, allExchangeData)
	collectFutureFutureObservations(observations, allExchangeData)

	return observations
}

func collectSpotFutureObservations(observations map[string]invertidaObservation, info *integrations.ExchangeFutureInfo, exchange string) {
	for _, spotData := range info.SpotPrices {
		if spotData.AskPrice <= 0 || spotData.BidPrice <= 0 {
			continue
		}

		baseSymbol, quoteSymbol, err := identifyEquivalentPairsInFuture(spotData.Symbol)
		if err != nil {
			continue
		}

		futurePrices, err := calculateFuturePrices(baseSymbol, quoteSymbol, info.FutureBookTickerList)
		if err != nil {
			continue
		}
		if !areValidPrices(futurePrices) {
			continue
		}

		ticker := singleNameNormalization(spotData.Symbol)

		buySpotSellFutureKey := buildSpotFutureStateKey(ticker, exchange, BUY_SPOT_SELL_FUTURE)
		buySpotSellFutureBuy := spotData.AskPrice
		buySpotSellFutureSell := futurePrices.BidPrice
		observations[buySpotSellFutureKey] = invertidaObservation{
			OpportunityKey: buySpotSellFutureKey,
			EventType:      entity.InvertidaEventTypeSpotFuture,
			Ticker:         ticker,
			Exchange:       exchange,
			Strategy:       BUY_SPOT_SELL_FUTURE,
			BuyPrice:       buySpotSellFutureBuy,
			SellPrice:      buySpotSellFutureSell,
			Inverted:       isInvertedState(buySpotSellFutureBuy, buySpotSellFutureSell),
		}

		sellSpotBuyFutureKey := buildSpotFutureStateKey(ticker, exchange, SELL_SPOT_BUY_FUTURE)
		sellSpotBuyFutureBuy := futurePrices.AskPrice
		sellSpotBuyFutureSell := spotData.BidPrice
		observations[sellSpotBuyFutureKey] = invertidaObservation{
			OpportunityKey: sellSpotBuyFutureKey,
			EventType:      entity.InvertidaEventTypeSpotFuture,
			Ticker:         ticker,
			Exchange:       exchange,
			Strategy:       SELL_SPOT_BUY_FUTURE,
			BuyPrice:       sellSpotBuyFutureBuy,
			SellPrice:      sellSpotBuyFutureSell,
			Inverted:       isInvertedState(sellSpotBuyFutureBuy, sellSpotBuyFutureSell),
		}
	}
}

func collectCrossExchangeSpotFutureObservations(observations map[string]invertidaObservation, allExchangeData map[string]*integrations.ExchangeFutureInfo) {
	exchanges := make([]string, 0, len(allExchangeData))
	for exchange := range allExchangeData {
		exchanges = append(exchanges, exchange)
	}

	for i := 0; i < len(exchanges); i++ {
		spotExchange := exchanges[i]
		spotData := allExchangeData[spotExchange]
		if spotData == nil || len(spotData.SpotPrices) == 0 {
			continue
		}

		for j := 0; j < len(exchanges); j++ {
			if i == j {
				continue
			}

			futureExchange := exchanges[j]
			futureData := allExchangeData[futureExchange]
			if futureData == nil || len(futureData.FutureBookTickerList) == 0 {
				continue
			}

			combinedName := spotExchange + "->" + futureExchange
			crossInfo := &integrations.ExchangeFutureInfo{
				SpotPrices:           spotData.SpotPrices,
				FutureBookTickerList: futureData.FutureBookTickerList,
				FutureContracts:      futureData.FutureContracts,
			}
			collectSpotFutureObservations(observations, crossInfo, combinedName)
		}
	}
}

func collectFutureFutureObservations(observations map[string]invertidaObservation, allExchangeData map[string]*integrations.ExchangeFutureInfo) {
	exchangeDataList := make([]exchangeFutureData, 0, len(allExchangeData))
	for exchangeName, info := range allExchangeData {
		if info == nil {
			continue
		}
		exchangeDataList = append(exchangeDataList, buildExchangeFutureData(info, exchangeName))
	}

	if len(exchangeDataList) < 2 {
		return
	}

	allSymbols := make(map[string]struct{})
	for _, data := range exchangeDataList {
		for symbol := range data.BookTickers {
			allSymbols[symbol] = struct{}{}
		}
	}

	for symbol := range allSymbols {
		ticker := singleNameNormalization(symbol)

		for i := 0; i < len(exchangeDataList); i++ {
			tickerA, okA := exchangeDataList[i].BookTickers[symbol]
			if !okA || tickerA.AskPrice <= 0 || tickerA.BidPrice <= 0 {
				continue
			}

			for j := i + 1; j < len(exchangeDataList); j++ {
				tickerB, okB := exchangeDataList[j].BookTickers[symbol]
				if !okB || tickerB.AskPrice <= 0 || tickerB.BidPrice <= 0 {
					continue
				}

				buyExchangeA := exchangeDataList[i].ExchangeName
				sellExchangeB := exchangeDataList[j].ExchangeName
				keyAB := buildFutureFutureStateKey(ticker, buyExchangeA, sellExchangeB)
				buyAB := tickerA.AskPrice
				sellAB := tickerB.BidPrice
				observations[keyAB] = invertidaObservation{
					OpportunityKey: keyAB,
					EventType:      entity.InvertidaEventTypeFutureFuture,
					Ticker:         ticker,
					BuyExchange:    buyExchangeA,
					SellExchange:   sellExchangeB,
					BuyPrice:       buyAB,
					SellPrice:      sellAB,
					Inverted:       isInvertedState(buyAB, sellAB),
				}

				buyExchangeB := exchangeDataList[j].ExchangeName
				sellExchangeA := exchangeDataList[i].ExchangeName
				keyBA := buildFutureFutureStateKey(ticker, buyExchangeB, sellExchangeA)
				buyBA := tickerB.AskPrice
				sellBA := tickerA.BidPrice
				observations[keyBA] = invertidaObservation{
					OpportunityKey: keyBA,
					EventType:      entity.InvertidaEventTypeFutureFuture,
					Ticker:         ticker,
					BuyExchange:    buyExchangeB,
					SellExchange:   sellExchangeA,
					BuyPrice:       buyBA,
					SellPrice:      sellBA,
					Inverted:       isInvertedState(buyBA, sellBA),
				}
			}
		}
	}
}

func buildSpotFutureStateKey(ticker string, exchange string, strategy string) string {
	return strings.ToUpper(strings.TrimSpace(ticker)) + "|" +
		strings.ToLower(strings.TrimSpace(exchange)) + "|" +
		strings.ToUpper(strings.TrimSpace(strategy)) + "|SPOT_FUTURE"
}

func buildFutureFutureStateKey(ticker string, buyExchange string, sellExchange string) string {
	return strings.ToUpper(strings.TrimSpace(ticker)) + "|" +
		strings.ToLower(strings.TrimSpace(buyExchange)) + "|" +
		strings.ToLower(strings.TrimSpace(sellExchange)) + "|FUTURE_FUTURE"
}

func isInvertedState(buyPrice float64, sellPrice float64) bool {
	if buyPrice <= 0 || sellPrice <= 0 {
		return false
	}

	normalizedBuy := roundWithPrecision(buyPrice, invertidaPriceDecimals)
	normalizedSell := roundWithPrecision(sellPrice, invertidaPriceDecimals)
	return normalizedBuy >= normalizedSell
}
