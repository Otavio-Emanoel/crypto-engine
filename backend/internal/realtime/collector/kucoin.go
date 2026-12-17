package collector

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
	"github.com/gorilla/websocket"
)

const (
	kucoinSpotTokenURL        = "https://api.kucoin.com/api/v1/bullet-public"
	kucoinFutureTokenURL      = "https://api-futures.kucoin.com/api/v1/bullet-public"
	kucoinFuturesPairsPerConn = 120
)

var kucoinDialer = websocket.Dialer{
	ReadBufferSize:   16384,
	WriteBufferSize:  4096,
	HandshakeTimeout: 15 * time.Second,
}

type kucoinTokenResponse struct {
	Code string `json:"code"`
	Data struct {
		Token           string `json:"token"`
		InstanceServers []struct {
			Endpoint     string `json:"endpoint"`
			PingInterval int64  `json:"pingInterval"`
		} `json:"instanceServers"`
	} `json:"data"`
}

type kucoinTickerMsg struct {
	Type    string `json:"type"`
	Topic   string `json:"topic"`
	Subject string `json:"subject"`
	Data    struct {
		Symbol string `json:"symbol"`
		// Spot fields
		BestBid string `json:"bestBid"`
		BestAsk string `json:"bestAsk"`
		// Future fields (tickerV2)
		BestBidPrice string `json:"bestBidPrice"`
		BestAskPrice string `json:"bestAskPrice"`
		// Common quantity fields
		BestBidSize string `json:"bestBidSize"`
		BestAskSize string `json:"bestAskSize"`
		Time         int64  `json:"time"`
		// Timestamp (pode vir em ms ou ns dependendo do tópico)
		Ts int64 `json:"ts"`
	} `json:"data"`
}

type KuCoinCollector struct {
	stopCh  chan struct{}
	running bool
	mu      sync.Mutex
	conns   []*websocket.Conn
}

func NewKuCoinCollector() *KuCoinCollector {
	return &KuCoinCollector{
		stopCh: make(chan struct{}),
		conns:  make([]*websocket.Conn, 0),
	}
}

func (k *KuCoinCollector) Name() string {
	return constants.KUCOIN
}

func (k *KuCoinCollector) Start(out chan<- Tick) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.running {
		return nil
	}
	k.running = true
	k.stopCh = make(chan struct{})

	// Spot: stream global de ticker para todos os símbolos
	go k.runStream(kucoinSpotTokenURL, []string{"/market/ticker:all"}, "SPOT", out)

	// Futures: sem canal global estável para todos; assinamos por símbolo com sharding.
	sd := NewSymbolDiscovery()
	futuresPairs, err := sd.KuCoinFuturesSymbols()
	if err != nil {
		pkg.LogE("[KuCoin] ⛔ Failed to fetch futures symbols: %v - falling back to hardcoded pairs", err)
		futuresPairs = []string{"XBTUSDTM", "ETHUSDTM", "SOLUSDTM"}
	}
	pkg.LogI("[KuCoin FUTURES] Discovered %d active contracts", len(futuresPairs))
	k.startFuturesPool(futuresPairs, out)

	return nil
}

func (k *KuCoinCollector) startFuturesPool(symbols []string, out chan<- Tick) {
	if len(symbols) == 0 {
		return
	}

	numConns := (len(symbols) + kucoinFuturesPairsPerConn - 1) / kucoinFuturesPairsPerConn
	if numConns < 1 {
		numConns = 1
	}

	for connIdx := 0; connIdx < numConns; connIdx++ {
		start := connIdx * kucoinFuturesPairsPerConn
		end := start + kucoinFuturesPairsPerConn
		if end > len(symbols) {
			end = len(symbols)
		}
		if start >= len(symbols) {
			break
		}

		chunk := symbols[start:end]
		topics := make([]string, 0, len(chunk))
		for _, sym := range chunk {
			topics = append(topics, "/contractMarket/tickerV2:"+sym)
		}

		go k.runStream(kucoinFutureTokenURL, topics, "FUTURE", out)
	}
}

func (k *KuCoinCollector) getWSEndpoint(tokenURL string) (string, int64, error) {
	resp, err := http.Post(tokenURL, "application/json", nil)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	var tokenResp kucoinTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", 0, err
	}
	if tokenResp.Code != "200000" || len(tokenResp.Data.InstanceServers) == 0 {
		return "", 0, fmt.Errorf("invalid token response")
	}

	server := tokenResp.Data.InstanceServers[0]
	wsURL := fmt.Sprintf("%s?token=%s&connectId=%d", server.Endpoint, tokenResp.Data.Token, time.Now().UnixMilli())
	return wsURL, server.PingInterval, nil
}

