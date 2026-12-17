package dispatcher

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/engine"
	"github.com/gorilla/websocket"
)

// Constantes recomendadas pelo gorilla websocket pattern
const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 2048
)

// ClientMessage é a estrutura de comandos recebidos do frontend via WS
type ClientMessage struct {
	Action string `json:"action"` // "ping", "set_filters"
}

// Client representa um usuário conectado via WebSocket.
// No modelo de Scanner, TODOS os clientes recebem TODAS as oportunidades
// automaticamente, sem necessidade de subscribe.
type Client struct {
	dispatcher *Dispatcher
	conn       *websocket.Conn
	send       chan []byte // Canal de bytes brutos pré-serializados
	mu         sync.RWMutex
}

func NewClient(d *Dispatcher, conn *websocket.Conn) *Client {
	return &Client{
		dispatcher: d,
		conn:       conn,
		send:       make(chan []byte, 64),
	}
}

// readPump consome mensagens do frontend (apenas ping/pong no modelo Scanner)
func (c *Client) readPump() {
	defer func() {
		c.dispatcher.RemoveClient(c)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			break
		}

		var req ClientMessage
		if err := json.Unmarshal(message, &req); err != nil {
			continue
		}

		switch req.Action {
		case "ping":
			// Responde pong como JSON
			pong := []byte(`{"action":"pong"}`)
			select {
			case c.send <- pong:
			default:
			}
		}
		// Qualquer outro action é ignorado (subscribe não é necessário no Scanner)
	}
}

// writePump envia mensagens do buffer para o WebSocket do frontend
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// SendRaw envia bytes brutos pré-serializados de forma non-blocking
func (c *Client) SendRaw(data []byte) {
	select {
	case c.send <- data:
	default:
		// Drop silencioso se buffer cheio (cliente lento)
	}
}

// ProcessAndSend DEPRECATED — mantido por compatibilidade, mas no modelo Scanner
// o broadcast é feito com bytes pré-serializados via BroadcastOpportunities.
func (c *Client) ProcessAndSend(opps []engine.Opportunity) {
	// No modelo Scanner, não usado diretamente
}
