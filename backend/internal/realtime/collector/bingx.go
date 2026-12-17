package collector

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
	"github.com/gorilla/websocket"
)

const (
	bingxSpotWSURL    = "wss://open-api-ws.bingx.com/market"
	bingxSwapWSURL    = "wss://open-api-swap.bingx.com/swap-market"
	bingxPairsPerConn = 100 // Limite por conexão para sharding de symbols
)

type bingxTickerMsg struct {
	Code int             `json:"code"`
	Data bingxTickerData `json:"data"`
}

type bingxTickerData struct {
	Symbol        string `json:"s"`
	BidPriceLower string `json:"b"`
	AskPriceLower string `json:"a"`
	BidQtyLower   string `json:"B"`
	AskQtyLower   string `json:"A"`
	EventTime     int64  `json:"E"`
}

type BingXCollector struct {
	stopCh  chan struct{}
	running bool
	mu      sync.Mutex
	conns   []*websocket.Conn // Pool de conexões
}

func NewBingXCollector() *BingXCollector {
	return &BingXCollector{
		stopCh: make(chan struct{}),
		conns:  make([]*websocket.Conn, 0),
	}
}

func (b *BingXCollector) Name() string {
	return constants.BINGX
}

func (b *BingXCollector) Start(out chan<- Tick) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.running {
		return nil
	}
	b.running = true
	b.stopCh = make(chan struct{})

	sd := NewSymbolDiscovery()

	// Fetch all SPOT pairs from REST API
	spotPairs, err := sd.BingXSpotSymbols()
	if err != nil {
		pkg.LogE("[BingX] ⛔ Failed to fetch spot symbols: %v - falling back to hardcoded pairs", err)
		spotPairs = []string{"BTC-USDT", "ETH-USDT", "BNB-USDT", "SOL-USDT", "XRP-USDT"}
	}

	// Fetch all FUTURES pairs from REST API
	futuresPairs, err := sd.BingXFuturesSymbols()
	if err != nil {
		pkg.LogE("[BingX] ⛔ Failed to fetch futures symbols: %v - falling back to hardcoded pairs", err)
		futuresPairs = []string{"BTC-USDT", "ETH-USDT", "BNB-USDT", "SOL-USDT", "XRP-USDT"}
	}

	// Sharding: distribui symbols em múltiplas conexões WebSocket por lote.
	b.startConnectionPool(bingxSpotWSURL, spotPairs, "SPOT", out)
	b.startConnectionPool(bingxSwapWSURL, futuresPairs, "FUTURE", out)

	return nil
}

// runStream executa uma conexão WebSocket para um ÚNICO par
func (b *BingXCollector) runStream(wsURL string, dataType string, marketType string, out chan<- Tick) {
	delay := 1 * time.Second

	for {
		select {
		case <-b.stopCh:
			return
		default:
		}

		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			pkg.LogE("[BingX %s] ⛔ Falha no dial para %s: %v. Tentando denovo em %v", marketType, dataType, err, delay)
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

		// Subscrever ao par
		subMsg := map[string]interface{}{
			"id":       "bookTicker_" + dataType,
			"reqType":  "sub",
			"dataType": dataType,
		}
		_ = conn.WriteJSON(subMsg)

		// Ping keepalive
		pingDone := make(chan struct{})
		go func(c *websocket.Conn) {
			defer close(pingDone)
			ticker := time.NewTicker(20 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					if err := c.WriteMessage(websocket.TextMessage, []byte("Ping")); err != nil {
						return
					}
				case <-b.stopCh:
					return
				}
			}
		}(conn)

		b.readLoop(conn, marketType, 1, 1, out)
		conn.Close()
		<-pingDone

		pkg.LogI("[BingX %s] ⛔ Conexão perdida para %s. Reconectando...", marketType, dataType)
	}
}

// startConnectionPool cria um pool de conexões e distribui pares entre elas
func (b *BingXCollector) startConnectionPool(wsURL string, pairs []string, marketType string, out chan<- Tick) {
	if len(pairs) == 0 {
		return
	}

	// Calcular número de conexões necessárias baseado no limite por conexão.
	numConns := (len(pairs) + bingxPairsPerConn - 1) / bingxPairsPerConn
	if numConns < 1 {
		numConns = 1
	}

	for connIdx := 0; connIdx < numConns; connIdx++ {
		start := connIdx * bingxPairsPerConn
		end := start + bingxPairsPerConn
		if end > len(pairs) {
			end = len(pairs)
		}
		if start >= len(pairs) {
			break
		}

		chunkPairs := pairs[start:end]
		go b.runPooledStream(wsURL, chunkPairs, marketType, out, connIdx+1, numConns)
	}
}

