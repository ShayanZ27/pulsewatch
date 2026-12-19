import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { api, clearSession, getSavedEmail, getToken, setSession } from './api';
import { ConfirmModal, HeartbeatLoader, LogoPulseSVG, PlayingHeartbeat } from './components/PulseVisuals';

const THEME_KEY = 'pulsewatch_theme';
const POLL_MS = 10000;
const DEMO_EMAIL = import.meta.env.VITE_DEMO_EMAIL || 'guest@pulsewatch.dev';
const DEMO_PASSWORD = import.meta.env.VITE_DEMO_PASSWORD || 'GuestDemo123!';

function deriveStatus(monitor, stats) {
  if (!monitor.is_active) return 'PAUSED';
  if (stats?.current_status) return stats.current_status;
  if (monitor.latest_is_up === true) return 'UP';
  if (monitor.latest_is_up === false) return 'DOWN';
  return 'PENDING';
}

function formatTime(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

export default function App() {
  const [theme, setTheme] = useState(() => localStorage.getItem(THEME_KEY) || 'dark');
  const [token, setTokenState] = useState(() => getToken());
  const [userEmail, setUserEmail] = useState(() => getSavedEmail());

  // Auth form state
  const [authMode, setAuthMode] = useState('login');
  const [emailInput, setEmailInput] = useState('');
  const [passwordInput, setPasswordInput] = useState('');
  const [authLoading, setAuthLoading] = useState(false);
  const [guestLoading, setGuestLoading] = useState(false);
  const [authError, setAuthError] = useState('');

  // Dashboard state
  const [monitors, setMonitors] = useState([]);
  const [statsById, setStatsById] = useState({});
  const [initialLoading, setInitialLoading] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [dashError, setDashError] = useState('');
  const [lastUpdated, setLastUpdated] = useState('');
  const [filter, setFilter] = useState('ALL');

  // Add Monitor form state
  const [showAddForm, setShowAddForm] = useState(false);
  const [newName, setNewName] = useState('');
  const [newUrl, setNewUrl] = useState('');
  const [newInterval, setNewInterval] = useState(30);
  const [newTimeout, setNewTimeout] = useState(3000);
  const [newWebhook, setNewWebhook] = useState('');
  const [creating, setCreating] = useState(false);
  const [formError, setFormError] = useState('');

  // Edit Monitor modal state
  const [editingMonitor, setEditingMonitor] = useState(null);
  const [editName, setEditName] = useState('');
  const [editUrl, setEditUrl] = useState('');
  const [editInterval, setEditInterval] = useState(30);
  const [editTimeout, setEditTimeout] = useState(3000);
  const [editWebhook, setEditWebhook] = useState('');
  const [savingEdit, setSavingEdit] = useState(false);
  const [editError, setEditError] = useState('');

  // Confirmation modal state
  const [confirmState, setConfirmState] = useState({
    open: false,
    title: '',
    message: '',
    confirmLabel: '',
    danger: false,
    loading: false,
    onConfirm: null,
  });

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    localStorage.setItem(THEME_KEY, theme);
  }, [theme]);

  const toggleTheme = () => setTheme((prev) => (prev === 'dark' ? 'light' : 'dark'));

  const handleSessionExpired = useCallback(() => {
    clearSession();
    setTokenState('');
    setUserEmail('');
    setMonitors([]);
    setStatsById({});
  }, []);

  const fetchDashboard = useCallback(
    async ({ silent = false } = {}) => {
      if (!getToken()) return;
      if (!silent) setRefreshing(true);
      setDashError('');

      try {
        const list = await api.listMonitors();
        const items = Array.isArray(list) ? list : [];
        setMonitors(items);

        const statsEntries = await Promise.all(
          items.map(async (m) => {
            try {
              const st = await api.getMonitorStats(m.id);
              return [m.id, st];
            } catch {
              return [m.id, null];
            }
          })
        );
        setStatsById(Object.fromEntries(statsEntries));
        setLastUpdated(new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' }));
      } catch (err) {
        if (err.status === 401) {
          handleSessionExpired();
          setAuthError('Your session expired. Please sign in again.');
        } else {
          setDashError(err.message || 'Failed to load monitors');
        }
      } finally {
        setInitialLoading(false);
        setRefreshing(false);
      }
    },
    [handleSessionExpired]
  );

  useEffect(() => {
    if (!token) return;
    setInitialLoading(true);
    fetchDashboard({ silent: true });

    const timer = setInterval(() => {
      fetchDashboard({ silent: true });
    }, POLL_MS);

    return () => clearInterval(timer);
  }, [token, fetchDashboard]);

  const handleGuestLogin = useCallback(async () => {
    setAuthMode('login');
    setAuthError('');
    setEmailInput(DEMO_EMAIL);
    setPasswordInput(DEMO_PASSWORD);
    setGuestLoading(true);

    try {
      const loginData = await api.login(DEMO_EMAIL, DEMO_PASSWORD);
      setSession(loginData.token, DEMO_EMAIL);
      setTokenState(loginData.token);
      setUserEmail(DEMO_EMAIL);
      setEmailInput('');
      setPasswordInput('');
    } catch (err) {
      setAuthError(err.message || 'Guest demo login failed');
    } finally {
      setGuestLoading(false);
    }
  }, []);

  // Support direct resume link: https://<your-app>.vercel.app/?demo=1
  useEffect(() => {
    if (token) return;
    const params = new URLSearchParams(window.location.search);
    if (params.get('demo') === '1') {
      params.delete('demo');
      const cleanUrl = `${window.location.pathname}${params.toString() ? `?${params.toString()}` : ''}`;
      window.history.replaceState({}, '', cleanUrl);
      handleGuestLogin();
    }
  }, [token, handleGuestLogin]);

  async function handleAuthSubmit(e) {
    e.preventDefault();
    setAuthError('');
    setAuthLoading(true);

    try {
      const cleanEmail = emailInput.trim();
      if (authMode === 'register') {
        await api.register(cleanEmail, passwordInput);
      }
      const loginData = await api.login(cleanEmail, passwordInput);
      setSession(loginData.token, cleanEmail);
      setTokenState(loginData.token);
      setUserEmail(cleanEmail);
      setEmailInput('');
      setPasswordInput('');
    } catch (err) {
      setAuthError(err.message || 'Authentication failed');
    } finally {
      setAuthLoading(false);
    }
  }

  async function handleCreateMonitor(e) {
    e.preventDefault();
    setFormError('');
    setCreating(true);

    try {
      await api.createMonitor({
        name: newName.trim(),
        url: newUrl.trim(),
        interval_sec: Number(newInterval) || 30,
        timeout_ms: Number(newTimeout) || 3000,
        webhook_url: newWebhook.trim(),
      });
      setNewName('');
      setNewUrl('');
      setNewInterval(30);
      setNewTimeout(3000);
      setNewWebhook('');
      setShowAddForm(false);
      await fetchDashboard();
    } catch (err) {
      setFormError(err.message || 'Failed to create monitor');
    } finally {
      setCreating(false);
    }
  }

  function openEditModal(m) {
    setEditingMonitor(m);
    setEditName(m.name);
    setEditUrl(m.url);
    setEditInterval(m.interval_sec);
    setEditTimeout(m.timeout_ms);
    setEditWebhook(m.webhook_url || '');
    setEditError('');
  }

  function closeEditModal() {
    if (savingEdit) return;
    setEditingMonitor(null);
    setEditError('');
  }

  async function handleSaveEdit(e) {
    e.preventDefault();
    if (!editingMonitor) return;
    setEditError('');
    setSavingEdit(true);

    try {
      await api.updateMonitor(editingMonitor.id, {
        name: editName.trim(),
        url: editUrl.trim(),
        interval_sec: Number(editInterval) || 30,
        timeout_ms: Number(editTimeout) || 3000,
        webhook_url: editWebhook.trim(),
      });
      setEditingMonitor(null);
      await fetchDashboard({ silent: true });
    } catch (err) {
      setEditError(err.message || 'Failed to update monitor');
    } finally {
      setSavingEdit(false);
    }
  }

  function closeConfirm() {
    setConfirmState((prev) => ({ ...prev, open: false, loading: false, onConfirm: null }));
  }

  function requestTogglePause(m) {
    if (m.is_active) {
      setConfirmState({
        open: true,
        title: `Pause "${m.name}"?`,
        message: 'Background probing will stop immediately and no webhook alerts will fire until you resume it.',
        confirmLabel: 'Pause Monitor',
        danger: false,
        loading: false,
        onConfirm: async () => {
          setConfirmState((prev) => ({ ...prev, loading: true }));
          try {
            await api.updateMonitor(m.id, { is_active: false });
            await fetchDashboard({ silent: true });
            closeConfirm();
          } catch (err) {
            setDashError(err.message);
            closeConfirm();
          }
        },
      });
    } else {
      api
        .updateMonitor(m.id, { is_active: true })
        .then(() => fetchDashboard({ silent: true }))
        .catch((err) => setDashError(err.message));
    }
  }

  function requestDelete(m) {
    setConfirmState({
      open: true,
      title: `Delete "${m.name}"?`,
      message: 'This permanently removes the monitor and cascades all of its check history from PostgreSQL.',
      confirmLabel: 'Delete Permanently',
      danger: true,
      loading: false,
      onConfirm: async () => {
        setConfirmState((prev) => ({ ...prev, loading: true }));
        try {
          await api.deleteMonitor(m.id);
          await fetchDashboard({ silent: true });
          closeConfirm();
        } catch (err) {
          setDashError(err.message);
          closeConfirm();
        }
      },
    });
  }

  function requestLogout() {
    setConfirmState({
      open: true,
      title: 'Sign out of PulseWatch?',
      message: 'Your session token will be cleared from this browser. Active monitors will keep running in the background.',
      confirmLabel: 'Sign Out',
      danger: true,
      loading: false,
      onConfirm: () => {
        handleSessionExpired();
        closeConfirm();
      },
    });
  }

  const counts = useMemo(() => {
    let up = 0;
    let down = 0;
    let paused = 0;
    monitors.forEach((m) => {
      const st = deriveStatus(m, statsById[m.id]);
      if (st === 'UP') up += 1;
      else if (st === 'DOWN') down += 1;
      else if (st === 'PAUSED') paused += 1;
    });
    return { total: monitors.length, up, down, paused };
  }, [monitors, statsById]);

  const filteredMonitors = useMemo(() => {
    if (filter === 'ALL') return monitors;
    return monitors.filter((m) => deriveStatus(m, statsById[m.id]) === filter);
  }, [monitors, statsById, filter]);

  const avatarInitial = (userEmail || 'U').charAt(0).toUpperCase();

  return (
    <div className="min-h-screen antialiased">
      {/* Top Navigation Bar */}
      <nav
        className="sticky top-0 z-30 backdrop-blur-md border-b"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--pw-bg) 82%, transparent)',
          borderColor: 'var(--pw-border)',
        }}
      >
        <div className="max-w-6xl mx-auto px-4 sm:px-6 h-16 flex items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <LogoPulseSVG size={26} />
            <span className="text-base font-bold tracking-tight">PulseWatch</span>
            {token && (
              <span
                className="hidden sm:inline-flex items-center gap-1.5 ml-2 px-2.5 py-0.5 rounded-full text-xs font-medium pw-elevated"
                style={{ color: 'var(--pw-muted)' }}
              >
                <PlayingHeartbeat size={15} />
                Live · 10s poll
              </span>
            )}
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={toggleTheme}
              aria-label="Toggle dark or light mode"
              title="Toggle Dark / Light Mode"
              className="w-9 h-9 rounded-full pw-elevated flex items-center justify-center cursor-pointer hover:opacity-90"
              style={{ color: 'var(--pw-text)' }}
            >
              {theme === 'dark' ? (
                <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                  <circle cx="12" cy="12" r="4" />
                  <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
                </svg>
              ) : (
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
                </svg>
              )}
            </button>

            {token && (
              <button
                type="button"
                onClick={requestLogout}
                className="inline-flex items-center gap-2 pl-1.5 pr-3 py-1 rounded-full pw-elevated text-xs font-medium cursor-pointer hover:opacity-90"
                style={{ color: 'var(--pw-text)' }}
              >
                <span
                  className="w-6 h-6 rounded-full flex items-center justify-center text-xs font-bold"
                  style={{ backgroundColor: 'var(--pw-accent)', color: 'var(--pw-accent-text)' }}
                >
                  {avatarInitial}
                </span>
                <span className="hidden sm:inline">Logout</span>
              </button>
            )}
          </div>
        </div>
      </nav>

      {/* AUTH VIEW */}
      {!token ? (
        <main className="px-4 py-14">
          <div className="max-w-md mx-auto pw-hero rounded-2xl p-7 space-y-6" style={{ boxShadow: 'var(--pw-shadow)' }}>
            <div className="flex items-center gap-3">
              <div className="w-11 h-11 rounded-xl pw-elevated flex items-center justify-center">
                <LogoPulseSVG size={26} />
              </div>
              <div>
                <h1 className="text-xl font-bold tracking-tight">PulseWatch</h1>
                <p className="text-xs" style={{ color: 'var(--pw-muted)' }}>
                  Concurrent Uptime &amp; SLA Monitor
                </p>
              </div>
            </div>

            <div className="grid grid-cols-2 gap-1 p-1 rounded-full pw-elevated text-xs">
              <button
                type="button"
                onClick={() => {
                  setAuthMode('login');
                  setAuthError('');
                }}
                className="py-2 rounded-full font-semibold cursor-pointer"
                style={
                  authMode === 'login'
                    ? { backgroundColor: 'var(--pw-accent)', color: 'var(--pw-accent-text)' }
                    : { color: 'var(--pw-muted)' }
                }
              >
                Sign In
              </button>
              <button
                type="button"
                onClick={() => {
                  setAuthMode('register');
                  setAuthError('');
                }}
                className="py-2 rounded-full font-semibold cursor-pointer"
                style={
                  authMode === 'register'
                    ? { backgroundColor: 'var(--pw-accent)', color: 'var(--pw-accent-text)' }
                    : { color: 'var(--pw-muted)' }
                }
              >
                Create Account
              </button>
            </div>

            {authError && (
              <div
                className="px-3.5 py-2.5 rounded-xl text-xs font-medium"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--pw-down) 14%, transparent)',
                  border: '1px solid var(--pw-down)',
                  color: 'var(--pw-down)',
                }}
              >
                {authError}
              </div>
            )}

            <form onSubmit={handleAuthSubmit} className="space-y-4">
              <div className="space-y-1.5">
                <label className="block text-xs font-medium" style={{ color: 'var(--pw-muted)' }}>
                  Email
                </label>
                <input
                  type="email"
                  required
                  value={emailInput}
                  onChange={(e) => setEmailInput(e.target.value)}
                  placeholder="you@example.com"
                  className="w-full px-3.5 py-2.5 text-sm rounded-xl pw-elevated focus:outline-none"
                  style={{ color: 'var(--pw-text)' }}
                />
              </div>
              <div className="space-y-1.5">
                <label className="block text-xs font-medium" style={{ color: 'var(--pw-muted)' }}>
                  Password
                </label>
                <input
                  type="password"
                  required
                  minLength={8}
                  value={passwordInput}
                  onChange={(e) => setPasswordInput(e.target.value)}
                  placeholder="At least 8 characters"
                  className="w-full px-3.5 py-2.5 text-sm rounded-xl pw-elevated focus:outline-none"
                  style={{ color: 'var(--pw-text)' }}
                />
              </div>
              <button
                type="submit"
                disabled={authLoading || guestLoading}
                className="w-full py-2.5 rounded-full text-sm font-semibold cursor-pointer hover:opacity-90 disabled:opacity-60 flex items-center justify-center gap-2"
                style={{ backgroundColor: 'var(--pw-accent)', color: 'var(--pw-accent-text)' }}
              >
                {authLoading ? (
                  <HeartbeatLoader
                    color="var(--pw-accent-text)"
                    size={18}
                    text={authMode === 'login' ? 'Signing in...' : 'Creating account...'}
                  />
                ) : authMode === 'login' ? (
                  'Sign In to Dashboard'
                ) : (
                  'Create Account'
                )}
              </button>
            </form>

            <div className="relative flex items-center py-1">
              <div className="flex-grow border-t" style={{ borderColor: 'var(--pw-border)' }} />
              <span className="px-3 text-xs" style={{ color: 'var(--pw-muted)' }}>
                or explore immediately
              </span>
              <div className="flex-grow border-t" style={{ borderColor: 'var(--pw-border)' }} />
            </div>

            <button
              type="button"
              disabled={authLoading || guestLoading}
              onClick={handleGuestLogin}
              className="w-full py-2.5 rounded-full text-sm font-medium pw-elevated cursor-pointer hover:opacity-90 disabled:opacity-60 flex items-center justify-center gap-2"
              style={{ color: 'var(--pw-text)' }}
            >
              {guestLoading ? (
                <HeartbeatLoader size={18} text="Signing into Guest Demo..." />
              ) : (
                <>
                  <PlayingHeartbeat size={15} />
                  Continue as Guest (Live Demo)
                </>
              )}
            </button>
          </div>
        </main>
      ) : (
        /* DASHBOARD VIEW */
        <main className="max-w-6xl mx-auto px-4 sm:px-6 py-6 space-y-6">
          {/* Hero Overview Banner */}
          <section className="pw-hero rounded-2xl p-6 flex flex-col md:flex-row md:items-center justify-between gap-6">
            <div className="space-y-2">
              <div
                className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold uppercase tracking-wider pw-elevated"
                style={{ color: 'var(--pw-accent)' }}
              >
                <span className="w-1.5 h-1.5 rounded-full" style={{ backgroundColor: 'var(--pw-accent)' }} />
                System Telemetry
              </div>
              <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">Service Health Overview</h1>
              <p className="text-sm max-w-lg" style={{ color: 'var(--pw-muted)' }}>
                Concurrent Go probes running in real time with 24-hour SLA rollups and edge-triggered webhook alerts.
              </p>
              <div className="flex flex-wrap items-center gap-2.5 pt-2">
                <button
                  type="button"
                  onClick={() => {
                    setShowAddForm((prev) => !prev);
                    setFormError('');
                  }}
                  className="px-4 py-2 rounded-full text-xs font-semibold cursor-pointer hover:opacity-90"
                  style={{ backgroundColor: 'var(--pw-accent)', color: 'var(--pw-accent-text)' }}
                >
                  {showAddForm ? 'Close Form' : '+ Add Monitor'}
                </button>
                <button
                  type="button"
                  disabled={refreshing}
                  onClick={() => fetchDashboard()}
                  className="inline-flex items-center gap-2 px-4 py-2 rounded-full text-xs font-medium pw-elevated cursor-pointer hover:opacity-90 disabled:opacity-60"
                  style={{ color: 'var(--pw-text)' }}
                >
                  {refreshing ? <HeartbeatLoader size={18} text="Refreshing..." /> : 'Refresh Now'}
                </button>
              </div>
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-4 md:grid-cols-2 lg:grid-cols-4 gap-3 shrink-0">
              {[
                { label: 'TOTAL', value: counts.total, color: 'var(--pw-text)' },
                { label: 'UP', value: counts.up, color: 'var(--pw-up)' },
                { label: 'DOWN', value: counts.down, color: 'var(--pw-down)' },
                { label: 'PAUSED', value: counts.paused, color: 'var(--pw-muted)' },
              ].map((kpi) => (
                <div key={kpi.label} className="pw-elevated rounded-xl px-4 py-3 text-center min-w-[82px]">
                  <div className="text-xl font-bold font-mono tabular-nums" style={{ color: kpi.color }}>
                    {kpi.value}
                  </div>
                  <div className="text-[11px] font-semibold tracking-wider mt-0.5" style={{ color: 'var(--pw-muted)' }}>
                    {kpi.label}
                  </div>
                </div>
              ))}
            </div>
          </section>

          {dashError && (
            <div
              className="px-4 py-3 rounded-xl text-xs font-medium flex items-center justify-between"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--pw-down) 14%, transparent)',
                border: '1px solid var(--pw-down)',
                color: 'var(--pw-down)',
              }}
            >
              <span>{dashError}</span>
              <button type="button" onClick={() => setDashError('')} className="underline cursor-pointer">
                Dismiss
              </button>
            </div>
          )}

          {/* Collapsible Add Monitor Form */}
          {showAddForm && (
            <section className="pw-surface rounded-2xl p-5 space-y-4">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-semibold">Register New Endpoint</h2>
                <button
                  type="button"
                  onClick={() => setShowAddForm(false)}
                  className="text-xs cursor-pointer hover:underline"
                  style={{ color: 'var(--pw-muted)' }}
                >
                  Cancel
                </button>
              </div>

              {formError && (
                <div
                  className="px-3.5 py-2 rounded-xl text-xs font-medium"
                  style={{
                    backgroundColor: 'color-mix(in srgb, var(--pw-down) 14%, transparent)',
                    border: '1px solid var(--pw-down)',
                    color: 'var(--pw-down)',
                  }}
                >
                  {formError}
                </div>
              )}

              <form onSubmit={handleCreateMonitor} className="grid grid-cols-1 sm:grid-cols-12 gap-3">
                <div className="sm:col-span-3 space-y-1">
                  <label className="block text-xs" style={{ color: 'var(--pw-muted)' }}>
                    Name
                  </label>
                  <input
                    type="text"
                    required
                    value={newName}
                    onChange={(e) => setNewName(e.target.value)}
                    placeholder="Production API"
                    className="w-full px-3 py-2 text-sm rounded-xl pw-elevated focus:outline-none"
                    style={{ color: 'var(--pw-text)' }}
                  />
                </div>
                <div className="sm:col-span-4 space-y-1">
                  <label className="block text-xs" style={{ color: 'var(--pw-muted)' }}>
                    Target URL
                  </label>
                  <input
                    type="url"
                    required
                    value={newUrl}
                    onChange={(e) => setNewUrl(e.target.value)}
                    placeholder="https://example.com/health"
                    className="w-full px-3 py-2 text-sm rounded-xl pw-elevated focus:outline-none"
                    style={{ color: 'var(--pw-text)' }}
                  />
                </div>
                <div className="sm:col-span-2 space-y-1">
                  <label className="block text-xs" style={{ color: 'var(--pw-muted)' }}>
                    Interval (s)
                  </label>
                  <input
                    type="number"
                    min={10}
                    required
                    value={newInterval}
                    onChange={(e) => setNewInterval(e.target.value)}
                    className="w-full px-3 py-2 text-sm font-mono rounded-xl pw-elevated focus:outline-none"
                    style={{ color: 'var(--pw-text)' }}
                  />
                </div>
                <div className="sm:col-span-3 space-y-1">
                  <label className="block text-xs" style={{ color: 'var(--pw-muted)' }}>
                    Timeout (ms)
                  </label>
                  <input
                    type="number"
                    min={500}
                    max={10000}
                    required
                    value={newTimeout}
                    onChange={(e) => setNewTimeout(e.target.value)}
                    className="w-full px-3 py-2 text-sm font-mono rounded-xl pw-elevated focus:outline-none"
                    style={{ color: 'var(--pw-text)' }}
                  />
                </div>
                <div className="sm:col-span-9 space-y-1">
                  <label className="block text-xs" style={{ color: 'var(--pw-muted)' }}>
                    Webhook URL (optional — fires on UP ↔ DOWN)
                  </label>
                  <input
                    type="url"
                    value={newWebhook}
                    onChange={(e) => setNewWebhook(e.target.value)}
                    placeholder="https://webhook.site/..."
                    className="w-full px-3 py-2 text-sm rounded-xl pw-elevated focus:outline-none"
                    style={{ color: 'var(--pw-text)' }}
                  />
                </div>
                <div className="sm:col-span-3 flex items-end">
                  <button
                    type="submit"
                    disabled={creating}
                    className="w-full py-2 px-4 rounded-full text-xs font-semibold cursor-pointer hover:opacity-90 disabled:opacity-60 flex items-center justify-center"
                    style={{ backgroundColor: 'var(--pw-accent)', color: 'var(--pw-accent-text)' }}
                  >
                    {creating ? <HeartbeatLoader color="var(--pw-accent-text)" size={16} text="Saving..." /> : 'Create Monitor'}
                  </button>
                </div>
              </form>
            </section>
          )}

          {/* Filter Pills Row */}
          <section className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-2 text-xs">
              {[
                { key: 'ALL', label: `All (${counts.total})` },
                { key: 'UP', label: `Operational (${counts.up})` },
                { key: 'DOWN', label: `Incidents (${counts.down})` },
                { key: 'PAUSED', label: `Paused (${counts.paused})` },
              ].map((f) => {
                const active = filter === f.key;
                return (
                  <button
                    key={f.key}
                    type="button"
                    onClick={() => setFilter(f.key)}
                    className="px-3.5 py-1.5 rounded-full font-medium cursor-pointer"
                    style={
                      active
                        ? { backgroundColor: 'var(--pw-accent)', color: 'var(--pw-accent-text)', border: '1px solid transparent' }
                        : { backgroundColor: 'var(--pw-surface)', color: 'var(--pw-muted)', border: '1px solid var(--pw-border)' }
                    }
                  >
                    {f.label}
                  </button>
                );
              })}
            </div>
            {lastUpdated && (
              <span className="text-xs font-mono" style={{ color: 'var(--pw-muted)' }}>
                Updated {lastUpdated}
              </span>
            )}
          </section>

          {/* Initial Oscilloscope Loader or Monitor Cards */}
          {initialLoading ? (
            <HeartbeatLoader variant="block" text="Syncing PulseWatch Telemetry..." />
          ) : filteredMonitors.length === 0 ? (
            <section className="pw-surface rounded-2xl p-10 text-center text-sm" style={{ color: 'var(--pw-muted)' }}>
              {monitors.length === 0
                ? 'No monitors yet. Click "+ Add Monitor" above to start tracking your first endpoint.'
                : 'No monitors match the selected filter.'}
            </section>
          ) : (
            <section className="grid grid-cols-1 md:grid-cols-2 gap-4">
              {filteredMonitors.map((m) => {
                const stats = statsById[m.id];
                const status = deriveStatus(m, stats);
                const statusColor =
                  status === 'UP'
                    ? 'var(--pw-up)'
                    : status === 'DOWN'
                      ? 'var(--pw-down)'
                      : status === 'PENDING'
                        ? 'var(--pw-warn)'
                        : 'var(--pw-muted)';

                // Backend returns recent_checks newest-first; reverse so strip reads oldest -> newest (left -> right).
                const checksChrono = stats?.recent_checks ? [...stats.recent_checks].reverse() : [];
                const padCount = Math.max(0, 20 - checksChrono.length);
                const slots = [...Array(padCount).fill(null), ...checksChrono.slice(-20)];

                return (
                  <article key={m.id} className="pw-surface rounded-2xl p-5 space-y-4 flex flex-col justify-between">
                    <div className="space-y-3.5">
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            {status === 'UP' && <PlayingHeartbeat color="var(--pw-up)" size={16} />}
                            <h3 className="text-sm font-semibold truncate">{m.name}</h3>
                            {m.webhook_url && (
                              <span className="text-[11px] px-2 py-0.5 rounded-full pw-elevated" style={{ color: 'var(--pw-muted)' }}>
                                Webhook
                              </span>
                            )}
                          </div>
                          <a
                            href={m.url}
                            target="_blank"
                            rel="noreferrer"
                            className="block text-xs font-mono truncate mt-1 hover:underline"
                            style={{ color: 'var(--pw-muted)' }}
                          >
                            {m.url}
                          </a>
                        </div>
                        <span
                          className="shrink-0 px-2.5 py-0.5 rounded-full text-xs font-semibold font-mono"
                          style={{ color: statusColor, border: `1px solid ${statusColor}` }}
                        >
                          {status}
                        </span>
                      </div>

                      <div className="grid grid-cols-3 gap-2 py-3 border-y" style={{ borderColor: 'var(--pw-border)' }}>
                        <div>
                          <div className="text-xs" style={{ color: 'var(--pw-muted)' }}>
                            24h Uptime
                          </div>
                          <div className="text-sm font-semibold font-mono tabular-nums mt-0.5">
                            {stats && stats.total_checks_24h > 0 ? `${stats.uptime_24h_percent.toFixed(2)}%` : '—'}
                          </div>
                        </div>
                        <div>
                          <div className="text-xs" style={{ color: 'var(--pw-muted)' }}>
                            Avg Latency
                          </div>
                          <div className="text-sm font-semibold font-mono tabular-nums mt-0.5">
                            {stats && stats.total_checks_24h > 0 ? `${stats.avg_latency_ms} ms` : '—'}
                          </div>
                        </div>
                        <div>
                          <div className="text-xs" style={{ color: 'var(--pw-muted)' }}>
                            Interval
                          </div>
                          <div className="text-sm font-semibold font-mono tabular-nums mt-0.5">{m.interval_sec}s</div>
                        </div>
                      </div>

                      <div className="space-y-1.5">
                        <div className="flex items-center justify-between text-xs" style={{ color: 'var(--pw-muted)' }}>
                          <span>Last 20 checks</span>
                          <span className="font-mono">{stats ? `${stats.total_checks_24h} / 24h` : '—'}</span>
                        </div>
                        <div className="flex items-center gap-1 pt-0.5">
                          {slots.map((c, idx) => {
                            if (!c) {
                              return (
                                <div
                                  key={`empty-${idx}`}
                                  className="flex-1 h-7 rounded-sm"
                                  style={{ backgroundColor: 'var(--pw-border-strong)', opacity: 0.35 }}
                                />
                              );
                            }
                            const barColor = c.is_up ? 'var(--pw-up)' : 'var(--pw-down)';
                            const tip = c.is_up
                              ? `UP · ${c.status_code} · ${c.latency_ms}ms · ${formatTime(c.checked_at)}`
                              : `DOWN · ${c.error_message || `HTTP ${c.status_code}`} · ${formatTime(c.checked_at)}`;
                            return (
                              <div
                                key={c.id || idx}
                                className="bar-slot relative flex-1 h-7 rounded-sm cursor-pointer transition-transform hover:scale-y-110"
                                style={{ backgroundColor: barColor }}
                              >
                                <div
                                  className="bar-tooltip absolute bottom-full left-1/2 -translate-x-1/2 mb-1.5 z-20 whitespace-nowrap px-2.5 py-1 rounded-lg text-xs font-mono pw-surface"
                                  style={{ boxShadow: 'var(--pw-shadow)', color: 'var(--pw-text)' }}
                                >
                                  {tip}
                                </div>
                              </div>
                            );
                          })}
                        </div>
                      </div>
                    </div>

                    <div className="flex items-center justify-end gap-2 pt-1">
                      <button
                        type="button"
                        onClick={() => openEditModal(m)}
                        className="px-3.5 py-1.5 rounded-full text-xs font-medium pw-elevated cursor-pointer hover:opacity-90"
                        style={{ color: 'var(--pw-text)' }}
                      >
                        Edit
                      </button>
                      <button
                        type="button"
                        onClick={() => requestTogglePause(m)}
                        className="px-3.5 py-1.5 rounded-full text-xs font-medium pw-elevated cursor-pointer hover:opacity-90"
                        style={{ color: 'var(--pw-text)' }}
                      >
                        {m.is_active ? 'Pause' : 'Resume'}
                      </button>
                      <button
                        type="button"
                        onClick={() => requestDelete(m)}
                        className="px-3.5 py-1.5 rounded-full text-xs font-medium pw-elevated cursor-pointer hover:opacity-90"
                        style={{ color: 'var(--pw-down)' }}
                      >
                        Delete
                      </button>
                    </div>
                  </article>
                );
              })}
            </section>
          )}
        </main>
      )}

      {/* Edit Monitor Modal */}
      {editingMonitor && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4"
          style={{ backgroundColor: 'rgba(0, 0, 0, 0.6)', backdropFilter: 'blur(4px)' }}
          onClick={(e) => {
            if (e.target === e.currentTarget) closeEditModal();
          }}
        >
          <div className="w-full max-w-lg pw-surface rounded-2xl p-6 space-y-4" style={{ boxShadow: 'var(--pw-shadow)' }}>
            <div className="flex items-center justify-between">
              <h3 className="text-base font-semibold">Edit Monitor</h3>
              <button
                type="button"
                onClick={closeEditModal}
                className="text-xs cursor-pointer hover:underline"
                style={{ color: 'var(--pw-muted)' }}
              >
                Cancel
              </button>
            </div>

            {editError && (
              <div
                className="px-3.5 py-2 rounded-xl text-xs font-medium"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--pw-down) 14%, transparent)',
                  border: '1px solid var(--pw-down)',
                  color: 'var(--pw-down)',
                }}
              >
                {editError}
              </div>
            )}

            <form onSubmit={handleSaveEdit} className="space-y-3.5">
              <div className="space-y-1">
                <label className="block text-xs" style={{ color: 'var(--pw-muted)' }}>
                  Name
                </label>
                <input
                  type="text"
                  required
                  value={editName}
                  onChange={(e) => setEditName(e.target.value)}
                  className="w-full px-3 py-2 text-sm rounded-xl pw-elevated focus:outline-none"
                  style={{ color: 'var(--pw-text)' }}
                />
              </div>

              <div className="space-y-1">
                <label className="block text-xs" style={{ color: 'var(--pw-muted)' }}>
                  Target URL
                </label>
                <input
                  type="url"
                  required
                  value={editUrl}
                  onChange={(e) => setEditUrl(e.target.value)}
                  className="w-full px-3 py-2 text-sm rounded-xl pw-elevated focus:outline-none"
                  style={{ color: 'var(--pw-text)' }}
                />
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1">
                  <label className="block text-xs" style={{ color: 'var(--pw-muted)' }}>
                    Interval (s)
                  </label>
                  <input
                    type="number"
                    min={10}
                    required
                    value={editInterval}
                    onChange={(e) => setEditInterval(e.target.value)}
                    className="w-full px-3 py-2 text-sm font-mono rounded-xl pw-elevated focus:outline-none"
                    style={{ color: 'var(--pw-text)' }}
                  />
                </div>
                <div className="space-y-1">
                  <label className="block text-xs" style={{ color: 'var(--pw-muted)' }}>
                    Timeout (ms)
                  </label>
                  <input
                    type="number"
                    min={500}
                    max={10000}
                    required
                    value={editTimeout}
                    onChange={(e) => setEditTimeout(e.target.value)}
                    className="w-full px-3 py-2 text-sm font-mono rounded-xl pw-elevated focus:outline-none"
                    style={{ color: 'var(--pw-text)' }}
                  />
                </div>
              </div>

              <div className="space-y-1">
                <label className="block text-xs" style={{ color: 'var(--pw-muted)' }}>
                  Webhook URL (leave blank to disable alerts)
                </label>
                <input
                  type="url"
                  value={editWebhook}
                  onChange={(e) => setEditWebhook(e.target.value)}
                  placeholder="https://webhook.site/..."
                  className="w-full px-3 py-2 text-sm rounded-xl pw-elevated focus:outline-none"
                  style={{ color: 'var(--pw-text)' }}
                />
              </div>

              <div className="flex items-center justify-end gap-2 pt-2">
                <button
                  type="button"
                  disabled={savingEdit}
                  onClick={closeEditModal}
                  className="px-4 py-2 rounded-full text-xs font-medium pw-elevated cursor-pointer hover:opacity-90 disabled:opacity-50"
                  style={{ color: 'var(--pw-text)' }}
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={savingEdit}
                  className="px-4 py-2 rounded-full text-xs font-semibold cursor-pointer hover:opacity-90 disabled:opacity-60 inline-flex items-center gap-2"
                  style={{ backgroundColor: 'var(--pw-accent)', color: 'var(--pw-accent-text)' }}
                >
                  {savingEdit ? <HeartbeatLoader color="var(--pw-accent-text)" size={16} text="Saving..." /> : 'Save Changes'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      <ConfirmModal
        open={confirmState.open}
        title={confirmState.title}
        message={confirmState.message}
        confirmLabel={confirmState.confirmLabel}
        danger={confirmState.danger}
        loading={confirmState.loading}
        onCancel={closeConfirm}
        onConfirm={() => confirmState.onConfirm && confirmState.onConfirm()}
      />
    </div>
  );
}
