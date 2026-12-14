// Copies to a plugged-in drive (a USB stick at the box): the server's
// list, polled while one is queued or running, and the way to start one.
import { api } from './api.js';

export const copies = $state({ list: [] });

const active = (c) => c.status === 'queued' || c.status === 'running';
export const busy = () => copies.list.some(active);

let timer = null;

// refresh reads the list, and keeps reading every second while a copy is
// on its way.
export async function refresh() {
  clearTimeout(timer);
  try {
    copies.list = await api.get('/api/copies');
  } catch {
    // the server is away for a moment: try again below
  }
  if (busy()) timer = setTimeout(refresh, 1000);
}

// start queues a copy: { id, season?, dir }.
export async function start(body) {
  const c = await api.post('/api/copies', body);
  await refresh();
  return c;
}

// cancel stops a queued or running copy; a finished one leaves the list.
export async function cancel(id) {
  await api.del('/api/copies/' + id);
  await refresh();
}

// fraction is how far a copy is, 0 to 1.
export const fraction = (c) => (c.total_bytes ? Math.min(1, c.done_bytes / c.total_bytes) : c.status === 'done' ? 1 : 0);
