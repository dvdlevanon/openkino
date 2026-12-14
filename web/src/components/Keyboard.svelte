<script>
  // The floating on-screen keyboard, for a TV or a computer with only a
  // mouse: it types into the field osk.target. The letters span the
  // screen, keys stretched to fill it, and drag up and down by the top bar;
  // the number pad (number fields) is small and drags anywhere. The place
  // is kept in this browser. A layout per language, a globe key between. Keys never
  // take the focus, so the field keeps its caret.
  import { osk, close } from '../lib/osk.svelte.js';
  import { layouts, numpad, choices, next, put, erase, keep } from '../lib/keyboard.js';
  import { langs } from '../lib/langs.svelte.js';
  import { languageName } from '../lib/catalog.js';
  import { locale, t } from '../lib/i18n.js';
  import { getPref, setPref } from '../lib/prefs.js';
  import { untrack } from 'svelte';

  const list = $derived(choices(locale(), [...langs.ui, ...langs.metadata]));
  let lang = $state(null);
  const current = $derived(list.includes(lang) ? lang : list[0]);
  const layout = $derived(layouts[current]);
  let shift = $state(false);
  const numeric = $derived(osk.target?.type === 'number');
  const rows = $derived(numeric ? numpad : layout.rows);

  let box = $state();
  let pos = $state(load()); // null: at the bottom

  // Opened, it comes back where it was put, inside this window.
  $effect(() => {
    if (box) untrack(() => pos && place(pos.x, pos.y));
  });

  function load() {
    try {
      const p = JSON.parse(getPref('device', 'keyboard-pos', 'null'));
      return Number.isFinite(p?.x) && Number.isFinite(p?.y) ? p : null;
    } catch {
      return null;
    }
  }

  // The field's text and selection; a number field has no selection, so
  // its caret is at the end.
  function sel(el) {
    const n = el.value.length;
    try {
      return [el.selectionStart ?? n, el.selectionEnd ?? n];
    } catch {
      return [n, n];
    }
  }
  function apply(el, r) {
    el.value = r.value;
    try {
      el.setSelectionRange(r.caret, r.caret);
    } catch {
      // number fields have no selection
    }
    el.dispatchEvent(new Event('input', { bubbles: true }));
  }
  function type(k) {
    const el = osk.target;
    if (!el) return;
    const text = shift ? k.toUpperCase() : k;
    const [s, e] = sel(el);
    apply(el, put(el.value, s, e, text, el.maxLength));
    shift = false;
  }
  function back() {
    const el = osk.target;
    if (!el) return;
    const [s, e] = sel(el);
    apply(el, erase(el.value, s, e));
  }
  // enter is the field's Enter: a number field takes its value, a form is
  // sent; the typing is done.
  function enter() {
    const el = osk.target;
    if (!el) return;
    if (el.type === 'number') el.dispatchEvent(new Event('change', { bubbles: true }));
    else el.form?.requestSubmit();
    close();
  }

  // Dragging by the top bar. Under the page's zoom (the profile's UI size)
  // the box moves in its own pixels, the mouse in the screen's.
  let drag = null;
  function grab(e) {
    if (e.button !== 0 || e.target.closest('button')) return;
    e.preventDefault();
    const z = box.currentCSSZoom || 1;
    const r = box.getBoundingClientRect();
    drag = { x: e.clientX, y: e.clientY, left: r.left / z, top: r.top / z, z };
    e.currentTarget.setPointerCapture(e.pointerId);
  }
  function move(e) {
    if (!drag) return;
    place(drag.left + (e.clientX - drag.x) / drag.z, drag.top + (e.clientY - drag.y) / drag.z);
  }
  function drop() {
    if (!drag) return;
    drag = null;
    setPref('device', 'keyboard-pos', JSON.stringify(pos));
  }
  function place(x, y) {
    const z = box.currentCSSZoom || 1;
    const r = box.getBoundingClientRect();
    pos = keep(x, y, r.width / z, r.height / z, innerWidth / z, innerHeight / z);
  }
  // A smaller window keeps it in view.
  function resized() {
    if (pos && box) place(pos.x, pos.y);
  }
</script>

<svelte:window onresize={resized} />

