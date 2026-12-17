package collector

// Tick representa a estrutura padronizada de dados de preço recebidos de qualquer corretora.
// Todos os campos de símbolo já vêm NORMALIZADOS pelo collector (ex: "BTCUSDT").
type Tick struct {
	Exchange   string
	Symbol     string  // Símbolo NORMALIZADO (ex: "BTCUSDT") — chave de cruzamento no Aggregator
	RawSymbol  string  // Símbolo original da exchange para debug/logs (ex: "BTC-USDT", "XBTUSDTM")
	MarketType string  // "SPOT" ou "FUTURE"
	Bid        float64 // Maior preço que alguém quer comprar (melhor oferta de compra)
	Ask        float64 // Menor preço que alguém quer vender (melhor oferta de venda)
	BidQty     float64 // Quantidade/Liquidez na melhor oferta de compra
	AskQty     float64 // Quantidade/Liquidez na melhor oferta de venda
	Vol24      float64 // Volume de 24 horas (em USD ou moeda de cotação)
	Ts         int64   // Timestamp em milissegundos — preferência para o timestamp da exchange quando disponível
}

// Collector define o contrato que todas as implementações de corretoras devem seguir
// para plugar no pool de WebSockets baseados em eventos de mercado de alta frequência.
type Collector interface {
	// Start inicia a conexão com a exchange e começa a enviar Ticks para o canal out.
	// Não deve bloquear a thread principal (rodar em goroutine interna).
	// Os Ticks DEVEM ter Symbol normalizado via NormalizeSymbol().
	Start(out chan<- Tick) error

	// Stop encerra a conexão de forma limpa e paralisa a emissão de Ticks.
	Stop() error

	// Name retorna o nome da corretora para identificação em logs e metadados.
	Name() string
}
