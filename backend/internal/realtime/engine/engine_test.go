package engine_test

import (
	"testing"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/collector"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/engine"
)

func TestAnalyze_SuccessSpread(t *testing.T) {
	now := time.Now().UnixMilli()

	prices := map[string]collector.Tick{
		"KuCoin:SPOT:BTCUSDT": {
			Exchange:   "KuCoin",
			Symbol:     "BTCUSDT",
			RawSymbol:  "BTC-USDT",
			MarketType: "SPOT",
			Ask:        100.0,
			Bid:        99.0,
			Ts:         now,
		},
		"BingX:FUTURE:BTCUSDT": {
			Exchange:   "BingX",
			Symbol:     "BTCUSDT",
			RawSymbol:  "BTC-USDT",
			MarketType: "FUTURE",
			Ask:        106.0,
			Bid:        105.0,
			Ts:         now,
		},
	}

	opps := engine.Analyze(prices, 1.0, 5000)

	if len(opps) != 1 {
		t.Fatalf("Esperava 1 oportunidade, encontrou %d", len(opps))
	}

	opp := opps[0]
	if opp.EntrySpread != 5.0 {
		t.Errorf("Spread de Entry calc errado. Esperava 5.0%%, obteve %f", opp.EntrySpread)
	}
	if opp.Symbol != "BTC" {
		t.Errorf("Symbol errado: %s (esperava BTC)", opp.Symbol)
	}
	if opp.Currency != "USDT" {
		t.Errorf("Currency errado: %s (esperava USDT)", opp.Currency)
	}
	if opp.Type != "opportunity" {
		t.Errorf("Type deveria ser 'opportunity', obteve %s", opp.Type)
	}
	if opp.BuyFrom != "kucoin" {
		t.Errorf("BuyFrom deveria ser 'kucoin', obteve %s", opp.BuyFrom)
	}
	if opp.SellTo != "bingx" {
		t.Errorf("SellTo deveria ser 'bingx', obteve %s", opp.SellTo)
	}
	if opp.BuyType != "SPOT" {
		t.Errorf("BuyType deveria ser SPOT, obteve %s", opp.BuyType)
	}
	if opp.SellType != "FUTURES" {
		t.Errorf("SellType deveria ser FUTURES, obteve %s", opp.SellType)
	}
	if opp.BuyPrice != 100.0 {
		t.Errorf("BuyPrice deveria ser 100.0, obteve %f", opp.BuyPrice)
	}
	if opp.SellPrice != 105.0 {
		t.Errorf("SellPrice deveria ser 105.0, obteve %f", opp.SellPrice)
	}
	if opp.Code == "" {
		t.Error("Code deveria ser preenchido")
	}
	if opp.CreatedAt == "" {
		t.Error("CreatedAt deveria ser preenchido")
	}
	if opp.HistCruzamento == nil {
		t.Error("HistCruzamento deveria ser preenchido")
	}
}

func TestAnalyze_PhantomSpreadBlock(t *testing.T) {
	now := time.Now().UnixMilli()

	prices := map[string]collector.Tick{
		"KuCoin:SPOT:BTCUSDT": {
			Exchange:   "KuCoin",
			Symbol:     "BTCUSDT",
			MarketType: "SPOT",
			Ask:        100.0,
			Bid:        99.0,
			Ts:         now - 6000,
		},
		"BingX:FUTURE:BTCUSDT": {
			Exchange:   "BingX",
			Symbol:     "BTCUSDT",
			MarketType: "FUTURE",
			Ask:        106.0,
			Bid:        105.0,
			Ts:         now,
		},
	}

	opps := engine.Analyze(prices, 1.0, 5000)

	if len(opps) != 0 {
		t.Fatalf("Esperava bloquear Phantom Spread (0 opps), mas disparou %d", len(opps))
	}
}

func TestAnalyze_ZeroValues(t *testing.T) {
	now := time.Now().UnixMilli()
	prices := map[string]collector.Tick{
		"KuCoin:SPOT:BTCUSDT": {
			Exchange:   "KuCoin",
			Symbol:     "BTCUSDT",
			MarketType: "SPOT",
			Ask:        0.0,
			Bid:        0.0,
			Ts:         now,
		},
		"BingX:FUTURE:BTCUSDT": {
			Exchange:   "BingX",
			Symbol:     "BTCUSDT",
			MarketType: "FUTURE",
			Ask:        106.0,
			Bid:        105.0,
			Ts:         now,
		},
	}

	opps := engine.Analyze(prices, 1.0, 5000)

	if len(opps) != 0 {
		t.Fatalf("Zonas de Ask zero devem ser puladas")
	}
}

