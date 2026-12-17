package collector_test

import (
	"testing"

	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/collector"
)

func TestNormalizeSymbol_KuCoinSpot(t *testing.T) {
	tests := []struct {
		raw      string
		expected string
	}{
		{"BTC-USDT", "BTCUSDT"},
		{"ETH-USDT", "ETHUSDT"},
		{"SOL-USDT", "SOLUSDT"},
		{"DOGE-USDT", "DOGEUSDT"},
	}

	for _, tt := range tests {
		result := collector.NormalizeSymbol(tt.raw, "KuCoin", "SPOT")
		if result != tt.expected {
			t.Errorf("KuCoin SPOT NormalizeSymbol(%q) = %q, want %q", tt.raw, result, tt.expected)
		}
	}
}

func TestNormalizeSymbol_KuCoinFuture(t *testing.T) {
	tests := []struct {
		raw      string
		expected string
	}{
		{"XBTUSDTM", "BTCUSDT"},     // XBT alias → BTC, remove M
		{"ETHUSDTM", "ETHUSDT"},     // Remove M
		{"SOLUSDTM", "SOLUSDT"},     // Remove M
		{"DOGEUSDTM", "DOGEUSDT"},   // Remove M
	}

	for _, tt := range tests {
		result := collector.NormalizeSymbol(tt.raw, "KuCoin", "FUTURE")
		if result != tt.expected {
			t.Errorf("KuCoin FUTURE NormalizeSymbol(%q) = %q, want %q", tt.raw, result, tt.expected)
		}
	}
}

func TestNormalizeSymbol_MEXC(t *testing.T) {
	tests := []struct {
		raw        string
		marketType string
		expected   string
	}{
		{"BTCUSDT", "SPOT", "BTCUSDT"},
		{"ETHUSDT", "SPOT", "ETHUSDT"},
		{"BTC_USDT", "FUTURE", "BTCUSDT"},
		{"ETH_USDT", "FUTURE", "ETHUSDT"},
	}

	for _, tt := range tests {
		result := collector.NormalizeSymbol(tt.raw, "MEXC", tt.marketType)
		if result != tt.expected {
			t.Errorf("MEXC %s NormalizeSymbol(%q) = %q, want %q", tt.marketType, tt.raw, result, tt.expected)
		}
	}
}

func TestNormalizeSymbol_GateIO(t *testing.T) {
	tests := []struct {
		raw        string
		marketType string
		expected   string
	}{
		{"BTC_USDT", "SPOT", "BTCUSDT"},
		{"ETH_USDT", "SPOT", "ETHUSDT"},
		{"BTC_USDT", "FUTURE", "BTCUSDT"},
		{"SOL_USDT", "FUTURE", "SOLUSDT"},
	}

	for _, tt := range tests {
		result := collector.NormalizeSymbol(tt.raw, "Gate.io", tt.marketType)
		if result != tt.expected {
			t.Errorf("Gate.io %s NormalizeSymbol(%q) = %q, want %q", tt.marketType, tt.raw, result, tt.expected)
		}
	}
}

func TestNormalizeSymbol_Bitget(t *testing.T) {
	tests := []struct {
		raw      string
		expected string
	}{
		{"BTCUSDT", "BTCUSDT"},
		{"BTCUSDT_SPBL", "BTCUSDT"},
		{"ETHUSDT", "ETHUSDT"},
		{"SOLUSDT_UMCBL", "SOLUSDT"},
	}

	for _, tt := range tests {
		result := collector.NormalizeSymbol(tt.raw, "Bitget", "SPOT")
		if result != tt.expected {
			t.Errorf("Bitget NormalizeSymbol(%q) = %q, want %q", tt.raw, result, tt.expected)
		}
	}
}

func TestNormalizeSymbol_BingX(t *testing.T) {
	tests := []struct {
		raw      string
		expected string
	}{
		{"BTC-USDT", "BTCUSDT"},
		{"ETH-USDT", "ETHUSDT"},
		{"SOL-USDT", "SOLUSDT"},
	}

	for _, tt := range tests {
		result := collector.NormalizeSymbol(tt.raw, "BingX", "SPOT")
		if result != tt.expected {
			t.Errorf("BingX NormalizeSymbol(%q) = %q, want %q", tt.raw, result, tt.expected)
		}
	}
}

func TestNormalizeSymbol_CrossExchangeEquality(t *testing.T) {
	// O teste mais importante: a mesma moeda de exchanges diferentes
	// DEVE resultar no mesmo símbolo normalizado.
	
	btcInputs := []struct {
		raw        string
		exchange   string
		marketType string
	}{
		{"BTC-USDT", "KuCoin", "SPOT"},
		{"XBTUSDTM", "KuCoin", "FUTURE"},
		{"BTCUSDT", "MEXC", "SPOT"},
		{"BTC_USDT", "MEXC", "FUTURE"},
		{"BTC_USDT", "Gate.io", "SPOT"},
		{"BTC_USDT", "Gate.io", "FUTURE"},
		{"BTCUSDT", "Bitget", "SPOT"},
		{"BTCUSDT", "Bitget", "FUTURE"},
		{"BTC-USDT", "BingX", "SPOT"},
		{"BTC-USDT", "BingX", "FUTURE"},
	}

	expected := "BTCUSDT"
	for _, input := range btcInputs {
		result := collector.NormalizeSymbol(input.raw, input.exchange, input.marketType)
		if result != expected {
			t.Errorf("Cross-exchange: NormalizeSymbol(%q, %q, %q) = %q, want %q",
				input.raw, input.exchange, input.marketType, result, expected)
		}
	}
}

func TestIsPerpetualContract(t *testing.T) {
	tests := []struct {
		symbol   string
		exchange string
		expected bool
	}{
		// KuCoin perpétuos
		{"XBTUSDTM", "KuCoin", true},
		{"ETHUSDTM", "KuCoin", true},
		// KuCoin delivery (quarter)
		{"XBTMZ25", "KuCoin", false},

		// Gate.io perpétuos
		{"BTC_USDT", "Gate.io", true},
		// Gate.io delivery
		{"BTC_USDT_20260328", "Gate.io", false},

		// MEXC perpétuos
		{"BTC_USDT", "MEXC", true},
		{"BTCUSDT", "MEXC", true},

		// Bitget - sempre perpétuo (filtrado no collector)
		{"BTCUSDT", "Bitget", true},

		// BingX perpétuos
		{"BTC-USDT", "BingX", true},
	}

	for _, tt := range tests {
		result := collector.IsPerpetualContract(tt.symbol, tt.exchange)
		if result != tt.expected {
			t.Errorf("IsPerpetualContract(%q, %q) = %v, want %v",
				tt.symbol, tt.exchange, result, tt.expected)
		}
	}
}

func TestNormalizeSymbol_EmptyAndEdgeCases(t *testing.T) {
	if result := collector.NormalizeSymbol("", "MEXC", "SPOT"); result != "" {
		t.Errorf("Empty string should return empty, got %q", result)
	}

	if result := collector.NormalizeSymbol("  BTCUSDT  ", "MEXC", "SPOT"); result != "BTCUSDT" {
		t.Errorf("Trimmed whitespace should normalize, got %q", result)
	}

	if result := collector.NormalizeSymbol("btcusdt", "MEXC", "SPOT"); result != "BTCUSDT" {
		t.Errorf("Lowercase should be uppercased, got %q", result)
	}
}
