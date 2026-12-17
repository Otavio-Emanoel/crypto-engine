package dispatcher

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/engine"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/gorilla/websocket"
)

// AuthResolver validates an incoming WebSocket HTTP upgrade request and returns a user identifier.
type AuthResolver func(r *http.Request) (string, error)

func buildUpgrader() websocket.Upgrader {
	return websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			allowed := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS"))
			if allowed == "" || allowed == "*" {
				return true
			}
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin == "" {
				return true
			}
			for _, item := range strings.Split(allowed, ",") {
				if strings.TrimSpace(item) == origin {
					return true
				}
			}
			return false
		},
	}
}

// Dispatcher manages connected WebSocket clients and broadcasts scanner opportunities.
type Dispatcher struct {
	clients      map[*Client]bool
	mu           sync.RWMutex
	authResolver AuthResolver
	upgrader     websocket.Upgrader
}

func New(authResolver AuthResolver) *Dispatcher {
	return &Dispatcher{
		clients:      make(map[*Client]bool),
		authResolver: authResolver,
		upgrader:     buildUpgrader(),
	}
}

// HandleWebsocket upgrades HTTP connections to WebSocket after JWT validation.
func (d *Dispatcher) HandleWebsocket(w http.ResponseWriter, r *http.Request) {
	if d.authResolver != nil {
		if _, err := d.authResolver(r); err != nil {
			http.Error(w, "unauthorized websocket connection", http.StatusUnauthorized)
			return
		}
	}

	conn, err := d.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	client := NewClient(d, conn)

	d.mu.Lock()
	d.clients[client] = true
	d.mu.Unlock()

	go client.writePump()
	go client.readPump()
}

// RemoveClient unregisters a client and closes its outbound channel.
func (d *Dispatcher) RemoveClient(client *Client) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.clients[client]; ok {
		delete(d.clients, client)
		close(client.send)
	}
}

// Count returns the number of active WebSocket clients.
func (d *Dispatcher) Count() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.clients)
}

// BroadcastOpportunities serializes the payload once and sends it to all connected clients.
func (d *Dispatcher) BroadcastOpportunities(opps []engine.Opportunity) {
	d.mu.RLock()
	clientCount := len(d.clients)
	d.mu.RUnlock()

	if clientCount == 0 {
		return
	}

	payload := engine.BuildPayload(opps)
	raw, err := json.Marshal(payload)
	if err != nil {
		pkg.LogE("Dispatcher: failed to marshal payload: %v", err)
		return
	}

	d.mu.RLock()
	defer d.mu.RUnlock()

	for client := range d.clients {
		client.SendRaw(raw)
	}
}
