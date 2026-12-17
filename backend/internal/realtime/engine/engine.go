package engine

import (
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/collector"
)

// ─────────────────────────────────────────────────────────────────────────────
// bootTimestamp e idCounter formam o gerador de IDs seguro contra conflitos:
// Formato: "{boot_timestamp}-{counter_incremental}"
// Se o scanner reiniciar, o bootTimestamp muda garantindo unicidade global.
// ─────────────────────────────────────────────────────────────────────────────
var bootTimestamp = time.Now().UnixMilli()
var idCounter atomic.Int64

// nextID gera um ID único no formato "1711648800000-42"
func nextID() string {
	n := idCounter.Add(1)
	return fmt.Sprintf("%d-%d", bootTimestamp, n)
}

// splitSymbolParts extrai base e quote de um símbolo normalizado.
// Ex: "BTCUSDT" → ("BTC", "USDT"), "ETHUSDC" → ("ETH", "USDC")
func splitSymbolParts(symbol string) (base, quote string) {
	quotes := []string{"USDT", "USDC", "BUSD", "USD", "BTC", "ETH", "DAI", "TUSD"}
	upper := strings.ToUpper(symbol)
	for _, q := range quotes {
		if strings.HasSuffix(upper, q) && len(upper) > len(q) {
			return upper[:len(upper)-len(q)], q
		}
	}
	return upper, ""
}

// marketTypeLabel converte MarketType interno para o formato do contrato.
func marketTypeLabel(mt string) string {
	switch strings.ToUpper(mt) {
	case "FUTURE":
		return "FUTURES"
	case "SPOT":
		return "SPOT"
	default:
		return strings.ToUpper(mt)
	}
}

// buildCode gera o código único para a oportunidade.
// Formato: "{buyType}_{buyExchange}_{base}-{quote}_{sellExchange}_{sellType}"
func buildCode(buyType, buyExchange, base, quote, sellExchange, sellType string) string {
	return fmt.Sprintf("%s_%s_%s-%s_%s_%s",
		buyType,
		strings.ToLower(buyExchange),
		base, quote,
		strings.ToLower(sellExchange),
		sellType,
	)
}

// Opportunity contém a estrutura completa de uma oportunidade de arbitragem
// com o contrato exato esperado pelo frontend Scanner.
type Opportunity struct {
	Type           string          `json:"type"`
	Symbol         string          `json:"symbol"`
	Currency       string          `json:"current"`
	BuyFrom        string          `json:"buyFrom"`
	BuyType        string          `json:"buyType"`
	BuyPrice       float64         `json:"buyPrice"`
	BuyLiq         float64         `json:"buyLiquidity"`
	BuyVol24       float64         `json:"buyVol24"`
	BuyFR          float64         `json:"buyFundingRate"`
	SellTo         string          `json:"sellTo"`
	SellType       string          `json:"sellType"`
	SellPrice      float64         `json:"sellPrice"`
	SellLiq        float64         `json:"sellLiquidity"`
	SellVol24      float64         `json:"sellVol24"`
	SellFR         float64         `json:"sellFundingRate"`
	EntrySpread    float64         `json:"entrySpread"`
	ExitSpread     float64         `json:"exitSpread"`
	Code           string          `json:"code"`
	HistCruzamento *HistCruzamento `json:"histCruzamento"`
	CreatedAt      string          `json:"createdAt"`
	UpdatedAt      string          `json:"updatedAt"`
}

// HistCruzamento é o histórico de cruzamentos da oportunidade.
// Preenchido com zeros por padrão; pode ser enriquecido por outro serviço.
type HistCruzamento struct {
	TotalEntries  int                      `json:"totalEntries"`
	TotalExits    int                      `json:"totalExits"`
	InvertedCount int                      `json:"inverted_count"`
	EntryEvents   interface{}              `json:"entryEvents"`
	ExitEvents    interface{}              `json:"exitEvents"`
	ByInterval    map[string]IntervalStats `json:"byInterval"`
}

type IntervalStats struct {
	TotalEntries  int `json:"totalEntries"`
	TotalExits    int `json:"totalExits"`
	InvertedCount int `json:"inverted_count"`
}

// ScannerPayload é o envelope raiz enviado via WebSocket para o frontend.
type ScannerPayload struct {
	Count     int           `json:"count"`
	Timestamp string        `json:"timestamp"`
	Data      []Opportunity `json:"data"`
}

// newEmptyHist retorna um HistCruzamento zerado com todos os intervalos padrão.
func newEmptyHist() *HistCruzamento {
	return &HistCruzamento{
		ByInterval: map[string]IntervalStats{
			"1h": {},
			"2h": {},
			"4h": {},
			"6h": {},
		},
	}
}

// deriveType calcula o tipo de cruzamento baseado nos mercados envolvidos.
func deriveType(marketA, marketB string) string {
	if (marketA == "SPOT" && marketB == "FUTURE") || (marketA == "FUTURE" && marketB == "SPOT") {
		return "SPOT_FUTURE"
	}
	if marketA == "FUTURE" && marketB == "FUTURE" {
		return "FUTURE_FUTURE"
	}
	return "SPOT_SPOT"
}

// isValidOpportunityType verifica se a combinação buy/sell é válida.
// Aceita apenas:
//   - BUY_SPOT + SELL_FUTURES
//   - BUY_FUTURES + SELL_FUTURES
//
// Descarta:
//   - BUY_FUTURES + SELL_SPOT
func isValidOpportunityType(buyType, sellType string) bool {
	// Normalizar para comparação
	buyType = strings.ToUpper(buyType)
	sellType = strings.ToUpper(sellType)

	// Aceitar: SPOT → FUTURES
	if buyType == "SPOT" && sellType == "FUTURES" {
		return true
	}
	// Aceitar: FUTURES → FUTURES
	if buyType == "FUTURES" && sellType == "FUTURES" {
		return true
	}
	// Rejeitar tudo o mais (FUTURES → SPOT, SPOT → SPOT, etc)
	return false
}

