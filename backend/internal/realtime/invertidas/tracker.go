package invertidas

import (
	"sync"
	"time"
)

const maxWindow = 6 * time.Hour

type event struct {
	ts       time.Time
	inverted bool
	exitHit  bool
}

type state struct {
	lastSign   int // 1 = positive, -1 = negative, 0 = unknown
	lastFlipAt time.Time
	lastDurSec int64
	events     []event
}

// Summary holds inversion counts across standard time windows.
type Summary struct {
	TotalEntries          int
	TotalExits            int
	InvertedCount         int
	Invertidas4h          int
	ExitSpreadHits4h      int
	LastInvertidaAt       int64
	LastInvertidaDurSec   int64
	ByInterval            map[string]IntervalCount
}

type IntervalCount struct {
	TotalEntries  int
	TotalExits    int
	InvertedCount int
}

// Tracker records spread sign transitions in memory across 1h/2h/4h/6h windows.
type Tracker struct {
	mu     sync.RWMutex
	byCode map[string]*state
}

func NewTracker() *Tracker {
	return &Tracker{
		byCode: make(map[string]*state),
	}
}

// Observe records the latest entry and exit spread for an opportunity code.
func (t *Tracker) Observe(code string, entrySpread, exitSpread float64, now time.Time) {
	sign := 0
	if entrySpread > 0 {
		sign = 1
	} else if entrySpread < 0 {
		sign = -1
	}

	exitHit := exitSpread >= 1.5

	t.mu.Lock()
	defer t.mu.Unlock()

	st, ok := t.byCode[code]
	if !ok {
		st = &state{lastSign: sign}
		t.byCode[code] = st
		return
	}

	flipped := st.lastSign != 0 && sign != 0 && st.lastSign != sign
	if flipped || exitHit {
		if flipped {
			if !st.lastFlipAt.IsZero() {
				st.lastDurSec = int64(now.Sub(st.lastFlipAt).Seconds())
			}
			st.lastFlipAt = now
		}
		st.events = append(st.events, event{
			ts:       now,
			inverted: flipped,
			exitHit:  exitHit,
		})
	}
	if sign != 0 {
		st.lastSign = sign
	}

	// Prune events older than 6h
	cutoff := now.Add(-maxWindow)
	pruneIdx := 0
	for pruneIdx < len(st.events) && st.events[pruneIdx].ts.Before(cutoff) {
		pruneIdx++
	}
	if pruneIdx > 0 {
		st.events = st.events[pruneIdx:]
	}
}

// GetSummary returns aggregated inversion counts for a given opportunity code.
func (t *Tracker) GetSummary(code string, now time.Time) Summary {
	t.mu.RLock()
	defer t.mu.RUnlock()

	res := Summary{
		ByInterval: map[string]IntervalCount{
			"1h": {},
			"2h": {},
			"4h": {},
			"6h": {},
		},
	}

	st, ok := t.byCode[code]
	if !ok {
		return res
	}

	if !st.lastFlipAt.IsZero() {
		res.LastInvertidaAt = st.lastFlipAt.UnixMilli()
		res.LastInvertidaDurSec = st.lastDurSec
	}

	windows := []struct {
		key string
		dur time.Duration
	}{
		{"1h", 1 * time.Hour},
		{"2h", 2 * time.Hour},
		{"4h", 4 * time.Hour},
		{"6h", 6 * time.Hour},
	}

	for _, ev := range st.events {
		age := now.Sub(ev.ts)
		if age > maxWindow {
			continue
		}
		if ev.inverted {
			res.InvertedCount++
			res.TotalEntries++
		}
		if ev.exitHit {
			res.TotalExits++
		}
		for _, w := range windows {
			if age <= w.dur {
				ic := res.ByInterval[w.key]
				if ev.inverted {
					ic.InvertedCount++
					ic.TotalEntries++
				}
				if ev.exitHit {
					ic.TotalExits++
				}
				res.ByInterval[w.key] = ic
			}
		}
	}

	if c4, ok := res.ByInterval["4h"]; ok {
		res.Invertidas4h = c4.InvertedCount
		res.ExitSpreadHits4h = c4.TotalExits
	}

	return res
}
