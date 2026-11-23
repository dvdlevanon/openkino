// The metadata languages the config fetches, and the active profile's
// choice among them.
import { api } from './api.js';
import { session, choose } from './profile.svelte.js';

export const langs = $state({ metadata: [], default: '' });

let loaded = null;
export function loadLangs() {
  loaded ??= api
    .get('/api/languages')
    .then((l) => {
      langs.metadata = l.metadata || [];
      langs.default = l.default_metadata || '';
    })
    .catch(() => {
      loaded = null; // try again next time
    });
  return loaded;
}

// current is the language the active profile sees metadata in.
export function current() {
  return session.profile?.metadata_lang || langs.default;
}

// setLang saves a profile's language ('' is the default) and, for the
// active profile, makes it so at once.
export async function setLang(profileId, language) {
  const p = await api.put(`/api/profiles/${profileId}/metadata-language`, { language });
  if (session.profile?.id === p.id) choose(p);
  return p;
}
