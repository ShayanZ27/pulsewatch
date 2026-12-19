const API_BASE = import.meta.env.VITE_API_URL || 'http://localhost:8080';
const TOKEN_KEY = 'pulsewatch_token';
const EMAIL_KEY = 'pulsewatch_email';

export function getToken() {
  return localStorage.getItem(TOKEN_KEY) || '';
}

export function getSavedEmail() {
  return localStorage.getItem(EMAIL_KEY) || '';
}

export function setSession(token, email) {
  localStorage.setItem(TOKEN_KEY, token);
  if (email) localStorage.setItem(EMAIL_KEY, email);
}

export function clearSession() {
  localStorage.removeItem(TOKEN_KEY);
  localStorage.removeItem(EMAIL_KEY);
}

async function request(path, options = {}) {
  const token = getToken();
  const headers = {
    ...(options.body ? { 'Content-Type': 'application/json' } : {}),
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
    ...(options.headers || {}),
  };

  const resp = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers,
  });

  if (resp.status === 204) {
    return null;
  }

  let payload = null;
  try {
    payload = await resp.json();
  } catch {
    payload = null;
  }

  if (!resp.ok) {
    if (resp.status === 401 && token) {
      clearSession();
    }
    const err = new Error(payload?.error || `Request failed (${resp.status})`);
    err.status = resp.status;
    throw err;
  }

  return payload?.data ?? payload;
}

export const api = {
  register(email, password) {
    return request('/auth/register', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    });
  },
  login(email, password) {
    return request('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    });
  },
  listMonitors() {
    return request('/monitors');
  },
  createMonitor(body) {
    return request('/monitors', {
      method: 'POST',
      body: JSON.stringify(body),
    });
  },
  updateMonitor(id, body) {
    return request(`/monitors/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    });
  },
  deleteMonitor(id) {
    return request(`/monitors/${id}`, {
      method: 'DELETE',
    });
  },
  getMonitorStats(id) {
    return request(`/monitors/${id}/stats`);
  },
};
