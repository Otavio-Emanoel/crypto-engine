import type { Opportunity } from '../types';

export const ALL_EXCHANGES = ['KuCoin', 'Gate.io', 'MEXC', 'Bitget', 'BingX'] as const;

export function formatPrice(price: number): string {
  if (!Number.isFinite(price) || price <= 0) return '0.00';
  if (price >= 1000) return price.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  if (price >= 1) return price.toLocaleString('en-US', { minimumFractionDigits: 4, maximumFractionDigits: 4 });
  if (price >= 0.01) return price.toLocaleString('en-US', { minimumFractionDigits: 6, maximumFractionDigits: 6 });
  return price.toLocaleString('en-US', { minimumFractionDigits: 8, maximumFractionDigits: 8 });
}

export function formatVolume(vol?: number): string {
  if (!vol || !Number.isFinite(vol) || vol <= 0) return '$0';
  if (vol >= 1_000_000) return `$${(vol / 1_000_000).toFixed(2)}M`;
  if (vol >= 1_000) return `$${(vol / 1_000).toFixed(1)}K`;
  return `$${vol.toFixed(0)}`;
}

export function formatSignedPercent(val: number, decimals = 2): string {
  if (!Number.isFinite(val)) return '0.00%';
  const sign = val > 0 ? '+' : '';
  return `${sign}${val.toFixed(decimals)}%`;
}

export function formatFR(rate: number): string {
  if (!Number.isFinite(rate) || rate === 0) return '0.0000%';
  const pct = rate * 100;
  const sign = pct > 0 ? '+' : '';
  return `${sign}${pct.toFixed(4)}%`;
}

export function deriveStrategyType(opp: Opportunity): 'SPOT_FUTURE' | 'FUTURE_FUTURE' | 'SPOT_SPOT' {
  const b = opp.buyType.toUpperCase();
  const s = opp.sellType.toUpperCase();
  if (b === 'SPOT' && (s === 'FUTURES' || s === 'FUTURE')) return 'SPOT_FUTURE';
  if ((b === 'FUTURES' || b === 'FUTURE') && (s === 'FUTURES' || s === 'FUTURE')) return 'FUTURE_FUTURE';
  return 'SPOT_SPOT';
}

export function getExchangeTradeUrl(exchange: string, base: string, quote: string, marketType: string): string {
  const ex = exchange.toLowerCase();
  const isFut = marketType.toUpperCase().includes('FUTURE');
  const b = base.toUpperCase();
  const q = quote.toUpperCase();

  if (ex.includes('kucoin')) {
    return isFut ? `https://www.kucoin.com/futures/trade/${b}${q}M` : `https://www.kucoin.com/trade/${b}-${q}`;
  }
  if (ex.includes('gate')) {
    return isFut ? `https://www.gate.io/futures/USDT/${b}_${q}` : `https://www.gate.io/trade/${b}_${q}`;
  }
  if (ex.includes('mexc')) {
    return isFut ? `https://futures.mexc.com/exchange/${b}_${q}` : `https://www.mexc.com/exchange/${b}_${q}`;
  }
  if (ex.includes('bitget')) {
    return isFut ? `https://www.bitget.com/futures/usdt/${b}${q}` : `https://www.bitget.com/spot/${b}${q}`;
  }
  if (ex.includes('bingx')) {
    return isFut ? `https://bingx.com/en/perpetual/${b}-${q}` : `https://bingx.com/en/spot/${b}${q}`;
  }
  return '#';
}
