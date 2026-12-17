package realtime

import (
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/aggregator"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/collector"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/dispatcher"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/engine"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/invertidas"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
)

// Config holds tunable parameters for the real-time arbitrage pipeline.
type Config struct {
	MinSpreadThreshold float64
	MaxTickAgeMs       int64
	BroadcastInterval  time.Duration
}

// Metrics exposes live pipeline observability counters.
type Metrics struct {
	TicksReceived  int64 `json:"ticksReceived"`
	OppsFound      int64 `json:"oppsFound"`
	BroadcastCount int64 `json:"broadcastCount"`
	TrackedSymbols int   `json:"trackedSymbols"`
	WSClients      int   `json:"wsClients"`
}

// Pipeline connects Collectors → Aggregator → Engine → Dispatcher.
type Pipeline struct {
	Collectors *collector.Manager
	Aggregator *aggregator.Aggregator
	Dispatcher *dispatcher.Dispatcher
	Invertidas *invertidas.Tracker
	cfg        Config

	stopCh   chan struct{}
	stopOnce sync.Once

	latestMu sync.RWMutex
	latest   []engine.Opportunity

	ticksReceived  atomic.Int64
	oppsFound      atomic.Int64
	broadcastCount atomic.Int64
}

func NewPipeline(cfg Config, authResolver dispatcher.AuthResolver) *Pipeline {
	if cfg.BroadcastInterval <= 0 {
		cfg.BroadcastInterval = 1 * time.Second
	}
	if cfg.MaxTickAgeMs <= 0 {
		cfg.MaxTickAgeMs = 60000
	}

	p := &Pipeline{
		Collectors: collector.NewManager(),
		Aggregator: aggregator.New(),
		Dispatcher: dispatcher.New(authResolver),
		Invertidas: invertidas.NewTracker(),
		cfg:        cfg,
		stopCh:     make(chan struct{}),
	}

	p.Collectors.Register(collector.NewKuCoinCollector())
	p.Collectors.Register(collector.NewBingXCollector())
	p.Collectors.Register(collector.NewMEXCCollector())
	p.Collectors.Register(collector.NewGateIOCollector())
	p.Collectors.Register(collector.NewBitgetCollector())

	return p
}

// Start launches all exchange WebSocket collectors and the event-driven loop.
func (p *Pipeline) Start() {
	pkg.LogI("Pipeline: starting event-driven stream (interval=%s, threshold=%.2f%%, maxAge=%dms)",
		p.cfg.BroadcastInterval, p.cfg.MinSpreadThreshold, p.cfg.MaxTickAgeMs)

	p.Collectors.StartAll()
	tickChan := p.Collectors.GetStream()

	go p.runLoop(tickChan)
	go p.runMetricsLogger()
}

// Stop gracefully stops the pipeline loop and all collectors.
func (p *Pipeline) Stop() {
	p.stopOnce.Do(func() {
		close(p.stopCh)
		p.Collectors.StopAll()
	})
}

func (p *Pipeline) runLoop(tickChan <-chan collector.Tick) {
	ticker := time.NewTicker(p.cfg.BroadcastInterval)
	defer ticker.Stop()

	firstTickSeen := make(map[string]bool)

	for {
		select {
		case <-p.stopCh:
			return

		case tick := <-tickChan:
			p.Aggregator.Update(tick)
			p.ticksReceived.Add(1)

			key := tick.Exchange + ":" + tick.MarketType
			if !firstTickSeen[key] {
				firstTickSeen[key] = true
				pkg.LogI("[Pipeline] First tick from %s -> %s (bid=%.4f, ask=%.4f)",
					key, tick.Symbol, tick.Bid, tick.Ask)
			}

		case <-ticker.C:
			snapshot := p.Aggregator.GetAll()
			if len(snapshot) == 0 {
				p.Dispatcher.BroadcastOpportunities(nil)
				p.broadcastCount.Add(1)
				continue
			}

			// Evaluate all opportunities (including negative spreads so EN mode and invertidas tracking work)
			opps := engine.Analyze(snapshot, -100, p.cfg.MaxTickAgeMs)
			now := time.Now().UTC()
			for idx := range opps {
				p.Invertidas.Observe(opps[idx].Code, opps[idx].EntrySpread, opps[idx].ExitSpread, now)
				sum := p.Invertidas.GetSummary(opps[idx].Code, now)
				byInterval := make(map[string]engine.IntervalStats, len(sum.ByInterval))
				for k, v := range sum.ByInterval {
					byInterval[k] = engine.IntervalStats{
						TotalEntries:  v.TotalEntries,
						TotalExits:    v.TotalExits,
						InvertedCount: v.InvertedCount,
					}
				}
				opps[idx].HistCruzamento = &engine.HistCruzamento{
					TotalEntries:  sum.TotalEntries,
					TotalExits:    sum.TotalExits,
					InvertedCount: sum.InvertedCount,
					ByInterval:    byInterval,
				}
			}

			sort.Slice(opps, func(i, j int) bool {
				return opps[i].EntrySpread > opps[j].EntrySpread
			})

			p.latestMu.Lock()
			p.latest = opps
			p.latestMu.Unlock()

			p.Dispatcher.BroadcastOpportunities(opps)
			p.oppsFound.Add(int64(len(opps)))
			p.broadcastCount.Add(1)
		}
	}
}

