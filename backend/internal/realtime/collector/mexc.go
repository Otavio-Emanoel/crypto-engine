package collector

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
	"github.com/gorilla/websocket"
)

const (
	mexcSpotWSURL                    = "wss://wbs.mexc.com/ws"
	mexcFutureWSURL                  = "wss://contract.mexc.com/edge"
	mexcSpotPairsPerConn             = 30
	mexcFuturePairsPerConn           = 30
	mexcSpotImmediateChangeThreshold = 0.003
	mexcSpotConfirmChangeThreshold   = 0.0015
	mexcSpotPendingConfirmAge        = 900 * time.Millisecond
	mexcSpotPendingConfirmCount      = 3
	mexcSpotStaleAcceptAfter         = 15 * time.Second
)

type mexcSpotBookLevel struct {
	Price    string `json:"price"`
	Quantity string `json:"quantity"`
}

type mexcSpotBookMsg struct {
	Channel           string          `json:"channel"`
	C                 string          `json:"c"`
	Symbol            string          `json:"symbol"`
	S                 string          `json:"s"`
	SendTime          int64           `json:"sendtime"`
	SendTime2         int64           `json:"sendTime"`
	Timestamp         int64           `json:"t"`
	Data              json.RawMessage `json:"d"`
	PublicLimitDepths struct {
		AsksList []mexcSpotBookLevel `json:"asksList"`
		BidsList []mexcSpotBookLevel `json:"bidsList"`
	} `json:"publiclimitdepths"`
	PublicBookTicker struct {
		BidPrice    string `json:"bidprice"`
		BidPrice2   string `json:"bidPrice"`
		BidQuantity string `json:"bidquantity"`
		AskPrice    string `json:"askprice"`
		AskPrice2   string `json:"askPrice"`
		AskQuantity string `json:"askquantity"`
	} `json:"publicbookticker"`
}

type mexcSpotBookTickerData struct {
	Symbol      string `json:"s"`
	Symbol2     string `json:"symbol"`
	Bid         string `json:"b"`
	BidPrice    string `json:"bidPrice"`
	BidPrice2   string `json:"bidprice"`
	BidQuantity string `json:"B"`
	Ask         string `json:"a"`
	AskPrice    string `json:"askPrice"`
	AskPrice2   string `json:"askprice"`
	AskQuantity string `json:"A"`
}

type mexcSpotDepthData struct {
	Asks [][]string `json:"asks"`
	Bids [][]string `json:"bids"`
}

type mexcFutureDepthMsg struct {
	Channel string `json:"channel"`
	Symbol  string `json:"symbol"`
	Data    struct {
		Asks json.RawMessage `json:"asks"`
		Bids json.RawMessage `json:"bids"`
	} `json:"data"`
	Timestamp int64 `json:"ts"`
}

type mexcSpotPriceGuard struct {
	Bid          float64
	Ask          float64
	UpdatedAt    time.Time
	PendingBid   float64
	PendingAsk   float64
	PendingSince time.Time
	PendingCount int
}

type MEXCCollector struct {
	stopCh     chan struct{}
	running    bool
	mu         sync.Mutex
	conns      []*websocket.Conn
	spotGuards map[string]*mexcSpotPriceGuard
}

func NewMEXCCollector() *MEXCCollector {
	return &MEXCCollector{
		stopCh:     make(chan struct{}),
		conns:      make([]*websocket.Conn, 0),
		spotGuards: make(map[string]*mexcSpotPriceGuard),
	}
}

func (m *MEXCCollector) Name() string {
	return constants.MEXC
}

