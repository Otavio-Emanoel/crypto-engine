import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity,
  ArrowUpDown,
  BarChart3,
  Ban,
  Clock,
  ExternalLink,
  Filter,
  Pause,
  Play,
  Radio,
  RotateCcw,
  Search,
  Trash2,
  Volume2,
  VolumeX,
  X,
} from 'lucide-react';
import { api } from '../api';
import type { FutureScannerEntry, Opportunity, ProExchangeData } from '../types';
import {
  ALL_EXCHANGES,
  formatFR,
  formatPrice,
  formatSignedPercent,
  formatVolume,
  getExchangeTradeUrl,
} from '../utils/formatters';
import { ArbitrageGlobe3D } from './ArbitrageGlobe3D';
import { Tilt3DCard } from './Tilt3DCard';

interface Props {
  token: string;
  onSelectSymbol?: (fullSymbol: string) => void;
}

interface NormalizedScannerItem {
  key: string;
  unique: string;
  ticker: string;
  base: string;
  quote: string;
  type: 'SPOT_FUTURE' | 'FUTURE_FUTURE';
  strategy: string;
  buyExchange: string;
  sellExchange: string;
  buyMarket: string;
  sellMarket: string;
  buyPrice: number;
  sellPrice: number;
  spreadPercentage: number;
  spreadExitPercentage: number;
  fundingRate: number | null;
  buyFundingRate: number | null;
  sellFundingRate: number | null;
  netFunding: number | null;
  volumeBestBuy: number;
  volumeBestSell: number;
  volume24hBuy: number;
  volume24hSell: number;
  invertidas4h: number;
  exitSpreadHits4h: number;
  invertidasByHour: number[];
  lastInvertidaAt: string;
  lastInvertidaDurationSec: number;
  buyExchangePro?: ProExchangeData | null;
  sellExchangePro?: ProExchangeData | null;
  timestamp: number;
}

interface ExchangeSelection {
  buySpot: string[];
  buyFuture: string[];
  sellFuture: string[];
}

type SortKey = 'ticker' | 'spread' | 'fundingRate' | 'invertidas' | null;
type SortDir = 'asc' | 'desc' | null;

const PREFS_KEY = 'crypto_engine_scanner_prefs_v2';

function toNum(v: unknown, fb = 0): number {
  const n = Number(v);
  return Number.isFinite(n) ? n : fb;
}

function normalizeTs(raw: unknown): number {
  if (typeof raw === 'number' && Number.isFinite(raw)) return raw;
  if (typeof raw === 'string') {
    const asNum = Number(raw);
    if (Number.isFinite(asNum)) return asNum;
    const asDate = Date.parse(raw);
    if (Number.isFinite(asDate)) return asDate;
  }
  return Date.now();
}