func (p *Pipeline) runMetricsLogger() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-p.stopCh:
			return
		case <-ticker.C:
			m := p.GetMetrics()
			pkg.LogI("[Pipeline Metrics] ticks=%d | symbols=%d | opps=%d | broadcasts=%d | ws_clients=%d",
				m.TicksReceived, m.TrackedSymbols, m.OppsFound, m.BroadcastCount, m.WSClients)
		}
	}
}

// GetLatestOpportunities returns the most recent computed opportunities (for REST /v1/scanner).
func (p *Pipeline) GetLatestOpportunities() []engine.Opportunity {
	p.latestMu.RLock()
	defer p.latestMu.RUnlock()

	if len(p.latest) == 0 {
		return []engine.Opportunity{}
	}
	out := make([]engine.Opportunity, len(p.latest))
	copy(out, p.latest)
	return out
}

// GetSymbolMonitor returns all live exchange ticks and opportunities for a specific symbol (for /v1/monitor).
func (p *Pipeline) GetSymbolMonitor(symbol string) ([]collector.Tick, []engine.Opportunity) {
	norm := strings.ToUpper(strings.TrimSpace(symbol))
	ticks := p.Aggregator.GetSymbolPrices(norm)

	var matchingOpps []engine.Opportunity
	for _, opp := range p.GetLatestOpportunities() {
		full := strings.ToUpper(opp.Symbol + opp.Currency)
		if full == norm || strings.ToUpper(opp.Symbol) == norm {
			matchingOpps = append(matchingOpps, opp)
		}
	}
	if matchingOpps == nil {
		matchingOpps = []engine.Opportunity{}
	}
	if ticks == nil {
		ticks = []collector.Tick{}
	}
	return ticks, matchingOpps
}

// SymbolInfo summarizes a tracked coin across all connected exchanges.
type SymbolInfo struct {
	Symbol         string   `json:"symbol"`
	Exchanges      []string `json:"exchanges"`
	Markets        []string `json:"markets"`
	ExchangesCount int      `json:"exchangesCount"`
	BestSpread     float64  `json:"bestSpread"`
	HasOpportunity bool     `json:"hasOpportunity"`
}

// GetAvailableSymbols returns all tracked symbols sorted by best spread descending, then symbol ascending.
func (p *Pipeline) GetAvailableSymbols() []SymbolInfo {
	grouped := p.Aggregator.GetAllGrouped()

	bestSpreadBySym := make(map[string]float64)
	hasOppBySym := make(map[string]bool)
	for _, opp := range p.GetLatestOpportunities() {
		full := strings.ToUpper(opp.Symbol + opp.Currency)
		if !hasOppBySym[full] || opp.EntrySpread > bestSpreadBySym[full] {
			bestSpreadBySym[full] = opp.EntrySpread
			hasOppBySym[full] = true
		}
	}

	out := make([]SymbolInfo, 0, len(grouped))
	for sym, ticks := range grouped {
		exSet := make(map[string]struct{})
		mktSet := make(map[string]struct{})
		for _, t := range ticks {
			exSet[t.Exchange] = struct{}{}
			mktSet[strings.ToUpper(t.MarketType)] = struct{}{}
		}
		exchanges := make([]string, 0, len(exSet))
		for ex := range exSet {
			exchanges = append(exchanges, ex)
		}
		sort.Strings(exchanges)

		markets := make([]string, 0, len(mktSet))
		for m := range mktSet {
			markets = append(markets, m)
		}
		sort.Strings(markets)

		out = append(out, SymbolInfo{
			Symbol:         sym,
			Exchanges:      exchanges,
			Markets:        markets,
			ExchangesCount: len(exchanges),
			BestSpread:     bestSpreadBySym[sym],
			HasOpportunity: hasOppBySym[sym],
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].HasOpportunity != out[j].HasOpportunity {
			return out[i].HasOpportunity
		}
		if out[i].BestSpread != out[j].BestSpread {
			return out[i].BestSpread > out[j].BestSpread
		}
		if out[i].ExchangesCount != out[j].ExchangesCount {
			return out[i].ExchangesCount > out[j].ExchangesCount
		}
		return out[i].Symbol < out[j].Symbol
	})

	return out
}

// GetMetrics returns current observability counters.
func (p *Pipeline) GetMetrics() Metrics {
	return Metrics{
		TicksReceived:  p.ticksReceived.Load(),
		OppsFound:      p.oppsFound.Load(),
		BroadcastCount: p.broadcastCount.Load(),
		TrackedSymbols: p.Aggregator.SymbolCount(),
		WSClients:      p.Dispatcher.Count(),
	}
}
