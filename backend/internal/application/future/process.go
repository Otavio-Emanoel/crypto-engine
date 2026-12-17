package future

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/integrations"
	"github.com/Otavio-Emanoel/crypto-engine/internal/entity"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
)

var futureProcessBusy atomic.Bool

func beginFutureProcessCycle() bool {
	return futureProcessBusy.CompareAndSwap(false, true)
}

func endFutureProcessCycle() {
	futureProcessBusy.Store(false)
}

type futureExchangeConfig struct {
	GetFunc      func() (*integrations.ExchangeFutureInfo, error)
	ExchangeName string
}

func getFutureExchangeConfigs() []futureExchangeConfig {
	return []futureExchangeConfig{
		{integrations.GetBingXFuture, constants.BINGX},
		{integrations.GetGateIOFuture, constants.GATE_IO},
		{integrations.GetMexcFuture, constants.MEXC},
		{integrations.GetBitgetFuture, constants.BIDGET},
		{integrations.GetKuCoinFuture, constants.KUCOIN},
	}
}

// ProcessFuture fetches REST spot, futures, and funding rates concurrently
// across all 5 exchanges and updates RealtimeCache + SpreadWindowAccumulator.
func ProcessFuture() {
	if !beginFutureProcessCycle() {
		return
	}
	defer endFutureProcessCycle()

	var wg sync.WaitGroup
	var mu sync.Mutex
	allExchangeData := make(map[string]*integrations.ExchangeFutureInfo)
	allSpotFutureEntities := make([]entity.FutureOperationEntity, 0)

	for _, config := range getFutureExchangeConfigs() {
		wg.Add(1)
		go func(cfg futureExchangeConfig) {
			defer wg.Done()
			info, entities := processExchangeFuture(cfg.GetFunc, cfg.ExchangeName)
			if info != nil {
				mu.Lock()
				allExchangeData[cfg.ExchangeName] = info
				allSpotFutureEntities = append(allSpotFutureEntities, entities...)
				mu.Unlock()
			}
		}(config)
	}

	wg.Wait()

	crossEntities := processSpotXFutureCrossExchangeWithCache(allExchangeData)
	allSpotFutureEntities = append(allSpotFutureEntities, crossEntities...)

	allFutureFutureEntities := processFutureFutureWithCache(allExchangeData)

	observeInvertidaTransitions(allExchangeData)

	accumulator := GetSpreadWindowAccumulator()
	now := time.Now()
	accumulator.UpdateSpotFuture(allSpotFutureEntities, now)
	accumulator.UpdateFutureFuture(allFutureFutureEntities, now)

	rtCache := GetRealtimeCache()
	rtCache.UpdateSpotFuture(allSpotFutureEntities)
	rtCache.UpdateFutureFuture(allFutureFutureEntities)

	pkg.LogI("[FutureScanner] Updated cache: %d spot_future | %d future_future",
		len(allSpotFutureEntities), len(allFutureFutureEntities))
}

func processExchangeFuture(
	getFutureData func() (*integrations.ExchangeFutureInfo, error),
	exchange string,
) (*integrations.ExchangeFutureInfo, []entity.FutureOperationEntity) {
	exchangeFutureInfo, err := getFutureData()
	if err != nil || exchangeFutureInfo == nil {
		if err != nil {
			pkg.LogE("[FutureScanner] %s fetch error: %v", exchange, err)
		}
		return nil, nil
	}

	opportunities, err := CompareSpotXFuture(exchangeFutureInfo)
	if err != nil {
		return exchangeFutureInfo, nil
	}

	entities := make([]entity.FutureOperationEntity, 0, len(opportunities))
	for _, opp := range opportunities {
		e := entity.NewFutureOperationEntity(
			opp.Symbol,
			opp.SpotPrice,
			opp.FuturePrice,
			opp.EntrySpotAsk,
			opp.EntryFutureBid,
			opp.ExitSpotBid,
			opp.ExitFutureAsk,
			opp.Spread,
			opp.SpreadPercentage,
			opp.SpreadExit,
			opp.SpreadExitPercentage,
			opp.Strategy,
			opp.FundingRate,
			exchange,
			opp.IsProfitable,
			opp.Volume,
			opp.AnnualizedROI,
			opp.VolumeBestBuy,
			opp.VolumeBestSell,
			opp.Volume24hBuy,
			opp.Volume24hSell,
		)
		entities = append(entities, *e)
	}

	return exchangeFutureInfo, entities
}

