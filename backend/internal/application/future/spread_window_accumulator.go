package future

import (
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/internal/entity"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const scannerHistoryWindow = 4 * time.Hour
const exitSpreadThreshold = 1.5
const scannerExitBucketWindow = time.Minute

type scannerWindowCounter struct {
	buckets map[int64]int
	lastAt  time.Time
}

type scannerExitWindowCounter struct {
	buckets map[int64]struct{}
	lastAt  time.Time
}

type ScannerInvertidaSummary struct {
	Count           int
	LastAt          time.Time
	HourlyCounts    []int
	LastDurationSec int
}

type spotFutureWindowState struct {
	windowStart time.Time
	updateCount int

	bestEntry entity.FutureOperationEntity
	hasEntry  bool
	entryAt   time.Time

	bestExit entity.FutureOperationEntity
	hasExit  bool
	exitAt   time.Time

	maxVolume         float64
	maxVolumeBestBuy  float64
	maxVolumeBestSell float64
}

type futureFutureWindowState struct {
	windowStart time.Time
	updateCount int

	bestEntry entity.FutureFutureOperationEntity
	hasEntry  bool
	entryAt   time.Time

	bestExit entity.FutureFutureOperationEntity
	hasExit  bool
	exitAt   time.Time

	maxVolumeBestBuy  float64
	maxVolumeBestSell float64
}

type SpreadWindowAccumulator struct {
	mu sync.Mutex

	spotFutureWindows    map[string]*spotFutureWindowState
	futureFutureWindows  map[string]*futureFutureWindowState
	spotFutureExitHits   map[string]*scannerExitWindowCounter
	futureFutureExitHits map[string]*scannerExitWindowCounter
}

var (
	spreadWindowAccumulator     *SpreadWindowAccumulator
	spreadWindowAccumulatorOnce sync.Once
)

func GetSpreadWindowAccumulator() *SpreadWindowAccumulator {
	spreadWindowAccumulatorOnce.Do(func() {
		spreadWindowAccumulator = &SpreadWindowAccumulator{
			spotFutureWindows:    make(map[string]*spotFutureWindowState),
			futureFutureWindows:  make(map[string]*futureFutureWindowState),
			spotFutureExitHits:   make(map[string]*scannerExitWindowCounter),
			futureFutureExitHits: make(map[string]*scannerExitWindowCounter),
		}
	})

	return spreadWindowAccumulator
}

func (a *SpreadWindowAccumulator) UpdateSpotFuture(items []entity.FutureOperationEntity, now time.Time) {
	if len(items) == 0 {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	for _, item := range items {
		key := spotFutureOpportunityKey(item)
		state, ok := a.spotFutureWindows[key]
		if !ok {
			state = &spotFutureWindowState{windowStart: now}
			a.spotFutureWindows[key] = state
		}

		state.updateCount++
		itemTs := resolveEntityTimestamp(item.TimeStamp, now)

		if !state.hasEntry || item.SpreadPercentage > state.bestEntry.SpreadPercentage {
			state.bestEntry = item
			state.hasEntry = true
			state.entryAt = itemTs
		}

		if !state.hasExit || item.SpreadExitPercentage > state.bestExit.SpreadExitPercentage {
			state.bestExit = item
			state.hasExit = true
			state.exitAt = itemTs
		}

		if state.updateCount == 1 {
			state.maxVolume = item.Volume
			state.maxVolumeBestBuy = item.VolumeBestBuy
			state.maxVolumeBestSell = item.VolumeBestSell
		} else {
			if item.Volume > state.maxVolume {
				state.maxVolume = item.Volume
			}
			if item.VolumeBestBuy > state.maxVolumeBestBuy {
				state.maxVolumeBestBuy = item.VolumeBestBuy
			}
			if item.VolumeBestSell > state.maxVolumeBestSell {
				state.maxVolumeBestSell = item.VolumeBestSell
			}
		}

		if item.SpreadExitPercentage >= exitSpreadThreshold {
			recordScannerExitWindowHit(a.spotFutureExitHits, key, itemTs)
		}
	}
}

func (a *SpreadWindowAccumulator) UpdateFutureFuture(items []entity.FutureFutureOperationEntity, now time.Time) {
	if len(items) == 0 {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	for _, item := range items {
		key := futureFutureOpportunityKey(item)
		state, ok := a.futureFutureWindows[key]
		if !ok {
			state = &futureFutureWindowState{windowStart: now}
			a.futureFutureWindows[key] = state
		}

		state.updateCount++
		itemTs := resolveEntityTimestamp(item.TimeStamp, now)

		if !state.hasEntry || item.SpreadPercentage > state.bestEntry.SpreadPercentage {
			state.bestEntry = item
			state.hasEntry = true
			state.entryAt = itemTs
		}

		if !state.hasExit || item.SpreadExitPercentage > state.bestExit.SpreadExitPercentage {
			state.bestExit = item
			state.hasExit = true
			state.exitAt = itemTs
		}

		if state.updateCount == 1 {
			state.maxVolumeBestBuy = item.VolumeBestBuy
			state.maxVolumeBestSell = item.VolumeBestSell
		} else {
			if item.VolumeBestBuy > state.maxVolumeBestBuy {
				state.maxVolumeBestBuy = item.VolumeBestBuy
			}
			if item.VolumeBestSell > state.maxVolumeBestSell {
				state.maxVolumeBestSell = item.VolumeBestSell
			}
		}

		if item.SpreadExitPercentage >= exitSpreadThreshold {
			recordScannerExitWindowHit(a.futureFutureExitHits, key, itemTs)
		}
	}
}

func (a *SpreadWindowAccumulator) SnapshotSpotFutureExitHits(keys []string, now time.Time) map[string]int {
	if now.IsZero() {
		now = time.Now()
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	result := make(map[string]int, len(keys))
	for _, key := range keys {
		counter, ok := a.spotFutureExitHits[key]
		if !ok {
			continue
		}
		pruneScannerExitWindowCounter(counter, now)
		result[key] = len(counter.buckets)
	}

	return result
}

func (a *SpreadWindowAccumulator) SnapshotFutureFutureExitHits(keys []string, now time.Time) map[string]int {
	if now.IsZero() {
		now = time.Now()
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	result := make(map[string]int, len(keys))
	for _, key := range keys {
		counter, ok := a.futureFutureExitHits[key]
		if !ok {
			continue
		}
		pruneScannerExitWindowCounter(counter, now)
		result[key] = len(counter.buckets)
	}

	return result
}

func (a *SpreadWindowAccumulator) DrainSpotFuture(now time.Time) []entity.FutureOperationEntity {
	if now.IsZero() {
		now = time.Now()
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if len(a.spotFutureWindows) == 0 {
		return nil
	}

	result := make([]entity.FutureOperationEntity, 0, len(a.spotFutureWindows))
	for _, state := range a.spotFutureWindows {
		agg, ok := buildSpotFutureWindowAggregate(state, now)
		if !ok {
			continue
		}
		result = append(result, agg)
	}

	a.spotFutureWindows = make(map[string]*spotFutureWindowState)
	return result
}

func (a *SpreadWindowAccumulator) DrainFutureFuture(now time.Time) []entity.FutureFutureOperationEntity {
	if now.IsZero() {
		now = time.Now()
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if len(a.futureFutureWindows) == 0 {
		return nil
	}

	result := make([]entity.FutureFutureOperationEntity, 0, len(a.futureFutureWindows))
	for _, state := range a.futureFutureWindows {
		agg, ok := buildFutureFutureWindowAggregate(state, now)
		if !ok {
			continue
		}
		result = append(result, agg)
	}

	a.futureFutureWindows = make(map[string]*futureFutureWindowState)
	return result
}

func buildSpotFutureWindowAggregate(state *spotFutureWindowState, now time.Time) (entity.FutureOperationEntity, bool) {
	if state == nil || !state.hasEntry || !state.hasExit {
		return entity.FutureOperationEntity{}, false
	}

	windowStart := pkg.ToSaoPauloTime(state.windowStart)
	windowEnd := pkg.ToSaoPauloTime(now)
	entryAt := pkg.ToSaoPauloTime(state.entryAt)
	exitAt := pkg.ToSaoPauloTime(state.exitAt)

	entry := state.bestEntry
	exit := state.bestExit

	agg := entry
	agg.Spread = entry.Spread
	agg.SpreadPercentage = entry.SpreadPercentage
	agg.EntrySpotAsk = entry.EntrySpotAsk
	agg.EntryFutureBid = entry.EntryFutureBid
	agg.SpreadExit = exit.SpreadExit
	agg.SpreadExitPercentage = exit.SpreadExitPercentage
	agg.ExitSpotBid = exit.ExitSpotBid
	agg.ExitFutureAsk = exit.ExitFutureAsk
	agg.IsProfitable = agg.SpreadPercentage > 0 && agg.SpreadExitPercentage > 0

	agg.Volume = state.maxVolume
	agg.VolumeBestBuy = state.maxVolumeBestBuy
	agg.VolumeBestSell = state.maxVolumeBestSell

	agg.WindowStart = windowStart.Format(pkg.DEFAULT_DATE_TIME_FORMAT)
	agg.WindowEnd = windowEnd.Format(pkg.DEFAULT_DATE_TIME_FORMAT)
	agg.EntryBestAt = entryAt.Format(pkg.DEFAULT_DATE_TIME_FORMAT)
	agg.ExitBestAt = exitAt.Format(pkg.DEFAULT_DATE_TIME_FORMAT)
	agg.UpdateCount = state.updateCount
	agg.CreatedAt = entryAt.Format(pkg.DEFAULT_DATE_TIME_FORMAT)
	agg.TimeStamp = primitive.NewDateTimeFromTime(state.entryAt)

	return agg, true
}

func buildFutureFutureWindowAggregate(state *futureFutureWindowState, now time.Time) (entity.FutureFutureOperationEntity, bool) {
	if state == nil || !state.hasEntry || !state.hasExit {
		return entity.FutureFutureOperationEntity{}, false
	}

	windowStart := pkg.ToSaoPauloTime(state.windowStart)
	windowEnd := pkg.ToSaoPauloTime(now)
	entryAt := pkg.ToSaoPauloTime(state.entryAt)
	exitAt := pkg.ToSaoPauloTime(state.exitAt)

	entry := state.bestEntry
	exit := state.bestExit

	agg := entry
	agg.Spread = entry.Spread
	agg.SpreadPercentage = entry.SpreadPercentage
	agg.EntryBuyAsk = entry.EntryBuyAsk
	agg.EntrySellBid = entry.EntrySellBid
	agg.SpreadExit = exit.SpreadExit
	agg.SpreadExitPercentage = exit.SpreadExitPercentage
	agg.ExitBuyBid = exit.ExitBuyBid
	agg.ExitSellAsk = exit.ExitSellAsk
	agg.IsProfitable = agg.SpreadPercentage > 0 && agg.SpreadExitPercentage > 0

	agg.VolumeBestBuy = state.maxVolumeBestBuy
	agg.VolumeBestSell = state.maxVolumeBestSell

	agg.WindowStart = windowStart.Format(pkg.DEFAULT_DATE_TIME_FORMAT)
	agg.WindowEnd = windowEnd.Format(pkg.DEFAULT_DATE_TIME_FORMAT)
	agg.EntryBestAt = entryAt.Format(pkg.DEFAULT_DATE_TIME_FORMAT)
	agg.ExitBestAt = exitAt.Format(pkg.DEFAULT_DATE_TIME_FORMAT)
	agg.UpdateCount = state.updateCount
	agg.CreatedAt = entryAt.Format(pkg.DEFAULT_DATE_TIME_FORMAT)
	agg.TimeStamp = primitive.NewDateTimeFromTime(state.entryAt)

	return agg, true
}

func resolveEntityTimestamp(ts primitive.DateTime, fallback time.Time) time.Time {
	if ts == 0 {
		return fallback
	}

	return ts.Time()
}

func recordScannerWindowHit(store map[string]*scannerWindowCounter, key string, ts time.Time) {
	if key == "" {
		return
	}

	hourKey := ts.Unix() / 3600
	counter, ok := store[key]
	if !ok {
		counter = &scannerWindowCounter{buckets: make(map[int64]int)}
		store[key] = counter
	}

	counter.buckets[hourKey]++
	if counter.lastAt.IsZero() || ts.After(counter.lastAt) {
		counter.lastAt = ts
	}
	pruneScannerWindowCounter(counter, ts)
}

func recordScannerExitWindowHit(store map[string]*scannerExitWindowCounter, key string, ts time.Time) {
	if key == "" {
		return
	}

	bucketKey := ts.Unix() / int64(scannerExitBucketWindow/time.Second)
	counter, ok := store[key]
	if !ok {
		counter = &scannerExitWindowCounter{buckets: make(map[int64]struct{})}
		store[key] = counter
	}

	counter.buckets[bucketKey] = struct{}{}
	if counter.lastAt.IsZero() || ts.After(counter.lastAt) {
		counter.lastAt = ts
	}
	pruneScannerExitWindowCounter(counter, ts)
}

func pruneScannerWindowCounter(counter *scannerWindowCounter, now time.Time) {
	if counter == nil {
		return
	}

	cutoff := now.Add(-scannerHistoryWindow).Unix() / 3600
	for bucket := range counter.buckets {
		if bucket < cutoff {
			delete(counter.buckets, bucket)
		}
	}
}

func pruneScannerExitWindowCounter(counter *scannerExitWindowCounter, now time.Time) {
	if counter == nil {
		return
	}

	cutoff := now.Add(-scannerHistoryWindow).Unix() / int64(scannerExitBucketWindow/time.Second)
	for bucket := range counter.buckets {
		if bucket < cutoff {
			delete(counter.buckets, bucket)
		}
	}
}

func snapshotScannerWindowCounter(counter *scannerWindowCounter, now time.Time) ScannerInvertidaSummary {
	result := ScannerInvertidaSummary{HourlyCounts: make([]int, 4)}
	if counter == nil {
		return result
	}

	cutoff := now.Add(-scannerHistoryWindow).Unix() / 3600
	nowHour := now.Unix() / 3600
	for bucket, count := range counter.buckets {
		if bucket < cutoff {
			continue
		}
		result.Count += count
		bucketIdx := int(nowHour - bucket)
		if bucketIdx < 0 {
			continue
		}
		if bucketIdx >= len(result.HourlyCounts) {
			bucketIdx = len(result.HourlyCounts) - 1
		}
		result.HourlyCounts[len(result.HourlyCounts)-1-bucketIdx] += count
	}
	result.LastAt = counter.lastAt
	return result
}
