package aggregator

import (
	"fmt"
	"sync"

	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/collector"
)

// Aggregator centraliza o último estado de todos os preços do mercado.
// Hierarquia: Symbol → (Exchange:MarketType) → Tick
// Agora os Symbols são NORMALIZADOS (ex: "BTCUSDT"), garantindo que
// ticks de diferentes exchanges para a mesma moeda se encontrem.
type Aggregator struct {
	mu     sync.RWMutex
	prices map[string]map[string]collector.Tick
}

func New() *Aggregator {
	return &Aggregator{
		prices: make(map[string]map[string]collector.Tick),
	}
}

// Update recebe um Tick individual (já normalizado pelo Collector) e atualiza
// o mapa de forma O(1). Chamado pelo loop event-driven da Pipeline.
func (a *Aggregator) Update(tick collector.Tick) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.prices[tick.Symbol] == nil {
		a.prices[tick.Symbol] = make(map[string]collector.Tick)
	}

	key := fmt.Sprintf("%s:%s", tick.Exchange, tick.MarketType)
	a.prices[tick.Symbol][key] = tick
}

// GetSymbolPrices retorna o snapshot O(1) de todos os ticks de uma moeda específica.
func (a *Aggregator) GetSymbolPrices(symbol string) []collector.Tick {
	a.mu.RLock()
	defer a.mu.RUnlock()

	marketMap := a.prices[symbol]
	if len(marketMap) == 0 {
		return nil
	}

	ticks := make([]collector.Tick, 0, len(marketMap))
	for _, tick := range marketMap {
		ticks = append(ticks, tick)
	}
	return ticks
}

// GetAll copia o mapa de preços para cálculos paralelos sem segurar o lock.
// As chaves agora são normalizadas, garantindo cruzamento correto.
func (a *Aggregator) GetAll() map[string]collector.Tick {
	a.mu.RLock()
	defer a.mu.RUnlock()

	copyMap := make(map[string]collector.Tick)
	for _, marketMap := range a.prices {
		for _, v := range marketMap {
			key := fmt.Sprintf("%s:%s:%s", v.Exchange, v.MarketType, v.Symbol)
			copyMap[key] = v
		}
	}
	return copyMap
}

// SymbolCount retorna a quantidade de símbolos únicos sendo rastreados.
// Usado para métricas de observabilidade na Pipeline.
func (a *Aggregator) SymbolCount() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return len(a.prices)
}

// GetAllGrouped returns a thread-safe copy of all ticks grouped by normalized symbol.
func (a *Aggregator) GetAllGrouped() map[string][]collector.Tick {
	a.mu.RLock()
	defer a.mu.RUnlock()

	grouped := make(map[string][]collector.Tick, len(a.prices))
	for sym, marketMap := range a.prices {
		ticks := make([]collector.Tick, 0, len(marketMap))
		for _, tick := range marketMap {
			ticks = append(ticks, tick)
		}
		grouped[sym] = ticks
	}
	return grouped
}