function normalizeScannerResponse(entries: FutureScannerEntry[]): NormalizedScannerItem[] {
  const deduped = new Map<string, NormalizedScannerItem>();

  for (const entry of entries) {
    if (entry.type === 'spot_future' && entry.spot_future) {
      const sf = entry.spot_future;
      const [base, quote = 'USDT'] = (sf.ticker || '').split('/');
      const rawEx = String(sf.exchange || '').trim();
      let buyEx = sf.buyExchange || rawEx;
      let sellEx = sf.sellExchange || rawEx;
      if (rawEx.includes('->')) {
        const [spotEx = '', futEx = ''] = rawEx.split('->').map((p) => p.trim());
        const isBuySpot = sf.strategy === 'BUY_SPOT_SELL_FUTURE';
        buyEx = isBuySpot ? spotEx : futEx;
        sellEx = isBuySpot ? futEx : spotEx;
      }

      const key = `SPOT_FUTURE:${sf.ticker}:${buyEx}:${sellEx}:${sf.strategy}`;
      const ts = normalizeTs(sf.timestamp ?? entry.timestamp);
      const prev = deduped.get(key);
      if (prev && prev.timestamp > ts) continue;

      deduped.set(key, {
        key,
        unique: sf.unique || key,
        ticker: sf.ticker,
        base,
        quote,
        type: 'SPOT_FUTURE',
        strategy: sf.strategy || 'BUY_SPOT_SELL_FUTURE',
        buyExchange: buyEx,
        sellExchange: sellEx,
        buyMarket: 'SPOT',
        sellMarket: 'FUTURES',
        buyPrice: toNum(sf.entrySpotAsk || sf.spotPrice),
        sellPrice: toNum(sf.entryFutureBid || sf.futurePrice),
        spreadPercentage: toNum(sf.spreadPercentage),
        spreadExitPercentage: toNum(sf.spreadExitPercentage),
        fundingRate: sf.fundingRate ?? null,
        buyFundingRate: sf.strategy === 'BUY_SPOT_SELL_FUTURE' ? null : (sf.fundingRate ?? null),
        sellFundingRate: sf.strategy === 'BUY_SPOT_SELL_FUTURE' ? (sf.fundingRate ?? null) : null,
        netFunding: null,
        volumeBestBuy: toNum(sf.volume_best_buy),
        volumeBestSell: toNum(sf.volume_best_sell),
        volume24hBuy: toNum(sf.volume_24h_buy),
        volume24hSell: toNum(sf.volume_24h_sell),
        invertidas4h: toNum(sf.invertidas_4h),
        exitSpreadHits4h: toNum(sf.exit_spread_hits_4h),
        invertidasByHour: Array.isArray(sf.invertidasByHour) ? sf.invertidasByHour.map((v) => toNum(v)) : [],
        lastInvertidaAt: sf.last_invertida_at || '',
        lastInvertidaDurationSec: toNum(sf.last_invertida_duration_sec),
        buyExchangePro: sf.buy_exchange_pro,
        sellExchangePro: sf.sell_exchange_pro,
        timestamp: ts,
      });
    } else if (entry.type === 'future_future' && entry.future_future) {
      const ff = entry.future_future;
      const [base, quote = 'USDT'] = (ff.ticker || '').split('/');
      const key = `FUTURE_FUTURE:${ff.ticker}:${ff.buyExchange}:${ff.sellExchange}`;
      const ts = normalizeTs(ff.timestamp ?? entry.timestamp);
      const prev = deduped.get(key);
      if (prev && prev.timestamp > ts) continue;

      deduped.set(key, {
        key,
        unique: ff.unique || key,
        ticker: ff.ticker,
        base,
        quote,
        type: 'FUTURE_FUTURE',
        strategy: '',
        buyExchange: ff.buyExchange,
        sellExchange: ff.sellExchange,
        buyMarket: 'FUTURES',
        sellMarket: 'FUTURES',
        buyPrice: toNum(ff.entryBuyAsk || ff.buyFuturePrice),
        sellPrice: toNum(ff.entrySellBid || ff.sellFuturePrice),
        spreadPercentage: toNum(ff.spreadPercentage),
        spreadExitPercentage: toNum(ff.spreadExitPercentage),
        fundingRate: null,
        buyFundingRate: ff.buyFundingRate ?? null,
        sellFundingRate: ff.sellFundingRate ?? null,
        netFunding: ff.netFunding ?? null,
        volumeBestBuy: toNum(ff.volume_best_buy),
        volumeBestSell: toNum(ff.volume_best_sell),
        volume24hBuy: toNum(ff.volume_24h_buy),
        volume24hSell: toNum(ff.volume_24h_sell),
        invertidas4h: toNum(ff.invertidas_4h),
        exitSpreadHits4h: toNum(ff.exit_spread_hits_4h),
        invertidasByHour: Array.isArray(ff.invertidasByHour) ? ff.invertidasByHour.map((v) => toNum(v)) : [],
        lastInvertidaAt: ff.last_invertida_at || '',
        lastInvertidaDurationSec: toNum(ff.last_invertida_duration_sec),
        buyExchangePro: ff.buy_exchange_pro,
        sellExchangePro: ff.sell_exchange_pro,
        timestamp: ts,
      });
    }
  }

  return Array.from(deduped.values());
}

function getInvertidasCount(item: NormalizedScannerItem, hours: number): number {
  if (hours < 4 && item.invertidasByHour.length > 0) {
    return item.invertidasByHour.slice(-hours).reduce((acc, v) => acc + v, 0);
  }
  return item.invertidas4h;
}

function formatDuration(sec: number): string {
  if (!sec || sec <= 0) return '—';
  if (sec < 60) return `${sec}s`;
  const m = Math.floor(sec / 60);
  if (m < 60) return `${m}m ${sec % 60}s`;
  return `${Math.floor(m / 60)}h ${m % 60}m`;
}

function getFundingRateInfo(item: NormalizedScannerItem): { label: string; semantic: 'receive' | 'pay'; sub: string } {
  if (item.type === 'SPOT_FUTURE') {
    const rate = item.sellFundingRate ?? item.fundingRate;
    if (rate == null) return { label: '—', semantic: 'receive', sub: '' };
    const receive = rate >= 0;
    return {
      label: formatFR(rate),
      semantic: receive ? 'receive' : 'pay',
      sub: receive ? 'Você recebe' : 'Você paga',
    };
  }
  const net = item.netFunding ?? ((item.sellFundingRate ?? 0) - (item.buyFundingRate ?? 0)) * 100;
  const receive = net >= 0;
  return {
    label: `${net >= 0 ? '+' : ''}${net.toFixed(4)}%`,
    semantic: receive ? 'receive' : 'pay',
    sub: receive ? 'Lucro líquido' : 'Custo de funding',
  };
}

