import React, { useEffect, useMemo, useState } from 'react';
import {
  BarChart3,
  ExternalLink,
  Filter,
  Layers,
  Radio,
  Search,
  Trash2,
  X,
} from 'lucide-react';
import { api } from '../api';
import type { MonitorOperationEntity, MonitorResponse, Opportunity, SymbolInfo } from '../types';
import {
  ALL_EXCHANGES,
  formatPrice,
  formatSignedPercent,
  formatVolume,
  getExchangeTradeUrl,
} from '../utils/formatters';
import { ArbitrageGlobe3D } from './ArbitrageGlobe3D';
import { Tilt3DCard } from './Tilt3DCard';

interface Props {
  token: string;
  initialSymbol: string;
}

export const MonitorView: React.FC<Props> = ({ token, initialSymbol }) => {
  const [subTab, setSubTab] = useState<'spot_monitor' | 'all_symbols'>('spot_monitor');
  const [operations, setOperations] = useState<MonitorOperationEntity[]>([]);
  const [allSymbols, setAllSymbols] = useState<SymbolInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [lastUpdated, setLastUpdated] = useState('—');

  // Filter sidebar state
  const [sidebarOpen, setSidebarOpen] = useState(true);
  const [buyExchanges, setBuyExchanges] = useState<string[]>([...ALL_EXCHANGES]);
  const [sellExchanges, setSellExchanges] = useState<string[]>([...ALL_EXCHANGES]);
  const [networkMatch, setNetworkMatch] = useState(false);
  const [spreadMin, setSpreadMin] = useState('');
  const [volumeMin, setVolumeMin] = useState('');

  // Table state
  const [search, setSearch] = useState('');
  const [hiddenTickers, setHiddenTickers] = useState<Record<string, boolean>>({});
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(50);

  // Detail Modal (HistoryDetailsModal + 3D Globe)
  const [inspectSymbol, setInspectSymbol] = useState<string | null>(
    initialSymbol && initialSymbol !== 'BTCUSDT' ? initialSymbol : null,
  );
  const [selectedOp, setSelectedOp] = useState<MonitorOperationEntity | null>(null);
  const [detailData, setDetailData] = useState<MonitorResponse | null>(null);

  // Poll GET /v1/arbitrage every 2.5s
  useEffect(() => {
    let active = true;
    const fetchMonitor = async () => {
      if (buyExchanges.length === 0 || sellExchanges.length === 0) {
        setOperations([]);
        return;
      }
      setLoading(true);
      try {
        const list = await api.getArbitrage(token, {
          buyExchange: buyExchanges.join(','),
          sellExchange: sellExchanges.join(','),
          networkMatch,
          spreadMin: Number(spreadMin) || undefined,
          volumeMin: Number(volumeMin) || undefined,
        });
        if (active && Array.isArray(list)) {
          setOperations(list);
          setLastUpdated(new Date().toLocaleTimeString('pt-BR', { hour12: false }));
        }
      } catch {
        // ignore transient error
      } finally {
        if (active) setLoading(false);
      }
    };

    fetchMonitor();
    const timer = window.setInterval(fetchMonitor, 2500);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [token, buyExchanges, sellExchanges, networkMatch, spreadMin, volumeMin]);

  // Load all tracked symbols (GET /v1/symbols)
  useEffect(() => {
    let active = true;
    const loadSyms = () => {
      api
        .getSymbols(token)
        .then((res) => {
          if (active && Array.isArray(res.symbols)) setAllSymbols(res.symbols);
        })
        .catch(() => {});
    };
    loadSyms();
    const timer = window.setInterval(loadSyms, 6000);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [token]);

  // Live 1s detail ticks when modal is open
  useEffect(() => {
    if (!inspectSymbol) {
      setDetailData(null);
      return;
    }
    let active = true;
    const load = () => {
      api
        .getMonitor(token, inspectSymbol.replace('/', ''))
        .then((res) => active && setDetailData(res))
        .catch(() => {});
    };
    load();
    const timer = window.setInterval(load, 1000);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [token, inspectSymbol]);

  const visibleOps = useMemo(() => {
    const q = search.trim().toUpperCase();
    return operations.filter((op) => {
      if (hiddenTickers[op.ticker]) return false;
      if (q && !op.ticker.toUpperCase().includes(q)) return false;
      return true;
    });
  }, [operations, hiddenTickers, search]);

  const pagedOps = useMemo(
    () => visibleOps.slice(page * rowsPerPage, page * rowsPerPage + rowsPerPage),
    [visibleOps, page, rowsPerPage],
  );

  const visibleSymbols = useMemo(() => {
    const q = search.trim().toUpperCase();
    return allSymbols
      .filter((s) => !q || s.symbol.includes(q))
      .slice(0, 250);
  }, [allSymbols, search]);

  const bestSpread = useMemo(() => {
    if (visibleOps.length === 0) return 0;
    return Math.max(...visibleOps.map((o) => o.profit_percent_ask_bid));
  }, [visibleOps]);

  const toggleExchange = (list: string[], setList: React.Dispatch<React.SetStateAction<string[]>>, ex: string) => {
    setList((prev) => (prev.includes(ex) ? prev.filter((x) => x !== ex) : [...prev, ex]));
    setPage(0);
  };

  const modalGlobeOpps: Opportunity[] = useMemo(() => {
    if (!selectedOp) return detailData?.opportunities ?? [];
    const [base, quote = 'USDT'] = selectedOp.ticker.split(/[/\-_]/);
    return [
      {
        type: 'SPOT_SPOT',
        symbol: base,
        current: quote,
        buyFrom: selectedOp.best_buy_exchange_name,
        buyType: 'SPOT',
        buyPrice: selectedOp.min_price_ask,
        buyVol24: selectedOp.volume_best_buy,
        buyFundingRate: 0,
        sellTo: selectedOp.best_sell_exchange_name,
        sellType: 'SPOT',
        sellPrice: selectedOp.max_price_bid,
        sellVol24: selectedOp.volume_best_sell,
        sellFundingRate: 0,
        entrySpread: selectedOp.profit_percent_ask_bid,
        exitSpread: selectedOp.spread_exit,
        code: selectedOp.unique,
        createdAt: selectedOp.created_at,
        updatedAt: '',
      },
    ];
  }, [selectedOp, detailData]);

  return (
    <div className={sidebarOpen ? 'monitor-arb-layout' : ''}>
      {/* Left Collapsible Filter Sidebar */}
      {sidebarOpen && (
        <aside className="glass-panel monitor-sidebar">
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 14 }}>
            <h3 style={{ margin: 0, fontSize: '0.95rem' }}>Filtros</h3>
            <button type="button" className="btn btn-icon" onClick={() => setSidebarOpen(false)}>
              <X size={15} />
            </button>
          </div>

          <div style={{ marginBottom: 16 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 6 }}>
              <span className="stat-label">Compra</span>
              <button
                type="button"
                className="link-btn"
                onClick={() =>
                  setBuyExchanges((prev) => (prev.length === ALL_EXCHANGES.length ? [] : [...ALL_EXCHANGES]))
                }
              >
                {buyExchanges.length === ALL_EXCHANGES.length ? 'Limpar' : 'Todas'}
              </button>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 5 }}>
              {ALL_EXCHANGES.map((ex) => (
                <label key={`buy-${ex}`} style={{ fontSize: '0.84rem', cursor: 'pointer' }}>
                  <input
                    type="checkbox"
                    checked={buyExchanges.includes(ex)}
                    onChange={() => toggleExchange(buyExchanges, setBuyExchanges, ex)}
                  />{' '}
                  {ex}
                </label>
              ))}
            </div>
          </div>

          <div style={{ marginBottom: 16 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 6 }}>
              <span className="stat-label">Venda</span>
              <button
                type="button"
                className="link-btn"
                onClick={() =>
                  setSellExchanges((prev) => (prev.length === ALL_EXCHANGES.length ? [] : [...ALL_EXCHANGES]))
                }
              >
                {sellExchanges.length === ALL_EXCHANGES.length ? 'Limpar' : 'Todas'}
              </button>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 5 }}>
              {ALL_EXCHANGES.map((ex) => (
                <label key={`sell-${ex}`} style={{ fontSize: '0.84rem', cursor: 'pointer' }}>
                  <input
                    type="checkbox"
                    checked={sellExchanges.includes(ex)}
                    onChange={() => toggleExchange(sellExchanges, setSellExchanges, ex)}
                  />{' '}
                  {ex}
                </label>
              ))}
            </div>
          </div>

          <div className="field">
            <label style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer' }}>
              <input type="checkbox" checked={networkMatch} onChange={(e) => setNetworkMatch(e.target.checked)} />
              Apenas redes em comum
            </label>
          </div>

          <div className="field">
            <label>Spread Mínimo (%)</label>
            <input
              className="input"
              type="number"
              step="0.1"
              placeholder="Ex: 0.5"
              value={spreadMin}
              onChange={(e) => setSpreadMin(e.target.value)}
            />
          </div>

          <div className="field">
            <label>Volume Mínimo ($)</label>
            <input
              className="input"
              type="number"
              step="1000"
              placeholder="Ex: 50000"
              value={volumeMin}
              onChange={(e) => setVolumeMin(e.target.value)}
            />
          </div>
        </aside>
      )}

      {/* Main Content */}
      <section style={{ minWidth: 0 }}>
        {/* Monitor Summary Cards */}
        <div className="stats-grid" style={{ marginBottom: 16 }}>
          <Tilt3DCard className="stat-card" maxTilt={7}>
            <div className="stat-label">Oportunidades Encontradas</div>
            <div className="stat-value">{visibleOps.length}</div>
          </Tilt3DCard>
          <Tilt3DCard className="stat-card" maxTilt={7}>
            <div className="stat-label">Melhor Spread</div>
            <div className="stat-value spread-pos">{formatSignedPercent(bestSpread)}</div>
          </Tilt3DCard>
          <Tilt3DCard className="stat-card" maxTilt={7}>
            <div className="stat-label">Moedas Rastreadas</div>
            <div className="stat-value">{allSymbols.length.toLocaleString()}</div>
          </Tilt3DCard>
          <Tilt3DCard className="stat-card" maxTilt={7}>
            <div className="stat-label">Última Busca</div>
            <div className="stat-value mono" style={{ fontSize: '1.05rem', marginTop: 10 }}>
              {lastUpdated}
            </div>
          </Tilt3DCard>
        </div>

        {/* Main Glass Table Card */}
        <div className="glass-panel scanner-shell">
          <div className="scanner-toolbar">
            <div className="toolbar-group">
              {!sidebarOpen && (
                <button type="button" className="btn" onClick={() => setSidebarOpen(true)}>
                  <Filter size={14} /> Filtros
                </button>
              )}
              <button
                type="button"
                className={`toggle-pill ${subTab === 'spot_monitor' ? 'active' : ''}`}
                onClick={() => setSubTab('spot_monitor')}
              >
                <Radio size={12} style={{ marginRight: 5, verticalAlign: 'middle' }} />
                Monitor Spot × Spot ({visibleOps.length})
              </button>
              <button
                type="button"
                className={`toggle-pill ${subTab === 'all_symbols' ? 'active' : ''}`}
                onClick={() => setSubTab('all_symbols')}
              >
                <Layers size={12} style={{ marginRight: 5, verticalAlign: 'middle' }} />
                Todas as Moedas ({allSymbols.length.toLocaleString()})
              </button>
            </div>

            <div style={{ position: 'relative', minWidth: 230, flex: '0 1 280px' }}>
              <Search size={15} color="var(--muted)" style={{ position: 'absolute', left: 11, top: 11 }} />
              <input
                className="input"
                style={{ width: '100%', paddingLeft: 32 }}
                placeholder="Buscar ativo..."
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value);
                  setPage(0);
                }}
              />
            </div>

            <span className={`badge ${loading ? 'badge-warn' : 'badge-live'}`}>
              {loading ? 'ATUALIZANDO' : 'MONITOR ATIVO'}
            </span>
          </div>

          {subTab === 'spot_monitor' ? (
            <>
              <div className="table-wrap" style={{ border: 'none', borderRadius: 0 }}>
                <table>
                  <thead>
                    <tr>
                      <th>OPORTUNIDADE</th>
                      <th>COMPRA</th>
                      <th>VENDA</th>
                      <th>SPREAD ENTRADA</th>
                      <th>INVERTIDAS</th>
                      <th>REDES</th>
                      <th>AÇÕES</th>
                    </tr>
                  </thead>
                  <tbody>
                    {pagedOps.length === 0 ? (
                      <tr>
                        <td colSpan={7} style={{ textAlign: 'center', color: 'var(--muted)', padding: 40 }}>
                          Nenhuma oportunidade Spot × Spot encontrada para os filtros atuais.
                        </td>
                      </tr>
                    ) : (
                      pagedOps.map((op) => {
                        const [base, quote = 'USDT'] = op.ticker.split(/[/\-_]/);
                        const buyUrl =
                          op.best_buy_exchange_link ||
                          getExchangeTradeUrl(op.best_buy_exchange_name, base, quote, 'SPOT');
                        const sellUrl =
                          op.best_sell_exchange_link ||
                          getExchangeTradeUrl(op.best_sell_exchange_name, base, quote, 'SPOT');

                        return (
                          <tr
                            key={op.unique}
                            className="clickable"
                            onClick={() => {
                              setSelectedOp(op);
                              setInspectSymbol(`${base}${quote}`);
                            }}
                          >
                            <td>
                              <div style={{ fontWeight: 700, fontSize: '0.94rem' }}>{op.ticker}</div>
                              <span className="badge badge-type" style={{ marginTop: 4 }}>
                                SPOT · SPOT
                              </span>
                            </td>
                            <td>
                              <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                                <span style={{ fontWeight: 600 }}>{op.best_buy_exchange_name}</span>
                                <a
                                  href={buyUrl}
                                  target="_blank"
                                  rel="noopener noreferrer"
                                  onClick={(e) => e.stopPropagation()}
                                  style={{ color: 'var(--accent)' }}
                                >
                                  <ExternalLink size={12} />
                                </a>
                              </div>
                              <div className="mono" style={{ fontSize: '0.86rem' }}>
                                ${formatPrice(op.min_price_ask)}
                              </div>
                              <div style={{ fontSize: '0.73rem', color: 'var(--muted)' }}>
                                VOL: {formatVolume(op.volume_best_buy)}
                              </div>
                            </td>
                            <td>
                              <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                                <span style={{ fontWeight: 600 }}>{op.best_sell_exchange_name}</span>
                                <a
                                  href={sellUrl}
                                  target="_blank"
                                  rel="noopener noreferrer"
                                  onClick={(e) => e.stopPropagation()}
                                  style={{ color: 'var(--accent)' }}
                                >
                                  <ExternalLink size={12} />
                                </a>
                              </div>
                              <div className="mono" style={{ fontSize: '0.86rem' }}>
                                ${formatPrice(op.max_price_bid)}
                              </div>
                              <div style={{ fontSize: '0.73rem', color: 'var(--muted)' }}>
                                VOL: {formatVolume(op.volume_best_sell)}
                              </div>
                            </td>
                            <td>
                              <div className="mono spread-pos" style={{ fontSize: '0.96rem' }}>
                                {formatSignedPercent(op.profit_percent_ask_bid)}
                              </div>
                              <div className="mono" style={{ fontSize: '0.74rem', color: 'var(--muted)' }}>
                                Saída: {formatSignedPercent(op.spread_exit)}
                              </div>
                            </td>
                            <td className="mono" style={{ fontWeight: 600, color: '#eab308' }}>
                              {op.invertidas}
                            </td>
                            <td>
                              {op.common_networks && op.common_networks.length > 0 ? (
                                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4, maxWidth: 160 }}>
                                  {op.common_networks.slice(0, 3).map((net) => (
                                    <span key={net} className="chip-mini ok">
                                      {net}
                                    </span>
                                  ))}
                                </div>
                              ) : (
                                <span style={{ color: 'var(--muted)', fontSize: '0.78rem' }}>—</span>
                              )}
                            </td>
                            <td onClick={(e) => e.stopPropagation()}>
                              <div style={{ display: 'flex', gap: 5 }}>
                                <button
                                  type="button"
                                  className="btn btn-icon"
                                  title="Abrir Corretoras"
                                  onClick={() => {
                                    window.open(buyUrl, '_blank', 'noopener,noreferrer');
                                    window.open(sellUrl, '_blank', 'noopener,noreferrer');
                                  }}
                                >
                                  <ExternalLink size={14} />
                                </button>
                                <button
                                  type="button"
                                  className="btn btn-icon"
                                  title="Detalhes & Globo 3D"
                                  onClick={() => {
                                    setSelectedOp(op);
                                    setInspectSymbol(`${base}${quote}`);
                                  }}
                                >
                                  <BarChart3 size={14} />
                                </button>
                                <button
                                  type="button"
                                  className="btn btn-icon"
                                  title="Ocultar"
                                  onClick={() => setHiddenTickers((p) => ({ ...p, [op.ticker]: true }))}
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
                    Página {page + 1} de {Math.max(1, Math.ceil(visibleOps.length / rowsPerPage))}
                  </span>
                  <button type="button" className="btn" disabled={page === 0} onClick={() => setPage((p) => Math.max(0, p - 1))}>
                    Anterior
                  </button>
                  <button
                    type="button"
                    className="btn"
                    disabled={(page + 1) * rowsPerPage >= visibleOps.length}
                    onClick={() => setPage((p) => p + 1)}
                  >
                    Próxima
                  </button>
                </div>
              </div>
            </>
          ) : (
            <div className="table-wrap" style={{ border: 'none', borderRadius: 0 }}>
              <table>
                <thead>
                  <tr>
                    <th>Moeda</th>
                    <th>Exchanges Conectadas</th>
                    <th>Mercados</th>
                    <th>Melhor Spread</th>
                    <th>Inspecionar</th>
                  </tr>
                </thead>
                <tbody>
                  {visibleSymbols.map((sym) => (
                    <tr
                      key={sym.symbol}
                      className="clickable"
                      onClick={() => {
                        setSelectedOp(null);
                        setInspectSymbol(sym.symbol);
                      }}
                    >
                      <td style={{ fontWeight: 700 }}>{sym.symbol}</td>
                      <td>
                        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4 }}>
                          {sym.exchanges.map((ex) => (
                            <span key={ex} className="badge badge-type">
                              {ex}
                            </span>
                          ))}
                        </div>
                      </td>
                      <td style={{ color: 'var(--muted)', fontSize: '0.82rem' }}>{sym.markets.join(' · ')}</td>
                      <td className={`mono ${sym.hasOpportunity && sym.bestSpread >= 0 ? 'spread-pos' : ''}`}>
                        {sym.hasOpportunity ? formatSignedPercent(sym.bestSpread) : '—'}
                      </td>
                      <td>
                        <button type="button" className="btn">
                          Ver Preços 3D
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </section>

      {/* 3D Spatial Detail Modal */}
      {inspectSymbol && (
        <div
          className="modal-backdrop"
          onClick={() => {
            setInspectSymbol(null);
            setSelectedOp(null);
          }}
        >
          <div className="glass-panel modal-card" style={{ maxWidth: 900 }} onClick={(e) => e.stopPropagation()}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 14 }}>
              <div>
                <h2 style={{ margin: 0, fontSize: '1.25rem' }}>{inspectSymbol} — Análise &amp; Ticks ao Vivo</h2>
                <span style={{ fontSize: '0.8rem', color: 'var(--muted)' }}>
                  {selectedOp
                    ? `${selectedOp.best_buy_exchange_name} → ${selectedOp.best_sell_exchange_name} (${formatSignedPercent(selectedOp.profit_percent_ask_bid)})`
                    : 'Preços em tempo real por exchange (1s)'}
                </span>
              </div>
              <button
                type="button"
                className="btn btn-icon"
                onClick={() => {
                  setInspectSymbol(null);
                  setSelectedOp(null);
                }}
              >
                <X size={18} />
              </button>
            </div>

            <div className="glass-panel globe-panel" style={{ marginBottom: 16 }}>
              <ArbitrageGlobe3D opportunities={modalGlobeOpps} activeSymbol={inspectSymbol} />
            </div>

            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Exchange</th>
                    <th>Mercado</th>
                    <th>Best Bid</th>
                    <th>Best Ask</th>
                    <th>Vol 24h</th>
                    <th>Atualizado</th>
                  </tr>
                </thead>
                <tbody>
                  {!detailData || detailData.ticks.length === 0 ? (
                    <tr>
                      <td colSpan={6} style={{ textAlign: 'center', color: 'var(--muted)', padding: 20 }}>
                        Carregando ticks de {inspectSymbol}...
                      </td>
                    </tr>
                  ) : (
                    detailData.ticks.map((tick) => (
                      <tr key={`${tick.Exchange}-${tick.MarketType}`}>
                        <td style={{ fontWeight: 700 }}>{tick.Exchange}</td>
                        <td>
                          <span className="badge badge-type">{tick.MarketType}</span>
                        </td>
                        <td className="mono spread-pos">${formatPrice(tick.Bid)}</td>
                        <td className="mono spread-neg">${formatPrice(tick.Ask)}</td>
                        <td className="mono" style={{ color: 'var(--muted)' }}>{formatVolume(tick.Vol24)}</td>
                        <td className="mono" style={{ color: 'var(--muted)' }}>
                          {new Date(tick.Ts).toLocaleTimeString()}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
