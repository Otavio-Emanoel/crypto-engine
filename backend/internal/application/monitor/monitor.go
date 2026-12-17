package monitor

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/integrations"
	"github.com/Otavio-Emanoel/crypto-engine/internal/application/fee"
	"github.com/Otavio-Emanoel/crypto-engine/internal/entity"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/currency"
	"github.com/xrash/smetrics"
)

type ComparePricesResult struct {
	Fee            map[string]fee.FeeAssetInfo
	Name           string
	ExchangePrices map[string][]float64
	ExchangeChains map[string][]string
}

type PriceInfo struct {
	ExchangeName string
	AskPrice     float64
	BidPrice     float64
	Volume       float64
	Fee          fee.FeeAssetInfo
	Chains       map[string][]string
	Quote        string
}

type ExchangePriceMap struct {
	sync.RWMutex
	Prices map[string][]PriceInfo
}

type ArbitrageOpportunity struct {
	Symbol           string
	BuyExchange      PriceInfo
	SellExchange     PriceInfo
	ProfitPercent    float64
	CommonNetworks   []string
	BuyExchangeLink  string
	SellExchangeLink string
	Invertidas       int
}

type MonitorCache struct {
	mu         sync.RWMutex
	operations []entity.OperationEntity
	updatedAt  time.Time
}

var (
	monitorCache     *MonitorCache
	monitorCacheOnce sync.Once
	monitorBusy      atomic.Bool
)

func GetMonitorCache() *MonitorCache {
	monitorCacheOnce.Do(func() {
		monitorCache = &MonitorCache{}
	})
	return monitorCache
}

func (mc *MonitorCache) Update(ops []entity.OperationEntity) {
	mc.mu.Lock()
	defer mc.mu.Unlock()
	mc.operations = ops
	mc.updatedAt = time.Now()
}

func (mc *MonitorCache) GetAll() []entity.OperationEntity {
	mc.mu.RLock()
	defer mc.mu.RUnlock()
	out := make([]entity.OperationEntity, len(mc.operations))
	copy(out, mc.operations)
	return out
}

type IntegrationManager struct {
	handlers   []func(collection *[]ComparePricesResult, feeManager *fee.FeeManager)
	feeManager *fee.FeeManager
}

var (
	imInstance *IntegrationManager
	imOnce     sync.Once
)

func GetIntegrationManager() *IntegrationManager {
	imOnce.Do(func() {
		integrations.InitMexcCapitalUpdater()
		fm := fee.NewFeeManager()
		fm.UpdateFees()
		imInstance = &IntegrationManager{
			feeManager: fm,
		}
		imInstance.handlers = []func(collection *[]ComparePricesResult, feeManager *fee.FeeManager){
			getBitget,
			getGateIO,
			getKuCoin,
			getMexc,
			getBingX,
		}
	})
	return imInstance
}

func (i *IntegrationManager) GetFeeManager() *fee.FeeManager {
	return i.feeManager
}

func (i *IntegrationManager) GetAsyncResult() []ComparePricesResult {
	results := make([]ComparePricesResult, 0, len(i.handlers))
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(len(i.handlers))

	for _, handler := range i.handlers {
		go func(h func(collection *[]ComparePricesResult, feeManager *fee.FeeManager)) {
			defer wg.Done()
			localResults := make([]ComparePricesResult, 0, 1)
			h(&localResults, i.feeManager)
			if len(localResults) > 0 {
				mu.Lock()
				results = append(results, localResults...)
				mu.Unlock()
			}
		}(handler)
	}
	wg.Wait()
	return results
}

func getBitget(collection *[]ComparePricesResult, fm *fee.FeeManager) {
	prices, chains, err := integrations.GetPricesBitget()
	if err != nil {
		pkg.LogE("Monitor fail get %s: %v", constants.BIDGET, err)
		return
	}
	*collection = append(*collection, ComparePricesResult{
		ExchangePrices: prices,
		ExchangeChains: chains,
		Name:           constants.BIDGET,
		Fee:            fm.GetDeepCopyExchangeFee(constants.BIDGET),
	})
}

