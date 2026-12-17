package future

import (
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/internal/entity"
)

const scannerRealtimeCacheMaxAge = 5 * time.Minute

// RealtimeCache stores the latest computed future arbitrage results in memory.
// This avoids MongoDB round-trips and enables sub-second refresh for the frontend.
type RealtimeCache struct {
	mu sync.RWMutex

	// Latest spot x future results (includes cross-exchange)
	spotFutureResults []entity.FutureOperationEntity
	spotFutureTime    time.Time

	// Latest future x future results
	futureFutureResults []entity.FutureFutureOperationEntity
	futureFutureTime    time.Time
}

var (
	realtimeCache     *RealtimeCache
	realtimeCacheOnce sync.Once
)

// GetRealtimeCache returns the singleton realtime cache.
func GetRealtimeCache() *RealtimeCache {
	realtimeCacheOnce.Do(func() {
		realtimeCache = &RealtimeCache{}
	})
	return realtimeCache
}

// UpdateSpotFuture stores the latest spot x future results.
func (rc *RealtimeCache) UpdateSpotFuture(results []entity.FutureOperationEntity) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	rc.spotFutureResults = results
	rc.spotFutureTime = time.Now()
}

// UpdateFutureFuture stores the latest future x future results.
func (rc *RealtimeCache) UpdateFutureFuture(results []entity.FutureFutureOperationEntity) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	rc.futureFutureResults = results
	rc.futureFutureTime = time.Now()
}

// GetSpotFuture returns the latest spot x future results.
// Returns nil if data is older than maxAge.
func (rc *RealtimeCache) GetSpotFuture(maxAge time.Duration) []entity.FutureOperationEntity {
	rc.mu.RLock()
	defer rc.mu.RUnlock()

	if time.Since(rc.spotFutureTime) > maxAge {
		return nil
	}

	// Return a copy to avoid race conditions
	result := make([]entity.FutureOperationEntity, len(rc.spotFutureResults))
	copy(result, rc.spotFutureResults)
	return result
}

// GetFutureFuture returns the latest future x future results.
// Returns nil if data is older than maxAge.
func (rc *RealtimeCache) GetFutureFuture(maxAge time.Duration) []entity.FutureFutureOperationEntity {
	rc.mu.RLock()
	defer rc.mu.RUnlock()

	if time.Since(rc.futureFutureTime) > maxAge {
		return nil
	}

	// Return a copy to avoid race conditions
	result := make([]entity.FutureFutureOperationEntity, len(rc.futureFutureResults))
	copy(result, rc.futureFutureResults)
	return result
}

// FilterSpotFuture returns filtered results from the cache.
func (rc *RealtimeCache) FilterSpotFuture(
	exchanges []string,
	strategies []string,
	spreadPercentageMin *float64,
	volumeMin *float64,
) []entity.FutureOperationEntity {
	all := rc.GetSpotFuture(scannerRealtimeCacheMaxAge)
	if all == nil {
		return nil
	}

	var result []entity.FutureOperationEntity
	for _, item := range all {
		// Exchange filter (also match cross-exchange "Binance->Gate.io")
		if len(exchanges) > 0 {
			matched := false
			for _, ex := range exchanges {
				if ex == "" {
					continue
				}
				if item.Exchange == ex {
					matched = true
					break
				}
				// Cross-exchange match
				if len(item.Exchange) > len(ex) {
					for _, c := range []string{"->", "<-"} {
						if contains(item.Exchange, ex, c) {
							matched = true
							break
						}
					}
				}
				if matched {
					break
				}
			}
			if !matched {
				continue
			}
		}

		// Strategy filter
		if len(strategies) > 0 {
			matched := false
			for _, s := range strategies {
				if s != "" && item.Strategy == s {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}

		// Spread filter
		if spreadPercentageMin != nil && item.SpreadPercentage < *spreadPercentageMin {
			continue
		}

		// Volume filter
		if volumeMin != nil && item.Volume < *volumeMin {
			continue
		}

		result = append(result, item)
	}

	return result
}

// FilterFutureFuture returns filtered future x future results from the cache.
func (rc *RealtimeCache) FilterFutureFuture(
	exchanges []string,
	spreadPercentageMin *float64,
) []entity.FutureFutureOperationEntity {
	all := rc.GetFutureFuture(scannerRealtimeCacheMaxAge)
	if all == nil {
		return nil
	}

	var result []entity.FutureFutureOperationEntity
	for _, item := range all {
		// Exchange filter
		if len(exchanges) > 0 {
			matched := false
			for _, ex := range exchanges {
				if ex == "" {
					continue
				}
				if item.BuyExchange == ex || item.SellExchange == ex {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}

		// Spread filter
		if spreadPercentageMin != nil && item.SpreadPercentage < *spreadPercentageMin {
			continue
		}

		result = append(result, item)
	}

	return result
}

func contains(s, substr, sep string) bool {
	return len(s) >= len(substr) && (s == substr ||
		(len(s) > len(substr)+len(sep) && (s[:len(substr)+len(sep)] == substr+sep || s[len(s)-len(substr)-len(sep):] == sep+substr)))
}
