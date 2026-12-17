package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/internal/application/future"
	"github.com/Otavio-Emanoel/crypto-engine/internal/application/monitor"
	"github.com/Otavio-Emanoel/crypto-engine/internal/entity"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
	"github.com/vmihailenco/msgpack/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type ProExchangeData struct {
	Name            string  `json:"name"`
	WithdrawFee     float64 `json:"withdrawFee"`
	MinWithdraw     float64 `json:"minWithdraw"`
	DepositEnabled  bool    `json:"depositEnabled"`
	WithdrawEnabled bool    `json:"withdrawEnabled"`
}

type FutureOperationScannerEntity struct {
	Unique                   string             `json:"unique"`
	Ticker                   string             `json:"ticker"`
	SpotPrice                float64            `json:"spotPrice"`
	FuturePrice              float64            `json:"futurePrice"`
	EntrySpotAsk             float64            `json:"entrySpotAsk"`
	EntryFutureBid           float64            `json:"entryFutureBid"`
	ExitSpotBid              float64            `json:"exitSpotBid"`
	ExitFutureAsk            float64            `json:"exitFutureAsk"`
	SpreadPercentage         float64            `json:"spreadPercentage"`
	SpreadExitPercentage     float64            `json:"spreadExitPercentage"`
	Strategy                 string             `json:"strategy"`
	FundingRate              float64            `json:"fundingRate"`
	Exchange                 string             `json:"exchange"`
	Volume                   float64            `json:"volume"`
	VolumeBestBuy            float64            `json:"volume_best_buy"`
	VolumeBestSell           float64            `json:"volume_best_sell"`
	Volume24hBuy             float64            `json:"volume_24h_buy"`
	Volume24hSell            float64            `json:"volume_24h_sell"`
	Invertidas4h             int                `json:"invertidas_4h"`
	ExitSpreadHits4h         int                `json:"exit_spread_hits_4h"`
	InvertidasByHour         []int              `json:"invertidasByHour"`
	LastInvertidaAt          string             `json:"last_invertida_at"`
	LastInvertidaDurationSec int                `json:"last_invertida_duration_sec"`
	BuyExchangePro           *ProExchangeData   `json:"buy_exchange_pro,omitempty"`
	SellExchangePro          *ProExchangeData   `json:"sell_exchange_pro,omitempty"`
	CreatedAt                string             `json:"created_at"`
	TimeStamp                primitive.DateTime `json:"timestamp"`
}

type FutureFutureOperationScannerEntity struct {
	Unique                   string             `json:"unique"`
	Ticker                   string             `json:"ticker"`
	BuyExchange              string             `json:"buyExchange"`
	SellExchange             string             `json:"sellExchange"`
	BuyFuturePrice           float64            `json:"buyFuturePrice"`
	SellFuturePrice          float64            `json:"sellFuturePrice"`
	EntryBuyAsk              float64            `json:"entryBuyAsk"`
	EntrySellBid             float64            `json:"entrySellBid"`
	ExitBuyBid               float64            `json:"exitBuyBid"`
	ExitSellAsk              float64            `json:"exitSellAsk"`
	SpreadPercentage         float64            `json:"spreadPercentage"`
	SpreadExitPercentage     float64            `json:"spreadExitPercentage"`
	BuyFundingRate           float64            `json:"buyFundingRate"`
	SellFundingRate          float64            `json:"sellFundingRate"`
	NetFunding               float64            `json:"netFunding"`
	VolumeBestBuy            float64            `json:"volume_best_buy"`
	VolumeBestSell           float64            `json:"volume_best_sell"`
	Volume24hBuy             float64            `json:"volume_24h_buy"`
	Volume24hSell            float64            `json:"volume_24h_sell"`
	Invertidas4h             int                `json:"invertidas_4h"`
	ExitSpreadHits4h         int                `json:"exit_spread_hits_4h"`
	InvertidasByHour         []int              `json:"invertidasByHour"`
	LastInvertidaAt          string             `json:"last_invertida_at"`
	LastInvertidaDurationSec int                `json:"last_invertida_duration_sec"`
	BuyExchangePro           *ProExchangeData   `json:"buy_exchange_pro,omitempty"`
	SellExchangePro          *ProExchangeData   `json:"sell_exchange_pro,omitempty"`
	CreatedAt                string             `json:"created_at"`
	TimeStamp                primitive.DateTime `json:"timestamp"`
}

