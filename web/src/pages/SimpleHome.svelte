<script>
  import Empty from '../components/Empty.svelte';
  import RemoveButton from '../components/RemoveButton.svelte';
  import Row from '../components/Row.svelte';
  import TitleCard from '../components/TitleCard.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { left, meta, runtime, src } from '../lib/format.js';
  import { episodeName } from '../lib/words.js';
  import { t } from '../lib/i18n.js';
  // Simple mode's home: one big title, what was begun, what just arrived,
  // and the programme's rows. Nothing to choose or arrange.

  let home = $state(null);
  let error = $state('');
  api.get('/api/simple').then((h) => (home = h)).catch((e) => (error = e.message));
  const empty = $derived(home && !home.big && !home.continue.length && !home.arrived.length && !home.rows.length);

  async function remove(c) {
    home.continue = home.continue.filter((x) => x.video_id !== c.video_id);
    await api.del('/api/progress/' + encodeURIComponent(c.video_id)).catch(() => {});
  }
</script>

<div class="page">
  <h1 class="visually-hidden">{t('nav.home')}</h1>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if home}
    {#if home.big}
      <section class="big" style:background-image={`url(${src(home.big.backdrop, 1280)})`} data-big={home.big.id}>
        <div class="words">
          <h2 dir="auto">{home.big.title}</h2>
          <p class="facts">{meta(home.big.year, home.big.kind === 'movie' ? runtime(home.big.runtime_min) : '')}</p>
          {#if home.big.overview}<p class="about" dir="auto">{home.big.overview}</p>{/if}
          <div class="do">
            <a class="btn primary" href={links.play(home.big)}>
              <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>{t('play')}
            </a>
            <a class="btn" href={links.title(home.big.id)}>{t('simple.more')}</a>
          </div>
        </div>
      </section>
    {/if}

    {#if home.continue.length}
      <Row label={t('home.continue')} id="row-continue">
        {#each home.continue as c (c.video_id)}
          <div class="removable">
            <TitleCard title={c.title} href={links.page(c.title.id, c.video_id)} sub={episodeName(c.episode) || left(c.progress)} progress={c.progress} showProgress />
            <RemoveButton label={t('home.continue-remove', { title: c.title.title })} onclick={() => remove(c)} data-remove={c.video_id} />
          </div>
        {/each}
      </Row>
    {/if}

    {#if home.arrived.length}
      <Row label={t('simple.arrived')} reason={t('simple.arrived-line')} id="row-arrived">
        {#each home.arrived as x (x.id)}<TitleCard title={x} sub={meta(x.year)} showProgress />{/each}
      </Row>
    {/if}

    {#each home.rows as row (row.theme)}
      <Row label={row.name} reason={row.line} id="programme-{row.theme}">
        {#each row.items as x (x.id)}<TitleCard title={x} sub={meta(x.year)} showProgress />{/each}
      </Row>
    {/each}

    {#if empty}<Empty title={t('simple.empty')} hint={t('simple.empty-hint')} />{/if}
  {:else if !error}
    <p class="muted" aria-busy="true">{t('loading')}</p>
  {/if}
</div>

<style>
  .big {
    position: relative; display: flex; align-items: flex-end; min-height: clamp(340px, 46vh, 560px); border-radius: 20px;
    overflow: hidden; background: var(--panel) center 25% / cover no-repeat;
  }
  /* The words sit on the picture's dark foot, white in every theme. */
  .words {
    width: 100%; padding: 120px 40px 36px; color: #fff;
    background: linear-gradient(to top, rgba(0, 0, 0, 0.88), rgba(0, 0, 0, 0.55) 55%, transparent);
  }
  h2 { font-size: clamp(30px, 4.4vw, 52px); font-weight: 800; }
  .facts { margin: 8px 0 0; font-size: 15px; opacity: 0.85; }
  .about {
    margin: 12px 0 0; max-width: 64ch; font-size: 16px; line-height: 1.55;
    display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden;
  }
  .do { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 20px; }
  .do .btn:not(.primary) { color: #fff; background: rgba(255, 255, 255, 0.16); border-color: rgba(255, 255, 255, 0.3); }
  .do .btn:not(.primary):hover { background: rgba(255, 255, 255, 0.28); }
  .removable { position: relative; min-width: 0; }
  @media (max-width: 720px) {
    .words { padding: 90px 18px 20px; }
    .big { border-radius: 14px; }
  }
</style>
