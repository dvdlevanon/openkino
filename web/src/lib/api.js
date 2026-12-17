import { t } from './i18n.js';

// The openkino API. Every call sends the active profile in X-Profile.

let profileId = null;

export function useProfile(id) {
  profileId = id ?? null;
}

export class ApiError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

// busy counts the calls in flight (saves on the way out left aside) and
// tells the page, which shows a thin bar while it waits (Busy.svelte).
let inFlight = 0;
function busy(d) {
  inFlight += d;
  if (typeof window !== 'undefined') window.dispatchEvent(new CustomEvent('openkino:busy', { detail: inFlight }));
}

async function call(method, path, body, { keepalive = false, raw = false } = {}) {
  if (keepalive) return send(method, path, body, keepalive);
  busy(1);
  try {
    return await send(method, path, body, keepalive, raw);
  } finally {
    busy(-1);
  }
}

async function send(method, path, body, keepalive, raw = false) {
  const headers = {};
  if (profileId != null) headers['X-Profile'] = String(profileId);
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  let r;
  try {
    r = await fetch(path, { method, headers, keepalive, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new ApiError(0, t('error.offline'));
  }
  const text = await r.text();
  if (raw && r.ok) return text;
  let data = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    // not JSON
  }
  if (!r.ok) throw new ApiError(r.status, data?.error || r.statusText || 'request failed');
  return data;
}

export const api = {
  get: (path) => call('GET', path),
  // text is a GET whose answer is plain text, given as it is.
  text: (path) => call('GET', path, undefined, { raw: true }),
  put: (path, body, opts) => call('PUT', path, body, opts),
  post: (path, body) => call('POST', path, body),
  del: (path) => call('DELETE', path),
};
