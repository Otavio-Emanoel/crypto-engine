package collector

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
	"github.com/gorilla/websocket"
)

const (
	gateioSpotWSURL           = "wss://api.gateio.ws/ws/v4/"
	gateioFutureWSURL         = "wss://fx-ws.gateio.ws/v4/ws/usdt"
	gateioSpotPairsPerConn    = 200
	gateioFuturesPairsPerConn = 120
)

type gateioWSMsg struct {
	Time    int64           `json:"time"`
	TimeMs  int64           `json:"time_ms"`
	Channel string          `json:"channel"`
	Event   string          `json:"event"`
	Result  json.RawMessage `json:"result"`
	Data    json.RawMessage `json:"data"`
}

type gateioSpotResult struct {
	CurrencyPair string          `json:"currency_pair"`
	Symbol       string          `json:"s"`
	Ask          json.RawMessage `json:"a"`
	Bid          json.RawMessage `json:"b"`
	AskQty       json.RawMessage `json:"A"`
	BidQty       json.RawMessage `json:"B"`
	UpdateTime   int64           `json:"t"`
}

type gateioFutureResult struct {
	Contract string          `json:"contract"`
	Symbol   string          `json:"s"`
	Bid1     json.RawMessage `json:"b"`
	Ask1     json.RawMessage `json:"a"`
	BidSize  json.RawMessage `json:"B"`
	AskSize  json.RawMessage `json:"A"`
	UpdateTs int64           `json:"t"`
	EventTs  int64           `json:"E"`
}

func parseGateFloat(raw json.RawMessage) float64 {
	if len(raw) == 0 {
		return 0
	}

	var strVal string
	if err := json.Unmarshal(raw, &strVal); err == nil {
		return pkg.ParseFloat64(strVal)
	}

	var numVal float64
	if err := json.Unmarshal(raw, &numVal); err == nil {
		return numVal
	}

	return 0
}

func gatePayload(msg gateioWSMsg) json.RawMessage {
	if len(msg.Result) > 0 {
		return msg.Result
	}
	return msg.Data
}

type GateIOCollector struct {
	stopCh  chan struct{}
	running bool
	mu      sync.Mutex
	spot    *websocket.Conn
	fut     *websocket.Conn
	conns   []*websocket.Conn
}

func NewGateIOCollector() *GateIOCollector {
	return &GateIOCollector{
		stopCh: make(chan struct{}),
		conns:  make([]*websocket.Conn, 0),
	}
}

func (g *GateIOCollector) Name() string {
	return constants.GATE_IO
}

func (g *GateIOCollector) Start(out chan<- Tick) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.running {
		return nil
	}
	g.running = true
	g.stopCh = make(chan struct{})

	sd := NewSymbolDiscovery()
	spotPairs, err := sd.GateIOSpotSymbols()
	if err != nil {
		spotPairs = []string{
			"BNB_USDT",
			"SOL_USDT",
			"XRP_USDT",
			"LINK-USD",
			"DOGE-USD",
			"DOT-USD",
		}
	}
	g.startSpotPool(spotPairs, out)

	futuresPairs, err := sd.GateIOFuturesSymbols()
	if err != nil {
		futuresPairs = []string{
			"BNB_USDT",
			"SOL_USDT",
			"XRP_USDT",
			"LINK-USD",
			"DOGE-USD",
			"DOT-USD",
		}
	}

	g.startFuturesPool(futuresPairs, out)

	return nil
}

func (g *GateIOCollector) startSpotPool(pairs []string, out chan<- Tick) {
	if len(pairs) == 0 {
		return
	}

	numConns := (len(pairs) + gateioSpotPairsPerConn - 1) / gateioSpotPairsPerConn
	if numConns < 1 {
		numConns = 1
	}

	for connIdx := 0; connIdx < numConns; connIdx++ {
		start := connIdx * gateioSpotPairsPerConn
		end := start + gateioSpotPairsPerConn
		if end > len(pairs) {
			end = len(pairs)
		}
		if start >= len(pairs) {
			break
		}

		chunk := pairs[start:end]
		go g.runStream(gateioSpotWSURL, "spot.book_ticker", chunk, "SPOT", out)
	}
}

func (g *GateIOCollector) startFuturesPool(pairs []string, out chan<- Tick) {
	if len(pairs) == 0 {
		return
	}

	numConns := (len(pairs) + gateioFuturesPairsPerConn - 1) / gateioFuturesPairsPerConn
	if numConns < 1 {
		numConns = 1
	}

	for connIdx := 0; connIdx < numConns; connIdx++ {
		start := connIdx * gateioFuturesPairsPerConn
		end := start + gateioFuturesPairsPerConn
		if end > len(pairs) {
			end = len(pairs)
		}
		if start >= len(pairs) {
			break
		}

		chunk := pairs[start:end]
		go g.runStream(gateioFutureWSURL, "futures.book_ticker", chunk, "FUTURE", out)
	}
}