type FutureScannerEntry struct {
	Type         string                              `json:"type"`
	Timestamp    int64                               `json:"timestamp"`
	CreatedAt    string                              `json:"created_at"`
	SpotFuture   *FutureOperationScannerEntity       `json:"spot_future,omitempty"`
	FutureFuture *FutureFutureOperationScannerEntity `json:"future_future,omitempty"`
}

type FutureScannerResponse struct {
	Exchanges []string             `json:"exchanges"`
	Count     int                  `json:"count"`
	Data      []FutureScannerEntry `json:"data"`
}

func writeEncodedResponse(w http.ResponseWriter, r *http.Request, status int, payload any) {
	accept := strings.ToLower(r.Header.Get("Accept"))
	useMsgpack := strings.Contains(accept, "application/x-msgpack") || strings.Contains(accept, "application/msgpack")

	if useMsgpack {
		var buf bytes.Buffer
		enc := msgpack.NewEncoder(&buf)
		enc.SetCustomStructTag("json")
		if err := enc.Encode(payload); err == nil {
			w.Header().Set("Content-Type", "application/x-msgpack")
			w.WriteHeader(status)
			_, _ = w.Write(buf.Bytes())
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func normalizeExchangeName(name string) string {
	trimmed := strings.TrimSpace(name)
	for _, ex := range constants.GetFutureExchangesList() {
		if strings.EqualFold(ex, trimmed) {
			return ex
		}
	}
	return trimmed
}

func parseExchangesParam(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if n := normalizeExchangeName(p); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func parseCSVUpper(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.ToUpper(strings.TrimSpace(p)); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func parseFloatPtr(raw string) *float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
		return &v
	}
	return nil
}

func extractCoinFromTicker(ticker string) string {
	coin := ticker
	if idx := strings.IndexAny(ticker, "/-_"); idx != -1 {
		coin = ticker[:idx]
	}
	return strings.ToUpper(strings.TrimSpace(coin))
}

func getProExchangeData(exchangeName, coin string) ProExchangeData {
	normalized := normalizeExchangeName(exchangeName)
	feeMgr := monitor.GetIntegrationManager().GetFeeManager()

	data := ProExchangeData{
		Name:            normalized,
		DepositEnabled:  true,
		WithdrawEnabled: true,
	}

	if feeInfo, ok := feeMgr.GetFeeInfo(normalized, coin); ok && feeInfo != nil {
		data.WithdrawFee = feeInfo.WithdrawFee
		data.MinWithdraw = feeInfo.MinWithdraw
		data.DepositEnabled = feeInfo.DepositEnabled
		data.WithdrawEnabled = feeInfo.WithdrawEnabled
	}

	return data
}

func spotFutureOppKey(op entity.FutureOperationEntity) string {
	return strings.ToUpper(strings.TrimSpace(op.Ticker)) + "|" +
		strings.ToLower(strings.TrimSpace(op.Exchange)) + "|" +
		strings.ToUpper(strings.TrimSpace(op.Strategy)) + "|SPOT_FUTURE"
}

func futureFutureOppKey(op entity.FutureFutureOperationEntity) string {
	return strings.ToUpper(strings.TrimSpace(op.Ticker)) + "|" +
		strings.ToLower(strings.TrimSpace(op.BuyExchange)) + "|" +
		strings.ToLower(strings.TrimSpace(op.SellExchange)) + "|FUTURE_FUTURE"
}

func enrichSpotFutureMetadata(data []entity.FutureOperationEntity) {
	if len(data) == 0 {
		return
	}
	now := time.Now()
	keys := make([]string, 0, len(data))
	seen := make(map[string]struct{}, len(data))
	for _, item := range data {
		k := spotFutureOppKey(item)
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			keys = append(keys, k)
		}
	}

	exitHits := future.GetSpreadWindowAccumulator().SnapshotSpotFutureExitHits(keys, now)
	summary := future.SnapshotInvertidaSummary(entity.InvertidaEventTypeSpotFuture, keys, now)
	spLoc := pkg.GetNowInSaoPaulo().Location()

	for i := range data {
		k := spotFutureOppKey(data[i])
		data[i].InvertidasByHour = make([]int, 4)
		if hit, ok := exitHits[k]; ok {
			data[i].ExitSpreadHits4h = hit
		}
		if st, ok := summary[k]; ok {
			data[i].Invertidas4h = st.Count
			if len(st.HourlyCounts) == 4 {
				data[i].InvertidasByHour = st.HourlyCounts
			}
			if !st.LastAt.IsZero() {
				data[i].LastInvertidaAt = st.LastAt.In(spLoc).Format(pkg.DEFAULT_DATE_TIME_FORMAT)
			}
			data[i].LastInvertidaDurationSec = st.LastDurationSec
		}
	}
}

func enrichFutureFutureMetadata(data []entity.FutureFutureOperationEntity) {
	if len(data) == 0 {
		return
	}
	now := time.Now()
	keys := make([]string, 0, len(data))
	seen := make(map[string]struct{}, len(data))
	for _, item := range data {
		k := futureFutureOppKey(item)
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			keys = append(keys, k)
		}
	}

	exitHits := future.GetSpreadWindowAccumulator().SnapshotFutureFutureExitHits(keys, now)
	summary := future.SnapshotInvertidaSummary(entity.InvertidaEventTypeFutureFuture, keys, now)
	spLoc := pkg.GetNowInSaoPaulo().Location()

	for i := range data {
		k := futureFutureOppKey(data[i])
		data[i].InvertidasByHour = make([]int, 4)
		if hit, ok := exitHits[k]; ok {
			data[i].ExitSpreadHits4h = hit
		}
		if st, ok := summary[k]; ok {
			data[i].Invertidas4h = st.Count
			if len(st.HourlyCounts) == 4 {
				data[i].InvertidasByHour = st.HourlyCounts
			}
			if !st.LastAt.IsZero() {
				data[i].LastInvertidaAt = st.LastAt.In(spLoc).Format(pkg.DEFAULT_DATE_TIME_FORMAT)
			}
			data[i].LastInvertidaDurationSec = st.LastDurationSec
		}
	}
}

// GetFutureScanner serves the GET /v1/arbitrage/future/scanner REST endpoint
// backed by RealtimeCache + SpreadWindowAccumulator + MessagePack + Brotli.
func (h *Handler) GetFutureScanner(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	exchanges := parseExchangesParam(q.Get("exchanges"))
	if len(exchanges) == 0 {
		exchanges = constants.GetFutureExchangesList()
	}
	strategies := parseCSVUpper(q.Get("strategies"))
	spreadPercentage := parseFloatPtr(q.Get("spreadPercentage"))
	volumeMin := parseFloatPtr(q.Get("volumeMin"))

	limit := 15000
	if v, err := strconv.Atoi(strings.TrimSpace(q.Get("limit"))); err == nil && v > 0 {
		if v > 50000 {
			v = 50000
		}
		limit = v
	}

	rtCache := future.GetRealtimeCache()
	spotFutureResults := rtCache.FilterSpotFuture(exchanges, strategies, spreadPercentage, volumeMin)
	futureFutureResults := rtCache.FilterFutureFuture(exchanges, spreadPercentage)

	if len(spotFutureResults) > limit {
		spotFutureResults = spotFutureResults[:limit]
	}
	if len(futureFutureResults) > limit {
		futureFutureResults = futureFutureResults[:limit]
	}

	enrichSpotFutureMetadata(spotFutureResults)
	enrichFutureFutureMetadata(futureFutureResults)

	combined := make([]FutureScannerEntry, 0, len(spotFutureResults)+len(futureFutureResults))

	for _, item := range spotFutureResults {
		coin := extractCoinFromTicker(item.Ticker)
		buyEx := item.Exchange
		if strings.Contains(item.Exchange, "->") {
			parts := strings.Split(item.Exchange, "->")
			if len(parts) == 2 {
				buyEx = strings.TrimSpace(parts[0])
			}
		}
		bPro := getProExchangeData(buyEx, coin)
		sf := FutureOperationScannerEntity{
			Unique:                   item.Unique,
			Ticker:                   item.Ticker,
			SpotPrice:                item.SpotPrice,
			FuturePrice:              item.FuturePrice,
			EntrySpotAsk:             item.EntrySpotAsk,
			EntryFutureBid:           item.EntryFutureBid,
			ExitSpotBid:              item.ExitSpotBid,
			ExitFutureAsk:            item.ExitFutureAsk,
			SpreadPercentage:         item.SpreadPercentage,
			SpreadExitPercentage:     item.SpreadExitPercentage,
			Strategy:                 item.Strategy,
			FundingRate:              item.FundingRate,
			Exchange:                 item.Exchange,
			Volume:                   item.Volume,
			VolumeBestBuy:            item.VolumeBestBuy,
			VolumeBestSell:           item.VolumeBestSell,
			Volume24hBuy:             item.Volume24hBuy,
			Volume24hSell:            item.Volume24hSell,
			Invertidas4h:             item.Invertidas4h,
			ExitSpreadHits4h:         item.ExitSpreadHits4h,
			InvertidasByHour:         item.InvertidasByHour,
			LastInvertidaAt:          item.LastInvertidaAt,
			LastInvertidaDurationSec: item.LastInvertidaDurationSec,
			BuyExchangePro:           &bPro,
			CreatedAt:                item.CreatedAt,
			TimeStamp:                item.TimeStamp,
		}
		combined = append(combined, FutureScannerEntry{
			Type:       "spot_future",
			Timestamp:  item.TimeStamp.Time().UnixMilli(),
			CreatedAt:  item.CreatedAt,
			SpotFuture: &sf,
		})
	}

	for _, item := range futureFutureResults {
		ff := FutureFutureOperationScannerEntity{
			Unique:                   item.Unique,
			Ticker:                   item.Ticker,
			BuyExchange:              item.BuyExchange,
			SellExchange:             item.SellExchange,
			BuyFuturePrice:           item.BuyFuturePrice,
			SellFuturePrice:          item.SellFuturePrice,
			EntryBuyAsk:              item.EntryBuyAsk,
			EntrySellBid:             item.EntrySellBid,
			ExitBuyBid:               item.ExitBuyBid,
			ExitSellAsk:              item.ExitSellAsk,
			SpreadPercentage:         item.SpreadPercentage,
			SpreadExitPercentage:     item.SpreadExitPercentage,
			BuyFundingRate:           item.BuyFundingRate,
			SellFundingRate:          item.SellFundingRate,
			NetFunding:               item.NetFunding,
			VolumeBestBuy:            item.VolumeBestBuy,
			VolumeBestSell:           item.VolumeBestSell,
			Volume24hBuy:             item.Volume24hBuy,
			Volume24hSell:            item.Volume24hSell,
			Invertidas4h:             item.Invertidas4h,
			ExitSpreadHits4h:         item.ExitSpreadHits4h,
			InvertidasByHour:         item.InvertidasByHour,
			LastInvertidaAt:          item.LastInvertidaAt,
			LastInvertidaDurationSec: item.LastInvertidaDurationSec,
			CreatedAt:                item.CreatedAt,
			TimeStamp:                item.TimeStamp,
		}
		combined = append(combined, FutureScannerEntry{
			Type:         "future_future",
			Timestamp:    item.TimeStamp.Time().UnixMilli(),
			CreatedAt:    item.CreatedAt,
			FutureFuture: &ff,
		})
	}

	sort.SliceStable(combined, func(i, j int) bool {
		return combined[i].Timestamp > combined[j].Timestamp
	})

	if len(combined) > limit {
		combined = combined[:limit]
	}

	writeEncodedResponse(w, r, http.StatusOK, FutureScannerResponse{
		Exchanges: exchanges,
		Count:     len(combined),
		Data:      combined,
	})
}

func parseExchangeSet(raw string) map[string]bool {
	set := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		if t := strings.ToLower(strings.TrimSpace(part)); t != "" {
			set[t] = true
		}
	}
	return set
}

