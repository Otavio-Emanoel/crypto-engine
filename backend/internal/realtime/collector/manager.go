package collector

import (
	"sync"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
)

// Manager é o responsável por orquestrar todos os collectors configurados
// de todas as corretoras na v2. Ele provê um canal de saída unificado (multiplexado)
// para o submódulo Aggregator consumir.
type Manager struct {
	collectors []Collector
	tickChan   chan Tick
	mu         sync.Mutex
	running    bool
}

// NewManager cria uma nova instância pronta para receber corretoras.
func NewManager() *Manager {
	return &Manager{
		collectors: make([]Collector, 0),
		// Buffer MUITO maior para suportar descoberta dinâmica de 1000+ pares
		// Cada par gera múltiplos ticks/segundo, então com 1000+ pares podemos ter
		// 10k+ ticks/segundo. Com ticker de 500ms, precisamos de buffer de pelo menos
		// 5000. Usando 1M para margem de segurança máxima.
		tickChan: make(chan Tick, 1000000),
	}
}

// Register adiciona um novo collector de exchange ao Manager.
// Ideal ser chamado na inicialização antes do StartAll.
func (m *Manager) Register(c Collector) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.collectors = append(m.collectors, c)
}

// GetStream retorna o canal de Ticks, somente de leitura, para quem quiser
// escutar todo o feed multiplexado de todas as corretoras do Manager.
func (m *Manager) GetStream() <-chan Tick {
	return m.tickChan
}

// StartAll percorre todas as corretoras e aciona a conexão WS de cada uma.
func (m *Manager) StartAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return
	}

	pkg.LogI("[Manager] Inicializando channel de ticks com buffer: %d", cap(m.tickChan))

	for _, c := range m.collectors {
		pkg.LogI("[Realtime V2] Iniciando collector: %s", c.Name())
		if err := c.Start(m.tickChan); err != nil {
			pkg.LogE("[Realtime V2] Erro ao iniciar collector %s: %v", c.Name(), err)
		}
	}

	m.running = true
}

// StopAll envia o comando de encerramento para cada conexão e frita a orquestração.
func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return
	}

	for _, c := range m.collectors {
		pkg.LogI("[Realtime V2] Parando collector: %s", c.Name())
		if err := c.Stop(); err != nil {
			pkg.LogE("[Realtime V2] Erro ao parar collector %s: %v", c.Name(), err)
		}
	}

	m.running = false
}
