// The active profile, remembered per browser.
import { api, useProfile } from './api.js';

const KEY = 'openkino.profile';

function load() {
  try {
    return JSON.parse(localStorage.getItem(KEY)) || null;
  } catch {
    return null;
  }
}

export const session = $state({ profile: load() });
useProfile(session.profile?.id);

// simple: the profile sees simple mode (the default), not everything.
export const simple = () => !!session.profile && session.profile.mode !== 'advanced';

export async function setMode(mode) {
  const p = await api.put(`/api/profiles/${session.profile.id}/mode`, { mode });
  if (session.profile?.id === p.id) choose(p);
}

export function choose(p) {
  session.profile = p;
  useProfile(p?.id);
  try {
    if (p) localStorage.setItem(KEY, JSON.stringify(p));
    else localStorage.removeItem(KEY);
  } catch {
    // private window: the choice lasts for this tab only
  }
}

// refresh reloads the stored profile (another device may have changed its
// style) and forgets it when it is gone.
export async function refresh() {
  if (!session.profile) return;
  try {
    const list = await api.get('/api/profiles');
    const p = list.find((x) => x.id === session.profile.id);
    choose(p || null);
  } catch {
    // offline for a moment: keep what we have
  }
}

export function initial(name) {
  return (Array.from(name.trim())[0] || '?').toUpperCase();
}

// shuffle gives the profile a new home seed: its home rows come in a new
// order, the same on every device until the next shuffle.
export async function shuffle() {
  if (!session.profile) return;
  choose(await api.post(`/api/profiles/${session.profile.id}/shuffle`));
}