// GetArbitrage serves the GET /v1/arbitrage REST endpoint for Spot x Spot Monitor.
func (h *Handler) GetArbitrage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	buyFilter := parseExchangeSet(q.Get("buyExchange"))
	sellFilter := parseExchangeSet(q.Get("sellExchange"))
	networkMatch := strings.EqualFold(strings.TrimSpace(q.Get("networkMatch")), "true")

	volumeMin := 0.0
	if v, err := strconv.ParseFloat(strings.TrimSpace(q.Get("volumeMin")), 64); err == nil && v > 0 {
		volumeMin = v
	}

	spreadMin := 0.0
	if v, err := strconv.ParseFloat(strings.TrimSpace(q.Get("spreadMin")), 64); err == nil && v > 0 {
		spreadMin = v
	}

	allOps := monitor.GetMonitorCache().GetAll()
	filtered := make([]entity.OperationEntity, 0, len(allOps))
	for _, op := range allOps {
		if len(buyFilter) > 0 && !buyFilter[strings.ToLower(op.BestBuyExchangeName)] {
			continue
		}
		if len(sellFilter) > 0 && !sellFilter[strings.ToLower(op.BestSellExchangeName)] {
			continue
		}
		if networkMatch && len(op.CommonNetworks) == 0 {
			continue
		}
		if volumeMin > 0 && (op.VolumeBestBuy < volumeMin || op.VolumeBestSell < volumeMin) {
			continue
		}
		if spreadMin > 0 && op.ProfitPercentAskBid < spreadMin {
			continue
		}
		filtered = append(filtered, op)
	}

	writeEncodedResponse(w, r, http.StatusOK, filtered)
}