// Analyze varre o snapshot total do aggregator. Agrupa por símbolo e cruza N×N.
func Analyze(prices map[string]collector.Tick, threshold float64, maxAgeMillis int64) []Opportunity {
	var results []Opportunity

	grouped := make(map[string][]collector.Tick)
	for _, tick := range prices {
		grouped[tick.Symbol] = append(grouped[tick.Symbol], tick)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)

	for symbol, ticks := range grouped {
		symbolResults := analyzeSymbol(symbol, ticks, threshold, maxAgeMillis, now)
		results = append(results, symbolResults...)
	}

	return results
}

// BuildPayload empacota as oportunidades no envelope raiz esperado pelo frontend.
func BuildPayload(opps []Opportunity) ScannerPayload {
	if opps == nil {
		opps = []Opportunity{}
	}
	return ScannerPayload{
		Count:     len(opps),
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Data:      opps,
	}
}

func pickVol24(t collector.Tick) float64 {
	if t.Vol24 > 0 {
		return t.Vol24
	}
	return t.AskQty * t.Ask
}

func analyzeSymbol(symbol string, ticks []collector.Tick, threshold float64, maxAgeMillis int64, nowISO string) []Opportunity {
	results := []Opportunity{}

	if len(ticks) < 2 {
		return results
	}

	base, quote := splitSymbolParts(symbol)

	for i := 0; i < len(ticks); i++ {
		a := ticks[i]
		for j := i + 1; j < len(ticks); j++ {
			b := ticks[j]
			marketA := strings.ToUpper(a.MarketType)
			marketB := strings.ToUpper(b.MarketType)

			// Mesma corretora e mesmo mercado → descartar
			if a.Exchange == b.Exchange && marketA == marketB {
				continue
			}

			// Requisito do scanner: ignorar cruzamentos SPOT x SPOT.
			if marketA == "SPOT" && marketB == "SPOT" {
				continue
			}

			// Preço zero → descartar
			if a.Ask <= 0 || a.Bid <= 0 || b.Ask <= 0 || b.Bid <= 0 {
				continue
			}

			// Diferença máxima de idade (anti-Phantom Spread)
			if math.Abs(float64(a.Ts-b.Ts)) > float64(maxAgeMillis) {
				continue
			}

			// Cenário 1: Compra na corretora "A" (ask), Vende na "B" (bid)
			entry1 := (b.Bid - a.Ask) / a.Ask * 100
			exit1 := (a.Bid - b.Ask) / a.Bid * 100

			if entry1 >= threshold {
				buyType := marketTypeLabel(a.MarketType)
				sellType := marketTypeLabel(b.MarketType)

				// Filtro: Aceitar apenas SPOT→FUTURES e FUTURES→FUTURES
				if !isValidOpportunityType(buyType, sellType) {
					continue
				}

				results = append(results, Opportunity{
					Type:           deriveType(a.MarketType, b.MarketType),
					Symbol:         base,
					Currency:       quote,
					BuyFrom:        strings.ToLower(a.Exchange),
					BuyType:        buyType,
					BuyPrice:       a.Ask,
					BuyLiq:         a.AskQty * a.Ask,
					BuyVol24:       pickVol24(a),
					BuyFR:          0,
					SellTo:         strings.ToLower(b.Exchange),
					SellType:       sellType,
					SellPrice:      b.Bid,
					SellLiq:        b.BidQty * b.Bid,
					SellVol24:      pickVol24(b),
					SellFR:         0,
					EntrySpread:    entry1,
					ExitSpread:     exit1,
					Code:           buildCode(buyType, a.Exchange, base, quote, b.Exchange, sellType),
					HistCruzamento: newEmptyHist(),
					CreatedAt:      nowISO,
					UpdatedAt:      nowISO,
				})
			}

			// Cenário 2: Compra na corretora "B" (ask), Vende na "A" (bid)
			entry2 := (a.Bid - b.Ask) / b.Ask * 100
			exit2 := (b.Bid - a.Ask) / b.Bid * 100

			if entry2 >= threshold {
				buyType := marketTypeLabel(b.MarketType)
				sellType := marketTypeLabel(a.MarketType)

				// Filtro: Aceitar apenas SPOT→FUTURES e FUTURES→FUTURES
				if !isValidOpportunityType(buyType, sellType) {
					continue
				}

				results = append(results, Opportunity{
					Type:           deriveType(b.MarketType, a.MarketType),
					Symbol:         base,
					Currency:       quote,
					BuyFrom:        strings.ToLower(b.Exchange),
					BuyType:        buyType,
					BuyPrice:       b.Ask,
					BuyLiq:         b.AskQty * b.Ask,
					BuyVol24:       pickVol24(b),
					BuyFR:          0,
					SellTo:         strings.ToLower(a.Exchange),
					SellType:       sellType,
					SellPrice:      a.Bid,
					SellLiq:        a.BidQty * a.Bid,
					SellVol24:      pickVol24(a),
					SellFR:         0,
					EntrySpread:    entry2,
					ExitSpread:     exit2,
					Code:           buildCode(buyType, b.Exchange, base, quote, a.Exchange, sellType),
					HistCruzamento: newEmptyHist(),
					CreatedAt:      nowISO,
					UpdatedAt:      nowISO,
				})
			}
		}
	}

	return results
}
