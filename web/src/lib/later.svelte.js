// The profile's Watch later marks made on this page: every button for the
// same title shows the same, and home's row follows what is added on it.
// A new page (or another profile) starts over from what the server says.
import { api } from './api.js';
import { router } from './router.svelte.js';
import { session } from './profile.svelte.js';

export const marks = $state({ page: '', on: {}, changes: 0 });

const page = () => `${session.profile?.id}|${router.path}`;

// isLater: whether the title is on the list, given what the server said.
export function isLater(id, given) {
  return marks.page === page() && id in marks.on ? marks.on[id] : !!given;
}

// setLater puts a title on the list or takes it off; the mark changes at
// once and goes back if the server says no.
export async function setLater(id, on) {
  if (marks.page !== page()) {
    marks.page = page();
    marks.on = {};
  }
  const before = marks.on[id];
  marks.on[id] = on;
  try {
    const path = '/api/later/' + encodeURIComponent(id);
    if (on) await api.put(path);
    else await api.del(path);
    marks.changes++;
  } catch (e) {
    if (before === undefined) delete marks.on[id];
    else marks.on[id] = before;
    throw e;
  }
}
