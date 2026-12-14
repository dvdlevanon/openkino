// The on-screen keyboard: which field it types into (null: closed), and
// the action every text field wears so it gets the keyboard's button.
import { session } from './profile.svelte.js';
import { t } from './i18n.js';

export const osk = $state({ target: null });

// touch: a phone or tablet, which has its own keyboard: no button, and the
// keyboard never opens.
export const touch = () => typeof matchMedia === 'function' && matchMedia('(hover: none) and (pointer: coarse)').matches;

// auto: the profile wants the keyboard whenever a text field gets focus.
const auto = () => session.profile?.keyboard === 'auto' && !touch();

export function openFor(el) {
  if (!touch()) osk.target = el;
}

export function close() {
  osk.target = null;
}

const icon = '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">' +
  '<rect x="2" y="6" width="20" height="13" rx="2"></rect><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M6 14h.01M18 14h.01M9 15h6"></path></svg>';

// typing: <input use:typing>. Puts a keyboard button right after the
// field (hidden on touch screens by app.css), opens the keyboard on focus
// when the profile wants it, moves an open keyboard to the field focused
// next, and closes it when focus leaves the fields.
export function typing(node) {
  node.dataset.osk = '';
  const button = document.createElement('button');
  button.type = 'button';
  button.className = 'osk-key';
  button.title = button.ariaLabel = t('osk.open');
  button.innerHTML = icon;
  // The field keeps its focus (and its caret) while the button is pressed.
  button.addEventListener('pointerdown', (e) => e.preventDefault());
  button.addEventListener('click', (e) => {
    e.preventDefault();
    e.stopPropagation();
    if (osk.target === node) return close();
    node.focus();
    openFor(node);
  });
  node.after(button);

  function focus() {
    if (auto() || (osk.target && osk.target !== node)) openFor(node);
  }
  function blur() {
    // Where focus went is known only after the blur.
    setTimeout(() => {
      if (osk.target !== node) return;
      const a = document.activeElement;
      if (a !== node && !(a instanceof HTMLElement && 'osk' in a.dataset)) close();
    });
  }
  function key(e) {
    if (e.key === 'Escape' && osk.target === node) close();
  }
  node.addEventListener('focus', focus);
  node.addEventListener('blur', blur);
  node.addEventListener('keydown', key);
  return {
    destroy() {
      node.removeEventListener('focus', focus);
      node.removeEventListener('blur', blur);
      node.removeEventListener('keydown', key);
      button.remove();
      if (osk.target === node) close();
    },
  };
}
