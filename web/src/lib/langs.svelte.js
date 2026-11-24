// The languages the config offers (metadata, and the interface's) and the
// active profile's choice among them.
import { api } from './api.js';
import { session, choose } from './profile.svelte.js';

// ready: the first load is over (or failed): the app waits for it, so the
// page is drawn once, in the right language.
export const langs = $state({ metadata: [], default: '', ui: ['en'], defaultUI: 'en', loaded: false, ready: false });

let loaded = null;
export function loadLangs() {
  loaded ??= api
    .get('/api/languages')
    .then((l) => {
      langs.metadata = l.metadata || [];
      langs.default = l.default_metadata || '';
      langs.ui = l.ui?.length ? l.ui : ['en'];
      langs.defaultUI = l.default_ui || langs.ui[0];
      langs.loaded = true;
      langs.ready = true;
    })
    .catch(() => {
      langs.ready = true; // English until the server answers
      loaded = null; // try again next time
    });
  return loaded;
}

// current is the language the active profile sees metadata in.
export function current() {
  return session.profile?.metadata_lang || langs.default;
}

// currentUI is the language of the active profile's interface.
export function currentUI() {
  const own = session.profile?.ui_lang;
  return own && langs.ui.includes(own) ? own : langs.defaultUI;
}

// setLang saves a profile's metadata language ('' is the default) and, for
// the active profile, makes it so at once.
export async function setLang(profileId, language) {
  return save(profileId, 'metadata-language', language);
}

// setUILang saves a profile's interface language ('' is the default).
export async function setUILang(profileId, language) {
  return save(profileId, 'ui-language', language);
}

async function save(profileId, what, language) {
  const p = await api.put(`/api/profiles/${profileId}/${what}`, { language });
  if (session.profile?.id === p.id) choose(p);
  return p;
}
