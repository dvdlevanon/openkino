// Per-profile preferences kept in this browser.

function key(profileId, name) {
  return `openkino.${profileId}.${name}`;
}

export function getPref(profileId, name, fallback) {
  try {
    return localStorage.getItem(key(profileId, name)) ?? fallback;
  } catch {
    return fallback;
  }
}

export function setPref(profileId, name, value) {
  try {
    localStorage.setItem(key(profileId, name), value);
  } catch {
    // private window: lasts for this page only
  }
}
