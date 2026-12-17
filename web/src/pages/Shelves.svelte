<script>
  // Shelves: sets the house can complete. Tabs: all, each kind, the
  // complete ones (the trophy shelf), and the shopping list of every
  // missing film by priority. The tab is in the URL.
  import ShelfCard from '../components/ShelfCard.svelte';
  import Poster from '../components/Poster.svelte';
  import { api } from '../lib/api.js';
  import { links, query } from '../lib/paths.js';
  import { router } from '../lib/router.svelte.js';
  import { t, has } from '../lib/i18n.js';
  import { copyText, saveText } from '../lib/format.js';
  import { shelfLabel } from '../lib/words.js';

  const tab = $derived(router.query.get('tab') || '');

  let data = $state(null);
  let list = $state(null);
  let error = $state('');
  let copied = $state(false);
  $effect(() => {
    const which = tab;
    error = '';
    copied = false;
    if (which === 'missing') {
      list = null;
      api.get('/api/shelves/missing').then((x) => (list = x.missing)).catch((e) => (error = e.message));
      if (!data) api.get('/api/shelves').then((x) => (data = x)).catch(() => {});
      return;
    }
    const q = which === 'complete' ? query({ stars: 'complete' }) : query({ kind: which });
    api.get('/api/shelves' + q).then((x) => (data = x)).catch((e) => (error = e.message));
  });

  const kindName = (k) => (has('shelves.tab.' + k) ? t('shelves.tab.' + k) : k);
  const tabs = $derived([
    { id: '', label: t('shelves.tab.all') },
    ...(data?.kinds ?? []).map((k) => ({ id: k.kind, label: kindName(k.kind), n: k.count })),
    { id: 'complete', label: t('shelves.tab.complete'), n: data?.complete },
    { id: 'missing', label: t('shelves.tab.missing') },
  ]);

  async function copy() {
    const text = list.map((w) => `${w.title.title}${w.title.year ? ` (${w.title.year})` : ''}${w.title.imdb_id ? ' ' + w.title.imdb_id : ''}`).join('\n');
    copied = await copyText(text + '\n');
  }
  // exportText downloads the missing films' English names, one per line.
  async function exportText() {
    try {
      saveText('missing-movies.txt', await api.text('/api/shelves/missing.txt?lang=en'));
    } catch (e) {
      error = e.message;
    }
  }
  // why: the shelves a missing film fills, the one it completes worded so.
  function why(w) {
    return w.shelves.map((s) => {
      const name = shelfLabel(s);
      return s.want === 1 ? t('shelves.completes', { name }) : t('shelves.on', { name, n: s.want });
    }).join(' · ');
  }
</script>

<div class="page">
  <h1>{t('shelves.title')}</h1>
  <p class="muted hint">{t('shelves.hint')}</p>
  <nav class="pills" aria-label={t('shelves.tabs')}>
    {#each tabs as x (x.id)}
      <a class="pill" href={links.shelves(x.id)} aria-current={x.id === tab ? 'page' : undefined} data-tab={x.id || 'all'}>
        {x.label}{#if x.n}<span class="n">{x.n}</span>{/if}
      </a>
    {/each}
  </nav>
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if tab === 'missing'}
    {#if !list}
      {#if !error}<p class="muted" aria-busy="true">{t('loading')}</p>{/if}
    {:else if !list.length}
      <p class="muted">{t('shelves.list-none')}</p>
    {:else}
      <div class="listhead">
        <p class="muted">{t('shelves.list-hint')}</p>
        <span class="acts">
          <button class="btn" onclick={copy}>{copied ? '✓ ' + t('shelves.copied') : t('shelves.copy')}</button>
          <button class="btn" onclick={exportText} title={t('shelves.export-hint')} data-export>{t('shelves.export')}</button>
        </span>
      </div>
      <ol class="wants">
        {#each list as w (w.title.id)}
          <li data-want={w.title.id}>
            <span class="pic"><Poster title={w.title} sizes="56px" /></span>
            <span class="what">
              <span class="name" dir="auto">{w.title.title}{#if w.title.year}{" "}<span class="year">({w.title.year})</span>{/if}</span>
              <span class="sub">{why(w)}</span>
            </span>
            {#if w.title.imdb_id}<span class="imdb">{w.title.imdb_id}</span>{/if}
          </li>
        {/each}
      </ol>
    {/if}
  {:else if !data}
    {#if !error}<p class="muted" aria-busy="true">{t('loading')}</p>{/if}
  {:else if !data.shelves.length}
    <p class="muted">{tab === 'complete' ? t('shelves.none-complete') : t('shelves.none')}</p>
  {:else}
    <div class="grid">
      {#each data.shelves as s (s.id)}
        <ShelfCard shelf={s} />
      {/each}
    </div>
  {/if}
</div>

<style>
  h1 { font-size: 28px; }
  .hint { max-width: 640px; margin: 6px 0 18px; }
  .pills { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 24px; }
  .pill { display: inline-flex; align-items: center; gap: 6px; min-height: 44px; }
  .pill[aria-current='page'] { background: var(--accent); border-color: var(--accent); color: var(--on-accent); }
  .n { font-size: 12px; opacity: 0.8; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(160px, 1fr)); gap: 28px 20px; }
  .listhead { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 14px; }
  .listhead p { margin: 0; }
  .acts { display: flex; flex-wrap: wrap; gap: 8px; }
  .wants { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .wants li { display: grid; grid-template-columns: 48px 1fr auto; align-items: center; gap: 14px; padding: 8px 12px; border-radius: 12px; background: var(--surface); }
  .pic { display: block; }
  .what { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .name { font-size: 15px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .year { color: var(--muted); font-weight: 400; }
  .sub { font-size: 13px; color: var(--accent); }
  .imdb { font-size: 12px; color: var(--muted); font-family: ui-monospace, monospace; }
  @media (max-width: 720px) {
    .grid { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 20px 12px; }
    .imdb { display: none; }
    .wants li { grid-template-columns: 44px 1fr; }
  }
</style>
