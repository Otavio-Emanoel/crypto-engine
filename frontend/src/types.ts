export interface User {
  id: string;
  name: string;
  email: string;
  role: string;
  createdAt: string;
}

export interface Opportunity {
  type: 'SPOT_FUTURE' | 'FUTURE_FUTURE' | 'SPOT_SPOT' | string;
  symbol: string;
  current: string;
  buyFrom: string;
  buyType: string;
  buyPrice: number;
  buyLiquidity?: number;
  buyVol24: number;
  buyFundingRate: number;
  sellTo: string;
  sellType: string;
  sellPrice: number;
  sellLiquidity?: number;
  sellVol24: number;
  sellFundingRate: number;
  entrySpread: number;
  exitSpread: number;
  code: string;
  histCruzamento?: {
    totalEntries: number;
    totalExits: number;
    inverted_count: number;
  };
  createdAt: string;
  updatedAt: string;
}

export interface ScannerPayload {
  count: number;
  timestamp: string;
  data: Opportunity[];
}

export interface ProExchangeData {
  name: string;
  withdrawFee: number;
  minWithdraw: number;
  depositEnabled: boolean;
  withdrawEnabled: boolean;
}

export interface FutureOperationScannerEntity {
  unique: string;
  ticker: string;
  spotPrice: number;
  futurePrice: number;
  entrySpotAsk: number;
  entryFutureBid: number;
  exitSpotBid: number;
  exitFutureAsk: number;
  spreadPercentage: number;
  spreadExitPercentage: number;
  strategy: string;
  fundingRate: number;
  exchange: string;
  buyExchange?: string;
  sellExchange?: string;
  volume: number;
  volume_best_buy: number;
  volume_best_sell: number;
  volume_24h_buy: number;
  volume_24h_sell: number;
  invertidas_4h: number;
  exit_spread_hits_4h: number;
  invertidasByHour?: number[];
  last_invertida_at: string;
  last_invertida_duration_sec: number;
  buy_exchange_pro?: ProExchangeData | null;
  sell_exchange_pro?: ProExchangeData | null;
  created_at: string;
  timestamp: number | string;
}

export interface FutureFutureOperationScannerEntity {
  unique: string;
  ticker: string;
  buyExchange: string;
  sellExchange: string;
  buyFuturePrice: number;
  sellFuturePrice: number;
  entryBuyAsk: number;
  entrySellBid: number;
  exitBuyBid: number;
  exitSellAsk: number;
  spreadPercentage: number;
  spreadExitPercentage: number;
  buyFundingRate: number;
  sellFundingRate: number;
  netFunding: number;
  volume_best_buy: number;
  volume_best_sell: number;
  volume_24h_buy: number;
  volume_24h_sell: number;
  invertidas_4h: number;
  exit_spread_hits_4h: number;
  invertidasByHour?: number[];
  last_invertida_at: string;
  last_invertida_duration_sec: number;
  buy_exchange_pro?: ProExchangeData | null;
  sell_exchange_pro?: ProExchangeData | null;
  created_at: string;
  timestamp: number | string;
}

export interface FutureScannerEntry {
  type: 'spot_future' | 'future_future';
  timestamp: number;
  created_at: string;
  spot_future?: FutureOperationScannerEntity;
  future_future?: FutureFutureOperationScannerEntity;
}

export interface FutureScannerResponse {
  exchanges: string[];
  count: number;
  data: FutureScannerEntry[];
}

export interface FeeInfoEntity {
  base: string;
  buy_min_withdraw: number;
  buy_fee: number;
  sell_min_withdraw: number;
  sell_fee: number;
}

export interface MonitorOperationEntity {
  unique: string;
  ticker: string;
  best_buy_exchange_name: string;
  best_sell_exchange_name: string;
  min_price_ask: number;
  max_price_bid: number;
  best_buy_exchange_link: string;
  best_sell_exchange_link: string;
  volume_best_buy: number;
  volume_best_sell: number;
  common_networks: string[];
  profit_percent_ask_bid: number;
  spread_exit: number;
  invertidas: number;
  fee_price: number;
  fee_details?: FeeInfoEntity;
  created_at: string;
  timestamp: number | string;
}

export interface Tick {
  Exchange: string;
  Symbol: string;
  RawSymbol: string;
  MarketType: string;
  Bid: number;
  Ask: number;
  BidQty: number;
  AskQty: number;
  Vol24: number;
  Ts: number;
}

export interface MonitorResponse {
  symbol: string;
  ticks: Tick[];
  opportunities: Opportunity[];
}

export interface PipelineMetrics {
  ticksReceived: number;
  oppsFound: number;
  broadcastCount: number;
  trackedSymbols: number;
  wsClients: number;
}

export interface SymbolInfo {
  symbol: string;
  exchanges: string[];
  markets: string[];
  exchangesCount: number;
  bestSpread: number;
  hasOpportunity: boolean;
}

export interface SymbolsResponse {
  count: number;
  symbols: SymbolInfo[];
}
