export const API = (import.meta.env.VITE_API_URL || 'http://localhost:8080').replace(/\/$/, '');
export const API_KEY = import.meta.env.VITE_API_KEY || '';

export async function api(path, opts = {}) {
  const headers = { 'Content-Type': 'application/json', ...(opts.headers || {}) };
  if (API_KEY) headers['X-API-Key'] = API_KEY;
  const r = await fetch(API + path, { ...opts, headers });
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(data.error || 'Request failed');
  return data;
}
