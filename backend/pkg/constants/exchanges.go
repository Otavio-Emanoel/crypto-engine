package constants

import (
	"fmt"
	"strings"
)

const (
	GATE_IO = "Gate.io"
	KUCOIN  = "KuCoin"
	MEXC    = "MEXC"
	BINGX   = "BingX"
	BIDGET  = "Bitget"

	BITFINEX         = "Bitfinex"
	BITSTAMP         = "Bitstamp"
	MERCADO_BITCOIN  = "Mercado Bitcoin"
	BINANCE          = "Binance"
	KRAKEN           = "Kraken"
	CRYPTO_PONTO_COM = "Crypto.com"
	HTX              = "HTX"
	BYBIT            = "Bybit"
	BITNUVEM         = "Bitnuvem"
)

func GetFutureExchangesList() []string {
	return []string{
		GATE_IO,
		BINGX,
		MEXC,
		KUCOIN,
		BIDGET,
	}
}

func GetAvailableExchangesList() []string {
	return []string{
		BIDGET,
		GATE_IO,
		KUCOIN,
		MEXC,
		BINGX,
	}
}

func SupportedExchanges() []string {
	return GetAvailableExchangesList()
}

func GetExchangeLink(exchangeName, base, quote string) string {
	switch exchangeName {
	case BINANCE:
		return fmt.Sprintf("https://www.binance.com/en/trade/%s_%s?type=spot", base, quote)
	case BITFINEX:
		return fmt.Sprintf("https://trading.bitfinex.com/t/%s:%s?type=exchange", base, quote)
	case BIDGET:
		return fmt.Sprintf("https://www.bitget.com/spot/%s%s", base, quote)
	case BITSTAMP:
		return fmt.Sprintf("https://www.bitstamp.net/trade/%s/%s/", base, quote)
	case BYBIT:
		return fmt.Sprintf("https://www.bybit.com/en-US/trade/spot/%s/%s", base, quote)
	case GATE_IO:
		return fmt.Sprintf("https://www.gate.io/trade/%s_%s", base, quote)
	case KRAKEN:
		return fmt.Sprintf("https://pro.kraken.com/app/trade/%s-%s", base, quote)
	case MEXC:
		return fmt.Sprintf("https://www.mexc.com/exchange/%s_%s?_from=market", base, quote)
	case HTX, "XT":
		return fmt.Sprintf("https://www.htx.com/trade/%s_%s", strings.ToLower(base), strings.ToLower(quote))
	case CRYPTO_PONTO_COM:
		return fmt.Sprintf("https://crypto.com/exchange/trade/%s_%s", base, quote)
	case BINGX:
		return fmt.Sprintf("https://bingx.com/en-us/spot/%s%s/", base, quote)
	case MERCADO_BITCOIN:
		return fmt.Sprintf("https://pro.mercadobitcoin.com.br/pro/painel/%s/%s", base, quote)
	case KUCOIN:
		return fmt.Sprintf("https://www.kucoin.com/trade/%s-%s", base, quote)
	case BITNUVEM:
		return fmt.Sprintf("https://bitnuvem.com/v2/panel/trade/%s%s", base, quote)
	default:
		return fmt.Sprintf("https://www.google.com/search?q=%s+%s+trading", base, quote)
	}
}
