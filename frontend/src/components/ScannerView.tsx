import React, { useEffect, useMemo, useState } from 'react';
import { Activity, Globe2, Radio, Search } from 'lucide-react';
import { api } from '../api';
import type { Opportunity, PipelineMetrics, ScannerPayload } from '../types';
import { ArbitrageGlobe3D } from './ArbitrageGlobe3D';
import { Tilt3DCard } from './Tilt3DCard';

interface Props {
  token: string;
  onSelectSymbol: (fullSymbol: string) => void;
}

export const ScannerView: React.FC<Props> = ({ token, onSelectSymbol }) => {
  const [opportunities, setOpportunities] = useState<Opportunity[]>([]);
  const [metrics, setMetrics] = useState<PipelineMetrics | null>(null);
  const [wsStatus, setWsStatus] = useState<'connecting' | 'live' | 'reconnecting'>('connecting');
  const [lastUpdated, setLastUpdated] = useState<string>('-');

  const [symbolFilter, setSymbolFilter] = useState('');
  const [minSpread, setMinSpread] = useState('0.1');
  const [typeFilter, setTypeFilter] = useState('ALL');

  useEffect(() => {
    let active = true;
    let ws: WebSocket | null = null;
    let reconnectTimer: number | null = null;

    api
      .getScanner(token)
      .then((res) => {
        if (active && res.data) {
          setOpportunities(res.data);
          setLastUpdated(new Date(res.timestamp).toLocaleTimeString());
        }
      })
      .catch(() => {});

    const connect = () => {
      if (!active) return;
      setWsStatus('connecting');
      ws = new WebSocket(api.scannerWsUrl(token));

      ws.onopen = () => {
        if (active) setWsStatus('live');
      };

      ws.onmessage = (event) => {
        try {
          const payload: ScannerPayload = JSON.parse(event.data);
          if (active && Array.isArray(payload.data)) {
            setOpportunities(payload.data);
            setLastUpdated(new Date(payload.timestamp || Date.now()).toLocaleTimeString());
          }
        } catch {
          // ignore heartbeat/non-JSON frames
        }
      };

      ws.onclose = () => {
        if (!active) return;
        setWsStatus('reconnecting');
        reconnectTimer = window.setTimeout(connect, 2500);
      };
    };

    connect();

    const metricsInterval = window.setInterval(() => {
      api.getMetrics(token).then((m) => active && setMetrics(m)).catch(() => {});
    }, 5000);
    api.getMetrics(token).then((m) => active && setMetrics(m)).catch(() => {});

    return () => {
      active = false;
      if (reconnectTimer) clearTimeout(reconnectTimer);
      clearInterval(metricsInterval);
      ws?.close();
    };
  }, [token]);

  const filtered = useMemo(() => {
    const min = parseFloat(minSpread);
    const query = symbolFilter.trim().toUpperCase();

    return opportunities
      .filter((opp) => {
        if (!Number.isNaN(min) && opp.entrySpread < min) return false;
        if (typeFilter !== 'ALL' && opp.type !== typeFilter) return false;
        if (query && !`${opp.symbol}${opp.current}`.toUpperCase().includes(query)) return false;
        return true;
      })
      .slice(0, 100);
  }, [opportunities, minSpread, symbolFilter, typeFilter]);

  return (
    <div>
      <div className="stats-grid">
        <Tilt3DCard className="stat-card">
          <div className="stat-label">Stream Status</div>
          <div className="stat-value" style={{ fontSize: '1rem', marginTop: 10 }}>
            <span className={`badge ${wsStatus === 'live' ? 'badge-live' : 'badge-warn'}`}>
              <Radio size={14} />
              {wsStatus === 'live' ? 'LIVE WS' : wsStatus.toUpperCase()}
            </span>
          </div>
        </Tilt3DCard>
        <Tilt3DCard className="stat-card">
          <div className="stat-label">Opportunities</div>
          <div className="stat-value">{filtered.length}</div>
        </Tilt3DCard>
        <Tilt3DCard className="stat-card">
          <div className="stat-label">Tracked Symbols</div>
          <div className="stat-value">{metrics?.trackedSymbols ?? '-'}</div>
        </Tilt3DCard>
        <Tilt3DCard className="stat-card">
          <div className="stat-label">Ticks Processed</div>
          <div className="stat-value">{metrics ? metrics.ticksReceived.toLocaleString() : '-'}</div>
        </Tilt3DCard>
        <Tilt3DCard className="stat-card">
          <div className="stat-label">Last Update</div>
          <div className="stat-value mono" style={{ fontSize: '1.05rem', marginTop: 10 }}>
            {lastUpdated}
          </div>
        </Tilt3DCard>
      </div>

      <section className="glass-panel globe-panel">
        <div className="globe-panel-header">
          <div className="globe-panel-title">
            <Globe2 size={16} color="var(--accent)" />
            <span>3D Spatial Arbitrage Topology</span>
          </div>
          <span className="globe-panel-sub">
            {filtered.length} active cross-exchange vectors
          </span>
        </div>
        <div className="globe-stage">
          <ArbitrageGlobe3D opportunities={filtered} />
        </div>
      </section>

      <div className="toolbar">
        <div className="toolbar-group">
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <Search size={16} color="var(--muted)" />
            <input
              className="input"
              placeholder="Filter symbol (e.g. BTC)"
              value={symbolFilter}
              onChange={(e) => setSymbolFilter(e.target.value)}
            />
          </div>
          <input
            className="input"
            type="number"
            step="0.1"
            style={{ width: 130 }}
            placeholder="Min spread %"
            value={minSpread}
            onChange={(e) => setMinSpread(e.target.value)}
          />
          <select className="select" value={typeFilter} onChange={(e) => setTypeFilter(e.target.value)}>
            <option value="ALL">All Types</option>
            <option value="SPOT_FUTURE">SPOT → FUTURES</option>
            <option value="FUTURE_FUTURE">FUTURES → FUTURES</option>
          </select>
        </div>
        <div style={{ color: 'var(--muted)', fontSize: '0.82rem', display: 'flex', alignItems: 'center', gap: 6 }}>
          <Activity size={14} color="var(--accent)" /> Click any row to open real-time symbol monitor
        </div>
      </div>

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Pair</th>
              <th>Type</th>
              <th>Buy Exchange</th>
              <th>Buy Price</th>
              <th>Sell Exchange</th>
              <th>Sell Price</th>
              <th>Entry Spread</th>
              <th>Exit Spread</th>
            </tr>
          </thead>
          <tbody>
            {filtered.length === 0 ? (
              <tr>
                <td colSpan={8} style={{ textAlign: 'center', color: 'var(--muted)', padding: 32 }}>
                  Waiting for opportunities matching current filters...
                </td>
              </tr>
            ) : (
              filtered.map((opp) => (
                <tr
                  key={opp.code}
                  className="clickable"
                  onClick={() => onSelectSymbol(`${opp.symbol}${opp.current}`)}
                >
                  <td style={{ fontWeight: 700 }}>
                    {opp.symbol}/{opp.current}
                  </td>
                  <td>
                    <span className="badge badge-type">{opp.type}</span>
                  </td>
                  <td>
                    {opp.buyFrom.toUpperCase()} <span style={{ color: 'var(--muted)' }}>({opp.buyType})</span>
                  </td>
                  <td className="mono">{opp.buyPrice.toFixed(6)}</td>
                  <td>
                    {opp.sellTo.toUpperCase()} <span style={{ color: 'var(--muted)' }}>({opp.sellType})</span>
                  </td>
                  <td className="mono">{opp.sellPrice.toFixed(6)}</td>
                  <td className={`mono ${opp.entrySpread >= 0 ? 'spread-pos' : 'spread-neg'}`}>
                    {opp.entrySpread.toFixed(3)}%
                  </td>
                  <td className={`mono ${opp.exitSpread >= 0 ? 'spread-pos' : 'spread-neg'}`}>
                    {opp.exitSpread.toFixed(3)}%
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
};
