<script>
  import { links } from '../lib/paths.js';
  import { src, initials } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  // Cast, crew and companies at the bottom of a title page.
  let { title } = $props();

  // One chip per person, their roles joined: "Director · Writer · Producer".
  const crew = $derived.by(() => {
    const byId = new Map();
    for (const [role, list] of [[t('role.director'), title.directors], [t('role.writer'), title.writers], [t('role.producer'), title.producers]]) {
      for (const p of list) {
        if (!byId.has(p.id)) byId.set(p.id, { ...p, roles: [] });
        byId.get(p.id).roles.push(role);
      }
    }
    return [...byId.values()];
  });
</script>

{#if title.cast.length}
  <section class="block">
    <h2 class="section-title">{t('credits.cast')}</h2>
    <div class="cast">
      {#each title.cast as p (p.id)}
        <a class="person" href={links.person(p.id)}>
          <div class="photo">
            {#if p.photo}<img src={src(p.photo, 200)} alt="" loading="lazy" />{:else}<span>{initials(p.name)}</span>{/if}
          </div>
          <span class="n">{p.name}</span>
          {#if p.character}<span class="r">{p.character}</span>{/if}
        </a>
      {/each}
    </div>
  </section>
{/if}

<div class="two">
  {#if crew.length}
    <section class="block">
      <h2 class="section-title">{title.kind === 'series' ? t('credits.creators') : t('credits.directors')}</h2>
      <div class="chips">
        {#each crew as p (p.id)}
          <a class="chip" href={links.person(p.id)}><span class="n">{p.name}</span><span class="r">{p.roles.join(' · ')}</span></a>
        {/each}
      </div>
    </section>
  {/if}
  {#if title.companies.length}
    <section class="block">
      <h2 class="section-title">{t('search.companies')}</h2>
      <div class="chips">
        {#each title.companies as c (c.id)}
          <a class="company" href={links.company(c.id)} title={c.name}>
            {#if c.logo}<img src={src(c.logo, 200)} alt={c.name} loading="lazy" />{:else}{c.name}{/if}
          </a>
        {/each}
      </div>
    </section>
  {/if}
</div>

<style>
  .block { margin-top: 48px; min-width: 0; }
  .cast { display: grid; grid-auto-flow: column; grid-auto-columns: 128px; gap: 20px; overflow-x: auto; padding-bottom: 8px; }
  .person { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .photo {
    width: 128px; height: 160px; border-radius: var(--radius); background: var(--surface-2); overflow: hidden;
    display: flex; align-items: center; justify-content: center; font-family: var(--display); font-size: 36px; color: #6a6e7a;
  }
  .photo img { width: 100%; height: 100%; object-fit: cover; }
  .n { font-weight: 600; font-size: 14px; }
  .r { font-size: 13px; color: var(--muted); }
  .two { display: flex; flex-wrap: wrap; column-gap: 48px; }
  .two > .block { flex: 1 1 360px; }
  .chips { display: flex; flex-wrap: wrap; gap: 12px; }
  .chip {
    display: flex; flex-direction: column; gap: 2px; padding: 12px 18px; min-height: 44px;
    border-radius: var(--radius); background: var(--surface); border: 1px solid var(--line);
  }
  .chip:hover, .company:hover { background: var(--surface-2); }
  .company {
    display: flex; align-items: center; justify-content: center; width: 180px; height: 72px; padding: 12px;
    border-radius: var(--radius); background: var(--surface); border: 1px solid var(--line); font-weight: 600; color: var(--soft); text-align: center;
  }
  .company img { max-width: 100%; max-height: 100%; object-fit: contain; filter: brightness(0) invert(0.9); }
  @media (max-width: 720px) {
    .cast { grid-auto-columns: 96px; gap: 12px; }
    .photo { width: 96px; height: 120px; }
  }
</style>
