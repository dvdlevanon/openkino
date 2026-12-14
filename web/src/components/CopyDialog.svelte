<script>
  // Copy a title to a drive plugged into the box: the language of its
  // file and folder names, which subtitles go with it, then a drive and a
  // folder there (or a new one), "Copy here". The title gets a folder of
  // its own in it. The copy runs on the server; its progress is in the top
  // bar.
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../lib/api.js';
  import { start } from '../lib/copies.svelte.js';
  import { size } from '../lib/queue.js';
  import { typing } from '../lib/osk.svelte.js';
  import { getPref } from '../lib/prefs.js';
  import { session } from '../lib/profile.svelte.js';
  import { languageName, sourceName } from '../lib/catalog.js';
  import { t } from '../lib/i18n.js';

  // id: a movie, series or episode id; season: a series' season (0: all);
  // what: its name, for the heading; subLang: the subtitle language being
  // watched (the player's), else this browser's for the title.
  let { id, season = 0, what, subLang = undefined, onclose } = $props();
  // isolate keeps a name in another script whole inside a sentence
  // (first strong isolate … pop directional isolate).
  const isolate = (s) => String.fromCharCode(0x2068) + s + String.fromCharCode(0x2069);

  // What to copy: the names in each language and the subtitles, the one
  // shown when watching ticked.
  let preview = $state(null);
  let nameLang = $state('');
  let picked = $state([]); // indexes into preview.subtitles
  async function loadPreview() {
    const pid = session.profile?.id;
    const titleId = id.replace(/-s\d+e\d+$/, '');
    const wanted = subLang ?? getPref(pid, 'subs.' + titleId, getPref(pid, 'subs', ''));
    try {
      const p = await api.get(`/api/copies/preview?id=${encodeURIComponent(id)}&season=${season || 0}&subs=${encodeURIComponent(wanted || '')}`);
      preview = p;
      nameLang = p.names.some((n) => n.lang === p.name_lang) ? p.name_lang : p.names[0]?.lang;
      picked = p.subtitles.flatMap((s, i) => (s.default ? [i] : []));
    } catch (e) {
      error = e.message;
    }
  }
  untrack(loadPreview);
  const named = $derived(preview?.names.find((n) => n.lang === nameLang) || preview?.names[0]);
  function toggleSub(i) {
    picked = picked.includes(i) ? picked.filter((x) => x !== i) : [...picked, i].sort((a, b) => a - b);
  }
  const subLabel = (s) =>
    s.file
      ? `${languageName(s.language)} · ${sourceName(s.source)} · ${t('subs.match', { n: Math.round(s.score * 100) })}`
      : `${languageName(s.language)} · ${t('copy.episodes', { n: s.videos })}`;

  let drives = $state(null); // { drives, roots }
  let folder = $state(null); // the folder open; null: the drives
  let error = $state('');
  let busy = $state(false);
  let naming = $state(null); // a new folder's name, while making one
  let started = $state(false);
  let loading = $state(false); // a folder on its way: no copy till it is shown

  // The drives, again every 2 seconds while they are shown: a stick
  // plugged in meanwhile appears.
  let timer;
  async function loadDrives() {
    clearTimeout(timer);
    try {
      drives = await api.get('/api/drives');
    } catch (e) {
      error = e.message;
    }
    if (!folder && !started) timer = setTimeout(loadDrives, 2000);
  }
  loadDrives();
  onDestroy(() => clearTimeout(timer));

  async function open(path) {
    error = '';
    naming = null;
    loading = true;
    try {
      folder = await api.get('/api/drives/folder?path=' + encodeURIComponent(path));
      clearTimeout(timer);
    } catch (e) {
      error = e.message;
    } finally {
      loading = false;
    }
  }
  function up() {
    if (folder?.parent && !drives.drives.some((d) => d.path === folder.path)) open(folder.parent);
    else {
      folder = null;
      loadDrives();
    }
  }
  async function mkdir(e) {
    e.preventDefault();
    if (!naming?.trim()) return;
    error = '';
    try {
      folder = await api.post('/api/drives/folder', { path: folder.path, name: naming.trim() });
      naming = null;
    } catch (err) {
      error = err.message;
    }
  }
  async function copyHere() {
    error = '';
    busy = true;
    try {
      const subs = picked.map((i) => preview.subtitles[i]);
      await start({
        id, season: season || undefined, dir: folder.path, name_lang: nameLang,
        files: subs.filter((s) => s.file).map((s) => s.file),
        languages: subs.filter((s) => !s.file).map((s) => s.language),
      });
      started = true;
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }
  function key(e) {
    if (e.key === 'Escape' && naming === null) onclose();
  }
</script>

<svelte:document onkeydown={key} />

<div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="copy-head" data-copy-dialog>
    <div class="top">
      <h2 id="copy-head">{t('copy.title', { what: isolate(what) })}</h2>
      <button class="x" onclick={onclose} aria-label={t('copy.close')} title={t('copy.close')}>✕</button>
    </div>

    {#if started}
      <p class="ok" role="status">{t('copy.started')}</p>
      <div class="foot"><button class="btn primary" onclick={onclose}>{t('copy.ok')}</button></div>
    {:else}
    {#if preview}
      <section class="what">
        {#if preview.names.length > 1}
          <label class="names">
            <span class="k">{t('copy.names')}</span>
            <select class="select" bind:value={nameLang} name="copy-names">
              {#each preview.names as n (n.lang)}<option value={n.lang}>{languageName(n.lang)}</option>{/each}
            </select>
          </label>
        {/if}
        {#if named}
          <div class="made" data-made={named.folder + '/' + named.file}>
            <p>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><path d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"></path></svg>
              <bdi>{named.folder}</bdi>
            </p>
            <p class="file">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2"></rect><path d="M10 9.5l4.5 2.5-4.5 2.5z"></path></svg>
              <bdi>{named.file}</bdi>
            </p>
          </div>
        {/if}
        <fieldset class="subs">
          <legend class="k">{t('copy.subtitles')}</legend>
          {#each preview.subtitles as s, i}
            <label class="sub">
              <input type="checkbox" checked={picked.includes(i)} onchange={() => toggleSub(i)} data-sub={s.file || s.language} />
              <span>{subLabel(s)}{#if s.confirmed} · {t('copy.chosen')}{/if}</span>
            </label>
          {:else}
            <p class="muted">{t('copy.no-subtitles')}</p>
          {/each}
          {#if picked.length === 1}<p class="muted hint">{t('copy.one-sub')}</p>{/if}
        </fieldset>
        <p class="muted">{t('copy.videos-size', { n: preview.videos, size: size(preview.bytes) })}</p>
      </section>
    {/if}
    {#if !folder}
      <p class="muted">{t('copy.pick-drive')}</p>
      {#if drives?.drives.length}
        <ul class="list">
          {#each drives.drives as d (d.path)}
            <li><button class="item drive" onclick={() => open(d.path)} data-drive={d.name}>
              <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><rect x="7" y="2" width="10" height="7" rx="1"></rect><rect x="5" y="9" width="14" height="13" rx="2"></rect></svg>
              <span class="n" dir="auto">{d.name}</span>
              <span class="muted">{t('copy.free-of', { free: size(d.free), total: size(d.total) })}</span>
            </button></li>
          {/each}
        </ul>
      {:else if drives}
        <p class="none">{t('copy.no-drive')}</p>
      {/if}
      {#if drives?.roots.length}
        <p class="muted roots">{t('copy.or-browse')}
          {#each drives.roots as r}<button class="link" onclick={() => open(r)} dir="ltr">{r}</button>{/each}
        </p>
      {/if}
    {:else}
      <div class="where">
        <button class="btn ghost up" onclick={up} aria-label={t('copy.up')} title={t('copy.up')} data-up>
          <svg class="flip-rtl" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 5l-7 7 7 7"></path></svg>
        </button>
        <span class="path" dir="ltr" data-path={folder.path}>{folder.path}</span>
      </div>
      <ul class="list folders">
        {#each folder.folders as name (name)}
          <li><button class="item" onclick={() => open(folder.path + '/' + name)} data-folder={name}>
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><path d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"></path></svg>
            <span class="n" dir="auto">{name}</span>
          </button></li>
        {:else}
          <li class="muted empty">{t('copy.no-folders')}</li>
        {/each}
      </ul>
      {#if naming !== null}
        <form class="new" onsubmit={mkdir}>
          <input use:typing bind:value={naming} placeholder={t('copy.folder-name')} aria-label={t('copy.folder-name')} name="new-folder" autocomplete="off" />
          <button class="btn" disabled={!naming.trim()}>{t('copy.make')}</button>
          <button type="button" class="btn ghost" onclick={() => (naming = null)}>{t('cancel')}</button>
        </form>
      {:else if folder.writable}
        <button class="btn ghost newbtn" onclick={() => (naming = '')} data-new-folder>+ {t('copy.new-folder')}</button>
      {/if}
      <div class="foot">
        <span class="muted">{t('copy.free', { free: size(folder.free) })}</span>
        <button class="btn primary" disabled={busy || loading || !preview || !folder.writable} onclick={copyHere} data-copy-here>{t('copy.here')}</button>
      </div>
      {#if !folder.writable}<p class="muted">{t('copy.read-only')}</p>{/if}
    {/if}
    {/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </div>
</div>

<style>
  .backdrop {
    position: fixed; inset: 0; z-index: 50; display: flex; align-items: center; justify-content: center; padding: 16px;
    background: rgba(0, 0, 0, 0.6);
  }
  .dialog {
    width: min(560px, 100%); max-height: calc(100vh / var(--zoom, 1) - 32px); overflow-y: auto;
    display: flex; flex-direction: column; gap: 12px; padding: 20px; border-radius: 16px;
    background: var(--surface); border: 1px solid var(--border); box-shadow: var(--shadow-pop); animation: pop var(--dur) var(--ease);
  }
  .top { display: flex; align-items: flex-start; gap: 12px; }
  h2 { flex: 1; margin: 0; font-size: 20px; }
  .x { width: 44px; height: 44px; border: 0; border-radius: 10px; background: transparent; color: var(--muted); flex-shrink: 0; }
  .x:hover { color: var(--text); background: var(--surface-2); }
  .list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  .folders { max-height: 320px; overflow-y: auto; }
  .item {
    width: 100%; min-height: 48px; display: flex; align-items: center; gap: 12px; padding: 8px 12px; border-radius: 10px;
    border: 1px solid var(--border); background: var(--bg); color: var(--text); text-align: start; font: inherit;
  }
  .item:hover { border-color: var(--accent); color: var(--accent); }
  .item .n { flex: 1; font-weight: 600; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .drive { min-height: 64px; }
  .empty { padding: 8px 4px; }
  .none { padding: 12px; border-radius: 10px; background: var(--bg); }
  .roots { font-size: 13px; display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  .link { border: 0; background: none; color: var(--accent); text-decoration: underline; font: inherit; padding: 4px; }
  .where { display: flex; align-items: center; gap: 8px; }
  .up { min-width: 44px; min-height: 44px; padding: 0; }
  .path { flex: 1; min-width: 0; font-size: 13px; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; direction: rtl; text-align: left; }
  .new { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .new input {
    flex: 1 1 160px; min-height: 44px; padding: 0 12px; border-radius: 8px; border: 1px solid var(--border);
    background: var(--bg); color: var(--text); font-size: 16px;
  }
  .newbtn { align-self: flex-start; }
  .foot { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
  .ok { margin: 0; }
  .what { display: flex; flex-direction: column; gap: 10px; padding-bottom: 14px; border-bottom: 1px solid var(--border); }
  .what p { margin: 0; }
  .k { font-size: 13px; font-weight: 600; color: var(--muted); }
  .names { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
  .made { display: flex; flex-direction: column; gap: 4px; font-size: 14px; }
  .made p { display: flex; align-items: center; gap: 8px; word-break: break-word; }
  .made .file { padding-inline-start: 20px; }
  .made svg { flex-shrink: 0; color: var(--muted); }
  .subs { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; }
  .subs legend { padding: 0; margin-bottom: 6px; }
  .sub { display: flex; align-items: center; gap: 10px; min-height: 40px; padding: 0 8px; border-radius: 8px; cursor: pointer; }
  .sub:hover { background: var(--surface-2); }
  .sub input { width: 20px; height: 20px; accent-color: var(--accent); flex-shrink: 0; }
  .hint { font-size: 12px; padding: 0 8px; }
  .error { margin: 0; }
</style>
