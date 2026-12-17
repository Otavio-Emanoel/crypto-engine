import React, { useEffect, useState } from 'react';
import { LineChart, LogOut, Radar } from 'lucide-react';
import { api } from './api';
import { AuthView } from './components/AuthView';
import { MonitorView } from './components/MonitorView';
import { ScannerView } from './components/ScannerView';
import { Scene3D } from './components/Scene3D';
import type { User } from './types';

const TOKEN_KEY = 'crypto_engine_token';

export const App: React.FC = () => {
  const [token, setToken] = useState<string | null>(() => localStorage.getItem(TOKEN_KEY));
  const [user, setUser] = useState<User | null>(null);
  const [tab, setTab] = useState<'scanner' | 'monitor'>('scanner');
  const [selectedSymbol, setSelectedSymbol] = useState('BTCUSDT');

  useEffect(() => {
    if (!token) return;
    api
      .me(token)
      .then((res) => setUser(res.user))
      .catch(() => {
        localStorage.removeItem(TOKEN_KEY);
        setToken(null);
        setUser(null);
      });
  }, [token]);

  const handleAuth = (newToken: string, authUser: User) => {
    localStorage.setItem(TOKEN_KEY, newToken);
    setToken(newToken);
    setUser(authUser);
  };

  const handleLogout = () => {
    localStorage.removeItem(TOKEN_KEY);
    setToken(null);
    setUser(null);
  };

  if (!token) {
    return <AuthView onAuthenticated={handleAuth} />;
  }

  return (
    <>
      <Scene3D />
      <div className="app-shell">
        <div className="topbar-container">
          <header className="topbar">
            <div className="brand">
              <span className="brand-dot" />
              <span>Crypto Engine</span>
              <span className="brand-tag">3D Spatial</span>
            </div>

            <nav className="nav-tabs">
              <button
                className={`nav-btn ${tab === 'scanner' ? 'active' : ''}`}
                onClick={() => setTab('scanner')}
              >
                <Radar size={16} /> Scanner
              </button>
              <button
                className={`nav-btn ${tab === 'monitor' ? 'active' : ''}`}
                onClick={() => setTab('monitor')}
              >
                <LineChart size={16} /> Monitor
              </button>
            </nav>

            <div className="user-area">
              <span className="user-pill">{user?.email ?? 'Authenticated'}</span>
              <button className="btn btn-pill" onClick={handleLogout}>
                <LogOut size={14} /> Logout
              </button>
            </div>
          </header>
        </div>

        <main className="main-content">
          {tab === 'scanner' ? (
            <ScannerView
              token={token}
              onSelectSymbol={(sym) => {
                setSelectedSymbol(sym);
                setTab('monitor');
              }}
            />
          ) : (
            <MonitorView token={token} initialSymbol={selectedSymbol} />
          )}
        </main>
      </div>
    </>
  );
};

export default App;
