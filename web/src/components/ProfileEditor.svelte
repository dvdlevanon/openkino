<script>
  import Avatar from './Avatar.svelte';
  import { langs, loadLangs } from '../lib/langs.svelte.js';
  import { languageName } from '../lib/catalog.js';
  import { t } from '../lib/i18n.js';
  import { typing } from '../lib/osk.svelte.js';
  import { themes } from '../lib/themes.js';
  // Name, colour, icon and languages of a profile, new or existing.
  loadLangs();
  let { profile = null, onsave, oncancel } = $props();

  const colors = themes.map((th) => th.color); // each colour has its theme
  const icons = ['🦁', '🐯', '🐻', '🐼', '🐨', '🐸', '🐵', '🦊', '🐱', '🐶', '🐰', '🦄', '🐙', '🐢', '🦉', '🐧',
    '🦖', '🐬', '🚀', '⚽', '🎸', '🎨', '🌈', '⭐', '🌻', '🍕', '🍦', '👑', '🤖', '👻', '🧙', '🦸'];

  const start = () => ({ name: profile?.name ?? '', color: profile?.color ?? colors[1], icon: profile?.icon ?? '',
    lang: profile?.metadata_lang ?? '', ui: profile?.ui_lang ?? '' });
  let draft = $state(start());
  let busy = $state(false);

  async function submit(e) {
    e.preventDefault();
    busy = true;
    try {
      await onsave({ name: draft.name.trim(), color: draft.color, icon: draft.icon }, draft.lang, draft.ui);
    } finally {
      busy = false;
    }
  }
</script>

<form class="editor" onsubmit={submit}>
  <div class="preview"><Avatar profile={{ ...draft, name: draft.name || '?' }} size={96} /></div>
  <div class="fields">
    <label class="name">{t('profiles.name')} <span class="field"><input use:typing bind:value={draft.name} maxlength="40" required autocomplete="off" name="profile-name" /></span></label>
    <fieldset>
      <legend>{t('profiles.colour')}</legend>
      <div class="row">
        {#each colors as c}
          <label class="swatch" style:background={c}>
            <input type="radio" name="color" value={c} bind:group={draft.color} aria-label={t('profiles.colour-n', { c })} />
          </label>
        {/each}
      </div>
    </fieldset>
    <fieldset>
      <legend>{t('profiles.icon')}</legend>
      <div class="row icons">
        <label class="pick" title={t('profiles.initial-hint')}>
          <input type="radio" name="icon" value="" bind:group={draft.icon} aria-label={t('profiles.no-icon')} />
          <span class="letter">{(Array.from(draft.name.trim())[0] || 'A').toUpperCase()}</span>
        </label>
        {#each icons as ic}
          <label class="pick"><input type="radio" name="icon" value={ic} bind:group={draft.icon} aria-label={t('profiles.icon-n', { ic })} /><span>{ic}</span></label>
        {/each}
      </div>
    </fieldset>
    {#if langs.metadata.length > 1}
      <label class="name">{t('profiles.metadata-lang')}
        <select bind:value={draft.lang} name="metadata-lang">
          <option value="">{t('profiles.default-lang', { lang: languageName(langs.default) })}</option>
          {#each langs.metadata as l}<option value={l}>{languageName(l)}</option>{/each}
        </select>
      </label>
    {/if}
    {#if langs.ui.length > 1}
      <label class="name">{t('profiles.ui-lang')}
        <select bind:value={draft.ui} name="ui-lang">
          <option value="">{t('profiles.default-lang', { lang: languageName(langs.defaultUI) })}</option>
          {#each langs.ui as l}<option value={l}>{languageName(l)}</option>{/each}
        </select>
      </label>
    {/if}
    <div class="buttons">
      <button type="button" class="btn" onclick={oncancel}>{t('cancel')}</button>
      <button class="btn primary" disabled={!draft.name.trim() || busy}>{profile ? t('save') : t('create')}</button>
    </div>
  </div>
</form>

<style>
  .editor {
    display: flex; flex-wrap: wrap; gap: 24px; align-items: flex-start; text-align: start; max-width: 720px; width: 100%;
    padding: 24px; border-radius: 16px; background: var(--surface); border: 1px solid var(--line);
  }
  .preview { flex: 0 0 auto; }
  .fields { flex: 1 1 300px; display: flex; flex-direction: column; gap: 16px; min-width: 0; }
  .name { display: flex; flex-direction: column; gap: 6px; font-size: 13px; color: var(--muted); }
  .name select { min-height: 44px; padding: 0 12px; border-radius: 8px; border: 1px solid var(--border); background: var(--bg); font-size: 16px; color: var(--text); }
  .field { display: flex; align-items: center; gap: 6px; }
  .field input { flex: 1; min-width: 0; }
  .name input { min-height: 44px; padding: 0 12px; border-radius: 8px; border: 1px solid var(--border); background: var(--bg); font-size: 16px; color: var(--text); }
  fieldset { border: 0; padding: 0; margin: 0; }
  legend { font-size: 13px; color: var(--muted); padding: 0 0 6px; }
  .row { display: flex; flex-wrap: wrap; gap: 8px; }
  .swatch, .pick { width: 44px; height: 44px; border-radius: 8px; position: relative; cursor: pointer; }
  .pick { display: inline-flex; align-items: center; justify-content: center; background: var(--bg); border: 1px solid var(--border); font-size: 24px; }
  .pick .letter { font-size: 18px; font-weight: 700; color: var(--muted); }
  .swatch input, .pick input { position: absolute; inset: 0; opacity: 0; margin: 0; cursor: pointer; }
  .swatch:has(input:checked), .pick:has(input:checked) { outline: 3px solid var(--accent); outline-offset: 2px; }
  .swatch:has(input:focus-visible), .pick:has(input:focus-visible) { outline: 3px solid var(--text); outline-offset: 2px; }
  .buttons { display: flex; justify-content: flex-end; gap: 10px; }
</style>
