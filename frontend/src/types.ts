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
  buyVol24: number;
  buyFundingRate: number;
  sellTo: string;
  sellType: string;
  sellPrice: number;
  sellVol24: number;
  sellFundingRate: number;
  entrySpread: number;
  exitSpread: number;
  code: string;
  createdAt: string;
  updatedAt: string;
}

export interface ScannerPayload {
  count: number;
  timestamp: string;
  data: Opportunity[];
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
