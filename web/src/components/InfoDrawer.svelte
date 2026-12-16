<script>
  import { episodeName } from '../lib/words.js';
  import TechDetails from './TechDetails.svelte';
  import GenreLinks from './GenreLinks.svelte';
  import { links } from '../lib/paths.js';
  import { runtime, src, initials } from '../lib/format.js';
  import { simple } from '../lib/profile.svelte.js';
  import { t } from '../lib/i18n.js';
  // The player's info drawer: what is playing, its description, cast and
  // technical details (not in simple mode). Closed by default; the player owns whether it is open.
  let { video, title, episode, onclose } = $props();
</script>

<aside class="panel info" aria-label={t('info.label')}>
  <div class="top">
    <h2 dir="auto">{title?.title ?? ''}</h2>
    <button class="icon" onclick={onclose} aria-label={t('info.close')}>
      <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"></path></svg>
    </button>
  </div>

  {#if title}
    <div class="facts muted">
      {#if title.year}<span>{title.year}</span>{/if}
      {#if title.runtime_min}<span>{runtime(title.runtime_min)}</span>{/if}
      <GenreLinks genres={title.genres} />
    </div>
    {#if episode}
      <section>
        <h3 dir="auto">{episodeName(video.episode)}{episode.title ? ' · ' + episode.title : ''}</h3>
        {#if episode.overview}<p class="overview" dir="auto">{episode.overview}</p>{/if}
      </section>
    {/if}
    {#if title.overview}<p class="overview" dir="auto">{title.overview}</p>{/if}

    {#if title.directors?.length}
      <p class="crew"><span class="muted">{title.kind === 'series' ? t('info.created-by') : t('info.directed-by')}</span>
        {#each title.directors as p, i (p.id)}{i ? ', ' : ' '}<a href={links.person(p.id)}>{p.name}</a>{/each}
      </p>
    {/if}

    {#if title.cast?.length}
      <section>
        <h3>{t('credits.cast')}</h3>
        <ul class="cast">
          {#each title.cast.slice(0, 15) as p (p.id)}
            <li>
              <a href={links.person(p.id)}>
                <span class="photo">{#if p.photo}<img src={src(p.photo, 200)} alt="" loading="lazy" />{:else}{initials(p.name)}{/if}</span>
                <span class="who"><span class="n">{p.name}</span>{#if p.character}<span class="r">{p.character}</span>{/if}</span>
              </a>
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  {/if}

  {#if !simple()}
    <section>
      <h3>{t('tech.title')}</h3>
      <TechDetails {video} />
    </section>
  {/if}
</aside>

<style>
  .panel {
    width: 400px; max-width: 100%; height: 100%; overflow-y: auto; background: var(--surface); border-inline-start: 1px solid var(--border);
    padding: 24px; display: flex; flex-direction: column; gap: 18px;
  }
  .top { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  h2 { font-size: 20px; }
  h3 { font-size: 15px; margin-bottom: 10px; }
  .icon { width: 44px; height: 44px; flex: 0 0 auto; border: 0; border-radius: 8px; background: transparent; display: flex; align-items: center; justify-content: center; }
  .icon:hover { background: var(--surface-2); }
  .facts { display: flex; flex-wrap: wrap; gap: 6px 14px; font-size: 14px; }
  .overview { margin: 0; font-size: 15px; line-height: 1.6; color: var(--soft); }
  .crew { margin: 0; font-size: 14px; }
  .cast { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
  .cast a { display: flex; align-items: center; gap: 12px; color: var(--text); padding: 4px; border-radius: 8px; }
  .cast a:hover { background: var(--surface-2); }
  .photo {
    width: 44px; height: 44px; flex: 0 0 auto; border-radius: 50%; overflow: hidden; background: var(--surface-2);
    display: flex; align-items: center; justify-content: center; font-size: 13px; color: var(--muted);
  }
  .photo img { width: 100%; height: 100%; object-fit: cover; }
  .who { display: flex; flex-direction: column; }
  .n { font-weight: 600; font-size: 14px; }
  .r { font-size: 13px; color: var(--muted); }
  .info :global(.tech) { grid-template-columns: 1fr; }
</style>