func (g *GateIOCollector) runStream(wsURL string, channel string, payload []string, marketType string, out chan<- Tick) {
	delay := 1 * time.Second

	for {
		select {
		case <-g.stopCh:
			return
		default:
		}

		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			time.Sleep(delay)
			delay *= 2
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			continue
		}

		delay = 1 * time.Second

		g.mu.Lock()
		g.conns = append(g.conns, conn)
		if marketType == "SPOT" {
			g.spot = conn
		} else {
			g.fut = conn
		}
		g.mu.Unlock()

		subMsg := map[string]interface{}{
			"time":    time.Now().Unix(),
			"channel": channel,
			"event":   "subscribe",
			"payload": payload,
		}
		_ = conn.WriteJSON(subMsg)

		pingDone := make(chan struct{})
		go func(c *websocket.Conn) {
			defer close(pingDone)
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					pingChannel := "spot.ping"
					if marketType == "FUTURE" {
						pingChannel = "futures.ping"
					}
					ping := map[string]interface{}{
						"time":    time.Now().Unix(),
						"channel": pingChannel,
					}
					if err := c.WriteJSON(ping); err != nil {
						return
					}
				case <-g.stopCh:
					return
				}
			}
		}(conn)

		g.readLoop(conn, marketType, channel, out)
		conn.Close()
		<-pingDone

	}
}

func (g *GateIOCollector) readLoop(conn *websocket.Conn, marketType string, expectedChannel string, out chan<- Tick) {
	for {
		select {
		case <-g.stopCh:
			return
		default:
		}

		_, message, err := conn.ReadMessage()
		if err != nil {
			return
		}

		var msg gateioWSMsg
		if err := json.Unmarshal(message, &msg); err != nil || msg.Channel != expectedChannel || msg.Event != "update" {
			continue
		}

		exchangeTs := time.Now().UnixMilli()
		if msg.TimeMs > 0 {
			exchangeTs = msg.TimeMs
		} else if msg.Time > 0 {
			exchangeTs = msg.Time * 1000
		}

		if marketType == "SPOT" {
			payload := gatePayload(msg)
			if len(payload) == 0 {
				continue
			}

			var ticker gateioSpotResult
			if err := json.Unmarshal(payload, &ticker); err != nil {
				continue
			}

			rawSymbol := ticker.CurrencyPair
			if rawSymbol == "" {
				rawSymbol = ticker.Symbol
			}
			if rawSymbol == "" {
				continue
			}

			// Gate.io book_ticker: b/a são preços e B/A são quantidades.
			bid := parseGateFloat(ticker.Bid)
			ask := parseGateFloat(ticker.Ask)
			bidQty := parseGateFloat(ticker.BidQty)
			askQty := parseGateFloat(ticker.AskQty)
			if bid <= 0 || ask <= 0 {
				continue
			}

			normalized := NormalizeSymbol(rawSymbol, constants.GATE_IO, marketType)
			if normalized == "" {
				continue
			}

			// ── Validação de preços para detectar corrupção de dados ──
			validator := NewPriceValidator(normalized, constants.GATE_IO, marketType)
			bidStr := string(ticker.Bid)
			askStr := string(ticker.Ask)
			if isValid, _ := validator.ValidatePrice(bid, ask, bidStr, askStr); !isValid {
				continue
			}

			ts := exchangeTs
			if ticker.UpdateTime > 0 {
				ts = ticker.UpdateTime
			}

			tick := Tick{
				Exchange:   constants.GATE_IO,
				Symbol:     normalized,
				RawSymbol:  rawSymbol,
				MarketType: marketType,
				Bid:        bid,
				Ask:        ask,
				BidQty:     bidQty,
				AskQty:     askQty,
				Ts:         ts,
			}
			select {
			case out <- tick:
			default:
			}
		} else {
			payload := gatePayload(msg)
			if len(payload) == 0 {
				continue
			}

			var tickers []gateioFutureResult
			if err := json.Unmarshal(payload, &tickers); err != nil {
				var single gateioFutureResult
				if err2 := json.Unmarshal(payload, &single); err2 != nil {
					continue
				}
				tickers = []gateioFutureResult{single}
			}

			for _, t := range tickers {
				symbol := t.Contract
				if symbol == "" {
					symbol = t.Symbol
				}

				bid := parseGateFloat(t.Bid1)
				ask := parseGateFloat(t.Ask1)
				bidQty := parseGateFloat(t.BidSize)
				askQty := parseGateFloat(t.AskSize)
				if symbol == "" || bid <= 0 || ask <= 0 {
					continue
				}

				if !IsPerpetualContract(symbol, constants.GATE_IO) {
					continue
				}

				normalized := NormalizeSymbol(symbol, constants.GATE_IO, marketType)
				if normalized == "" {
					continue
				}

				// ── Validação de preços para detectar corrupção de dados ──
				validator := NewPriceValidator(normalized, constants.GATE_IO, marketType)
				// t.Bid1 e t.Ask1 são json.RawMessage, converter para string
				bid1Str := string(t.Bid1)
				ask1Str := string(t.Ask1)
				if isValid, _ := validator.ValidatePrice(bid, ask, bid1Str, ask1Str); !isValid {
					continue
				}

				ts := exchangeTs
				if t.UpdateTs > 0 {
					ts = t.UpdateTs
				} else if t.EventTs > 0 {
					ts = t.EventTs
				}

				tick := Tick{
					Exchange:   constants.GATE_IO,
					Symbol:     normalized,
					RawSymbol:  symbol,
					MarketType: marketType,
					Bid:        bid,
					Ask:        ask,
					BidQty:     bidQty,
					AskQty:     askQty,
					Ts:         ts,
				}
				select {
				case out <- tick:
				default:
				}
			}
		}
	}
}

func (g *GateIOCollector) Stop() error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if !g.running {
		return nil
	}

	close(g.stopCh)
	for _, conn := range g.conns {
		if conn != nil {
			conn.Close()
		}
	}
	g.running = false
	return nil
}