func getGateIO(collection *[]ComparePricesResult, fm *fee.FeeManager) {
	prices, chains, err := integrations.GetPricesGateIo()
	if err != nil {
		pkg.LogE("Monitor fail get %s: %v", constants.GATE_IO, err)
		return
	}
	*collection = append(*collection, ComparePricesResult{
		ExchangePrices: prices,
		ExchangeChains: chains,
		Name:           constants.GATE_IO,
		Fee:            fm.GetDeepCopyExchangeFee(constants.GATE_IO),
	})
}

func getKuCoin(collection *[]ComparePricesResult, fm *fee.FeeManager) {
	prices, chains, err := integrations.GetPricesKuCoin()
	if err != nil {
		pkg.LogE("Monitor fail get %s: %v", constants.KUCOIN, err)
		return
	}
	*collection = append(*collection, ComparePricesResult{
		ExchangePrices: prices,
		ExchangeChains: chains,
		Name:           constants.KUCOIN,
		Fee:            fm.GetDeepCopyExchangeFee(constants.KUCOIN),
	})
}

func getMexc(collection *[]ComparePricesResult, fm *fee.FeeManager) {
	prices, chains, err := integrations.GetPricesMexc()
	if err != nil {
		pkg.LogE("Monitor fail get %s: %v", constants.MEXC, err)
		return
	}
	*collection = append(*collection, ComparePricesResult{
		ExchangePrices: prices,
		ExchangeChains: chains,
		Name:           constants.MEXC,
		Fee:            fm.GetDeepCopyExchangeFee(constants.MEXC),
	})
}

func getBingX(collection *[]ComparePricesResult, fm *fee.FeeManager) {
	prices, chains, err := integrations.GetPricesBingX()
	if err != nil {
		pkg.LogE("Monitor fail get %s: %v", constants.BINGX, err)
		return
	}
	*collection = append(*collection, ComparePricesResult{
		ExchangePrices: prices,
		ExchangeChains: chains,
		Name:           constants.BINGX,
		Fee:            fm.GetDeepCopyExchangeFee(constants.BINGX),
	})
}

// ProcessSpotMonitor fetches all Spot prices & chains across the 5 exchanges,
// computes Spot x Spot opportunities, and updates MonitorCache.
func ProcessSpotMonitor() []entity.OperationEntity {
	if !monitorBusy.CompareAndSwap(false, true) {
		return nil
	}
	defer monitorBusy.Store(false)

	im := GetIntegrationManager()
	results := im.GetAsyncResult()
	if len(results) == 0 {
		return nil
	}

	ops := CompareBaseQuotePrices(results)

	dedup := make(map[string]entity.OperationEntity, len(ops))
	for _, op := range ops {
		k := op.Ticker + "|" + op.BestBuyExchangeName + "|" + op.BestSellExchangeName
		if existing, ok := dedup[k]; !ok || op.ProfitPercentAskBid > existing.ProfitPercentAskBid {
			dedup[k] = op
		}
	}

	finalOps := make([]entity.OperationEntity, 0, len(dedup))
	for _, op := range dedup {
		finalOps = append(finalOps, op)
	}
	sort.Slice(finalOps, func(i, j int) bool {
		return finalOps[i].ProfitPercentAskBid > finalOps[j].ProfitPercentAskBid
	})

	GetMonitorCache().Update(finalOps)
	pkg.LogI("[SpotMonitor] Updated cache: %d spot_spot opportunities", len(finalOps))
	return finalOps
}

func partialRatio(s1, s2 string) int {
	return int(smetrics.Jaro(s1, s2) * 100)
}

func extract(query string, choices []string, threshold int) []string {
	var results []string
	for _, choice := range choices {
		if partialRatio(query, choice) >= threshold {
			results = append(results, choice)
		}
	}
	return results
}