{#if osk.target}
  <!-- Nothing here takes the focus: pointerdown is prevented. -->
  <div class="osk" bind:this={box} role="group" aria-label={t('osk.label')} dir="ltr" data-keyboard data-layout={numeric ? 'numpad' : current}
    style:left={pos && numeric ? pos.x + 'px' : null} style:top={pos ? pos.y + 'px' : null} class:placed={!!pos} class:full={!numeric}>
    <div class="hold" role="presentation" onpointerdown={(e) => e.preventDefault()}>
      <div class="handle" role="presentation" onpointerdown={grab} onpointermove={move} onpointerup={drop} onpointercancel={drop} title={t('osk.move')}>
        <span class="grip" aria-hidden="true"></span>
        {#if !numeric}<span class="lang">{languageName(current)}</span>{/if}
        <button class="close" onclick={close} aria-label={t('osk.close')} title={t('osk.close')} data-osk-close>
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"></path></svg>
        </button>
      </div>
      <div class="keys" class:numpad={numeric}>
        {#each rows as row}
          <div class="row">
            {#each row as k}
              <button class="k" onclick={() => type(k)} data-k={k}>{shift ? k.toUpperCase() : k}</button>
            {/each}
          </div>
        {/each}
        <div class="row">
          {#if !numeric && layout.shift}
            <button class="k wide" class:on={shift} aria-pressed={shift} onclick={() => (shift = !shift)} aria-label={t('osk.shift')} title={t('osk.shift')} data-osk-key="shift">⇧</button>
          {/if}
          {#if !numeric && list.length > 1}
            <button class="k wide" onclick={() => { lang = next(list, current); shift = false; }} aria-label={t('osk.language')} title={t('osk.language')} data-osk-key="lang">
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="9"></circle><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"></path></svg>
            </button>
          {/if}
          {#if !numeric}<button class="k space" onclick={() => type(' ')} aria-label={t('osk.space')} data-osk-key="space"></button>{/if}
          <button class="k wide" onclick={back} aria-label={t('osk.backspace')} title={t('osk.backspace')} data-osk-key="back">⌫</button>
          <button class="k wide enter" onclick={enter} aria-label={t('osk.enter')} title={t('osk.enter')} data-osk-key="enter">⏎</button>
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  .osk {
    position: fixed; z-index: 60; left: 50%; bottom: 16px; translate: -50% 0;
    padding: 0 10px 10px; border-radius: 16px; background: var(--surface); border: 1px solid var(--border);
    box-shadow: var(--shadow-pop); user-select: none; touch-action: none; animation: pop var(--dur) var(--ease);
  }
  .osk.placed { bottom: auto; translate: none; }
  /* The letters: the screen's width, less a margin. */
  .osk.full { left: 16px; right: 16px; translate: none; }
  .full .row .k { flex: 1 1 0; min-width: 0; height: 56px; font-size: 24px; }
  .full .row .k.wide { flex-grow: 1.5; }
  .full .row .k.space { flex-grow: 6; }
  .handle { display: flex; align-items: center; gap: 10px; min-height: 44px; cursor: grab; }
  .handle:active { cursor: grabbing; }
  .grip { width: 40px; height: 5px; border-radius: 3px; background: var(--border); margin-inline-start: 6px; }
  .lang { flex: 1; font-size: 13px; font-weight: 600; color: var(--muted); }
  .grip + .close { margin-inline-start: auto; }
  .close {
    display: inline-flex; align-items: center; justify-content: center; width: 44px; height: 44px; border: 0; border-radius: 10px;
    background: transparent; color: var(--muted);
  }
  .close:hover { color: var(--text); background: var(--surface-2); }
  .keys { display: flex; flex-direction: column; gap: 6px; }
  .row { display: flex; justify-content: center; gap: 6px; }
  .k {
    min-width: 48px; height: 48px; padding: 0 6px; border: 1px solid var(--border); border-radius: 10px;
    background: var(--surface-2); color: var(--text); font: inherit; font-size: 20px; font-weight: 600;
    display: inline-flex; align-items: center; justify-content: center;
    transition: background var(--dur-fast) var(--ease), transform var(--dur-fast) var(--ease), color var(--dur-fast) var(--ease);
  }
  .k:hover { color: var(--accent); border-color: var(--accent); }
  .k:active { transform: scale(0.92); background: var(--accent-soft); }
  .k.wide { min-width: 72px; }
  .k.on { color: var(--on-accent); background: var(--accent); border-color: var(--accent); }
  .k.space { flex: 1; min-width: 200px; }
  .k.enter { color: var(--on-accent); background: var(--accent); border-color: var(--accent); }
  .numpad .k { min-width: 64px; }
</style>
