// frontend/src/components/LoginModal.tsx
import React, { useState, useEffect } from 'react';
import { useAuth } from '../context/AuthContext';
import { API_BASE_URL } from '../config/api';
import MFALogin from './MFALogin';

export interface LoginModalProps {
  isOpen: boolean;
  onClose: () => void;
  requireLogin?: boolean;
}

interface DemoAccount {
  email: string;
  password?: string;
  name: string;
  role: string;
}

interface MfaChallengeState {
  tempToken: string;
}

export default function LoginModal({ isOpen, onClose, requireLogin = false }: LoginModalProps) {
  const { login, isBackendOffline } = useAuth();
  const [email, setEmail] = useState<string>(import.meta.env.VITE_ADMIN_EMAIL || 'admin@portal.com');
  const [password, setPassword] = useState<string>(import.meta.env.VITE_ADMIN_PASSWORD || 'admin123');
  const [error, setError] = useState<string | null>(null);
  const [demoAccounts, setDemoAccounts] = useState<DemoAccount[]>([]);
  const [mfaChallenge, setMfaChallenge] = useState<MfaChallengeState | null>(null);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !requireLogin && onClose) {
        onClose();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [requireLogin, onClose]);

  useEffect(() => {
    if (!isOpen) {
      setMfaChallenge(null);
      setError(null);
    }
  }, [isOpen]);

  useEffect(() => {
    fetch(`${API_BASE_URL}/api/v1/auth/demo-accounts`)
      .then((res) => {
        if (!res.ok) throw new Error('Backend Offline');
        return res.json() as Promise<{ users?: DemoAccount[] }>;
      })
      .then((data) => setDemoAccounts(data.users || []))
      .catch(() => {
        setError('Backend Offline');
      });
  }, []);

  if (!isOpen) return null;

  const handleSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setError(null);
    const res = await login(email, password);
    if (res.success) {
      setMfaChallenge(null);
      onClose();
    } else if (res.mfaRequired && res.tempToken) {
      setMfaChallenge({ tempToken: res.tempToken });
    } else {
      setError(res.error || 'Backend Offline');
    }
  };

  const handleDemoClick = async (demoUser: DemoAccount) => {
    setError(null);
    const pass = demoUser.password || 'admin123';
    setEmail(demoUser.email);
    setPassword(pass);
    const res = await login(demoUser.email, pass);
    if (res.success) {
      setMfaChallenge(null);
      onClose();
    } else if (res.mfaRequired && res.tempToken) {
      setMfaChallenge({ tempToken: res.tempToken });
    } else {
      setError(res.error || 'Backend Offline');
    }
  };

  return (
    <div className="modal-backdrop" onClick={requireLogin ? undefined : onClose}>
      <div className="modal-card" onClick={(e) => e.stopPropagation()}>
        <div className="modal-header">
          <h3>🔐 Enterprise Portal Sign In</h3>
          {!requireLogin && (
            <button className="modal-close" onClick={onClose}>
              ✕
            </button>
          )}
        </div>

        {(error || isBackendOffline) && (
          <div className="alert-error">⚠️ {error || 'Backend Offline'}</div>
        )}

        {mfaChallenge ? (
          <MFALogin
            tempToken={mfaChallenge.tempToken}
            onSuccess={() => {
              setMfaChallenge(null);
              onClose();
            }}
            onCancel={() => {
              setMfaChallenge(null);
              setError(null);
            }}
          />
        ) : (
          <>
            <form onSubmit={handleSubmit} className="login-form">
              <div className="form-group">
                <label>Username / Email</label>
                <input
                  type="text"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="Username or Email"
                  required
                />
              </div>

              <div className="form-group">
                <label>Password</label>
                <input
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
              </div>

              <button type="submit" className="btn-primary full-width">
                Sign In to Dashboard
              </button>
            </form>

            <div className="demo-divider">
              <span>OR QUICK SIGN-IN AS</span>
            </div>

            <div className="demo-accounts-grid">
              {demoAccounts.map((acc) => (
                <button key={acc.email} className="btn-demo-account" onClick={() => handleDemoClick(acc)}>
                  <div className="demo-role">{acc.role === 'admin' ? '👨‍💼 Admin' : '👩‍💻 Client User'}</div>
                  <div className="demo-name">{acc.name}</div>
                  <div className="demo-email">{acc.email}</div>
                </button>
              ))}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