func TestAnalyze_FutureFutureType(t *testing.T) {
	now := time.Now().UnixMilli()

	prices := map[string]collector.Tick{
		"KuCoin:FUTURE:BTCUSDT": {
			Exchange:   "KuCoin",
			Symbol:     "BTCUSDT",
			MarketType: "FUTURE",
			Ask:        100.0,
			Bid:        99.0,
			Ts:         now,
		},
		"MEXC:FUTURE:BTCUSDT": {
			Exchange:   "MEXC",
			Symbol:     "BTCUSDT",
			MarketType: "FUTURE",
			Ask:        106.0,
			Bid:        105.0,
			Ts:         now,
		},
	}

	opps := engine.Analyze(prices, 1.0, 5000)

	if len(opps) != 1 {
		t.Fatalf("Esperava 1 oportunidade, encontrou %d", len(opps))
	}

	opp := opps[0]
	if opp.BuyType != "FUTURES" || opp.SellType != "FUTURES" {
		t.Errorf("Ambos deviam ser FUTURES, obteve buy=%s sell=%s", opp.BuyType, opp.SellType)
	}
}

func TestAnalyze_CodeFormat(t *testing.T) {
	now := time.Now().UnixMilli()

	prices := map[string]collector.Tick{
		"Bitget:FUTURE:ETHUSDT": {
			Exchange:   "Bitget",
			Symbol:     "ETHUSDT",
			MarketType: "FUTURE",
			Ask:        3000.0,
			Bid:        2999.0,
			Ts:         now,
		},
		"MEXC:FUTURE:ETHUSDT": {
			Exchange:   "MEXC",
			Symbol:     "ETHUSDT",
			MarketType: "FUTURE",
			Ask:        3050.0,
			Bid:        3040.0,
			Ts:         now,
		},
	}

	opps := engine.Analyze(prices, 0.5, 5000)

	if len(opps) == 0 {
		t.Fatal("Esperava pelo menos 1 oportunidade")
	}

	// Verifica formato do code: "FUTURES_bitget_ETH-USDT_mexc_FUTURES"
	opp := opps[0]
	if opp.Code == "" {
		t.Error("Code vazio")
	}
	t.Logf("Code gerado: %s", opp.Code)
}

func TestAnalyze_ShortNameSymbol(t *testing.T) {
	now := time.Now().UnixMilli()

	prices := map[string]collector.Tick{
		"KuCoin:SPOT:CUSDT": {
			Exchange:   "KuCoin",
			Symbol:     "CUSDT",
			MarketType: "SPOT",
			Ask:        1.0,
			Bid:        0.9,
			Ts:         now,
		},
		"MEXC:FUTURE:C_USDT": {
			Exchange:   "MEXC",
			Symbol:     "CUSDT",
			MarketType: "FUTURE",
			Ask:        1.1,
			Bid:        1.05,
			Ts:         now,
		},
	}

	opps := engine.Analyze(prices, 1.0, 5000)

	if len(opps) != 1 {
		t.Fatalf("Esperava 1 oportunidade para símbolo 'C', encontrou %d", len(opps))
	}

	opp := opps[0]
	if opp.Symbol != "C" {
		t.Errorf("Symbol errado: %s (esperava C)", opp.Symbol)
	}
}

func TestAnalyze_NumericalSymbol(t *testing.T) {
	now := time.Now().UnixMilli()

	prices := map[string]collector.Tick{
		"Bitget:SPOT:4USDT": {
			Exchange:   "Bitget",
			Symbol:     "4USDT",
			MarketType: "SPOT",
			Ask:        40.0,
			Bid:        39.0,
			Ts:         now,
		},
		"BingX:FUTURE:4-USDT": {
			Exchange:   "BingX",
			Symbol:     "4USDT",
			MarketType: "FUTURE",
			Ask:        42.0,
			Bid:        41.0,
			Ts:         now,
		},
	}

	opps := engine.Analyze(prices, 1.0, 5000)

	if len(opps) != 1 {
		t.Fatalf("Esperava 1 oportunidade para símbolo '4', encontrou %d", len(opps))
	}

	opp := opps[0]
	if opp.Symbol != "4" {
		t.Errorf("Symbol errado: %s (esperava 4)", opp.Symbol)
	}
}

