import React, { useState } from 'react';
import { ShieldCheck, Terminal } from 'lucide-react';
import { api } from '../api';
import type { User } from '../types';
import { Scene3D } from './Scene3D';
import { Tilt3DCard } from './Tilt3DCard';

interface Props {
  onAuthenticated: (token: string, user: User) => void;
}

export const AuthView: React.FC<Props> = ({ onAuthenticated }) => {
  const [mode, setMode] = useState<'login' | 'register'>('login');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setLoading(true);
    try {
      const res =
        mode === 'login'
          ? await api.login(email, password)
          : await api.register(name, email, password);
      onAuthenticated(res.token, res.user);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Authentication error');
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Scene3D intensity={1.1} />
      <div className="auth-wrapper">
        <Tilt3DCard maxTilt={8} className="auth-card">
          <div className="auth-terminal-header">
            <div className="brand">
              <span className="brand-dot" />
              <span>Crypto Engine</span>
            </div>
            <span className="auth-terminal-code">
              <Terminal size={12} /> SPATIAL TERMINAL
            </span>
          </div>

          <h1>{mode === 'login' ? 'Sign in' : 'Create account'}</h1>
          <p>Real-time multi-exchange arbitrage scanner &amp; spatial 3D monitor</p>

          {error && <div className="error-box">{error}</div>}

          <form onSubmit={handleSubmit}>
            {mode === 'register' && (
              <div className="field">
                <label>Name</label>
                <input
                  className="input"
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="Otavio"
                  required
                />
              </div>
            )}
            <div className="field">
              <label>Email</label>
              <input
                className="input"
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="otavio@example.com"
                required
              />
            </div>
            <div className="field">
              <label>Password</label>
              <input
                className="input"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Minimum 6 characters"
                minLength={6}
                required
              />
            </div>
            <button className="btn btn-primary" style={{ width: '100%', marginTop: 8 }} disabled={loading}>
              <ShieldCheck size={15} />
              {loading ? 'Please wait...' : mode === 'login' ? 'Sign In' : 'Create Account'}
            </button>
          </form>

          <div style={{ marginTop: 18, textAlign: 'center', fontSize: '0.85rem', color: 'var(--muted)' }}>
            {mode === 'login' ? (
              <>
                No account yet?{' '}
                <button
                  type="button"
                  className="btn btn-pill"
                  style={{ padding: '4px 12px', marginLeft: 6 }}
                  onClick={() => {
                    setMode('register');
                    setError(null);
                  }}
                >
                  Register
                </button>
              </>
            ) : (
              <>
                Already registered?{' '}
                <button
                  type="button"
                  className="btn btn-pill"
                  style={{ padding: '4px 12px', marginLeft: 6 }}
                  onClick={() => {
                    setMode('login');
                    setError(null);
                  }}
                >
                  Sign In
                </button>
              </>
            )}
          </div>
        </Tilt3DCard>
      </div>
    </>
  );
};