func (m *MEXCCollector) Start(out chan<- Tick) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return nil
	}
	m.running = true
	m.stopCh = make(chan struct{})
	m.conns = make([]*websocket.Conn, 0)
	m.spotGuards = make(map[string]*mexcSpotPriceGuard)

	sd := NewSymbolDiscovery()
	spotSymbols, err := sd.MEXCSpotSymbols()
	if err != nil {
		spotSymbols = []string{"BTCUSDT", "ETHUSDT", "SOLUSDT"}
	}

	if len(spotSymbols) > 0 {
		numConns := (len(spotSymbols) + mexcSpotPairsPerConn - 1) / mexcSpotPairsPerConn
		if numConns < 1 {
			numConns = 1
		}
		for connIdx := 0; connIdx < numConns; connIdx++ {
			start := connIdx * mexcSpotPairsPerConn
			end := start + mexcSpotPairsPerConn
			if end > len(spotSymbols) {
				end = len(spotSymbols)
			}
			if start >= len(spotSymbols) {
				break
			}

			chunk := spotSymbols[start:end]
			go m.runSpotStream(chunk, out, connIdx+1, numConns)
		}
	}

	futureSymbols, err := sd.MEXCFuturesSymbols()
	if err != nil {
		futureSymbols = []string{"BTC_USDT", "ETH_USDT", "SOL_USDT"}
	}

	if len(futureSymbols) > 0 {
		numConns := (len(futureSymbols) + mexcFuturePairsPerConn - 1) / mexcFuturePairsPerConn
		if numConns < 1 {
			numConns = 1
		}
		for connIdx := 0; connIdx < numConns; connIdx++ {
			start := connIdx * mexcFuturePairsPerConn
			end := start + mexcFuturePairsPerConn
			if end > len(futureSymbols) {
				end = len(futureSymbols)
			}
			if start >= len(futureSymbols) {
				break
			}

			chunk := futureSymbols[start:end]
			go m.runFutureStream(chunk, out, connIdx+1, numConns)
		}
	}

	return nil
}

func (m *MEXCCollector) runSpotStream(symbols []string, out chan<- Tick, poolIdx int, poolSize int) {
	delay := 1 * time.Second

	for {
		select {
		case <-m.stopCh:
			return
		default:
		}

		conn, _, err := websocket.DefaultDialer.Dial(mexcSpotWSURL, nil)
		if err != nil {
			time.Sleep(delay)
			delay *= 2
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			continue
		}

		delay = 1 * time.Second

		m.mu.Lock()
		m.conns = append(m.conns, conn)
		m.mu.Unlock()

		for _, symbol := range symbols {
			subMsg := map[string]interface{}{
				"method": "SUBSCRIPTION",
				"params": []string{fmt.Sprintf("spot@public.bookTicker.v3.api@%s", symbol)},
			}
			if err := conn.WriteJSON(subMsg); err != nil {
				break
			}
			time.Sleep(15 * time.Millisecond)
		}

		pingDone := make(chan struct{})
		go func(c *websocket.Conn) {
			defer close(pingDone)
			ticker := time.NewTicker(20 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					if err := c.WriteJSON(map[string]string{"method": "PING"}); err != nil {
						return
					}
				case <-m.stopCh:
					return
				}
			}
		}(conn)

		m.readSpotLoop(conn, out)
		conn.Close()
		<-pingDone

	}
}

func (m *MEXCCollector) runFutureStream(symbols []string, out chan<- Tick, poolIdx int, poolSize int) {
	delay := 1 * time.Second

	for {
		select {
		case <-m.stopCh:
			return
		default:
		}

		conn, _, err := websocket.DefaultDialer.Dial(mexcFutureWSURL, nil)
		if err != nil {
			time.Sleep(delay)
			delay *= 2
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			continue
		}

		delay = 1 * time.Second

		m.mu.Lock()
		m.conns = append(m.conns, conn)
		m.mu.Unlock()

		for _, symbol := range symbols {
			subMsg := map[string]interface{}{
				"method": "sub.depth.full",
				"param": map[string]interface{}{
					"symbol": symbol,
					"limit":  20,
				},
			}
			if err := conn.WriteJSON(subMsg); err != nil {
				break
			}
			time.Sleep(15 * time.Millisecond)
		}

		pingDone := make(chan struct{})
		go func(c *websocket.Conn) {
			defer close(pingDone)
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					if err := c.WriteJSON(map[string]string{"method": "ping"}); err != nil {
						return
					}
				case <-m.stopCh:
					return
				}
			}
		}(conn)

		m.readFutureLoop(conn, out)
		conn.Close()
		<-pingDone

	}
}