export const ScannerView: React.FC<Props> = ({ token }) => {
  const [scannerItems, setScannerItems] = useState<NormalizedScannerItem[]>([]);
  const [apiConnected, setApiConnected] = useState(false);
  const [pollError, setPollError] = useState('');
  const [lastUpdated, setLastUpdated] = useState('');
  const [latencyMs, setLatencyMs] = useState(0);

  // Toolbar Controls
  const [isPaused, setIsPaused] = useState(false);
  const [isProMode, setIsProMode] = useState(false);
  const [showExitSpread, setShowExitSpread] = useState(false);
  const [hideFundingRates, setHideFundingRates] = useState(false);
  const [showNegativeEntries, setShowNegativeEntries] = useState(false);
  const [search, setSearch] = useState('');

  // Filter Modal State
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [excludedOpen, setExcludedOpen] = useState(false);
  const [analysisItem, setAnalysisItem] = useState<NormalizedScannerItem | null>(null);

  const [exchangeSelection, setExchangeSelection] = useState<ExchangeSelection>(() => {
    try {
      const saved = JSON.parse(localStorage.getItem(PREFS_KEY) || '{}');
      if (saved.exchangeSelection) return saved.exchangeSelection;
    } catch {}
    return {
      buySpot: [...ALL_EXCHANGES],
      buyFuture: [...ALL_EXCHANGES],
      sellFuture: [...ALL_EXCHANGES],
    };
  });
  const [spreadMin, setSpreadMin] = useState('0.1');
  const [spreadMax, setSpreadMax] = useState('50');
  const [volumeMin, setVolumeMin] = useState('');
  const [volumeMax, setVolumeMax] = useState('');
  const [pollIntervalSec, setPollIntervalSec] = useState(1);
  const [hoursFilter, setHoursFilter] = useState(4);
  const [blacklistSymbols, setBlacklistSymbols] = useState<string[]>([]);
  const [draft, setDraft] = useState({
    exchangeSelection,
    spreadMin,
    spreadMax,
    volumeMin,
    volumeMax,
    pollIntervalSec,
    hoursFilter,
    blacklistSymbols,
    blacklistInput: '',
  });

  const [mutedTickers, setMutedTickers] = useState<Set<string>>(() => new Set());
  const [excludedList, setExcludedList] = useState<{ key: string; ticker: string; buyExchange: string; sellExchange: string }[]>([]);
  const [sortKey, setSortKey] = useState<SortKey>('spread');
  const [sortDir, setSortDir] = useState<SortDir>('desc');
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(50);

  // Spacebar pause shortcut
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.code === 'Space' && !['INPUT', 'SELECT', 'TEXTAREA'].includes((e.target as HTMLElement)?.tagName)) {
        e.preventDefault();
        setIsPaused((v) => !v);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  useEffect(() => {
    try {
      localStorage.setItem(PREFS_KEY, JSON.stringify({ exchangeSelection }));
    } catch {}
  }, [exchangeSelection]);

  // Sequential REST polling (GET /v1/arbitrage/future/scanner)
  useEffect(() => {
    if (isPaused) return;

    let stopped = false;
    let timeoutId: number | null = null;
    let controller: AbortController | null = null;

    const allExchanges = Array.from(
      new Set([...exchangeSelection.buySpot, ...exchangeSelection.buyFuture, ...exchangeSelection.sellFuture]),
    );

    const runCycle = async () => {
      if (stopped) return;
      const started = performance.now();
      controller = new AbortController();

      try {
        const minVal = Number(spreadMin);
        const res = await api.getFutureScanner(
          token,
          {
            exchanges: allExchanges.join(','),
            strategies: 'BUY_SPOT_SELL_FUTURE',
            spreadPercentage: !showNegativeEntries && Number.isFinite(minVal) && minVal > 0 ? minVal : undefined,
            limit: 50000,
          },
          controller.signal,
        );
        if (stopped) return;

        const elapsed = Math.round(performance.now() - started);
        setLatencyMs(elapsed);
        setScannerItems(normalizeScannerResponse(res.data || []));
        setApiConnected(true);
        setPollError('');
        setLastUpdated(new Date().toLocaleTimeString('pt-BR', { hour12: false }));
      } catch (err) {
        if (stopped || (err instanceof DOMException && err.name === 'AbortError')) return;
        setApiConnected(false);
        setPollError(err instanceof Error ? err.message : 'Falha ao atualizar scanner');
      } finally {
        if (!stopped) {
          const elapsed = performance.now() - started;
          const wait = Math.max(0, pollIntervalSec * 1000 - elapsed);
          timeoutId = window.setTimeout(runCycle, wait);
        }
      }
    };

    runCycle();
    return () => {
      stopped = true;
      if (timeoutId) clearTimeout(timeoutId);
      controller?.abort();
    };
  }, [token, isPaused, exchangeSelection, spreadMin, showNegativeEntries, pollIntervalSec]);

  const openFiltersModal = useCallback(() => {
    setDraft({
      exchangeSelection: {
        buySpot: [...exchangeSelection.buySpot],
        buyFuture: [...exchangeSelection.buyFuture],
        sellFuture: [...exchangeSelection.sellFuture],
      },
      spreadMin,
      spreadMax,
      volumeMin,
      volumeMax,
      pollIntervalSec,
      hoursFilter,
      blacklistSymbols: [...blacklistSymbols],
      blacklistInput: '',
    });
    setFiltersOpen(true);
  }, [exchangeSelection, spreadMin, spreadMax, volumeMin, volumeMax, pollIntervalSec, hoursFilter, blacklistSymbols]);

  const applyFilters = () => {
    setExchangeSelection(draft.exchangeSelection);
    setSpreadMin(draft.spreadMin);
    setSpreadMax(draft.spreadMax);
    setVolumeMin(draft.volumeMin);
    setVolumeMax(draft.volumeMax);
    setPollIntervalSec(Math.max(1, Number(draft.pollIntervalSec) || 1));
    setHoursFilter(draft.hoursFilter);
    setBlacklistSymbols(draft.blacklistSymbols);
    setFiltersOpen(false);
    setPage(0);
  };

  const filteredData = useMemo(() => {
    const buySpotSet = new Set(exchangeSelection.buySpot.map((e) => e.toLowerCase()));
    const buyFutSet = new Set(exchangeSelection.buyFuture.map((e) => e.toLowerCase()));
    const sellFutSet = new Set(exchangeSelection.sellFuture.map((e) => e.toLowerCase()));
    const excludedSet = new Set(excludedList.map((e) => e.key));
    const blacklistSet = new Set(blacklistSymbols);

    const minS = Number(spreadMin) || 0;
    const maxS = Number(spreadMax) || 0;
    const minV = Number(volumeMin) || 0;
    const maxV = Number(volumeMax) || 0;
    const q = search.trim().toUpperCase();

    const list = scannerItems.filter((item) => {
      if (excludedSet.has(item.key)) return false;

      const buyEx = item.buyExchange.toLowerCase();
      const sellEx = item.sellExchange.toLowerCase();
      if (!sellFutSet.has(sellEx)) return false;
      if (item.type === 'SPOT_FUTURE') {
        if (!buySpotSet.has(buyEx)) return false;
        if (item.strategy !== 'BUY_SPOT_SELL_FUTURE') return false;
      } else if (!buyFutSet.has(buyEx)) {
        return false;
      }

      if (showNegativeEntries) {
        if (item.spreadPercentage >= 0) return false;
      } else {
        if (item.spreadPercentage < 0) return false;
        if (minS > 0 && Math.abs(item.spreadPercentage) < minS) return false;
      }
      if (maxS > 0 && Math.abs(item.spreadPercentage) > maxS) return false;

      if (minV > 0) {
        const hasBuy = item.volume24hBuy > 0;
        const hasSell = item.volume24hSell > 0;
        if (hasBuy || hasSell) {
          if (!(hasBuy && item.volume24hBuy >= minV && hasSell && item.volume24hSell >= minV)) return false;
        }
      }
      if (maxV > 0) {
        if ((item.volume24hBuy > 0 && item.volume24hBuy > maxV) || (item.volume24hSell > 0 && item.volume24hSell > maxV)) {
          return false;
        }
      }

      if (blacklistSet.has(item.base.toUpperCase())) return false;
      if (q && !item.ticker.toUpperCase().includes(q)) return false;
      return true;
    });

    if (sortKey && sortDir) {
      list.sort((a, b) => {
        let cmp = 0;
        if (sortKey === 'ticker') cmp = a.ticker.localeCompare(b.ticker);
        else if (sortKey === 'spread') cmp = a.spreadPercentage - b.spreadPercentage;
        else if (sortKey === 'fundingRate') cmp = (a.sellFundingRate ?? 0) - (b.sellFundingRate ?? 0);
        else if (sortKey === 'invertidas') {
          const va = showNegativeEntries ? a.exitSpreadHits4h : getInvertidasCount(a, hoursFilter);
          const vb = showNegativeEntries ? b.exitSpreadHits4h : getInvertidasCount(b, hoursFilter);
          cmp = va - vb;
        }
        return sortDir === 'desc' ? -cmp : cmp;
      });
    }

    return list;
  }, [
    scannerItems,
    exchangeSelection,
    excludedList,
    blacklistSymbols,
    spreadMin,
    spreadMax,
    volumeMin,
    volumeMax,
    search,
    showNegativeEntries,
    sortKey,
    sortDir,
    hoursFilter,
  ]);

  const pagedData = useMemo(
    () => filteredData.slice(page * rowsPerPage, page * rowsPerPage + rowsPerPage),
    [filteredData, page, rowsPerPage],
  );

  const handleSort = (col: Exclude<SortKey, null>) => {
    if (sortKey !== col) {
      setSortKey(col);
      setSortDir('desc');
    } else if (sortDir === 'desc') {
      setSortDir('asc');
    } else {
      setSortKey(null);
      setSortDir(null);
    }
  };

  const openExchanges = (item: NormalizedScannerItem) => {
    window.open(getExchangeTradeUrl(item.buyExchange, item.base, item.quote, item.buyMarket), '_blank', 'noopener,noreferrer');
    window.open(getExchangeTradeUrl(item.sellExchange, item.base, item.quote, item.sellMarket), '_blank', 'noopener,noreferrer');
  };

  const toggleDraftExchange = (ex: string, cat: keyof ExchangeSelection, checked: boolean) => {
    setDraft((prev) => ({
      ...prev,
      exchangeSelection: {
        ...prev.exchangeSelection,
        [cat]: checked
          ? Array.from(new Set([...prev.exchangeSelection[cat], ex]))
          : prev.exchangeSelection[cat].filter((x) => x !== ex),
      },
    }));
  };

  const analysisGlobeOpps: Opportunity[] = useMemo(() => {
    if (!analysisItem) return [];
    return [
      {
        type: analysisItem.type,
        symbol: analysisItem.base,
        current: analysisItem.quote,
        buyFrom: analysisItem.buyExchange,
        buyType: analysisItem.buyMarket,
        buyPrice: analysisItem.buyPrice,
        buyVol24: analysisItem.volume24hBuy,
        buyFundingRate: analysisItem.buyFundingRate ?? 0,
        sellTo: analysisItem.sellExchange,
        sellType: analysisItem.sellMarket,
        sellPrice: analysisItem.sellPrice,
        sellVol24: analysisItem.volume24hSell,
        sellFundingRate: analysisItem.sellFundingRate ?? 0,
        entrySpread: analysisItem.spreadPercentage,
        exitSpread: analysisItem.spreadExitPercentage,
        code: analysisItem.unique,
        createdAt: '',
        updatedAt: '',
      },
    ];
  }, [analysisItem]);

  return (
    <div>
      {/* Integrated Scanner Card */}
      <div className="glass-panel scanner-shell">
        {/* Top Integrated Toolbar */}
        <div className="scanner-toolbar">
          {/* LEFT: Status + Last Updated */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
              <span className={`badge ${isPaused ? 'badge-warn' : apiConnected ? 'badge-live' : 'badge-warn'}`}>
                <Radio size={13} />
                {isPaused ? 'PAUSADO' : apiConnected ? `AO VIVO · ${latencyMs}ms` : 'CONECTANDO'}
              </span>
              <span style={{ fontSize: '0.8rem', color: 'var(--muted)' }}>
                {filteredData.length} oportunidades · {lastUpdated || '—'}
              </span>
            </div>
            {pollError && <span style={{ fontSize: '0.75rem', color: 'var(--red)' }}>{pollError}</span>}
          </div>

          {/* CENTER: Search */}
          <div style={{ position: 'relative', minWidth: 230, flex: '0 1 290px' }}>
            <Search size={15} color="var(--muted)" style={{ position: 'absolute', left: 11, top: 11 }} />
            <input
              className="input"
              style={{ width: '100%', paddingLeft: 32 }}
              placeholder="Buscar sinais..."
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setPage(0);
              }}
            />
          </div>

          {/* RIGHT: Toolbar Buttons */}
          <div className="toolbar-group">
            <button
              type="button"
              className={`btn btn-icon ${isPaused ? 'btn-primary' : ''}`}
              title={isPaused ? 'Retomar (Espaço)' : 'Pausar (Espaço)'}
              onClick={() => setIsPaused((v) => !v)}
            >
              {isPaused ? <Play size={15} /> : <Pause size={15} />}
            </button>
            <button
              type="button"
              className={`toggle-pill ${isProMode ? 'active' : ''}`}
              title="Modo PRO (Taxas, Liquidez, Volume e Duração)"
              onClick={() => setIsProMode((v) => !v)}
            >
              PRO
            </button>
            <button
              type="button"
              className={`toggle-pill ${showExitSpread ? 'active' : ''}`}
              title="MS — Mostrar spread de saída ao lado do spread"
              onClick={() => setShowExitSpread((v) => !v)}
            >
              MS
            </button>
            <button
              type="button"
              className={`toggle-pill ${hideFundingRates ? 'active' : ''}`}
              title="TX — Ocultar taxas de financiamento"
              onClick={() => setHideFundingRates((v) => !v)}
            >
              TX
            </button>
            <button
              type="button"
              className={`toggle-pill ${showNegativeEntries ? 'active' : ''}`}
              title="EN — Entradas Negativas"
              onClick={() => {
                setShowNegativeEntries((v) => !v);
                setPage(0);
              }}
            >
              EN
            </button>
            <button type="button" className="btn" title="Filtros do Scanner" onClick={openFiltersModal}>
              <Filter size={14} /> Filtros
            </button>
            <button
              type="button"
              className="btn btn-icon"
              title="Oportunidades Excluídas"
              onClick={() => setExcludedOpen(true)}
            >
              <Ban size={15} />
              {excludedList.length > 0 && <span className="pill-count">{excludedList.length}</span>}
            </button>
          </div>
        </div>

        {/* Scanner Table */}
        <div className="table-wrap" style={{ border: 'none', borderRadius: 0 }}>
          <table>
            <thead>
              <tr>
                <th className="sortable" onClick={() => handleSort('ticker')}>
                  OPORTUNIDADE <ArrowUpDown size={12} />
                </th>
                <th>COMPRA</th>
                <th>VENDA</th>
                <th className="sortable" onClick={() => handleSort('spread')}>
                  SPREAD <ArrowUpDown size={12} />
                </th>
                {!hideFundingRates && (
                  <th className="sortable" onClick={() => handleSort('fundingRate')}>
                    TAXA FINANC. <ArrowUpDown size={12} />
                  </th>
                )}
                <th className="sortable" onClick={() => handleSort('invertidas')}>
                  {showNegativeEntries ? 'SAÍDAS +1.5%' : `INVERTIDAS ${hoursFilter}H`} <ArrowUpDown size={12} />
                </th>
                <th>AÇÕES</th>
              </tr>
            </thead>
            <tbody>
              {pagedData.length === 0 ? (
                <tr>
                  <td colSpan={hideFundingRates ? 6 : 7} style={{ textAlign: 'center', color: 'var(--muted)', padding: 42 }}>
                    Nenhuma oportunidade encontrada para os filtros atuais.
                  </td>
                </tr>
              ) : (
                pagedData.map((item) => {
                  const isMuted = mutedTickers.has(item.ticker);
                  const frInfo = getFundingRateInfo(item);
                  const buyUrl = getExchangeTradeUrl(item.buyExchange, item.base, item.quote, item.buyMarket);
                  const sellUrl = getExchangeTradeUrl(item.sellExchange, item.base, item.quote, item.sellMarket);
                  const invCount = showNegativeEntries
                    ? item.exitSpreadHits4h
                    : getInvertidasCount(item, hoursFilter);
                  const maxCap =
                    item.volumeBestBuy > 0 && item.volumeBestSell > 0
                      ? Math.min(item.volumeBestBuy, item.volumeBestSell)
                      : Math.max(item.volumeBestBuy, item.volumeBestSell);

                  return (
                    <tr key={item.key} style={{ opacity: isMuted ? 0.45 : 1 }}>
                      {/* OPORTUNIDADE */}
                      <td>
                        <div style={{ fontWeight: 700, fontSize: '0.94rem' }}>{item.base}</div>
                        <span className="badge badge-type" style={{ marginTop: 4 }}>
                          {item.type === 'SPOT_FUTURE' ? 'SPOT · FUTURO' : 'FUTURO · FUTURO'}
                        </span>
                      </td>

                      {/* COMPRA */}
                      <td>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                          <span style={{ fontWeight: 600 }}>{item.buyExchange}</span>
                          <a href={buyUrl} target="_blank" rel="noopener noreferrer" style={{ color: 'var(--accent)' }}>
                            <ExternalLink size={12} />
                          </a>
                          <span className="mono" style={{ color: 'var(--muted)', fontSize: '0.82rem' }}>
                            {formatPrice(item.buyPrice)}
                          </span>
                        </div>
                        <div style={{ display: 'flex', gap: 8, marginTop: 3, fontSize: '0.73rem', color: 'var(--muted)' }}>
                          {!isProMode ? (
                            <>
                              {item.volume24hBuy > 0 && <span>VOL: {formatVolume(item.volume24hBuy)}</span>}
                              {item.buyFundingRate != null && <span>FR: {formatFR(item.buyFundingRate)}</span>}
                            </>
                          ) : (
                            <>
                              <span>LIQ: {item.volumeBestBuy > 0 ? formatVolume(item.volumeBestBuy) : '—'}</span>
                              <span>VOL: {item.volume24hBuy > 0 ? formatVolume(item.volume24hBuy) : '—'}</span>
                            </>
                          )}
                        </div>
                        {isProMode && item.buyExchangePro && (
                          <div style={{ display: 'flex', gap: 4, marginTop: 4 }}>
                            <span className={`chip-mini ${item.buyExchangePro.depositEnabled ? 'ok' : 'err'}`}>DEP</span>
                            <span className={`chip-mini ${item.buyExchangePro.withdrawEnabled ? 'ok' : 'err'}`}>SAQ</span>
                          </div>
                        )}
                      </td>

                      {/* VENDA */}
                      <td>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                          <span style={{ fontWeight: 600 }}>{item.sellExchange}</span>
                          <a href={sellUrl} target="_blank" rel="noopener noreferrer" style={{ color: 'var(--accent)' }}>
                            <ExternalLink size={12} />
                          </a>
                          <span className="mono" style={{ color: 'var(--muted)', fontSize: '0.82rem' }}>
                            {formatPrice(item.sellPrice)}
                          </span>
                        </div>
                        <div style={{ display: 'flex', gap: 8, marginTop: 3, fontSize: '0.73rem', color: 'var(--muted)' }}>
                          {!isProMode ? (
                            <>
                              {item.type !== 'SPOT_FUTURE' && item.volume24hSell > 0 && (
                                <span>VOL: {formatVolume(item.volume24hSell)}</span>
                              )}
                              {item.sellFundingRate != null && <span>FR: {formatFR(item.sellFundingRate)}</span>}
                            </>
                          ) : (
                            <>
                              <span>LIQ: {item.volumeBestSell > 0 ? formatVolume(item.volumeBestSell) : '—'}</span>
                              <span>VOL: {item.volume24hSell > 0 ? formatVolume(item.volume24hSell) : '—'}</span>
                            </>
                          )}
                        </div>
                      </td>

                      {/* SPREAD */}
                      <td>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                          <span className={`mono ${item.spreadPercentage > 0 ? 'spread-pos' : 'spread-neg'}`} style={{ fontSize: '0.96rem' }}>
                            {formatSignedPercent(item.spreadPercentage)}
                          </span>
                          {showExitSpread && (
                            <span className={`mono ${item.spreadExitPercentage >= 0 ? 'spread-pos' : 'spread-neg'}`} style={{ fontSize: '0.82rem' }}>
                              | {formatSignedPercent(item.spreadExitPercentage)}
                            </span>
                          )}
                        </div>
                        {isProMode && maxCap > 0 && (
                          <div style={{ fontSize: '0.72rem', color: 'var(--muted)', marginTop: 2 }}>
                            LIQ: {formatVolume(maxCap)}
                          </div>
                        )}
                      </td>

                      {/* TAXA FINANC. */}
                      {!hideFundingRates && (
                        <td>
                          {frInfo.label !== '—' ? (
                            <div>
                              <div className={`mono ${frInfo.semantic === 'receive' ? 'spread-pos' : 'spread-neg'}`} style={{ fontSize: '0.88rem' }}>
                                {frInfo.label}
                              </div>
                              <div style={{ fontSize: '0.7rem', color: 'var(--muted)' }}>{frInfo.sub}</div>
                            </div>
                          ) : (
                            <span style={{ color: 'var(--muted)' }}>—</span>
                          )}
                        </td>
                      )}

                      {/* INVERTIDAS */}
                      <td>
                        <div style={{ fontWeight: 600, color: '#eab308', fontSize: '0.85rem' }}>
                          {invCount} {showNegativeEntries ? 'saídas' : 'invertidas'}
                        </div>
                        {isProMode && item.lastInvertidaDurationSec > 0 && (
                          <div style={{ display: 'inline-flex', alignItems: 'center', gap: 4, fontSize: '0.72rem', color: 'var(--muted)' }}>
                            <Clock size={11} /> {formatDuration(item.lastInvertidaDurationSec)}
                          </div>
                        )}
                      </td>

                      {/* AÇÕES */}
                      <td>
                        <div style={{ display: 'flex', gap: 5 }}>
                          <button
                            type="button"
                            className="btn btn-icon"
                            title={isMuted ? 'Reativar Sinal' : 'Silenciar Sinal'}
                            onClick={() =>
                              setMutedTickers((prev) => {
                                const next = new Set(prev);
                                if (next.has(item.ticker)) next.delete(item.ticker);
                                else next.add(item.ticker);
                                return next;
                              })
                            }
                          >
                            {isMuted ? <Volume2 size={14} /> : <VolumeX size={14} />}
                          </button>
                          <button
                            type="button"
                            className="btn btn-icon"
                            title="Abrir Corretoras"
                            onClick={() => openExchanges(item)}
                          >
                            <ExternalLink size={14} />
                          </button>
                          <button
                            type="button"
                            className="btn btn-icon"
                            title="Card de Análise 3D"
                            onClick={() => setAnalysisItem(item)}
                          >
                            <BarChart3 size={14} />
                          </button>
                          <button
                            type="button"
                            className="btn btn-icon"
                            title="Excluir oportunidade"
                            onClick={() =>
                              setExcludedList((prev) => [
                                ...prev,
                                { key: item.key, ticker: item.ticker, buyExchange: item.buyExchange, sellExchange: item.sellExchange },
                              ])
                            }
                          >
                            <Trash2 size={14} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {/* Pagination Footer */}
        <div className="pagination-bar">
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <span>Linhas por página:</span>
            <select
              className="select"
              style={{ padding: '4px 8px' }}
              value={rowsPerPage}
              onChange={(e) => {
                setRowsPerPage(Number(e.target.value));
                setPage(0);
              }}
            >
              <option value={50}>50</option>
              <option value={100}>100</option>
              <option value={200}>200</option>
            </select>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <span>
              Página {page + 1} de {Math.max(1, Math.ceil(filteredData.length / rowsPerPage))}
            </span>
            <button type="button" className="btn" disabled={page === 0} onClick={() => setPage((p) => Math.max(0, p - 1))}>
              Anterior
            </button>
            <button
              type="button"
              className="btn"
              disabled={(page + 1) * rowsPerPage >= filteredData.length}
              onClick={() => setPage((p) => p + 1)}
            >
              Próxima
            </button>
          </div>
        </div>
      </div>

      {/* Filtros do Scanner Modal */}
      {filtersOpen && (
        <div className="modal-backdrop" onClick={() => setFiltersOpen(false)}>
          <div className="glass-panel modal-card" style={{ maxWidth: 680 }} onClick={(e) => e.stopPropagation()}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 16 }}>
              <h2 style={{ margin: 0, fontSize: '1.15rem' }}>Filtros do Scanner</h2>
              <button type="button" className="btn btn-icon" onClick={() => setFiltersOpen(false)}>
                <X size={18} />
              </button>
            </div>

            <div style={{ marginBottom: 18 }}>
              <div style={{ fontSize: '0.85rem', fontWeight: 700, color: 'var(--accent)', marginBottom: 8 }}>
                Exchanges e Tipos de Arbitragem
              </div>
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>Exchange</th>
                      <th>Compra</th>
                      <th>Venda</th>
                    </tr>
                  </thead>
                  <tbody>
                    {ALL_EXCHANGES.map((ex) => (
                      <tr key={ex}>
                        <td style={{ fontWeight: 600 }}>{ex}</td>
                        <td>
                          <label style={{ marginRight: 12, cursor: 'pointer' }}>
                            <input
                              type="checkbox"
                              checked={draft.exchangeSelection.buySpot.includes(ex)}
                              onChange={(e) => toggleDraftExchange(ex, 'buySpot', e.target.checked)}
                            />{' '}
                            Spot
                          </label>
                          <label style={{ cursor: 'pointer' }}>
                            <input
                              type="checkbox"
                              checked={draft.exchangeSelection.buyFuture.includes(ex)}
                              onChange={(e) => toggleDraftExchange(ex, 'buyFuture', e.target.checked)}
                            />{' '}
                            Futuros
                          </label>
                        </td>
                        <td>
                          <label style={{ cursor: 'pointer' }}>
                            <input
                              type="checkbox"
                              checked={draft.exchangeSelection.sellFuture.includes(ex)}
                              onChange={(e) => toggleDraftExchange(ex, 'sellFuture', e.target.checked)}
                            />{' '}
                            Futuros
                          </label>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>

            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 12, marginBottom: 16 }}>
              <div className="field">
                <label>Spread mínimo (%)</label>
                <input
                  className="input"
                  type="number"
                  step="0.01"
                  value={draft.spreadMin}
                  onChange={(e) => setDraft((p) => ({ ...p, spreadMin: e.target.value }))}
                />
              </div>
              <div className="field">
                <label>Spread máximo (%)</label>
                <input
                  className="input"
                  type="number"
                  step="0.1"
                  value={draft.spreadMax}
                  onChange={(e) => setDraft((p) => ({ ...p, spreadMax: e.target.value }))}
                />
              </div>
              <div className="field">
                <label>Volume mínimo 24h (USD)</label>
                <input
                  className="input"
                  type="number"
                  step="100"
                  value={draft.volumeMin}
                  onChange={(e) => setDraft((p) => ({ ...p, volumeMin: e.target.value }))}
                />
              </div>
              <div className="field">
                <label>Volume máximo 24h (USD)</label>
                <input
                  className="input"
                  type="number"
                  step="100"
                  value={draft.volumeMax}
                  onChange={(e) => setDraft((p) => ({ ...p, volumeMax: e.target.value }))}
                />
              </div>
              <div className="field">
                <label>Intervalo de atualização (seg)</label>
                <input
                  className="input"
                  type="number"
                  min={1}
                  value={draft.pollIntervalSec}
                  onChange={(e) => setDraft((p) => ({ ...p, pollIntervalSec: Number(e.target.value) || 1 }))}
                />
              </div>
              <div className="field">
                <label>Janela de Invertidas</label>
                <select
                  className="select"
                  value={draft.hoursFilter}
                  onChange={(e) => setDraft((p) => ({ ...p, hoursFilter: Number(e.target.value) }))}
                >
                  <option value={1}>1 Hora</option>
                  <option value={2}>2 Horas</option>
                  <option value={3}>3 Horas</option>
                  <option value={4}>4 Horas</option>
                </select>
              </div>
            </div>

            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <button type="button" className="btn" onClick={() => setFiltersOpen(false)}>
                Cancelar
              </button>
              <button type="button" className="btn btn-primary" onClick={applyFilters}>
                Aplicar Filtros
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Excluded Opportunities Modal */}
      {excludedOpen && (
        <div className="modal-backdrop" onClick={() => setExcludedOpen(false)}>
          <div className="glass-panel modal-card" style={{ maxWidth: 500 }} onClick={(e) => e.stopPropagation()}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 14 }}>
              <h3 style={{ margin: 0 }}>Oportunidades Excluídas ({excludedList.length})</h3>
              <button type="button" className="btn btn-icon" onClick={() => setExcludedOpen(false)}>
                <X size={16} />
              </button>
            </div>
            {excludedList.length === 0 ? (
              <p style={{ color: 'var(--muted)', fontSize: '0.88rem' }}>Nenhuma oportunidade excluída.</p>
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                {excludedList.map((ex) => (
                  <div key={ex.key} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', padding: 10, borderRadius: 8, background: 'rgba(15,23,42,0.55)' }}>
                    <span>
                      <strong>{ex.ticker}</strong> · {ex.buyExchange} → {ex.sellExchange}
                    </span>
                    <button
                      type="button"
                      className="btn"
                      onClick={() => setExcludedList((prev) => prev.filter((item) => item.key !== ex.key))}
                    >
                      <RotateCcw size={13} /> Restaurar
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* 3D Spatial Analysis Modal */}
      {analysisItem && (
        <div className="modal-backdrop" onClick={() => setAnalysisItem(null)}>
          <div className="glass-panel modal-card" style={{ maxWidth: 820 }} onClick={(e) => e.stopPropagation()}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 14 }}>
              <div>
                <h2 style={{ margin: 0, fontSize: '1.25rem' }}>
                  {analysisItem.ticker} — Card de Análise 3D
                </h2>
                <span className="badge badge-type" style={{ marginTop: 6 }}>
                  {analysisItem.type === 'SPOT_FUTURE' ? 'SPOT · FUTURO' : 'FUTURO · FUTURO'}
                </span>
              </div>
              <button type="button" className="btn btn-icon" onClick={() => setAnalysisItem(null)}>
                <X size={18} />
              </button>
            </div>

            <div className="stats-grid" style={{ marginBottom: 16 }}>
              <Tilt3DCard className="stat-card" maxTilt={6}>
                <div className="stat-label">Compra ({analysisItem.buyExchange})</div>
                <div className="stat-value mono">${formatPrice(analysisItem.buyPrice)}</div>
              </Tilt3DCard>
              <Tilt3DCard className="stat-card" maxTilt={6}>
                <div className="stat-label">Venda ({analysisItem.sellExchange})</div>
                <div className="stat-value mono">${formatPrice(analysisItem.sellPrice)}</div>
              </Tilt3DCard>
              <Tilt3DCard className="stat-card" maxTilt={6}>
                <div className="stat-label">Spread Entrada / Saída</div>
                <div className="stat-value mono spread-pos">
                  {formatSignedPercent(analysisItem.spreadPercentage)} | {formatSignedPercent(analysisItem.spreadExitPercentage)}
                </div>
              </Tilt3DCard>
            </div>

            <div className="glass-panel globe-panel" style={{ marginBottom: 14 }}>
              <ArbitrageGlobe3D opportunities={analysisGlobeOpps} activeSymbol={analysisItem.ticker} />
            </div>

            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <button type="button" className="btn btn-primary" onClick={() => openExchanges(analysisItem)}>
                <ExternalLink size={14} /> Abrir Corretoras
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
