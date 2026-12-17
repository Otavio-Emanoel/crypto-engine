package pkg

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const saoPauloFixedOffsetSeconds = -3 * 60 * 60

func getSaoPauloLocation() *time.Location {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err == nil {
		return loc
	}

	// Fallback para ambientes sem tzdata (ex.: imagens Alpine minimalistas).
	return time.FixedZone("America/Sao_Paulo", saoPauloFixedOffsetSeconds)
}

func RoundToTwoDecimalPlaces(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0.0
	}
	return math.Round(value*100) / 100
}

func SplitSymbol(symbol string) (string, string) {
	if strings.Contains(symbol, "/") {
		parts := strings.Split(symbol, "/")
		return parts[0], parts[1]
	}

	if strings.Contains(symbol, "-") {
		parts := strings.Split(symbol, "-")
		return parts[0], parts[1]
	}

	if strings.Contains(symbol, "_") {
		parts := strings.Split(symbol, "_")
		return parts[0], parts[1]
	}

	return symbol, ""
}

func Contains(slice []string, value string) bool {
	return slices.Contains(slice, value)
}

func Min(slice []float64) float64 {
	if len(slice) == 0 {
		return math.Inf(1) // Retorna positivo infinito se o slice estiver vazio
	}
	min := slice[0]
	for _, v := range slice {
		if v < min {
			min = v
		}
	}
	return min
}

func Max(slice []float64) float64 {
	if len(slice) == 0 {
		return math.Inf(-1) // Retorna negativo infinito se o slice estiver vazio
	}
	max := slice[0]
	for _, v := range slice {
		if v > max {
			max = v
		}
	}
	return max
}

func CalculateDuration(dateString string) string {
	loc := getSaoPauloLocation()

	t, err := time.ParseInLocation(DEFAULT_DATE_TIME_FORMAT, dateString, loc)
	if err != nil {
		fallbackLayouts := []string{
			"2006-01-02 15:04:05",
			time.RFC3339,
		}

		for _, layout := range fallbackLayouts {
			parsed, parseErr := time.ParseInLocation(layout, dateString, loc)
			if parseErr == nil {
				return CalculateDurationFromTime(parsed)
			}
		}

		LogE("Error: %s", err.Error())
		return ""
	}

	return CalculateDurationFromTime(t)
}

func ToSaoPauloTime(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}

	loc := getSaoPauloLocation()
	return t.In(loc)
}

func CalculateDurationFromTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	now := GetNowInSaoPaulo()
	duration := now.Sub(ToSaoPauloTime(t))

	if duration <= 0 {
		return "Agora"
	}

	years := int(duration.Hours() / 24 / 365)
	months := int(duration.Hours()/24/30) % 12
	days := int(duration.Hours()/24) % 30
	hours := int(duration.Hours()) % 24
	minutes := int(duration.Minutes()) % 60

	if years > 0 {
		return fmt.Sprintf("%d ano(s) atrás", years)
	} else if months > 0 {
		return fmt.Sprintf("%d mês(es) atrás", months)
	} else if days > 0 {
		return fmt.Sprintf("%d dia(s) atrás", days)
	} else if hours > 0 {
		return fmt.Sprintf("%d hora(s) e %d minuto(s) atrás", hours, minutes)
	} else if minutes > 0 {
		return fmt.Sprintf("%d minuto(s) atrás", minutes)
	}

	return "Agora"
}

func ParseFloat64(value string) float64 {
	result, _ := strconv.ParseFloat(value, 64)
	return result
}

func GetNowInSaoPaulo() time.Time {
	loc := getSaoPauloLocation()
	return time.Now().In(loc)
}

type BBOData struct {
	BidPrice  float64
	AskPrice  float64
	BidQty    float64
	AskQty    float64
	UpdatedAt int64 // Unix milliseconds — set by UpdateGlobalBBOCache
}

var (
	GlobalBBOCache   = make(map[string]map[string]BBOData)
	GlobalBBOCacheMu sync.RWMutex
)

func UpdateGlobalBBOCache(exchange, symbol string, bidPrice, askPrice, bidQty, askQty float64) {
	GlobalBBOCacheMu.Lock()
	defer GlobalBBOCacheMu.Unlock()
	if GlobalBBOCache[exchange] == nil {
		GlobalBBOCache[exchange] = make(map[string]BBOData)
	}
	GlobalBBOCache[exchange][symbol] = BBOData{
		BidPrice:  bidPrice,
		AskPrice:  askPrice,
		BidQty:    bidQty,
		AskQty:    askQty,
		UpdatedAt: time.Now().UnixMilli(),
	}
}

// NowMs returns the current time in Unix milliseconds.
func NowMs() int64 {
	return time.Now().UnixMilli()
}

func GetGlobalBBO(exchange, symbol string) (BBOData, bool) {
	GlobalBBOCacheMu.RLock()
	defer GlobalBBOCacheMu.RUnlock()
	if GlobalBBOCache[exchange] == nil {
		return BBOData{}, false
	}
	val, ok := GlobalBBOCache[exchange][symbol]
	return val, ok
}
