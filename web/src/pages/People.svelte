<script>
  // The people browser: everyone in the library's credits in one role
  // (actors, directors, writers, producers), by name, with their photos,
  // and a bar of letters that jumps to the first name starting with one.
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { router } from '../lib/router.svelte.js';
  import { src, initials } from '../lib/format.js';
  import { groupByLetter, barLetters } from '../lib/people.js';
  import { t } from '../lib/i18n.js';

  const roles = ['actor', 'director', 'writer', 'producer'];
  const role = $derived(roles.includes(router.query.get('role')) ? router.query.get('role') : 'actor');

  let list = $state(null);
  let error = $state('');
  $effect(() => {
    const r = role;
    list = null;
    error = '';
    api.get('/api/people?role=' + r).then((x) => { if (x.role === r) list = x.people; }).catch((e) => (error = e.message));
  });

  const groups = $derived(list ? groupByLetter(list) : []);
  const bar = $derived(barLetters(groups));

  function jump(letter) {
    document.getElementById('letter-' + letter)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }
</script>

<div class="page">
  <h1>{t('people.title')}</h1>
  <nav class="tabs" aria-label={t('people.roles')}>
    {#each roles as r (r)}
      <a class="pill" href={links.people(r)} aria-current={r === role ? 'page' : undefined}>{t('people.role.' + r)}</a>
    {/each}
  </nav>

  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if !list}
    {#if !error}<p class="muted" aria-busy="true">{t('loading')}</p>{/if}
  {:else if !list.length}
    <p class="muted">{t('people.none')}</p>
  {:else}
    <div class="letters" role="navigation" aria-label={t('people.letters')}>
      {#each bar as b (b.letter)}
        <button disabled={!b.on} onclick={() => jump(b.letter)} aria-label={t('people.jump', { letter: b.letter })}>{b.letter}</button>
      {/each}
    </div>
    <p class="muted count">{t('people.count', { n: list.length })}</p>
    {#each groups as g (g.letter)}
      <section class="group" id="letter-{g.letter}" aria-labelledby="h-{g.letter}">
        <h2 id="h-{g.letter}">{g.letter}</h2>
        <div class="grid">
          {#each g.people as p (p.id)}
            <a class="person" href={links.person(p.id)}>
              <div class="photo">
                {#if p.photo}<img src={src(p.photo, 200)} alt="" loading="lazy" />{:else}<span>{initials(p.name)}</span>{/if}
              </div>
              <span class="n"><bdi>{p.name}</bdi></span>
              <span class="r">{t('people.titles', { n: p.titles })}</span>
            </a>
          {/each}
        </div>
      </section>
    {/each}
  {/if}
</div>

<style>
  h1 { font-size: 28px; margin-bottom: 16px; }
  .tabs { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 16px; }
  .tabs .pill { display: inline-flex; align-items: center; }
  .tabs .pill[aria-current='page'] { background: var(--accent); border-color: var(--accent); color: var(--on-accent); }
  .letters {
    position: sticky; top: var(--top-bar, 0px); z-index: 5; display: flex; flex-wrap: wrap; gap: 2px;
    padding: 8px 0; background: var(--bg); border-bottom: 1px solid var(--line);
  }
  .letters button {
    min-width: 32px; min-height: 36px; padding: 0 6px; border: 0; border-radius: 6px;
    background: transparent; font-weight: 600; color: var(--text);
  }
  .letters button:hover:not(:disabled) { background: var(--surface-2); color: var(--accent); }
  .letters button:disabled { color: var(--border); cursor: default; }
  .count { margin: 12px 0 0; font-size: 13px; }
  /* Room for the sticky bar when a letter is jumped to. */
  .group { scroll-margin-top: calc(var(--top-bar, 0px) + 64px); }
  h2 { font-size: 22px; margin: 28px 0 14px; color: var(--accent); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(128px, 1fr)); gap: 20px; }
  .person { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .photo {
    aspect-ratio: 4 / 5; border-radius: var(--radius); background: var(--surface-2); overflow: hidden;
    display: flex; align-items: center; justify-content: center; font-family: var(--display); font-size: 36px; color: #6a6e7a;
  }
  .photo img { width: 100%; height: 100%; object-fit: cover; }
  .n { font-weight: 600; font-size: 14px; }
  .r { font-size: 13px; color: var(--muted); }
  @media (max-width: 720px) {
    .grid { grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); gap: 12px; }
    .letters button { min-width: 28px; }
    .group { scroll-margin-top: 110px; }
  }
</style>