// runPooledStream executa uma conexão WebSocket gerenciando múltiplos pares
func (b *BingXCollector) runPooledStream(wsURL string, pairs []string, marketType string, out chan<- Tick, poolIdx int, poolSize int) {
	delay := 1 * time.Second
	pairStr := ""
	if len(pairs) <= 3 {
		pairStr = " (" + pairs[0]
		for i := 1; i < len(pairs); i++ {
			pairStr += ", " + pairs[i]
		}
		pairStr += ")"
	} else {
		pairStr = fmt.Sprintf(" (%s, %s, ... +%d more)", pairs[0], pairs[1], len(pairs)-2)
	}

	for {
		select {
		case <-b.stopCh:
			return
		default:
		}

		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			pkg.LogE("[BingX %s Pool %d/%d] Falha no dial: %v. Tentando denovo em %v", marketType, poolIdx, poolSize, err, delay)
			time.Sleep(delay)
			delay *= 2
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			continue
		}

		delay = 1 * time.Second
		pkg.LogI("[BingX %s Pool %d/%d] Conectado com %d pares%s", marketType, poolIdx, poolSize, len(pairs), pairStr)

		b.mu.Lock()
		b.conns = append(b.conns, conn)
		b.mu.Unlock()

		// Subscrever a múltiplos pares nesta conexão
		for _, pair := range pairs {
			subMsg := map[string]interface{}{
				"id":       "bookTicker_" + pair + "@bookTicker",
				"reqType":  "sub",
				"dataType": pair + "@bookTicker",
			}
			_ = conn.WriteJSON(subMsg)
			time.Sleep(10 * time.Millisecond)
		}

		// Ping keepalive
		pingDone := make(chan struct{})
		go func(c *websocket.Conn) {
			defer close(pingDone)
			ticker := time.NewTicker(20 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					if err := c.WriteMessage(websocket.TextMessage, []byte("Ping")); err != nil {
						return
					}
				case <-b.stopCh:
					return
				}
			}
		}(conn)

		b.readLoop(conn, marketType, poolIdx, poolSize, out)
		conn.Close()
		<-pingDone
	}
}

func (b *BingXCollector) readLoop(conn *websocket.Conn, marketType string, poolIdx int, poolSize int, out chan<- Tick) {
	for {
		select {
		case <-b.stopCh:
			return
		default:
		}

		msgType, message, err := conn.ReadMessage()
		if err != nil {
			pkg.LogE("[BingX %s readLoop] ReadMessage error: %v", marketType, err)
			return
		}

		// BingX usa gzip
		if msgType == websocket.BinaryMessage {
			reader, err := gzip.NewReader(bytes.NewReader(message))
			if err != nil {
				continue
			}
			decompressed, err := io.ReadAll(reader)
			reader.Close()
			if err != nil {
				continue
			}
			message = decompressed
		}

		if string(message) == "Pong" {
			continue
		}

		var msg bingxTickerMsg
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}
		if msg.Code != 0 || msg.Data.Symbol == "" {
			continue
		}

		t := msg.Data

		// Book ticker da BingX: b/a são preços.
		bidStr, askStr := t.BidPriceLower, t.AskPriceLower
		if bidStr == "" || askStr == "" {
			continue
		}

		bid := pkg.ParseFloat64(bidStr)
		ask := pkg.ParseFloat64(askStr)
		bidQty := pkg.ParseFloat64(t.BidQtyLower)
		askQty := pkg.ParseFloat64(t.AskQtyLower)

		if bid <= 0 || ask <= 0 {
			continue
		}

		// ── Filtro de perpétuos ──
		if marketType == "FUTURE" && !IsPerpetualContract(t.Symbol, constants.BINGX) {
			continue
		}

		// ── Normalização do símbolo ──
		normalized := NormalizeSymbol(t.Symbol, constants.BINGX, marketType)
		if normalized == "" {
			continue
		}

		// ── Validação de preços para detectar corrupção de dados ──
		validator := NewPriceValidator(normalized, constants.BINGX, marketType)
		if isValid, _ := validator.ValidatePrice(bid, ask, bidStr, askStr); !isValid {
			continue
		}

		// ── Timestamp: usar o da exchange se disponível ──
		ts := time.Now().UnixMilli()
		if t.EventTime > 0 {
			ts = t.EventTime
		}

		tick := Tick{
			Exchange:   constants.BINGX,
			Symbol:     normalized,
			RawSymbol:  t.Symbol,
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

func (b *BingXCollector) Stop() error {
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
