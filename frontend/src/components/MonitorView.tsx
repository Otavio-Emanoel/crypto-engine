import React, { useEffect, useState } from 'react';
import { Globe2, RefreshCw } from 'lucide-react';
import { api } from '../api';
import type { MonitorResponse } from '../types';
import { ArbitrageGlobe3D } from './ArbitrageGlobe3D';

interface Props {
  token: string;
  initialSymbol: string;
}

export const MonitorView: React.FC<Props> = ({ token, initialSymbol }) => {
  const [symbol, setSymbol] = useState(initialSymbol || 'BTCUSDT');
  const [querySymbol, setQuerySymbol] = useState(initialSymbol || 'BTCUSDT');
  const [data, setData] = useState<MonitorResponse | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (initialSymbol) {
      setSymbol(initialSymbol);
      setQuerySymbol(initialSymbol);
    }
  }, [initialSymbol]);

  useEffect(() => {
    let active = true;

    const load = () => {
      api
        .getMonitor(token, querySymbol)
        .then((res) => {
          if (active) {
            setData(res);
            setError(null);
          }
        })
        .catch((err) => {
          if (active) setError(err instanceof Error ? err.message : 'Failed to load symbol');
        });
    };

    load();
    const interval = window.setInterval(load, 1000);
    return () => {
      active = false;
      clearInterval(interval);
    };
  }, [token, querySymbol]);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (symbol.trim()) {
      setQuerySymbol(symbol.trim().toUpperCase());
    }
  };

  return (
    <div>
      <form className="toolbar" onSubmit={handleSubmit}>
        <div className="toolbar-group">
          <input
            className="input"
            value={symbol}
            onChange={(e) => setSymbol(e.target.value.toUpperCase())}
            placeholder="Symbol (e.g. BTCUSDT)"
          />
          <button className="btn btn-primary" type="submit">
            <RefreshCw size={14} /> Monitor Symbol
          </button>
        </div>
        <div style={{ color: 'var(--muted)', fontSize: '0.85rem' }}>
          Auto-refreshing every 1s for <strong style={{ color: 'var(--text)' }}>{querySymbol}</strong>
        </div>
      </form>

      {error && <div className="error-box">{error}</div>}

      <section className="glass-panel globe-panel">
        <div className="globe-panel-header">
          <div className="globe-panel-title">
            <Globe2 size={16} color="var(--accent)" />
            <span>Spatial Liquidity Mesh — {querySymbol}</span>
          </div>
          <span className="globe-panel-sub">
            {data?.ticks.length ?? 0} venues · {data?.opportunities.length ?? 0} active crosses
          </span>
        </div>
        <div className="globe-stage">
          <ArbitrageGlobe3D opportunities={data?.opportunities ?? []} activeSymbol={querySymbol} />
        </div>
      </section>

      <div className="table-wrap" style={{ marginBottom: 20 }}>
        <table>
          <thead>
            <tr>
              <th>Exchange</th>
              <th>Market</th>
              <th>Raw Symbol</th>
              <th>Best Bid</th>
              <th>Best Ask</th>
              <th>Updated</th>
            </tr>
          </thead>
          <tbody>
            {!data || data.ticks.length === 0 ? (
              <tr>
                <td colSpan={6} style={{ textAlign: 'center', color: 'var(--muted)', padding: 28 }}>
                  No live ticks received yet for {querySymbol}
                </td>
              </tr>
            ) : (
              data.ticks.map((tick) => (
                <tr key={`${tick.Exchange}-${tick.MarketType}`}>
                  <td style={{ fontWeight: 700 }}>{tick.Exchange}</td>
                  <td>
                    <span className="badge badge-type">{tick.MarketType}</span>
                  </td>
                  <td className="mono">{tick.RawSymbol}</td>
                  <td className="mono spread-pos">{tick.Bid.toFixed(6)}</td>
                  <td className="mono spread-neg">{tick.Ask.toFixed(6)}</td>
                  <td className="mono" style={{ color: 'var(--muted)' }}>
                    {new Date(tick.Ts).toLocaleTimeString()}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      <div className="section-heading">
        <span>Active Arbitrage Crosses ({data?.opportunities.length ?? 0})</span>
      </div>
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Type</th>
              <th>Buy</th>
              <th>Sell</th>
              <th>Entry Spread</th>
              <th>Exit Spread</th>
            </tr>
          </thead>
          <tbody>
            {!data || data.opportunities.length === 0 ? (
              <tr>
                <td colSpan={5} style={{ textAlign: 'center', color: 'var(--muted)', padding: 24 }}>
                  No active crosses for {querySymbol}
                </td>
              </tr>
            ) : (
              data.opportunities.map((opp) => (
                <tr key={opp.code}>
                  <td>
                    <span className="badge badge-type">{opp.type}</span>
                  </td>
                  <td>
                    {opp.buyFrom.toUpperCase()} ({opp.buyType}) @ <span className="mono">{opp.buyPrice.toFixed(6)}</span>
                  </td>
                  <td>
                    {opp.sellTo.toUpperCase()} ({opp.sellType}) @ <span className="mono">{opp.sellPrice.toFixed(6)}</span>
                  </td>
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
