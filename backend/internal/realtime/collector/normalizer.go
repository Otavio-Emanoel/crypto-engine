package collector

import (
	"strings"
	"unicode"
)

// ─────────────────────────────────────────────────────────────────────────────
// Normalizer: módulo centralizado para unificar os formatos de símbolo de
// todas as 5 exchanges em um formato canônico: BTCUSDT (base+quote, uppercase,
// sem separadores).
//
// Exemplos de transformação:
//   KuCoin SPOT:  "BTC-USDT"    → "BTCUSDT"
//   KuCoin FUT:   "XBTUSDTM"   → "BTCUSDT"
//   MEXC SPOT:    "BTCUSDT"     → "BTCUSDT"
//   MEXC FUT:     "BTC_USDT"   → "BTCUSDT"
//   Gate.io:      "BTC_USDT"   → "BTCUSDT"
//   Bitget SPOT:  "BTCUSDT_SPBL" → "BTCUSDT"
//   Bitget FUT:   "BTCUSDT"    → "BTCUSDT"
//   BingX:        "BTC-USDT"   → "BTCUSDT"
// ─────────────────────────────────────────────────────────────────────────────

// symbolAliases mapeia nomes alternativos de moedas para seus nomes canônicos.
// Exchanges podem usar nomes diferentes para a mesma moeda.
var symbolAliases = map[string]string{
	"XBT":      "BTC",
	"XBTC":     "BTC",
	"BCHSV":    "BSV",
	"BCHABC":   "BCH",
	"SHIB1000": "1000SHIB",
	"LUNA2":    "LUNA",
	"IOTA":     "MIOTA",
	"BEAM":     "BEAM",
}

// perpetualSuffixes são sufixos que identificam contratos perpétuos e devem
// ser removidos para obter o símbolo base.
var perpetualSuffixes = []string{
	"_PERP",
	"_SWAP",
	"_UMCBL",
	"_DMCBL",
	"_CMCBL",
	"_SPBL",
	"USDT_M", // Apenas se for no final
}

var knownQuoteSuffixes = []string{
	"USDT", "USDC", "BUSD", "USD", "BTC", "ETH", "DAI", "TUSD", "BRL", "EUR",
}

// NormalizeSymbol converte qualquer formato de símbolo de exchange para um
// formato canônico: "BTCUSDT" (uppercase, sem separadores).
// É o coração da normalização — garante que BTCUSDT do MEXC e BTC-USDT
// do KuCoin resultem na mesma key no Aggregator.
func NormalizeSymbol(raw string, exchange string, marketType string) string {
	if raw == "" {
		return ""
	}

	s := strings.ToUpper(strings.TrimSpace(raw))

	// 1. Remover sufixos de tipo de contrato
	for _, suffix := range perpetualSuffixes {
		s = strings.TrimSuffix(s, suffix)
	}

	// 2. Tratamento específico por exchange para contratos futuros
	switch exchange {
	case "KuCoin":
		s = normalizeKuCoinSymbol(s, marketType)
	case "Gate.io":
		s = normalizeGateIOSymbol(s, marketType)
	case "Bitget":
		s = normalizeBitgetSymbol(s)
	}

	// 3. Remover separadores universais: - _ / .
	s = removeSeparators(s)

	// 4. Aplicar aliases de moedas conhecidas
	s = applyAliases(s)

	// 5. Validar formato final: precisa terminar com quote conhecida.
	if !hasKnownQuoteSuffix(s) {
		return ""
	}

	// 6. Garantir que a base não está vazia
	for _, q := range knownQuoteSuffixes {
		if strings.HasSuffix(s, q) {
			if len(s) <= len(q) {
				return ""
			}
			break
		}
	}

	return s
}

// normalizeKuCoinSymbol trata as particularidades da KuCoin:
// - SPOT: "BTC-USDT" → remove "-"
// - FUTURES: "XBTUSDTM" → remove "M" final, aplica alias XBT→BTC
func normalizeKuCoinSymbol(s string, marketType string) string {
	if marketType == "FUTURE" {
		// KuCoin futures adicionam "M" ao final (ex: XBTUSDTM, ETHUSDTM)
		if strings.HasSuffix(s, "M") && len(s) > 5 {
			s = s[:len(s)-1]
		}
	}
	return s
}

