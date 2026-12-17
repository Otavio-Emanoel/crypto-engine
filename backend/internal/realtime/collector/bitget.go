package collector

import (
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
	"github.com/gorilla/websocket"
)

const (
	bitgetWSURL        = "wss://ws.bitget.com/v2/ws/public"
	bitgetPairsPerConn = 80
)

type bitgetSpotArg struct {
	InstType string `json:"instType"`
	Channel  string `json:"channel"`
	InstId   string `json:"instId"`
}

type bitgetWSMsgWithArg struct {
	Event  string          `json:"event"`
	Action string          `json:"action"`
	Arg    bitgetSpotArg   `json:"arg"`
	Data   json.RawMessage `json:"data"`
}

type bitgetSpotTickerData struct {
	InstId string     `json:"instId"`
	Bids   [][]string `json:"bids"`
	Asks   [][]string `json:"asks"`
	Ts     string     `json:"ts"`
}

type bitgetFutureTickerData struct {
	InstId string `json:"instId"`
	BidPr  string `json:"bidPr"`
	AskPr  string `json:"askPr"`
	BidSz  string `json:"bidSz"`
	AskSz  string `json:"askSz"`
	Ts     string `json:"ts"`
}

type BitgetCollector struct {
	stopCh  chan struct{}
	running bool
	mu      sync.Mutex
	conns   []*websocket.Conn
}

func NewBitgetCollector() *BitgetCollector {
	return &BitgetCollector{
		stopCh: make(chan struct{}),
		conns:  make([]*websocket.Conn, 0),
	}
}

func (b *BitgetCollector) Name() string {
	return constants.BIDGET
}

func (b *BitgetCollector) Start(out chan<- Tick) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.running {
		return nil
	}
	b.running = true
	b.stopCh = make(chan struct{})

	sd := NewSymbolDiscovery()

	// Fetch all SPOT pairs from REST API
	spotPairs, err := sd.BitgetSpotSymbols()
	if err != nil {
		pkg.LogE("[Bitget] ⛔ Failed to fetch spot symbols: %v - falling back to hardcoded pairs", err)
		spotPairs = []string{"BTCUSDT", "ETHUSDT", "BNBUSDT", "SOLUSDT", "XRPUSDT"}
	}
	pkg.LogI("[Bitget SPOT] Discovered %d active trading pairs", len(spotPairs))

	// Fetch all FUTURES pairs from REST API
	futuresPairs, err := sd.BitgetFuturesSymbols()
	if err != nil {
		pkg.LogE("[Bitget] ⛔ Failed to fetch futures symbols: %v - falling back to hardcoded pairs", err)
		futuresPairs = []string{"BTCUSDT", "ETHUSDT", "BNBUSDT", "SOLUSDT", "XRPUSDT"}
	}
	pkg.LogI("[Bitget FUTURES] Discovered %d active trading pairs", len(futuresPairs))

	// SPOT/FUTURES: sharding em múltiplas conexões para evitar limites da exchange.
	b.startConnectionPool("SPOT", "books1", spotPairs, out)
	b.startConnectionPool("USDT-FUTURES", "ticker", futuresPairs, out)

	return nil
}

func (b *BitgetCollector) startConnectionPool(instType string, channel string, pairs []string, out chan<- Tick) {
	if len(pairs) == 0 {
		return
	}

	numConns := (len(pairs) + bitgetPairsPerConn - 1) / bitgetPairsPerConn
	if numConns < 1 {
		numConns = 1
	}

	for connIdx := 0; connIdx < numConns; connIdx++ {
		start := connIdx * bitgetPairsPerConn
		end := start + bitgetPairsPerConn
		if end > len(pairs) {
			end = len(pairs)
		}
		if start >= len(pairs) {
			break
		}

		chunk := pairs[start:end]
		go b.runPooledStream(instType, channel, chunk, out, connIdx+1, numConns)
	}
}

func (b *BitgetCollector) runPooledStream(instType string, channel string, instIDs []string, out chan<- Tick, poolIdx int, poolSize int) {
	delay := 1 * time.Second
	marketType := "SPOT"
	if instType != "SPOT" {
		marketType = "FUTURE"
	}

	for {
		select {
		case <-b.stopCh:
			return
		default:
		}

		conn, _, err := websocket.DefaultDialer.Dial(bitgetWSURL, nil)
		if err != nil {
			pkg.LogE("[ ⛔ Realtime Bitget %s Pool %d/%d] Falha no dial: %v. Tentando denovo em %v", marketType, poolIdx, poolSize, err, delay)
			time.Sleep(delay)
			delay *= 2
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			continue
		}

		delay = 1 * time.Second

		b.mu.Lock()
		b.conns = append(b.conns, conn)
		b.mu.Unlock()

		args := make([]map[string]string, 0, len(instIDs))
		for _, instID := range instIDs {
			args = append(args, map[string]string{
				"instType": instType,
				"channel":  channel,
				"instId":   instID,
			})
		}

		subMsg := map[string]interface{}{
			"op":   "subscribe",
			"args": args,
		}
		_ = conn.WriteJSON(subMsg)

		pingDone := make(chan struct{})
		go func(c *websocket.Conn) {
			defer close(pingDone)
			ticker := time.NewTicker(25 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					if err := c.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
						return
					}
				case <-b.stopCh:
					return
				}
			}
		}(conn)

		b.readLoop(conn, marketType, out)
		conn.Close()
		<-pingDone
	}
}

