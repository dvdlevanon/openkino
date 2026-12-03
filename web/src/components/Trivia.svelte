<script>
  import { api } from '../lib/api.js';
  import { t, locale } from '../lib/i18n.js';
  import { languageName } from '../lib/catalog.js';
  import { groups, money, paragraphs } from '../lib/trivia.js';
  // A title's trivia: facts (awards, what it adapts, where it was made,
  // money) from Wikidata and the background from its Wikipedia article,
  // each section opened on a click, with their sources. Nothing when
  // nothing is known.
  let { id } = $props();
  let data = $state(null);
  $effect(() => {
    const want = id;
    data = null;
    api.get('/api/titles/' + encodeURIComponent(want) + '/trivia').then((d) => { if (want === id) data = d; }).catch(() => {}); // extra: none on an error
  });
  const facts = $derived(groups(data?.facts));
  const article = $derived(data?.article);
  // A kind shows this many at first; the rest behind "N more".
  const FEW = 4;
  let open = $state({});
  const sizeOf = (k, n) => (open[k] ? n : Math.min(n, FEW));
  // An article in another language than the profile's says so.
  const other = $derived(article && article.language !== data.wanted ? article.language : '');
  const word = (f) => (f.kind === 'budget' || f.kind === 'box-office' ? money(f.amount, f.currency, locale()) : f.value);
</script>

{#if facts.length || article}
  <section class="block trivia" data-trivia>
    <h2 class="section-title">{t('trivia.title')}</h2>
    {#if facts.length}
      <dl class="facts">
        {#each facts as g (g.kind)}
          <div class="fact" data-fact={g.kind}>
            <dt>{t('trivia.' + g.kind)}</dt>
            <dd>
              <ul>
                {#each g.items.slice(0, sizeOf(g.kind, g.items.length)) as f, i (i)}
                  <li dir="auto">{word(f)}{#if f.year}<span class="year"> · {f.year}</span>{/if}</li>
                {/each}
              </ul>
              {#if g.items.length > FEW}
                <button class="more" onclick={() => (open = { ...open, [g.kind]: !open[g.kind] })} aria-expanded={!!open[g.kind]}>
                  {open[g.kind] ? t('trivia.less') : t('trivia.more', { n: g.items.length - FEW })}
                </button>
              {/if}
            </dd>
          </div>
        {/each}
      </dl>
    {/if}
    {#if article}
      <div class="article" data-article={article.language}>
        {#if other}<p class="muted small">{t('trivia.in-language', { language: languageName(other) })}</p>{/if}
        {#each paragraphs(article.lead) as p, i (i)}<p class="lead" dir="auto">{p}</p>{/each}
        {#each article.sections as s, i (i)}
          {#if s.text}
            <details class="sec" style:margin-inline-start="{(s.level - 2) * 18}px" data-section={s.heading}>
              <summary dir="auto">{s.heading}</summary>
              {#each paragraphs(s.text) as p, j (j)}<p dir="auto">{p}</p>{/each}
            </details>
          {:else}
            <h3 class="group" dir="auto" style:margin-inline-start="{(s.level - 2) * 18}px">{s.heading}</h3>
          {/if}
        {/each}
      </div>
    {/if}
    <p class="sources muted">
      {#if article}
        <span>{t('trivia.from-wikipedia')}</span>
        <a href={article.url} target="_blank" rel="noopener noreferrer" data-source="wikipedia">{t('trivia.read-all')}<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"></path></svg></a>
      {/if}
      {#if facts.length}<span>{t('trivia.facts-from')}</span>{/if}
    </p>
  </section>
{/if}

<style>
  .trivia { max-width: 900px; }
  .facts { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 14px 28px; margin: 0 0 22px; }
  .fact { min-width: 0; }
  dt { font-size: 12px; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); margin-bottom: 4px; }
  dd { margin: 0; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 3px; }
  li { font-size: 15px; line-height: 1.4; }
  .year { color: var(--muted); font-size: 13px; }
  .more { background: none; border: 0; padding: 4px 0; color: var(--accent); font: inherit; font-size: 13px; font-weight: 600; cursor: pointer; }
  .more:hover { text-decoration: underline; }
  .article { display: flex; flex-direction: column; gap: 6px; }
  .lead { margin: 0 0 8px; font-size: 16px; line-height: 1.65; color: var(--soft); }
  .sec { border-top: 1px solid var(--line, var(--border)); }
  .sec summary { cursor: pointer; padding: 10px 0; font-weight: 600; font-size: 15px; }
  .sec summary:hover { color: var(--accent); }
  .sec p { margin: 0 0 10px; line-height: 1.6; color: var(--soft); font-size: 15px; }
  .group { font-size: 15px; margin: 12px 0 0; padding-top: 10px; border-top: 1px solid var(--line, var(--border)); color: var(--muted); }
  .small { font-size: 13px; margin: 0 0 6px; }
  .sources { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 16px; margin-top: 16px; font-size: 13px; }
  .sources a { display: inline-flex; align-items: center; gap: 4px; color: var(--accent); font-weight: 600; }
  .sources svg { width: 13px; height: 13px; }
</style>