// normalizeGateIOSymbol trata as particularidades da Gate.io:
// - SPOT: "BTC_USDT" → remove "_"
// - FUTURES: "BTC_USDT" → remove "_" (mesmo formato)
func normalizeGateIOSymbol(s string, marketType string) string {
	// Gate.io usa "_" como separador — será removido pelo removeSeparators
	return s
}

// normalizeBitgetSymbol trata as particularidades da Bitget:
// - "BTCUSDT_SPBL" → "BTCUSDT" (sufixo de trading pair type)
func normalizeBitgetSymbol(s string) string {
	// Sufixos específicos do Bitget já foram removidos na etapa 1
	// Caso tenha alguma variação com underscore
	if idx := strings.Index(s, "_"); idx > 0 {
		s = s[:idx]
	}
	return s
}

// removeSeparators remove todos os separadores comuns de trading pairs.
func removeSeparators(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '-' || r == '_' || r == '/' || r == '.' || r == ':' || r == '@' {
			continue
		}
		if unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func hasKnownQuoteSuffix(s string) bool {
	for _, q := range knownQuoteSuffixes {
		if strings.HasSuffix(s, q) && len(s) > len(q) {
			return true
		}
	}
	return false
}

// applyAliases verifica se a parte base do símbolo tem um alias conhecido
// e o substitui pelo nome canônico.
// Ex: "XBTUSDT" → verifica XBT → BTC → "BTCUSDT"
func applyAliases(s string) string {
	// Tentar encontrar a base coin verificando contra os aliases
	for alias, canonical := range symbolAliases {
		if strings.HasPrefix(s, alias) {
			remaining := s[len(alias):]
			// Verificar se o restante parece ser uma quote coin válida
			if isValidQuoteSuffix(remaining) {
				return canonical + remaining
			}
		}
	}
	return s
}

// isValidQuoteSuffix verifica se o sufixo parece ser uma quote currency.
func isValidQuoteSuffix(s string) bool {
	validQuotes := []string{"USDT", "USDC", "USD", "BTC", "ETH", "BUSD", "DAI", "TUSD"}
	for _, q := range validQuotes {
		if strings.HasPrefix(s, q) {
			return true
		}
	}
	return false
}

// IsPerpetualContract determina se um contrato futuro é perpétuo (e não delivery).
// Retorna true para perpétuos que devemos processar, false para delivery contracts.
// NOTA: na dúvida, retorna true (melhor incluir demais do que filtrar indevidamente).
func IsPerpetualContract(symbol string, exchange string) bool {
	s := strings.ToUpper(symbol)

	switch exchange {
	case "KuCoin":
		// KuCoin perpétuos: XBTUSDTM, ETHUSDTM (terminam em M com USDT)
		// Delivery: XBTUSDZ25, BTCUSDH26 (terminam com quarter code + número)
		if hasExpiryDateSuffix(s) {
			return false
		}
		return true

	case "Gate.io":
		// Gate.io perpétuos USDT: "BTC_USDT"
		// Delivery: "BTC_USDT_20260328" (3 partes)
		parts := strings.Split(s, "_")
		if len(parts) >= 3 {
			// Se a terceira parte for uma data, é delivery
			return false
		}
		return true

	case "MEXC", "BingX", "Bitget":
		// Essas exchanges raramente têm delivery contracts nos feeds públicos.
		// Aceitar tudo por padrão.
		return true

	default:
		return true
	}
}

// hasExpiryDateSuffix verifica se o símbolo TERMINA com uma data de expiração.
// Só verifica o SUFIXO para evitar falsos positivos em nomes de moedas (M2, H2O, etc).
func hasExpiryDateSuffix(s string) bool {
	if len(s) < 3 {
		return false
	}

	// Padrão de quarter codes no FINAL: Z25, H26, M26, U26
	// São sempre 1 letra + 2 dígitos no final
	tail3 := s[len(s)-3:]
	if len(tail3) == 3 {
		letter := tail3[0]
		d1 := tail3[1]
		d2 := tail3[2]
		if (letter == 'Z' || letter == 'H' || letter == 'M' || letter == 'U') &&
			d1 >= '0' && d1 <= '9' && d2 >= '0' && d2 <= '9' {
			// Verificar que antes do quarter code não é parte do nome da moeda
			// KuCoin delivery: BTCUSDZ25, não XBTUSDTM (perpétuo)
			return true
		}
	}

	// Padrão de data completa: 8 dígitos consecutivos no final (20260328)
	if len(s) >= 8 {
		tail := s[len(s)-8:]
		allDigits := true
		for _, r := range tail {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return true
		}
	}

	return false
}
