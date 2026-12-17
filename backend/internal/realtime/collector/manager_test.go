package collector_test

import (
	"testing"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/collector"
)

type DummyCollector struct {
	stopCh chan struct{}
}

func (d *DummyCollector) Start(out chan<- collector.Tick) error {
	d.stopCh = make(chan struct{})
	go func() {
		out <- collector.Tick{
			Exchange:   "DUMMY",
			Symbol:     "BTCUSDT",
			MarketType: "SPOT",
			Bid:        50000,
			Ask:        50001,
			Ts:         time.Now().UnixMilli(),
		}
		
		<-d.stopCh
	}()
	return nil
}

func (d *DummyCollector) Stop() error {
	close(d.stopCh)
	return nil
}

func (d *DummyCollector) Name() string {
	return "DUMMY"
}

func TestManager(t *testing.T) {
	manager := collector.NewManager()
	
	dummy := &DummyCollector{}
	manager.Register(dummy)
	
	manager.StartAll()
	
	stream := manager.GetStream()
	
	select {
	case tick := <-stream:
		if tick.Exchange != "DUMMY" {
			t.Errorf("Expected Exchange DUMMY, got %s", tick.Exchange)
		}
		if tick.Symbol != "BTCUSDT" {
			t.Errorf("Expected Symbol BTCUSDT, got %s", tick.Symbol)
		}
		if tick.Bid != 50000 || tick.Ask != 50001 {
			t.Errorf("Expected Bid 50000 Ask 50001, got Bid %v Ask %v", tick.Bid, tick.Ask)
		}
	case <-time.After(1 * time.Second):
		t.Error("Timeout waiting for tick from DUMMY collector")
	}
	
	manager.StopAll()
}
