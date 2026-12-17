package collector

import (
	"fmt"
	"math"
	"sync"
)

var validatorCache sync.Map

// PriceValidator valida e detecta anomalias nos preços recebidos das exchanges
type PriceValidator struct {
	mu         sync.Mutex
	symbol     string
	exchange   string
	marketType string
	lastBid    float64
	lastAsk    float64
}

// NewPriceValidator cria um novo validador de preço
func NewPriceValidator(symbol string, exchange string, marketType string) *PriceValidator {
	key := fmt.Sprintf("%s|%s|%s", exchange, symbol, marketType)
	if existing, ok := validatorCache.Load(key); ok {
		return existing.(*PriceValidator)
	}

	pv := &PriceValidator{
		symbol:     symbol,
		exchange:   exchange,
		marketType: marketType,
		lastBid:    0,
		lastAsk:    0,
	}

	actual, _ := validatorCache.LoadOrStore(key, pv)
	return actual.(*PriceValidator)
}

// ValidatePrice verifica se o preço está dentro de limites razoáveis
func (pv *PriceValidator) ValidatePrice(bid, ask float64, rawBidStr, rawAskStr string) (bool, string) {
	pv.mu.Lock()
	defer pv.mu.Unlock()

	// 1. Verificar valores negativos ou zero
	if bid <= 0 || ask <= 0 {
		return false, fmt.Sprintf("INVALID_PRICE [%s:%s %s] bid=%f ask=%f rawBid=%q rawAsk=%q - ZERO_OR_NEGATIVE",
			pv.exchange, pv.symbol, pv.marketType, bid, ask, rawBidStr, rawAskStr)
	}

	// 2. Verificar se bid > ask (deve ser sempre bid < ask)
	if bid > ask {
		return false, fmt.Sprintf("INVALID_PRICE [%s:%s %s] bid=%f > ask=%f - BID_GREATER_THAN_ASK",
			pv.exchange, pv.symbol, pv.marketType, bid, ask)
	}

	// 3. Verificar se o spread é realisticamente possível (máx 50% para evitar data corruption)
	spread := ((ask - bid) / bid) * 100
	if spread > 50 {
		return false, fmt.Sprintf("INVALID_PRICE [%s:%s %s] bid=%f ask=%f spread=%.2f%% - EXCESSIVE_SPREAD",
			pv.exchange, pv.symbol, pv.marketType, bid, ask, spread)
	}

	// 4. Verificar mudanças excessivas de preço em tempo real (mais de 100x)
	if pv.lastBid > 0 {
		bidChange := math.Abs((bid - pv.lastBid) / pv.lastBid)
		if bidChange > 1.0 { // 100% change
			return false, fmt.Sprintf("PRICE_JUMP [%s:%s %s] bid %.f->%.f (%.2fx) - POSSIBLE_DECIMAL_CORRUPTION",
				pv.exchange, pv.symbol, pv.marketType, pv.lastBid, bid, bidChange)
		}
	}

	if pv.lastAsk > 0 {
		askChange := math.Abs((ask - pv.lastAsk) / pv.lastAsk)
		if askChange > 1.0 { // 100% change
			return false, fmt.Sprintf("PRICE_JUMP [%s:%s %s] ask %.f->%.f (%.2fx) - POSSIBLE_DECIMAL_CORRUPTION",
				pv.exchange, pv.symbol, pv.marketType, pv.lastAsk, ask, askChange)
		}
	}

	// 5. Valores muito pequenos podem ser legítimos (ex: memecoins), então não logar.

	// 6. Verificar valores muito grandes (possível erro de multiplicação)
	if bid > 1000000 || ask > 1000000 {
		if pv.symbol != "JPY" && pv.symbol != "VEF" { // Algumas moedas podem ter preços altos
			return false, fmt.Sprintf("INVALID_PRICE [%s:%s %s] bid=%.f ask=%.f - SUSPICIOUSLY_LARGE",
				pv.exchange, pv.symbol, pv.marketType, bid, ask)
		}
	}

	// ✅ Preço válido
	pv.lastBid = bid
	pv.lastAsk = ask
	return true, ""
}

// SuggestDecimalFix tenta sugerir se pode haver problema de escala decimal
func (pv *PriceValidator) SuggestDecimalFix(bid, ask float64, expectedRange float64) (float64, float64, string) {
	// Se bid é muito pequeno comparado com o esperado, multiplicar por 10^n
	if bid < expectedRange/100 && bid > 0 {
		factor := expectedRange / bid
		// Encontrar potência de 10 mais próxima
		if factor > 1 && factor < 1e8 {
			logFactor := math.Log10(factor)
			nearestPower := math.Round(logFactor)
			if nearestPower >= 0 && nearestPower <= 8 {
				multiplier := math.Pow(10, nearestPower)
				return bid * multiplier, ask * multiplier,
					fmt.Sprintf("SUGGESTED_FIX: multiply by 10^%.0f (factor: %.0f)", nearestPower, multiplier)
			}
		}
	}

	return bid, ask, ""
}
