package constants

import "fmt"

const (
	GATE_IO = "Gate.io"
	KUCOIN  = "KuCoin"
	MEXC    = "MEXC"
	BINGX   = "BingX"
	BIDGET  = "Bitget"
)

// SupportedExchanges returns the exchanges active in the real-time WebSocket pipeline.
func SupportedExchanges() []string {
	return []string{
		GATE_IO,
		KUCOIN,
		MEXC,
		BINGX,
		BIDGET,
	}
}

// GetExchangeSpotLink returns a direct trade URL for an exchange and pair.
func GetExchangeSpotLink(exchangeName, base, quote string) string {
	switch exchangeName {
	case BIDGET:
		return fmt.Sprintf("https://www.bitget.com/spot/%s%s", base, quote)
	case GATE_IO:
		return fmt.Sprintf("https://www.gate.io/trade/%s_%s", base, quote)
	case KUCOIN:
		return fmt.Sprintf("https://www.kucoin.com/trade/%s-%s", base, quote)
	case MEXC:
		return fmt.Sprintf("https://www.mexc.com/exchange/%s_%s", base, quote)
	case BINGX:
		return fmt.Sprintf("https://bingx.com/en/spot/%s%s", base, quote)
	default:
		return ""
	}
}