func findCommonNetworksForCoin(coin string, bestBuyEx, bestSellEx map[string][]string) []string {
	networks1, ok1 := bestBuyEx[coin]
	networks2, ok2 := bestSellEx[coin]
	if !ok1 || !ok2 {
		return []string{}
	}

	matchedSet := make(map[string]struct{})
	for _, n1 := range networks1 {
		for _, match := range extract(n1, networks2, 50) {
			matchedSet[match] = struct{}{}
		}
	}

	matched := make([]string, 0, len(matchedSet))
	for net := range matchedSet {
		matched = append(matched, net)
	}
	return matched
}

func isValidProfitPercent(profitPercentAskBid float64) bool {
	return profitPercentAskBid >= 0.05 && profitPercentAskBid <= 50
}

func sanitizeProfitPercent(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0.0
	}
	return value
}

func isOnBlacklist(symbol string) bool {
	for _, item := range []string{"SNS", "TRAC"} {
		if strings.Contains(symbol, item) {
			return true
		}
	}
	return false
}

func preprocessExchangeData(result []ComparePricesResult) *ExchangePriceMap {
	priceMap := &ExchangePriceMap{Prices: make(map[string][]PriceInfo)}
	for _, exchange := range result {
		for symbol, prices := range exchange.ExchangePrices {
			if len(prices) < 3 || isOnBlacklist(symbol) {
				continue
			}
			base, quote := pkg.SplitSymbol(symbol)
			feeInfo := fee.GetFeeOrDefault(base, exchange.Fee)
			priceMap.Lock()
			priceMap.Prices[symbol] = append(priceMap.Prices[symbol], PriceInfo{
				ExchangeName: exchange.Name,
				AskPrice:     prices[0],
				BidPrice:     prices[1],
				Volume:       prices[2],
				Fee:          feeInfo,
				Chains:       exchange.ExchangeChains,
				Quote:        quote,
			})
			priceMap.Unlock()
		}
	}
	return priceMap
}

func findBestPrices(prices []PriceInfo, currencySvc *currency.CurrencyService) (PriceInfo, PriceInfo, error) {
	var minAsk, maxBid PriceInfo
	var minAskConverted, maxBidConverted float64
	minAskSet := false
	maxBidSet := false

	for _, price := range prices {
		askPrice := price.AskPrice
		bidPrice := price.BidPrice
		if currencySvc != nil {
			var err error
			if askPrice, err = currencySvc.ConvertToUsd(askPrice, price.Quote); err != nil {
				continue
			}
			if bidPrice, err = currencySvc.ConvertToUsd(bidPrice, price.Quote); err != nil {
				continue
			}
		}

		if !minAskSet || askPrice < minAskConverted {
			minAsk = price
			minAskConverted = askPrice
			minAskSet = true
		}
		if !maxBidSet || bidPrice > maxBidConverted {
			maxBid = price
			maxBidConverted = bidPrice
			maxBidSet = true
		}
	}
	return minAsk, maxBid, nil
}

func createArbitrageOpportunity(symbol string, minAsk, maxBid PriceInfo) *ArbitrageOpportunity {
	if minAsk.ExchangeName == maxBid.ExchangeName || minAsk.AskPrice <= 0 {
		return nil
	}
	profitPercent := sanitizeProfitPercent((maxBid.BidPrice - minAsk.AskPrice) / minAsk.AskPrice * 100)
	if !isValidProfitPercent(profitPercent) {
		return nil
	}
	base, quote := pkg.SplitSymbol(symbol)
	commonNetworks := findCommonNetworksForCoin(base, minAsk.Chains, maxBid.Chains)
	return &ArbitrageOpportunity{
		Symbol:           symbol,
		BuyExchange:      minAsk,
		SellExchange:     maxBid,
		ProfitPercent:    profitPercent,
		CommonNetworks:   commonNetworks,
		BuyExchangeLink:  constants.GetExchangeLink(minAsk.ExchangeName, base, quote),
		SellExchangeLink: constants.GetExchangeLink(maxBid.ExchangeName, base, quote),
	}
}