func (b *BitgetCollector) runStream(instType string, channel string, instId string, out chan<- Tick) {
	delay := 1 * time.Second
	marketType := "SPOT"
	if instType != "SPOT" {
		marketType = "FUTURE"
	}

	for {
		select {
		case <-b.stopCh:
			return
		default:
		}

		conn, _, err := websocket.DefaultDialer.Dial(bitgetWSURL, nil)
		if err != nil {
			pkg.LogE("[Realtime Bitget %s] Falha no dial: %v. Tentando denovo em %v", marketType, err, delay)
			time.Sleep(delay)
			delay *= 2
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			continue
		}

		delay = 1 * time.Second
		pkg.LogI("[Realtime Bitget %s] Conectado", marketType)

		b.mu.Lock()
		b.conns = append(b.conns, conn)
		b.mu.Unlock()

		subMsg := map[string]interface{}{
			"op": "subscribe",
			"args": []map[string]string{
				{
					"instType": instType,
					"channel":  channel,
					"instId":   instId,
				},
			},
		}
		_ = conn.WriteJSON(subMsg)

		pingDone := make(chan struct{})
		go func(c *websocket.Conn) {
			defer close(pingDone)
			ticker := time.NewTicker(25 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					if err := c.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
						return
					}
				case <-b.stopCh:
					return
				}
			}
		}(conn)

		b.readLoop(conn, marketType, out)
		conn.Close()
		<-pingDone

	}
}

func (b *BitgetCollector) readLoop(conn *websocket.Conn, marketType string, out chan<- Tick) {
	for {
		select {
		case <-b.stopCh:
			return
		default:
		}

		_, message, err := conn.ReadMessage()
		if err != nil {
			return
		}

		if string(message) == "pong" {
			continue
		}

		var msg bitgetWSMsgWithArg
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}

		if msg.Action != "snapshot" && msg.Action != "update" {
			continue
		}

		// SPOT e FUTURES têm formatos diferentes
		if marketType == "SPOT" {
			b.parseSpotData(msg.Arg.InstId, msg.Data, out)
		} else {
			b.parseFutureData(msg.Data, out)
		}
	}
}

func (b *BitgetCollector) parseSpotData(spotInstId string, data json.RawMessage, out chan<- Tick) {
	var tickers []bitgetSpotTickerData
	if err := json.Unmarshal(data, &tickers); err != nil {
		return
	}

	if len(tickers) == 0 {
		return
	}

	for _, t := range tickers {

		// SPOT: bids[0][0] = best bid price, asks[0][0] = best ask price
		if len(t.Bids) == 0 || len(t.Asks) == 0 || len(t.Bids[0]) < 2 || len(t.Asks[0]) < 2 {
			continue
		}

		bid := pkg.ParseFloat64(t.Bids[0][0])
		ask := pkg.ParseFloat64(t.Asks[0][0])
		bidQty := pkg.ParseFloat64(t.Bids[0][1])
		askQty := pkg.ParseFloat64(t.Asks[0][1])

		if bid <= 0 || ask <= 0 {
			continue
		}

		// ── Normalização do símbolo ──
		normalized := NormalizeSymbol(spotInstId, constants.BIDGET, "SPOT")

		if normalized == "" {
			continue
		}

		// ── Validação de preços para detectar corrupção de dados ──
		validator := NewPriceValidator(normalized, constants.BIDGET, "SPOT")
		if isValid, _ := validator.ValidatePrice(bid, ask, t.Bids[0][0], t.Asks[0][0]); !isValid {
			continue
		}

		// ── Timestamp ──
		ts := time.Now().UnixMilli()
		if t.Ts != "" {
			if parsed, err := strconv.ParseInt(t.Ts, 10, 64); err == nil && parsed > 0 {
				ts = parsed
			}
		}

		tick := Tick{
			Exchange:   constants.BIDGET,
			Symbol:     normalized,
			RawSymbol:  spotInstId,
			MarketType: "SPOT",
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

func (b *BitgetCollector) parseFutureData(data json.RawMessage, out chan<- Tick) {
	var tickers []bitgetFutureTickerData
	if err := json.Unmarshal(data, &tickers); err != nil {
		return
	}

	for _, t := range tickers {
		bid := pkg.ParseFloat64(t.BidPr)
		ask := pkg.ParseFloat64(t.AskPr)
		bidQty := pkg.ParseFloat64(t.BidSz)
		askQty := pkg.ParseFloat64(t.AskSz)

		if bid <= 0 || ask <= 0 || t.InstId == "" {
			continue
		}

		// ── Normalização do símbolo ──
		normalized := NormalizeSymbol(t.InstId, constants.BIDGET, "FUTURE")
		if normalized == "" {
			continue
		}

		// ── Validação de preços para detectar corrupção de dados ──
		validator := NewPriceValidator(normalized, constants.BIDGET, "FUTURE")
		if isValid, _ := validator.ValidatePrice(bid, ask, t.BidPr, t.AskPr); !isValid {
			continue
		}

		// ── Timestamp ──
		ts := time.Now().UnixMilli()
		if t.Ts != "" {
			if parsed, err := strconv.ParseInt(t.Ts, 10, 64); err == nil && parsed > 0 {
				ts = parsed
			}
		}

		tick := Tick{
			Exchange:   constants.BIDGET,
			Symbol:     normalized,
			RawSymbol:  t.InstId,
			MarketType: "FUTURE",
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

func (b *BitgetCollector) Stop() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.running {
		return nil
	}

	close(b.stopCh)
	for _, conn := range b.conns {
		if conn != nil {
			conn.Close()
		}
	}
	b.running = false
	return nil
}