func processFutureFutureWithCache(allExchangeData map[string]*integrations.ExchangeFutureInfo) []entity.FutureFutureOperationEntity {
	if len(allExchangeData) < 2 {
		return nil
	}

	opportunities, err := CompareFutureXFuture(allExchangeData)
	if err != nil || len(opportunities) == 0 {
		return nil
	}

	entities := make([]entity.FutureFutureOperationEntity, len(opportunities))
	for i, opp := range opportunities {
		e := entity.NewFutureFutureOperationEntity(
			opp.Symbol, opp.BuyExchange, opp.SellExchange,
			opp.BuyFuturePrice, opp.SellFuturePrice,
			opp.EntryBuyAsk, opp.EntrySellBid, opp.ExitBuyBid, opp.ExitSellAsk,
			opp.Spread, opp.SpreadPercentage,
			opp.SpreadExit, opp.SpreadExitPercentage,
			opp.BuyFundingRate, opp.SellFundingRate,
			opp.NetFunding, opp.AnnualizedROI, opp.IsProfitable,
			opp.BuyVolume, opp.SellVolume,
			opp.Volume24hBuy, opp.Volume24hSell,
		)
		entities[i] = *e
	}
	return entities
}

func processSpotXFutureCrossExchangeWithCache(allExchangeData map[string]*integrations.ExchangeFutureInfo) []entity.FutureOperationEntity {
	if len(allExchangeData) < 2 {
		return nil
	}

	exchanges := make([]string, 0, len(allExchangeData))
	for name := range allExchangeData {
		exchanges = append(exchanges, name)
	}

	var allEntities []entity.FutureOperationEntity

	for i := 0; i < len(exchanges); i++ {
		spotExchange := exchanges[i]
		spotData := allExchangeData[spotExchange]
		if len(spotData.SpotPrices) == 0 {
			continue
		}

		for j := 0; j < len(exchanges); j++ {
			if i == j {
				continue
			}

			futureExchange := exchanges[j]
			futureData := allExchangeData[futureExchange]
			if len(futureData.FutureBookTickerList) == 0 || len(futureData.FutureContracts) == 0 {
				continue
			}

			crossInfo := &integrations.ExchangeFutureInfo{
				SpotPrices:           spotData.SpotPrices,
				FutureBookTickerList: futureData.FutureBookTickerList,
				FutureContracts:      futureData.FutureContracts,
			}

			opportunities, err := CompareSpotXFuture(crossInfo)
			if err != nil || len(opportunities) == 0 {
				continue
			}

			combinedName := spotExchange + "->" + futureExchange
			for _, opp := range opportunities {
				e := entity.NewFutureOperationEntity(
					opp.Symbol, opp.SpotPrice, opp.FuturePrice,
					opp.EntrySpotAsk, opp.EntryFutureBid, opp.ExitSpotBid, opp.ExitFutureAsk,
					opp.Spread, opp.SpreadPercentage, opp.SpreadExit,
					opp.SpreadExitPercentage, opp.Strategy, opp.FundingRate,
					combinedName, opp.IsProfitable, opp.Volume, opp.AnnualizedROI,
					opp.VolumeBestBuy, opp.VolumeBestSell,
					opp.Volume24hBuy, opp.Volume24hSell,
				)
				allEntities = append(allEntities, *e)
			}
		}
	}
	return allEntities
}