func createOperationEntity(opp *ArbitrageOpportunity) entity.OperationEntity {
	roundedProfit := pkg.RoundToTwoDecimalPlaces(sanitizeProfitPercent(opp.ProfitPercent))
	spreadExit := 0.0
	if opp.SellExchange.AskPrice > 0 && opp.BuyExchange.BidPrice > 0 {
		spreadExit = pkg.RoundToTwoDecimalPlaces(sanitizeProfitPercent(
			((opp.BuyExchange.BidPrice - opp.SellExchange.AskPrice) / opp.BuyExchange.BidPrice) * 100,
		))
	}
	message := fmt.Sprintf("%s %s -> %s (%.2f%%)", opp.Symbol, opp.BuyExchange.ExchangeName, opp.SellExchange.ExchangeName, roundedProfit)
	op := *entity.NewOperationEntity(
		message,
		opp.Symbol,
		opp.BuyExchange.ExchangeName,
		opp.SellExchange.ExchangeName,
		opp.BuyExchange.AskPrice,
		opp.SellExchange.BidPrice,
		opp.BuyExchangeLink,
		opp.SellExchangeLink,
		opp.BuyExchange.Volume,
		opp.SellExchange.Volume,
		opp.CommonNetworks,
		roundedProfit,
		pkg.RoundToTwoDecimalPlaces(opp.BuyExchange.Fee.WithdrawFee+opp.SellExchange.Fee.WithdrawFee),
		spreadExit,
		opp.Invertidas,
	)
	op.Unique = opp.Symbol + "|" + opp.BuyExchange.ExchangeName + "|" + opp.SellExchange.ExchangeName
	op.AddFeeInfo(opp.BuyExchange.Fee, opp.SellExchange.Fee)
	return op
}

func CompareBaseQuotePrices(result []ComparePricesResult) []entity.OperationEntity {
	priceMap := preprocessExchangeData(result)
	priceMap.RLock()
	symbols := make([]string, 0, len(priceMap.Prices))
	for s := range priceMap.Prices {
		symbols = append(symbols, s)
	}
	priceMap.RUnlock()

	chunkSize := len(symbols) / runtime.NumCPU()
	if chunkSize == 0 {
		chunkSize = 1
	}

	entitiesChan := make(chan entity.OperationEntity, len(symbols)+1)
	var wg sync.WaitGroup
	for i := 0; i < len(symbols); i += chunkSize {
		end := min(i+chunkSize, len(symbols))
		wg.Add(1)
		go func(chunk []string) {
			defer wg.Done()
			for _, symbol := range chunk {
				priceMap.RLock()
				prices := priceMap.Prices[symbol]
				priceMap.RUnlock()
				if len(prices) < 2 {
					continue
				}
				minAsk, maxBid, err := findBestPrices(prices, nil)
				if err != nil {
					continue
				}
				opp := createArbitrageOpportunity(symbol, minAsk, maxBid)
				if opp == nil {
					continue
				}
				invertidas := 0
				for a := 0; a < len(prices); a++ {
					for b := 0; b < len(prices); b++ {
						if a == b || prices[a].ExchangeName == prices[b].ExchangeName {
							continue
						}
						if prices[b].AskPrice > 0 && prices[a].BidPrice > 0 {
							if ((prices[a].BidPrice - prices[b].AskPrice) / prices[b].AskPrice) * 100 > 0 {
								invertidas++
							}
						}
					}
				}
				opp.Invertidas = invertidas / 2
				entitiesChan <- createOperationEntity(opp)
			}
		}(symbols[i:end])
	}

	go func() {
		wg.Wait()
		close(entitiesChan)
	}()

	out := make([]entity.OperationEntity, 0)
	for e := range entitiesChan {
		out = append(out, e)
	}
	return out
}
