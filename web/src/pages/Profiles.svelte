<script>
  import Avatar from '../components/Avatar.svelte';
  import ProfileEditor from '../components/ProfileEditor.svelte';
  import { setLang, setUILang } from '../lib/langs.svelte.js';
  import { t } from '../lib/i18n.js';
  import { api } from '../lib/api.js';
  import { session, choose } from '../lib/profile.svelte.js';
  import { router, navigate } from '../lib/router.svelte.js';

  let profiles = $state(null);
  let error = $state('');
  let managing = $state(false);
  let editing = $state(null); // 'new', or the profile being changed

  const sorted = (list) => [...list].sort((a, b) => Number(b.keep_history) - Number(a.keep_history) || a.name.localeCompare(b.name));

  async function load() {
    try {
      profiles = await api.get('/api/profiles');
    } catch (err) {
      error = err.message;
    }
  }
  load();

  function click(p) {
    if (managing) {
      editing = p;
      return;
    }
    choose(p);
    navigate(router.path === '/profiles' ? '/' : router.path + router.search, { replace: true });
  }

  async function save(fields, lang, uiLang) {
    error = '';
    try {
      if (editing === 'new') {
        let p = await api.post('/api/profiles', fields);
        if (lang) p = await setLang(p.id, lang);
        if (uiLang) p = await setUILang(p.id, uiLang);
        profiles = sorted([...profiles, p]);
      } else {
        let p = await api.put(`/api/profiles/${editing.id}`, fields);
        if (lang !== (p.metadata_lang ?? '')) p = await setLang(p.id, lang);
        if (uiLang !== (p.ui_lang ?? '')) p = await setUILang(p.id, uiLang);
        profiles = sorted(profiles.map((x) => (x.id === p.id ? p : x)));
        if (session.profile?.id === p.id) choose(p);
      }
      editing = null;
    } catch (err) {
      error = err.message;
    }
  }
</script>

<div class="who">
  <h1>{managing ? t('profiles.manage') : t('profiles.who')}</h1>
  {#if profiles}
    <ul>
      {#each profiles as p (p.id)}
        <li>
          <button class="prof" class:current={session.profile?.id === p.id} class:managing onclick={() => click(p)}
            aria-label={managing ? t('profiles.edit', { name: p.name }) : undefined}>
            <span class="pic">
              <Avatar profile={p} size={148} />
              {#if managing}<span class="pen" aria-hidden="true">✎</span>{/if}
            </span>
            <span class="name">{p.name}</span>
            <span class="note">{p.keep_history ? '' : t('profiles.no-history')}</span>
          </button>
        </li>
      {/each}
      {#if !managing}
        <li>
          <button class="prof" onclick={() => (editing = 'new')} aria-expanded={editing === 'new'}>
            <span class="plus" aria-hidden="true">+</span>
            <span class="name">{t('profiles.add')}</span>
            <span class="note"></span>
          </button>
        </li>
      {/if}
    </ul>
  {/if}
  {#if editing}
    {#key editing}
      <ProfileEditor profile={editing === 'new' ? null : editing} onsave={save} oncancel={() => (editing = null)} />
    {/key}
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <!-- With the profiles, not before: their arrival would push it from under a click. -->
  {#if profiles}
    <button class="btn" onclick={() => { managing = !managing; editing = null; }}>{managing ? t('profiles.done') : t('profiles.manage')}</button>
  {/if}
  <p class="muted small">{t('profiles.note')}</p>
</div>

<style>
  .who {
    min-height: calc(100vh / var(--zoom, 1)); display: flex; flex-direction: column; align-items: center; justify-content: center;
    gap: 32px; padding: 48px 16px; text-align: center;
  }
  h1 { font-size: clamp(32px, 5vw, 48px); font-weight: 600; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; justify-content: center; gap: 32px; }
  .prof {
    display: flex; flex-direction: column; align-items: center; gap: 12px; width: 168px;
    background: none; border: 0; padding: 10px; border-radius: 16px;
  }
  .pic { position: relative; display: inline-flex; }
  .prof:hover :global(.av), .prof:hover .plus { outline: 4px solid var(--accent); outline-offset: 4px; }
  .current :global(.av) { outline: 2px solid var(--muted); outline-offset: 4px; }
  .managing :global(.av) { opacity: 0.6; }
  .pen {
    position: absolute; inset: 0; display: flex; align-items: center; justify-content: center;
    font-size: 48px; color: var(--text); text-shadow: 0 2px 8px #000;
  }
  .plus {
    width: 148px; height: 148px; border-radius: 16%; border: 2px dashed var(--border);
    display: flex; align-items: center; justify-content: center; font-size: 56px; color: var(--muted);
  }
  .name { font-size: 20px; font-weight: 500; }
  .note { font-size: 13px; color: var(--muted); min-height: 16px; }
  .small { font-size: 14px; margin: 0; }
  @media (max-width: 720px) {
    ul { gap: 12px; }
    .prof { width: 120px; }
    .prof :global(.av), .plus { width: 100px !important; height: 100px !important; font-size: 40px !important; }
  }
</style>