func (m *MEXCCollector) readSpotLoop(conn *websocket.Conn, out chan<- Tick) {
	for {
		select {
		case <-m.stopCh:
			return
		default:
		}

		msgType, message, err := conn.ReadMessage()
		if err != nil {
			return
		}

		payload := message
		if msgType == websocket.BinaryMessage {
			if decompressed, ok := decompressGzip(message); ok {
				payload = decompressed
			}
		}

		rawSymbol, bid, ask, bidQty, askQty, ts, ok := parseMEXCSpotPayload(payload)
		if !ok || rawSymbol == "" || bid <= 0 || ask <= 0 {
			continue
		}

		normalized := NormalizeSymbol(rawSymbol, constants.MEXC, "SPOT")
		if normalized == "" {
			continue
		}

		if !m.acceptSpotPrice(normalized, bid, ask, ts) {
			continue
		}

		// ── Validação de preços para detectar corrupção de dados ──
		validator := NewPriceValidator(normalized, constants.MEXC, "SPOT")
		if isValid, _ := validator.ValidatePrice(bid, ask, "", ""); !isValid {
			continue
		}

		tick := Tick{
			Exchange:   constants.MEXC,
			Symbol:     normalized,
			RawSymbol:  rawSymbol,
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

func (m *MEXCCollector) readFutureLoop(conn *websocket.Conn, out chan<- Tick) {
	for {
		select {
		case <-m.stopCh:
			return
		default:
		}

		_, message, err := conn.ReadMessage()
		if err != nil {
			return
		}

		var msg mexcFutureDepthMsg
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}
		if !strings.HasPrefix(msg.Channel, "push.depth") {
			continue
		}

		if msg.Symbol == "" || !IsPerpetualContract(msg.Symbol, constants.MEXC) {
			continue
		}

		bids := parseMEXCFutureLevel(msg.Data.Bids)
		asks := parseMEXCFutureLevel(msg.Data.Asks)
		bid, ask, bidQty, askQty := bestBidAskQtyFromLevels(bids, asks)
		if bid <= 0 || ask <= 0 {
			continue
		}

		normalized := NormalizeSymbol(msg.Symbol, constants.MEXC, "FUTURE")
		if normalized == "" {
			continue
		}

		// ── Validação de preços para detectar corrupção de dados ──
		validator := NewPriceValidator(normalized, constants.MEXC, "FUTURE")
		if isValid, _ := validator.ValidatePrice(bid, ask, "", ""); !isValid {
			continue
		}

		ts := msg.Timestamp
		if ts <= 0 {
			ts = time.Now().UnixMilli()
		}

		tick := Tick{
			Exchange:   constants.MEXC,
			Symbol:     normalized,
			RawSymbol:  msg.Symbol,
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

func (m *MEXCCollector) acceptSpotPrice(symbol string, bid, ask float64, ts int64) bool {
	now := time.Now()
	if ts > 0 {
		tsTime := time.UnixMilli(ts)
		if !tsTime.IsZero() {
			now = tsTime
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	guard := m.spotGuards[symbol]
	if guard == nil {
		m.spotGuards[symbol] = &mexcSpotPriceGuard{
			Bid:       bid,
			Ask:       ask,
			UpdatedAt: now,
		}
		return true
	}

	lastMid := midPrice(guard.Bid, guard.Ask)
	nextMid := midPrice(bid, ask)
	if lastMid <= 0 || nextMid <= 0 {
		return false
	}

	change := absRatio(nextMid, lastMid)
	if change <= mexcSpotImmediateChangeThreshold || now.Sub(guard.UpdatedAt) >= mexcSpotStaleAcceptAfter {
		guard.Bid = bid
		guard.Ask = ask
		guard.UpdatedAt = now
		guard.PendingBid = 0
		guard.PendingAsk = 0
		guard.PendingSince = time.Time{}
		guard.PendingCount = 0
		return true
	}

	pendingMid := midPrice(guard.PendingBid, guard.PendingAsk)
	if pendingMid <= 0 || absRatio(nextMid, pendingMid) > mexcSpotConfirmChangeThreshold {
		guard.PendingBid = bid
		guard.PendingAsk = ask
		guard.PendingSince = now
		guard.PendingCount = 1
		return false
	}

	guard.PendingBid = bid
	guard.PendingAsk = ask
	guard.PendingCount++
	if guard.PendingCount >= mexcSpotPendingConfirmCount || now.Sub(guard.PendingSince) >= mexcSpotPendingConfirmAge {
		guard.Bid = bid
		guard.Ask = ask
		guard.UpdatedAt = now
		guard.PendingBid = 0
		guard.PendingAsk = 0
		guard.PendingSince = time.Time{}
		guard.PendingCount = 0
		return true
	}

	return false
}

func midPrice(bid, ask float64) float64 {
	if bid <= 0 || ask <= 0 {
		return 0
	}
	return (bid + ask) / 2
}

func absRatio(value, reference float64) float64 {
	if reference <= 0 {
		return 0
	}
	if value > reference {
		return (value - reference) / reference
	}
	return (reference - value) / reference
}

func (m *MEXCCollector) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return nil
	}

	close(m.stopCh)
	for _, c := range m.conns {
		if c != nil {
			c.Close()
		}
	}
	m.conns = nil
	m.running = false
	return nil
}

func decompressGzip(payload []byte) ([]byte, bool) {
	r, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return nil, false
	}
	defer r.Close()

	decoded, err := io.ReadAll(r)
	if err != nil {
		return nil, false
	}
	return decoded, true
}

func parseMEXCSpotPayload(payload []byte) (string, float64, float64, float64, float64, int64, bool) {
	if channel, asks, bids := parseMEXCSpotPBDepth(payload); channel != "" && (len(asks) > 0 || len(bids) > 0) {
		if !strings.HasPrefix(channel, "spot@public.limit.depth.v3.api.pb@") {
			return "", 0, 0, 0, 0, 0, false
		}
		symbol := symbolFromMEXCSpotChannel(channel)
		bid, ask, bidQty, askQty := bestBidAskQtyFromLevels(bids, asks)
		if symbol == "" || bid <= 0 || ask <= 0 {
			return "", 0, 0, 0, 0, 0, false
		}
		return symbol, bid, ask, bidQty, askQty, time.Now().UnixMilli(), true
	}

	var msg mexcSpotBookMsg
	if err := json.Unmarshal(payload, &msg); err != nil {
		return "", 0, 0, 0, 0, 0, false
	}

	channel := strings.TrimSpace(msg.Channel)
	if channel == "" {
		channel = strings.TrimSpace(msg.C)
	}
	if strings.EqualFold(channel, "PONG") {
		return "", 0, 0, 0, 0, 0, false
	}
	if channel != "" &&
		!strings.HasPrefix(channel, "spot@public.bookTicker.v3.api") &&
		!strings.HasPrefix(channel, "spot@public.limit.depth.v3.api") {
		return "", 0, 0, 0, 0, 0, false
	}

	symbol := strings.TrimSpace(msg.Symbol)
	if symbol == "" {
		symbol = strings.TrimSpace(msg.S)
	}
	if symbol == "" {
		symbol = symbolFromMEXCSpotChannel(channel)
	}

	if strings.HasPrefix(channel, "spot@public.bookTicker.v3.api") {
		bid, ask, bidQty, askQty := parseMEXCSpotBookTicker(msg.Data, msg.PublicBookTicker)
		if symbol == "" {
			var data mexcSpotBookTickerData
			if err := json.Unmarshal(msg.Data, &data); err == nil {
				symbol = strings.TrimSpace(data.Symbol)
				if symbol == "" {
					symbol = strings.TrimSpace(data.Symbol2)
				}
			}
		}
		if symbol == "" || bid <= 0 || ask <= 0 {
			return "", 0, 0, 0, 0, 0, false
		}

		ts := msg.SendTime
		if ts <= 0 {
			ts = msg.SendTime2
		}
		if ts <= 0 {
			ts = msg.Timestamp
		}
		if ts <= 0 {
			ts = time.Now().UnixMilli()
		}
		return symbol, bid, ask, bidQty, askQty, ts, true
	}

	var depthData mexcSpotDepthData
	if len(msg.Data) > 0 {
		_ = json.Unmarshal(msg.Data, &depthData)
	}
	bids := parseMEXCSpotStringLevels(depthData.Bids)
	asks := parseMEXCSpotStringLevels(depthData.Asks)
	if len(bids) == 0 && len(asks) == 0 {
		bids = parseMEXCSpotBookLevels(msg.PublicLimitDepths.BidsList)
		asks = parseMEXCSpotBookLevels(msg.PublicLimitDepths.AsksList)
	}

	bid, ask, bidQty, askQty := bestBidAskQtyFromLevels(bids, asks)
	if symbol == "" || bid <= 0 || ask <= 0 {
		return "", 0, 0, 0, 0, 0, false
	}

	ts := msg.SendTime
	if ts <= 0 {
		ts = msg.SendTime2
	}
	if ts <= 0 {
		ts = msg.Timestamp
	}
	if ts <= 0 {
		ts = time.Now().UnixMilli()
	}

	return symbol, bid, ask, bidQty, askQty, ts, true
}

func symbolFromMEXCSpotChannel(channel string) string {
	parts := strings.Split(channel, "@")
	for i, part := range parts {
		if strings.EqualFold(part, "api.pb") || strings.EqualFold(part, "api") {
			if i+1 < len(parts) {
				return strings.TrimSpace(parts[i+1])
			}
		}
	}
	return ""
}

func parseMEXCSpotBookTicker(raw json.RawMessage, fallback struct {
	BidPrice    string `json:"bidprice"`
	BidPrice2   string `json:"bidPrice"`
	BidQuantity string `json:"bidquantity"`
	AskPrice    string `json:"askprice"`
	AskPrice2   string `json:"askPrice"`
	AskQuantity string `json:"askquantity"`
}) (float64, float64, float64, float64) {
	var data mexcSpotBookTickerData
	_ = json.Unmarshal(raw, &data)

	bidStr := firstNonEmpty(data.Bid, data.BidPrice, data.BidPrice2, fallback.BidPrice, fallback.BidPrice2)
	askStr := firstNonEmpty(data.Ask, data.AskPrice, data.AskPrice2, fallback.AskPrice, fallback.AskPrice2)
	bidQtyStr := firstNonEmpty(data.BidQuantity, fallback.BidQuantity)
	askQtyStr := firstNonEmpty(data.AskQuantity, fallback.AskQuantity)

	bid, _ := strconv.ParseFloat(strings.TrimSpace(bidStr), 64)
	ask, _ := strconv.ParseFloat(strings.TrimSpace(askStr), 64)
	bidQty, _ := strconv.ParseFloat(strings.TrimSpace(bidQtyStr), 64)
	askQty, _ := strconv.ParseFloat(strings.TrimSpace(askQtyStr), 64)
	return bid, ask, bidQty, askQty
}

func bestBidAskQtyFromLevels(bids, asks [][]float64) (bidPrice, askPrice, bidQty, askQty float64) {
	for _, level := range bids {
		if len(level) < 2 || level[0] <= 0 || level[1] <= 0 {
			continue
		}
		if bidPrice == 0 || level[0] > bidPrice {
			bidPrice = level[0]
			bidQty = level[1]
		}
	}
	for _, level := range asks {
		if len(level) < 2 || level[0] <= 0 || level[1] <= 0 {
			continue
		}
		if askPrice == 0 || level[0] < askPrice {
			askPrice = level[0]
			askQty = level[1]
		}
	}
	return bidPrice, askPrice, bidQty, askQty
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func bestBidAskFromLevels(bids, asks [][]float64) (float64, float64) {
	var bid, ask float64
	for _, level := range bids {
		if len(level) < 2 || level[0] <= 0 || level[1] <= 0 {
			continue
		}
		if bid == 0 || level[0] > bid {
			bid = level[0]
		}
	}
	for _, level := range asks {
		if len(level) < 2 || level[0] <= 0 || level[1] <= 0 {
			continue
		}
		if ask == 0 || level[0] < ask {
			ask = level[0]
		}
	}
	return bid, ask
}

func parseMEXCSpotStringLevels(levels [][]string) [][]float64 {
	res := make([][]float64, 0, len(levels))
	for _, level := range levels {
		if len(level) < 2 {
			continue
		}
		price, errP := strconv.ParseFloat(strings.TrimSpace(level[0]), 64)
		qty, errQ := strconv.ParseFloat(strings.TrimSpace(level[1]), 64)
		if errP != nil || errQ != nil || price <= 0 || qty <= 0 {
			continue
		}
		res = append(res, []float64{price, qty})
	}
	return res
}

func parseMEXCSpotBookLevels(levels []mexcSpotBookLevel) [][]float64 {
	res := make([][]float64, 0, len(levels))
	for _, level := range levels {
		price, errP := strconv.ParseFloat(strings.TrimSpace(level.Price), 64)
		qty, errQ := strconv.ParseFloat(strings.TrimSpace(level.Quantity), 64)
		if errP != nil || errQ != nil || price <= 0 || qty <= 0 {
			continue
		}
		res = append(res, []float64{price, qty})
	}
	return res
}

func parseMEXCFutureLevel(raw json.RawMessage) [][]float64 {
	if len(raw) == 0 {
		return nil
	}

	var numeric [][]float64
	if err := json.Unmarshal(raw, &numeric); err == nil {
		res := make([][]float64, 0, len(numeric))
		for _, level := range numeric {
			if len(level) >= 2 && level[0] > 0 && level[1] > 0 {
				res = append(res, []float64{level[0], level[1]})
			}
		}
		if len(res) > 0 {
			return res
		}
	}

	var text [][]string
	if err := json.Unmarshal(raw, &text); err == nil {
		return parseMEXCSpotStringLevels(text)
	}

	var mixed [][]interface{}
	if err := json.Unmarshal(raw, &mixed); err != nil {
		return nil
	}

	res := make([][]float64, 0, len(mixed))
	for _, level := range mixed {
		if len(level) < 2 {
			continue
		}
		price, errP := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(level[0])), 64)
		qty, errQ := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(level[1])), 64)
		if errP != nil || errQ != nil || price <= 0 || qty <= 0 {
			continue
		}
		res = append(res, []float64{price, qty})
	}
	return res
}

func parseMEXCVarint(data []byte, offset int) (uint64, int) {
	var x uint64
	var s uint
	for i, b := range data[offset:] {
		if i == 9 {
			return 0, 0
		}
		if b < 0x80 {
			if i == 9 && b > 1 {
				return 0, 0
			}
			return x | uint64(b)<<s, offset + i + 1
		}
		x |= uint64(b&0x7f) << s
		s += 7
	}
	return 0, 0
}

func parseMEXCSpotPBDepth(data []byte) (channel string, asks, bids [][]float64) {
	for i := 0; i < len(data); {
		tagVal, nextI := parseMEXCVarint(data, i)
		if nextI == 0 {
			break
		}

		if tagVal == 10 {
			strLen, nI := parseMEXCVarint(data, nextI)
			if nI <= 0 || nI+int(strLen) > len(data) {
				break
			}
			channel = string(data[nI : nI+int(strLen)])
			i = nI + int(strLen)
			continue
		}

		if tagVal == 2426 {
			valLen, nI := parseMEXCVarint(data, nextI)
			if nI <= 0 || nI+int(valLen) > len(data) {
				break
			}
			payload := data[nI : nI+int(valLen)]
			parseMEXCSpotPBDepthPayload(payload, &asks, &bids)
			i = nI + int(valLen)
			continue
		}

		i = skipMEXCPBField(data, tagVal, nextI)
		if i <= 0 {
			break
		}
	}
	return channel, asks, bids
}

func parseMEXCSpotPBDepthPayload(payload []byte, asks, bids *[][]float64) {
	for j := 0; j < len(payload); {
		innerTag, nJ := parseMEXCVarint(payload, j)
		if nJ == 0 {
			break
		}
		if innerTag != 10 && innerTag != 18 {
			j = skipMEXCPBField(payload, innerTag, nJ)
			if j <= 0 {
				break
			}
			continue
		}

		levelLen, nK := parseMEXCVarint(payload, nJ)
		endLevel := nK + int(levelLen)
		if nK <= 0 || endLevel > len(payload) {
			break
		}

		price, qty := parseMEXCSpotPBLevel(payload[nK:endLevel])
		if price > 0 && qty > 0 {
			if innerTag == 18 {
				*bids = append(*bids, []float64{price, qty})
			} else {
				*asks = append(*asks, []float64{price, qty})
			}
		}
		j = endLevel
	}
}

func parseMEXCSpotPBLevel(levelData []byte) (float64, float64) {
	var price, qty float64
	for k := 0; k < len(levelData); {
		fieldTag, nL := parseMEXCVarint(levelData, k)
		if nL == 0 {
			break
		}
		strLen, nM := parseMEXCVarint(levelData, nL)
		endS := nM + int(strLen)
		if nM <= 0 || endS > len(levelData) {
			break
		}
		value := string(levelData[nM:endS])
		if fieldTag == 10 {
			price, _ = strconv.ParseFloat(value, 64)
		} else if fieldTag == 18 {
			qty, _ = strconv.ParseFloat(value, 64)
		}
		k = endS
	}
	return price, qty
}

func skipMEXCPBField(data []byte, tagVal uint64, valueOffset int) int {
	wireType := tagVal & 7
	switch wireType {
	case 0:
		_, next := parseMEXCVarint(data, valueOffset)
		return next
	case 1:
		if valueOffset+8 <= len(data) {
			return valueOffset + 8
		}
	case 2:
		fieldLen, next := parseMEXCVarint(data, valueOffset)
		if next > 0 && next+int(fieldLen) <= len(data) {
			return next + int(fieldLen)
		}
	case 5:
		if valueOffset+4 <= len(data) {
			return valueOffset + 4
		}
	}
	return 0
}
