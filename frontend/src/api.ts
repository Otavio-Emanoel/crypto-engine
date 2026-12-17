import { decode } from '@msgpack/msgpack';
import type {
  FutureScannerResponse,
  MonitorOperationEntity,
  MonitorResponse,
  PipelineMetrics,
  ScannerPayload,
  SymbolsResponse,
  User,
} from './types';

const API_URL = import.meta.env.VITE_API_URL || '';
const WS_URL =
  import.meta.env.VITE_WS_URL ||
  `${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${window.location.host}`;

async function request<T>(path: string, options: RequestInit = {}, token?: string | null): Promise<T> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(options.headers as Record<string, string> | undefined),
  };
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }

  const res = await fetch(`${API_URL}${path}`, { ...options, headers });
  const contentType = (res.headers.get('Content-Type') || '').toLowerCase();

  if (contentType.includes('msgpack')) {
    const buf = await res.arrayBuffer();
    if (!res.ok) {
      throw new Error(`Request failed (${res.status})`);
    }
    return decode(new Uint8Array(buf)) as T;
  }

  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((data as { error?: string }).error || `Request failed (${res.status})`);
  }
  return data as T;
}

export interface FutureScannerParams {
  exchanges?: string;
  strategies?: string;
  spreadPercentage?: number;
  spreadPercentageMax?: number;
  limit?: number;
}

export interface ArbitrageMonitorParams {
  buyExchange?: string;
  sellExchange?: string;
  networkMatch?: boolean;
  volumeMin?: number;
  spreadMin?: number;
}

export const api = {
  login: (email: string, password: string) =>
    request<{ token: string; user: User }>('/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    }),

  register: (name: string, email: string, password: string) =>
    request<{ token: string; user: User }>('/v1/auth/register', {
      method: 'POST',
      body: JSON.stringify({ name, email, password }),
    }),

  me: (token: string) => request<{ user: User }>('/v1/auth/me', {}, token),

  getScanner: (token: string) => request<ScannerPayload>('/v1/scanner', {}, token),

  getFutureScanner: (token: string, params: FutureScannerParams = {}, signal?: AbortSignal) => {
    const qs = new URLSearchParams();
    if (params.exchanges) qs.set('exchanges', params.exchanges);
    if (params.strategies) qs.set('strategies', params.strategies);
    if (params.spreadPercentage && params.spreadPercentage > 0) {
      qs.set('spreadPercentage', String(params.spreadPercentage));
    }
    if (params.spreadPercentageMax && params.spreadPercentageMax > 0) {
      qs.set('spreadPercentageMax', String(params.spreadPercentageMax));
    }
    qs.set('limit', String(params.limit ?? 15000));

    return request<FutureScannerResponse>(
      `/v1/arbitrage/future/scanner?${qs.toString()}`,
      {
        signal,
        headers: {
          Accept: 'application/x-msgpack, application/json',
        },
      },
      token,
    );
  },

  getArbitrage: (token: string, params: ArbitrageMonitorParams = {}, signal?: AbortSignal) => {
    const qs = new URLSearchParams();
    if (params.buyExchange) qs.set('buyExchange', params.buyExchange);
    if (params.sellExchange) qs.set('sellExchange', params.sellExchange);
    if (params.networkMatch) qs.set('networkMatch', 'true');
    if (params.volumeMin && params.volumeMin > 0) qs.set('volumeMin', String(params.volumeMin));
    if (params.spreadMin && params.spreadMin > 0) qs.set('spreadMin', String(params.spreadMin));
    const query = qs.toString();

    return request<MonitorOperationEntity[]>(
      `/v1/arbitrage${query ? `?${query}` : ''}`,
      {
        signal,
        headers: {
          Accept: 'application/x-msgpack, application/json',
        },
      },
      token,
    );
  },

  getSymbols: (token: string) => request<SymbolsResponse>('/v1/symbols', {}, token),

  getMonitor: (token: string, symbol: string) =>
    request<MonitorResponse>(`/v1/monitor/${encodeURIComponent(symbol)}`, {}, token),

  getMetrics: (token: string) => request<PipelineMetrics>('/v1/metrics', {}, token),

  scannerWsUrl: (token: string) => `${WS_URL}/ws/scanner?token=${encodeURIComponent(token)}`,
  monitorWsUrl: (token: string) => `${WS_URL}/ws/v2/monitor?token=${encodeURIComponent(token)}`,
};
