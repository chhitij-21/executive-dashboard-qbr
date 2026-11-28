// frontend/src/context/AuthContext.tsx
import React, { createContext, useContext, useState, useEffect } from 'react';
import { API_BASE_URL, apiFetch } from '../config/api';
import type { ClientTenant } from '../../../shared/types/qbr';

export interface AuthUser {
  id?: string;
  email?: string;
  name?: string;
  role?: string;
  assignedClient?: string;
  [key: string]: unknown;
}

export interface AuthSession {
  user?: AuthUser;
  token?: string;
  [key: string]: unknown;
}

export interface LoginResult {
  success: boolean;
  error?: string;
  mfaRequired?: boolean;
  tempToken?: string;
  user?: AuthUser;
}

export interface AuthContextValue {
  user: AuthUser | null;
  session: AuthSession | null;
  token: string | null;
  clients: ClientTenant[];
  activeClient: ClientTenant | null;
  activeLocation: string;
  loadingClients: boolean;
  authenticating: boolean;
  isBackendOffline: boolean;
  setActiveClient: (client: ClientTenant | null) => void;
  setActiveLocation: (location: string) => void;
  login: (email: string, password: string) => Promise<LoginResult>;
  completeMFALogin: (tempToken: string, code: string) => Promise<LoginResult>;
  logout: () => Promise<void>;
  refreshClients: (retryCount?: number) => Promise<void>;
  isAdmin: boolean;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null);
  const [session, setSession] = useState<AuthSession | null>(null);
  const [token, setToken] = useState<string | null>(() => localStorage.getItem('portal_token') || null);
  const [clients, setClients] = useState<ClientTenant[]>([]);
  const [activeClient, setActiveClientState] = useState<ClientTenant | null>(null);
  const [activeLocation, setActiveLocation] = useState<string>('All Locations');
  const [loadingClients, setLoadingClients] = useState<boolean>(true);
  const [authenticating, setAuthenticating] = useState<boolean>(true);
  const [isBackendOffline, setIsBackendOffline] = useState<boolean>(false);

  // On load: validate stored token against backend, or require explicit sign-in
  useEffect(() => {
    const checkSession = async () => {
      const storedToken = localStorage.getItem('portal_token');
      if (storedToken) {
        try {
          const res = await fetch(`${API_BASE_URL}/api/v1/auth/me`, {
            headers: { Authorization: `Bearer ${storedToken}` },
          });

          if (res.ok) {
            const json = (await res.json()) as { user?: AuthUser } & AuthUser;
            const userObj: AuthUser = json.user || json;
            setUser(userObj);
            setSession({ user: userObj, token: storedToken });
            setToken(storedToken);
            setIsBackendOffline(false);
            setAuthenticating(false);
            return;
          }
        } catch (err) {
          console.warn(
            'Session check failed, attempting auto-login fallback:',
            err instanceof Error ? err.message : String(err)
          );
        }
      }

      // Unauthenticated: Strictly clear token and require user login
      localStorage.removeItem('portal_token');
      setUser(null);
      setSession(null);
      setToken(null);
      setAuthenticating(false);
    };

    checkSession();
  }, []);

  // Fetch client list from backend with auto-retry for Render cold starts
  const refreshClients = async (retryCount = 0): Promise<void> => {
    try {
      setLoadingClients(true);
      const res = await apiFetch(`${API_BASE_URL}/api/v1/clients`);
      if (res.ok) {
        const json = (await res.json()) as { clients?: ClientTenant[] };
        const clientList = json.clients || [];
        setClients(clientList);
        setIsBackendOffline(false);
        const savedClientId = localStorage.getItem('portal_active_client_id');
        const savedClient = savedClientId ? clientList.find((c) => c.id === savedClientId) || null : null;

        if (savedClient) {
          setActiveClientState(savedClient);
        } else if (!activeClient && clientList.length > 0) {
          if (user?.role === 'client_user' && user?.assignedClient !== 'all') {
            const assigned = clientList.find((c) => c.id === user.assignedClient) || clientList[0];
            setActiveClientState(assigned);
          } else {
            setActiveClientState(clientList[0]);
          }
        }
      } else if (retryCount < 8) {
        setTimeout(() => refreshClients(retryCount + 1), 3000);
      } else {
        setIsBackendOffline(true);
      }
    } catch (err) {
      console.warn(
        `[AuthContext] Connection attempt ${retryCount + 1} failed (server spinning up...):`,
        err instanceof Error ? err.message : String(err)
      );
      if (retryCount < 8) {
        setTimeout(() => refreshClients(retryCount + 1), 3000);
      } else {
        setIsBackendOffline(true);
      }
    } finally {
      setLoadingClients(false);
    }
  };

  useEffect(() => {
    refreshClients();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [user]);

  useEffect(() => {
    if (!activeClient && clients && clients.length > 0) {
      const savedClientId = localStorage.getItem('portal_active_client_id');
      const savedClient = savedClientId ? clients.find((c) => c.id === savedClientId) || null : null;
      setActiveClientState(savedClient || clients[0]);
    }
  }, [clients, activeClient]);

  const setActiveClient = (client: ClientTenant | null) => {
    console.log('AUTH CONTEXT UPDATED:', client);
    setActiveClientState(client);
    if (client?.id) {
      localStorage.setItem('portal_active_client_id', client.id);
    }
    setActiveLocation('All Locations');
  };

  const login = async (email: string, password: string): Promise<LoginResult> => {
    try {
      const res = await fetch(`${API_BASE_URL}/api/v1/auth/login`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, password }),
      });

      const json = (await res.json()) as {
        mfaRequired?: boolean;
        tempToken?: string;
        token?: string;
        user?: AuthUser;
      } & AuthUser;

      if (!res.ok || res.status === 401) {
        return { success: false, error: 'Invalid username or password' };
      }

      if (json.mfaRequired) {
        return {
          success: false,
          mfaRequired: true,
          tempToken: json.tempToken,
          user: json.user,
        };
      }

      const sessionData: AuthSession = json;
      const userObj: AuthUser = json.user || json;

      setUser(userObj);
      setSession(sessionData);
      if (json.token) setToken(json.token);
      setIsBackendOffline(false);

      const safeUserStorage = {
        email: userObj.email,
        name: userObj.name,
        role: userObj.role,
        assignedClient: userObj.assignedClient,
      };
      localStorage.setItem('portal_user', JSON.stringify(safeUserStorage));
      if (json.token) localStorage.setItem('portal_token', json.token);

      if (userObj.role === 'client_user' && userObj.assignedClient !== 'all') {
        const target = clients.find((c) => c.id === userObj.assignedClient);
        if (target) setActiveClient(target);
      }

      return { success: true };
    } catch {
      return { success: false, error: 'Connection error — please ensure backend server is running.' };
    }
  };

  const completeMFALogin = async (tempToken: string, code: string): Promise<LoginResult> => {
    try {
      const res = await fetch(`${API_BASE_URL}/api/v1/mfa/login-verify`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ tempToken, token: code }),
      });

      const json = (await res.json()) as {
        success?: boolean;
        error?: string;
        token?: string;
        user?: AuthUser;
      } & AuthUser;

      if (!res.ok || !json.success) {
        return { success: false, error: json.error || 'Invalid 6-digit verification code' };
      }

      const sessionData: AuthSession = json;
      const userObj: AuthUser = json.user || json;

      setUser(userObj);
      setSession(sessionData);
      if (json.token) setToken(json.token);
      setIsBackendOffline(false);

      const safeUserStorage = {
        email: userObj.email,
        name: userObj.name,
        role: userObj.role,
        assignedClient: userObj.assignedClient,
      };
      localStorage.setItem('portal_user', JSON.stringify(safeUserStorage));
      if (json.token) localStorage.setItem('portal_token', json.token);

      if (userObj.role === 'client_user' && userObj.assignedClient !== 'all') {
        const target = clients.find((c) => c.id === userObj.assignedClient);
        if (target) setActiveClient(target);
      }

      return { success: true };
    } catch {
      return { success: false, error: 'Failed to verify MFA code. Please try again.' };
    }
  };

  const logout = async (): Promise<void> => {
    try {
      await apiFetch(`${API_BASE_URL}/api/v1/auth/logout`, { method: 'POST' });
    } catch {
      /* ignore network errors on logout */
    }

    setUser(null);
    setSession(null);
    setToken(null);
    localStorage.clear();
    sessionStorage.clear();
  };

  // Inactivity Timer (10 Minutes / 600,000 ms)
  useEffect(() => {
    if (!user) return;

    let timeoutId: ReturnType<typeof setTimeout> | null = null;

    const handleInactivity = () => {
      logout();
      localStorage.clear();
      sessionStorage.clear();
      window.location.href = '/';
    };

    const resetTimer = () => {
      if (timeoutId) clearTimeout(timeoutId);
      timeoutId = setTimeout(handleInactivity, 600000);
    };

    resetTimer();

    const activityEvents = ['mousemove', 'keydown', 'click', 'scroll'] as const;
    activityEvents.forEach((event) => window.addEventListener(event, resetTimer));

    return () => {
      if (timeoutId) clearTimeout(timeoutId);
      activityEvents.forEach((event) => window.removeEventListener(event, resetTimer));
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [user]);

  return (
    <AuthContext.Provider
      value={{
        user,
        session,
        token,
        clients,
        activeClient,
        activeLocation,
        loadingClients,
        authenticating,
        isBackendOffline,
        setActiveClient,
        setActiveLocation,
        login,
        completeMFALogin,
        logout,
        refreshClients,
        isAdmin: user?.role === 'admin',
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);
  if (!context) throw new Error('useAuth must be used within an AuthProvider');
  return context;
}
