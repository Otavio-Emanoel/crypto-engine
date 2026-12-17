package aggregator_test

import (
	"sync"
	"testing"

	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/aggregator"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/collector"
)

func TestAggregator_UpdateAndRead(t *testing.T) {
	agg := aggregator.New()

	// Injetar tick
	agg.Update(collector.Tick{
		Exchange:   "KUCOIN",
		Symbol:     "BTC-USDT",
		MarketType: "SPOT",
		Bid:        60000,
		Ask:        60001,
	})

	// Injetar tick Futuro para testar colisão separada
	agg.Update(collector.Tick{
		Exchange:   "KUCOIN",
		Symbol:     "BTC-USDT",
		MarketType: "FUTURE",
		Bid:        60050,
		Ask:        60051,
	})

	// Validar Spot
	allPrices := agg.GetAll()
	spotTick, ok := allPrices["KUCOIN:SPOT:BTC-USDT"]
	if !ok || spotTick.Bid != 60000 {
		t.Errorf("Esperava bid 60000 para SPOT, obteve %v", spotTick.Bid)
	}

	// Validar Future
	futTick, ok2 := allPrices["KUCOIN:FUTURE:BTC-USDT"]
	if !ok2 || futTick.Bid != 60050 {
		t.Errorf("Esperava bid 60050 para FUTURE, obteve %v", futTick.Bid)
	}
}

// Testar concorrencia (go test -race)
func TestAggregator_Concurrency(t *testing.T) {
	agg := aggregator.New()

	var wg sync.WaitGroup

	// Escritor
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			agg.Update(collector.Tick{
				Exchange:   "BINGX",
				Symbol:     "ETH-USDT",
				MarketType: "SPOT",
				Bid:        3000 + float64(i),
				Ask:        3001,
			})
		}
	}()

	// Leitores paralelos simultâneos para forçar leitura suja (se não usar mutex, daria crash)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_ = agg.GetSymbolPrices("ETH-USDT")
				_ = agg.GetAll()
			}
		}()
	}

	wg.Wait()
}