func (k *KuCoinCollector) runStream(tokenURL string, topics []string, marketType string, out chan<- Tick) {
	delay := 1 * time.Second

	for {
		select {
		case <-k.stopCh:
			return
		default:
		}

		wsURL, pingInterval, err := k.getWSEndpoint(tokenURL)
		if err != nil {
			time.Sleep(delay)
			delay = time.Duration(math.Min(float64(delay*2), float64(30*time.Second)))
			continue
		}

		conn, _, err := kucoinDialer.Dial(wsURL, nil)
		if err != nil {
			time.Sleep(delay)
			delay = time.Duration(math.Min(float64(delay*2), float64(30*time.Second)))
			continue
		}

		delay = 1 * time.Second

		k.mu.Lock()
		k.conns = append(k.conns, conn)
		k.mu.Unlock()

		for _, topic := range topics {
			subMsg := map[string]interface{}{
				"id":             time.Now().UnixMilli(),
				"type":           "subscribe",
				"topic":          topic,
				"privateChannel": false,
				"response":       true,
			}
			_ = conn.WriteJSON(subMsg)
			time.Sleep(10 * time.Millisecond)
		}

		// Goroutine de ping obrigatória da KuCoin
		pingDone := make(chan struct{})
		go func(c *websocket.Conn) {
			defer close(pingDone)
			interval := time.Duration(pingInterval) * time.Millisecond
			if interval <= 0 {
				interval = 18 * time.Second
			}
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					ping := map[string]interface{}{"id": time.Now().UnixMilli(), "type": "ping"}
					if err := c.WriteJSON(ping); err != nil {
						return
					}
				case <-k.stopCh:
					return
				}
			}
		}(conn)

		k.readLoop(conn, marketType, out)
		conn.Close()
		<-pingDone
	}
}

func (k *KuCoinCollector) readLoop(conn *websocket.Conn, marketType string, out chan<- Tick) {
	for {
		select {
		case <-k.stopCh:
			return
		default:
		}

		_, message, err := conn.ReadMessage()
		if err != nil {
			return
		}

		var msg kucoinTickerMsg
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}

		if msg.Type != "message" {
			continue
		}

		rawSymbol := msg.Data.Symbol
		if rawSymbol == "" {
			rawSymbol = msg.Subject
		}
		if marketType == "FUTURE" {
			if rawSymbol == "" || strings.EqualFold(rawSymbol, "tickerV2") {
				rawSymbol = kucoinSymbolFromTopic(msg.Topic)
			}
		}
		if rawSymbol == "" {
			continue
		}

		// ── Filtro de perpétuos: descartar delivery contracts nos futuros ──
		if marketType == "FUTURE" && !IsPerpetualContract(rawSymbol, constants.KUCOIN) {
			continue
		}

		bidStr, askStr := msg.Data.BestBid, msg.Data.BestAsk
		if marketType == "FUTURE" {
			bidStr, askStr = msg.Data.BestBidPrice, msg.Data.BestAskPrice
		}

		bid := pkg.ParseFloat64(bidStr)
		ask := pkg.ParseFloat64(askStr)
		bidQty := pkg.ParseFloat64(msg.Data.BestBidSize)
		askQty := pkg.ParseFloat64(msg.Data.BestAskSize)

		if bid <= 0 || ask <= 0 {
			continue
		}

		// ── Timestamp: usar o da exchange se disponível, senão time.Now() ──
		ts := time.Now().UnixMilli()
		sourceTs := msg.Data.Ts
		if sourceTs == 0 {
			sourceTs = msg.Data.Time
		}
		if sourceTs > 0 {
			// Futures da KuCoin frequentemente vêm em nanossegundos.
			if sourceTs > 1_000_000_000_000_000 {
				ts = sourceTs / 1_000_000
			} else if sourceTs > 1_000_000_000_000 {
				ts = sourceTs
			} else {
				ts = sourceTs * 1000
			}
		}

		// ── Normalização do símbolo ──
		normalized := NormalizeSymbol(rawSymbol, constants.KUCOIN, marketType)
		if normalized == "" {
			continue
		}

		// ── Validação de preços para detectar corrupção de dados ──
		validator := NewPriceValidator(normalized, constants.KUCOIN, marketType)
		if isValid, _ := validator.ValidatePrice(bid, ask, bidStr, askStr); !isValid {
			continue
		}

		tick := Tick{
			Exchange:   constants.KUCOIN,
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
	}
}

func kucoinSymbolFromTopic(topic string) string {
	// Formato esperado em futures: /contractMarket/tickerV2:XBTUSDTM
	if topic == "" {
		return ""
	}
	parts := strings.Split(topic, ":")
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[len(parts)-1])
}

func (k *KuCoinCollector) Stop() error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if !k.running {
		return nil
	}

	close(k.stopCh)
	for _, conn := range k.conns {
		if conn != nil {
			conn.Close()
		}
	}
	k.running = false
	return nil
}