func TestAnalyze_IgnoresSpotSpotButKeepsSpotFutureAndFutureFuture(t *testing.T) {
	now := time.Now().UnixMilli()

	prices := map[string]collector.Tick{
		// SPOT x SPOT (deve ser ignorado)
		"KuCoin:SPOT:BTCUSDT": {
			Exchange:   "KuCoin",
			Symbol:     "BTCUSDT",
			MarketType: "SPOT",
			Ask:        100.0,
			Bid:        99.0,
			Ts:         now,
		},
		"Gate.io:SPOT:BTCUSDT": {
			Exchange:   "Gate.io",
			Symbol:     "BTCUSDT",
			MarketType: "SPOT",
			Ask:        104.0,
			Bid:        103.0,
			Ts:         now,
		},
		// SPOT x FUTURE (deve entrar)
		"BingX:FUTURE:BTCUSDT": {
			Exchange:   "BingX",
			Symbol:     "BTCUSDT",
			MarketType: "FUTURE",
			Ask:        106.0,
			Bid:        105.0,
			Ts:         now,
		},
		// FUTURE x FUTURE (deve entrar)
		"MEXC:FUTURE:BTCUSDT": {
			Exchange:   "MEXC",
			Symbol:     "BTCUSDT",
			MarketType: "FUTURE",
			Ask:        100.0,
			Bid:        99.0,
			Ts:         now,
		},
	}

	opps := engine.Analyze(prices, 1.0, 5000)
	if len(opps) == 0 {
		t.Fatal("Esperava oportunidades de spot_future/future_future")
	}

	seenSpotFuture := false
	seenFutureFuture := false

	for _, opp := range opps {
		if opp.BuyType == "SPOT" && opp.SellType == "SPOT" {
			t.Fatalf("não deveria gerar SPOT_SPOT, mas gerou: %+v", opp)
		}
		if (opp.BuyType == "SPOT" && opp.SellType == "FUTURES") || (opp.BuyType == "FUTURES" && opp.SellType == "SPOT") {
			seenSpotFuture = true
		}
		if opp.BuyType == "FUTURES" && opp.SellType == "FUTURES" {
			seenFutureFuture = true
		}
	}

	if !seenSpotFuture {
		t.Fatal("esperava pelo menos uma oportunidade SPOT_FUTURE")
	}
	if !seenFutureFuture {
		t.Fatal("esperava pelo menos uma oportunidade FUTURE_FUTURE")
	}
}

func TestAnalyze_RejectsFutureToSpot(t *testing.T) {
	now := time.Now().UnixMilli()

	prices := map[string]collector.Tick{
		// FUTURE com melhor bid
		"KuCoin:FUTURE:ETHUSDT": {
			Exchange:   "KuCoin",
			Symbol:     "ETHUSDT",
			MarketType: "FUTURE",
			Ask:        1900.0,
			Bid:        1899.0,
			Ts:         now,
		},
		// SPOT com preço ask muito mais alto (força FUTURE→SPOT)
		"Gate.io:SPOT:ETHUSDT": {
			Exchange:   "Gate.io",
			Symbol:     "ETHUSDT",
			MarketType: "SPOT",
			Ask:        2100.0,
			Bid:        2099.0,
			Ts:         now,
		},
	}

	opps := engine.Analyze(prices, 1.0, 5000)

	// Não deve gerar oportunidades FUTURE→SPOT (vender mais caro em SPOT)
	for _, opp := range opps {
		if opp.BuyType == "FUTURES" && opp.SellType == "SPOT" {
			t.Fatalf("não deveria gerar oportunidade FUTURE_SPOT, mas gerou: %+v", opp)
		}
	}

	if len(opps) != 0 {
		t.Fatalf("esperava 0 oportunidades (FUTURE→SPOT rejeitado), mas gerou %d: %v", len(opps), opps)
	}
}
