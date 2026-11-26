<script>
  // The admin page: the drive's filesystems and folders, the library in
  // numbers, jobs and the setup. Read only; the CLI changes things.
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { bytes as size, codecName, containerName } from '../lib/tech.js';
  import { languageName } from '../lib/catalog.js';
  import { duration } from '../lib/queue.js';
  import { t, locale } from '../lib/i18n.js';

  let data = $state(null);
  let error = $state('');
  let busy = $state(false);
  let again;
  async function load(fresh = false) {
    busy = true;
    error = '';
    clearTimeout(again);
    try {
      data = await api.get(fresh ? '/api/admin?fresh=1' : '/api/admin');
      // The folders are measured in the background: ask again for them.
      if (data.sizes_pending) again = setTimeout(() => load(), 2000);
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }
  load();
  $effect(() => () => clearTimeout(again));

  // Values are isolated left to right, so "969 MB" stays so in Hebrew text.
  const [LRI, PDI] = [String.fromCodePoint(0x2066), String.fromCodePoint(0x2069)];
  const iso = (s) => (s ? LRI + s + PDI : s);
  const bytes = (b) => iso(size(b));
  const n = (x) => Number(x || 0).toLocaleString(locale());
  const pct = (part, whole) => (whole ? Math.round((part / whole) * 100) : 0);
  const when = (iso) => (iso ? new Date(iso).toLocaleString(locale(), { dateStyle: 'medium', timeStyle: 'short' }) : '');
  // sorted is a count map as [name, count], biggest first.
  const sorted = (m) => Object.entries(m || {}).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
  const hdrName = (h) => ({ sdr: 'SDR', hdr10: 'HDR10', hlg: 'HLG' })[h] || h;
  const langOr = (l) => (l === 'unknown' ? t('lang.unknown') : languageName(l));
  const folderTotal = $derived(data ? data.folders.reduce((s, f) => s + (f.part_of ? 0 : f.bytes), 0) : 0);
</script>

<div class="page admin">
  <div class="head">
    <h1>{t('admin.title')}</h1>
    <span class="muted">{t('admin.read-only')}</span>
    <div class="grow"></div>
    {#if data}<span class="muted small">{t('admin.as-of', { at: when(data.at) })}</span>{/if}
    <button class="btn" onclick={() => load(true)} disabled={busy}>{busy ? t('loading') : t('admin.refresh')}</button>
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if data}
    <section>
      <h2 class="section-title">{t('admin.storage')}</h2>
      <div class="cards">
        {#each data.filesystems as fs (fs.device)}
          {@const used = fs.total - fs.free}
          <div class="card fs">
            <div class="row"><strong dir="ltr">{fs.mount_point}</strong><span class="muted" dir="ltr">{fs.source} · {fs.type}</span></div>
            <div class="bar" role="img" aria-label={t('admin.used-of', { used: bytes(used), total: bytes(fs.total) })}>
              <span style:width="{pct(used, fs.total)}%" class:full={pct(used, fs.total) >= 90}></span>
            </div>
            <div class="row small">
              <span>{t('admin.used-of', { used: bytes(used), total: bytes(fs.total) })} ({pct(used, fs.total)}%)</span>
              <span class:warn={pct(used, fs.total) >= 90}>{t('admin.free', { free: bytes(fs.free) })}</span>
            </div>
            <p class="muted small">{t('admin.folders-on-it')}: <span dir="ltr">{fs.folders.join(', ')}</span></p>
          </div>
        {/each}
      </div>
      <table class="folders">
        <thead><tr><th>{t('admin.folder')}</th><th class="num">{t('admin.size')}</th><th class="num">{t('admin.files')}</th><th class="num">%</th></tr></thead>
        <tbody>
          {#each data.folders as f (f.name)}
            <tr class:part={f.part_of}>
              <td dir="ltr" class="name">{f.part_of ? f.part_of + '/' : ''}{f.name}{#if f.error}<span class="error small"> · {f.error}</span>{/if}</td>
              <td class="num">{bytes(f.bytes) || '0'}</td>
              <td class="num">{n(f.files)}</td>
              <td class="num">{f.part_of ? '' : pct(f.bytes, folderTotal)}</td>
            </tr>
          {/each}
        </tbody>
        <tfoot><tr><td>{t('admin.total')}</td><td class="num">{bytes(folderTotal)}</td><td></td><td></td></tr></tfoot>
      </table>
      {#if data.sizes_pending}
        <p class="muted small" aria-busy="true">{t('admin.measuring')}</p>
      {:else if data.sizes_at}
        <p class="muted small">{t('admin.sizes-as-of', { at: when(data.sizes_at) })}</p>
      {/if}
      <p class="muted small">{t('admin.root')}: <span dir="ltr">{data.root}</span></p>
    </section>

    <section>
      <h2 class="section-title">{t('admin.library')}</h2>
      {#if data.library}
        {@const lib = data.library}
        <div class="stats">
          <div class="stat"><b>{n(lib.movies)}</b><span>{t('nav.movies')}</span></div>
          <div class="stat"><b>{n(lib.series)}</b><span>{t('nav.series')}</span></div>
          <div class="stat"><b>{n(lib.episodes)}</b><span>{t('admin.episodes')}</span></div>
          <div class="stat"><b>{n(lib.people)}</b><span>{t('search.people')}</span></div>
          <div class="stat"><b>{n(lib.companies)}</b><span>{t('search.companies')}</span></div>
          <div class="stat"><b>{duration(lib.duration_ms)}</b><span>{t('admin.watch-time')}</span></div>
          <div class="stat"><b>{bytes(lib.video_bytes)}</b><span>{t('admin.video-size')}</span></div>
        </div>
        <div class="card">
          <div class="row"><strong>{t('admin.encoded', { n: n(lib.encoded), of: n(lib.videos) })}</strong>
            <a href={links.queue()}>{t('admin.waiting', { n: n(lib.waiting) })}</a></div>
          <div class="bar"><span style:width="{pct(lib.encoded, lib.videos)}%"></span></div>
        </div>
        <div class="breakdowns">
          {#each [
            [t('tech.label.codec'), sorted(lib.codecs).map(([k, v]) => [k === 'unknown' ? t('lang.unknown-short') : codecName(k), v])],
            [t('tech.label.resolution'), sorted(lib.resolutions).map(([k, v]) => [k === 'unknown' ? t('lang.unknown-short') : k, v])],
            [t('tech.label.dynamic-range'), sorted(lib.hdr).map(([k, v]) => [hdrName(k), v])],
            [t('tech.label.container'), sorted(lib.containers).map(([k, v]) => [k === 'unknown' ? t('lang.unknown-short') : containerName(k), v])],
            [t('admin.subtitles-in'), sorted(lib.subtitles).map(([k, v]) => [langOr(k), v])],
            [t('admin.audio-in'), sorted(lib.audio).map(([k, v]) => [langOr(k), v])],
          ] as [name, rows] (name)}
            {#if rows.length}
              <div class="card">
                <h3>{name}</h3>
                <ul>
                  {#each rows as [k, v] (k)}
                    <li><span>{k}</span><span class="muted">{n(v)}</span></li>
                  {/each}
                </ul>
              </div>
            {/if}
          {/each}
        </div>
        {#if lib.built_at}<p class="muted small">{t('admin.built-at', { at: when(lib.built_at) })}</p>{/if}
      {:else}
        <p class="error">{t('admin.no-catalog', { why: data.catalog_error })}</p>
      {/if}
    </section>

    <section>
      <h2 class="section-title">{t('admin.jobs')}</h2>
      <div class="stats">
        <div class="stat"><b>{n(data.jobs.waiting)}</b><span>{t('admin.jobs-waiting')}</span></div>
        <div class="stat"><b>{n(data.jobs.for_you)}</b><span>{t('admin.jobs-for-you')}</span></div>
        <div class="stat"><b class:warn={data.jobs.failed > 0}>{n(data.jobs.failed)}</b><span>{t('admin.jobs-failed')}</span></div>
        <div class="stat"><b>{n(data.jobs.running)}</b><span>{t('admin.jobs-running')}</span></div>
        <div class="stat"><b><a href={links.queue()}>{n(data.jobs.encode_queue)}</a></b><span>{t('queue.title')}</span></div>
        <div class="stat"><b><a href={links.queue('subtitles')}>{n(data.jobs.subtitle_queue || 0)}</a></b><span>{t('subsqueue.title')}</span></div>
      </div>
      {#if data.jobs.encoding_now}<p class="small">{t('admin.encoding-now', { id: data.jobs.encoding_now })}</p>{/if}
      {#if data.jobs.error || data.jobs.queue_error}<p class="error small">{data.jobs.error || data.jobs.queue_error}</p>{/if}
    </section>

    <section>
      <h2 class="section-title">{t('admin.setup')}</h2>
      <dl class="setup">
        <dt>{t('admin.version')}</dt><dd dir="ltr">{data.build.version} · {data.build.commit.slice(0, 7)}{data.build.modified ? ' (dirty)' : ''} · {data.build.go_version}</dd>
        <dt>{t('subs.title')}</dt><dd>{data.config.languages.subtitles.map(languageName).join(', ')}</dd>
        <dt>{t('admin.metadata-langs')}</dt><dd>{data.config.languages.metadata.map(languageName).join(', ')}</dd>
        <dt>{t('profiles.ui-lang')}</dt><dd>{data.config.languages.ui.map(languageName).join(', ')}</dd>
        <dt>{t('admin.encode')}</dt><dd dir="ltr">SVT-AV1 · CRF {data.config.encode.crf} · preset {data.config.encode.preset}</dd>
        <dt>{t('admin.providers')}</dt>
        <dd dir="ltr">{Object.entries(data.config.providers).map(([k, v]) => `${k}: ${v.join(', ')}`).join(' · ')}</dd>
        <dt>{t('admin.port')}</dt><dd dir="ltr">{data.config.port}</dd>
        <dt>{t('admin.trash-days')}</dt><dd>{t('admin.days', { n: data.config.gc.trash_days })}</dd>
      </dl>
    </section>
  {:else if !error}
    <p class="muted" aria-busy="true">{t('admin.gathering')}</p>
  {/if}
</div>

<style>
  .admin { display: flex; flex-direction: column; gap: 32px; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 8px 16px; }
  h1 { font-size: 28px; }
  h3 { font-size: 15px; margin-bottom: 8px; }
  .grow { flex: 1; }
  .small { font-size: 13px; }
  .cards, .breakdowns { display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 16px; margin-bottom: 16px; }
  .card { padding: 16px; border: 1px solid var(--border); border-radius: 12px; background: var(--surface); display: flex; flex-direction: column; gap: 10px; }
  .row { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 4px 12px; }
  .bar { height: 10px; border-radius: 5px; background: var(--surface-2); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--accent); }
  .bar span.full, .warn { color: var(--danger, #e5534b); }
  .bar span.full { background: var(--danger, #e5534b); }
  .stats { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 16px; }
  .stat { display: flex; flex-direction: column; gap: 2px; min-width: 120px; padding: 12px 16px; border: 1px solid var(--border); border-radius: 12px; }
  .stat b { font-family: var(--display); font-size: 24px; }
  .stat span { font-size: 13px; color: var(--muted); }
  table { width: 100%; max-width: 720px; border-collapse: collapse; font-size: 14px; margin-bottom: 8px; }
  th, td { padding: 8px 10px; border-bottom: 1px solid var(--line); text-align: start; }
  th { color: var(--muted); font-weight: 600; font-size: 13px; }
  .num { text-align: end; font-variant-numeric: tabular-nums; }
  td.name { text-align: start; }
  tfoot td { font-weight: 600; border-bottom: 0; }
  tr.part td { color: var(--muted); font-size: 13px; }
  tr.part td.name { padding-inline-start: 28px; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; font-size: 14px; }
  li { display: flex; justify-content: space-between; gap: 12px; }
  .setup { display: grid; grid-template-columns: max-content 1fr; gap: 8px 20px; margin: 0; font-size: 14px; }
  .setup dt { color: var(--muted); }
  .setup dd { margin: 0; overflow-wrap: anywhere; }
  @media (max-width: 720px) {
    .setup { grid-template-columns: 1fr; gap: 2px; }
    .setup dd { margin-bottom: 10px; }
  }
</style>
