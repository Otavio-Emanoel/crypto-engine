import type { MonitorResponse, PipelineMetrics, ScannerPayload, User } from './types';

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
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `Request failed (${res.status})`);
  }
  return data as T;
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

  getMonitor: (token: string, symbol: string) =>
    request<MonitorResponse>(`/v1/monitor/${encodeURIComponent(symbol)}`, {}, token),

  getMetrics: (token: string) => request<PipelineMetrics>('/v1/metrics', {}, token),

  scannerWsUrl: (token: string) => `${WS_URL}/ws/scanner?token=${encodeURIComponent(token)}`,
};
