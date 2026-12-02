<script>
  // Journeys: a road across the top, a journey picked for tonight, the
  // profile's unfinished journeys, then each kind as a band with a running
  // film strip of its posters.
  import Row from '../components/Row.svelte';
  import Poster from '../components/Poster.svelte';
  import Collage from '../components/Collage.svelte';
  import Frame from '../components/Frame.svelte';
  import { api } from '../lib/api.js';
  import { links } from '../lib/paths.js';
  import { navigate } from '../lib/router.svelte.js';
  import { src } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  import { journeyLabel, journeyReason } from '../lib/words.js';

  let data = $state(null);
  let error = $state('');
  let starting = $state(false);
  api.get('/api/journeys').then((d) => (data = d)).catch((e) => (error = e.message));

  // Each kind's sign.
  const icons = {
    director: 'M4 10h16v10H4zM4 10l1.6-4.6 14-1.6.6 4.2M8.4 5l1.8 4.6M13.4 4.4l1.8 4.6',
    actor: 'M12 3l2.6 5.6 6.1.7-4.5 4.2 1.2 6L12 16.6l-5.4 2.9 1.2-6-4.5-4.2 6.1-.7z',
    era: 'M6 3h12M6 21h12M7 3c0 5 10 6 10 9s-10 4-10 9M17 3c0 5-10 6-10 9s10 4 10 9',
  };
  const route = 'M6 19a2 2 0 1 0 0-.1M8 19h7a3.5 3.5 0 0 0 0-7H9a3.5 3.5 0 0 1 0-7h9M18 2v6l3-1.5L18 5';

  // Start the pick: it becomes the profile's and its first title plays.
  async function startPick() {
    starting = true;
    try {
      const j = await api.post(`/api/journeys/${encodeURIComponent(data.pick.id)}/start`);
      if (j.next) navigate(links.play(j.next));
    } catch (e) {
      error = e.message;
    } finally {
      starting = false;
    }
  }
  const examples = (k) => k.examples.map((e) => journeyLabel(e));
</script>

<div class="page">
  <section class="hero">
    <svg class="road flip-rtl" viewBox="0 0 1200 150" preserveAspectRatio="none" aria-hidden="true">
      <path class="tarmac" d="M30 118 C 260 118, 300 36, 560 46 S 900 136, 1170 52"></path>
      <path class="lane" d="M30 118 C 260 118, 300 36, 560 46 S 900 136, 1170 52"></path>
      <circle class="pin" cx="30" cy="118" r="9"></circle>
      <g class="flag" transform="translate(1170 52)"><path d="M0 0v-40"></path><path d="M0-40h22l-6 8 6 8H0z"></path></g>
    </svg>
    <div class="words">
      <h1>{t('journeys.title')}</h1>
      <p class="hint">{t('journeys.hint')}</p>
    </div>
  </section>

  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if !data}
    {#if !error}<p class="muted" aria-busy="true">{t('loading')}</p>{/if}
  {:else}
    {#if data.pick}
      {@const p = data.pick}
      <section class="pick" data-pick={p.id} aria-labelledby="journeys-pick">
        {#if p.posters[0]}<img class="wash" src={src(p.posters[0], 400)} alt="" aria-hidden="true" />{/if}
        <a class="pic" href={links.journey(p.id)} tabindex="-1" aria-hidden="true">
          <Frame kind="journey"><Collage posters={p.posters} photo={p.photo} portrait /></Frame>
        </a>
        <div class="about">
          <span class="kicker" id="journeys-pick">{t('journeys.pick')}</span>
          <h2><a href={links.journey(p.id)}><bdi>{journeyLabel(p)}</bdi></a></h2>
          <p class="why">{journeyReason(p)}</p>
          {#if p.posters.length > 1}
            <div class="peek" aria-hidden="true">
              {#each p.posters.slice(0, 4) as img, i (i)}<img src={src(img, 200)} alt="" loading="lazy" />{/each}
            </div>
          {/if}
          <div class="acts">
            <button class="btn primary big" onclick={startPick} disabled={starting}>
              <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4l13 8-13 8z"></path></svg>
              {t('journeys.start')}
            </button>
            <a class="btn ghost" href={links.journey(p.id)}>{t('journeys.pick-see')}</a>
          </div>
        </div>
      </section>
    {/if}

    {#if data.continue.length}
      <Row label={t('journeys.continue')} id="journeys-continue">
        {#each data.continue as j (j.id)}
          <div class="go">
            <a class="next" href={links.play(j.next)} title={t('journeys.next', { title: j.next.title })}>
              <Poster title={j.next} />
              <span class="play" aria-hidden="true"><svg width="28" height="28" viewBox="0 0 24 24" fill="currentColor"><path d="M7 4l13 8-13 8z"></path></svg></span>
            </a>
            <a class="which" href={links.journey(j.id)}>
              <span class="name" dir="auto">{journeyLabel(j)}</span>
              <span class="sub">{t('journeys.progress', { seen: j.seen, count: j.count })} · <bdi>{j.next.title}</bdi></span>
            </a>
          </div>
        {/each}
      </Row>
    {/if}

    {#if !data.kinds.length}
      <p class="muted">{t('journeys.none')}</p>
    {:else}
      <div class="kinds">
        {#each data.kinds as k (k.kind)}
          <a class="kind" href={links.journeys(k.kind)} data-kind={k.kind}>
            <div class="label">
              <span class="icon" aria-hidden="true">
                <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d={icons[k.kind] ?? route}></path></svg>
              </span>
              <span class="name">{t('journeys.kind.' + k.kind)}</span>
              <span class="count">{t('journeys.kinds', { n: k.count })}</span>
              {#if k.examples.length}
                <span class="examples">{#each examples(k) as name, i (i)}{#if i}<span class="dot">·</span>{/if}<bdi>{name}</bdi>{/each}{#if k.count > k.examples.length}<span class="dot">·</span>{t('journeys.more', { n: k.count - k.examples.length })}{/if}</span>
              {/if}
              <span class="go-arrow" aria-hidden="true"><svg class="flip-rtl" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14M13 6l6 6-6 6"></path></svg></span>
            </div>
            <div class="strip" aria-hidden="true">
              {#if k.posters.length}
                <div class="reel">
                  {#each [0, 1] as copy (copy)}
                    {#each k.posters as img, i (i)}<span class="cell"><img src={src(img, 200)} alt="" loading="lazy" /></span>{/each}
                  {/each}
                </div>
              {:else}
                <span class="empty">{t('journeys.kind.' + k.kind)}</span>
              {/if}
            </div>
          </a>
        {/each}
      </div>
    {/if}
  {/if}
</div>

<style>
  /* The road: drawn from Start to Finish as the page opens. */
  .hero { position: relative; padding: 8px 0 12px; }
  .road { display: block; width: 100%; height: 110px; overflow: visible; }
  .tarmac { fill: none; stroke: color-mix(in srgb, var(--text) 10%, transparent); stroke-width: 22; stroke-linecap: round; }
  .lane {
    fill: none; stroke: var(--accent); stroke-width: 3; stroke-linecap: round; stroke-dasharray: 18 14;
    animation: drive 1.6s var(--ease) both, flow 3s linear 1.6s infinite;
  }
  @keyframes drive { from { stroke-dasharray: 0 2400; } to { stroke-dasharray: 18 14; } }
  @keyframes flow { to { stroke-dashoffset: -64; } }
  .pin { fill: var(--accent); stroke: var(--bg); stroke-width: 4; }
  .flag path { stroke: var(--accent); stroke-width: 3; fill: var(--accent); stroke-linejoin: round; }
  .flag { opacity: 0; animation: arrive 0.4s var(--ease) 1.4s forwards; }
  @keyframes arrive { to { opacity: 1; } }
  .words { margin-top: 4px; }
  h1 { font-size: 44px; font-weight: 800; letter-spacing: -0.03em; }
  .hint { margin: 8px 0 0; max-width: 60ch; line-height: 1.6; color: var(--muted); font-size: 17px; }

  /* Tonight's journey: a big card over a blurred poster. */
  .pick {
    position: relative; isolation: isolate; overflow: hidden; margin-top: 40px;
    display: grid; grid-template-columns: 200px 1fr; gap: 36px; align-items: center;
    padding: 32px; border-radius: 24px; border: 1px solid var(--border); background: var(--surface);
  }
  .wash {
    position: absolute; inset: -40px; z-index: -1; width: calc(100% + 80px); height: calc(100% + 80px);
    object-fit: cover; filter: blur(36px) saturate(1.3); opacity: 0.45;
  }
  .pick::after {
    content: ''; position: absolute; inset: 0; z-index: -1;
    background: linear-gradient(90deg, color-mix(in srgb, var(--bg) 55%, transparent), color-mix(in srgb, var(--bg) 85%, transparent));
  }
  .pic { display: block; transition: transform var(--dur) var(--ease); }
  .pic:hover { transform: rotate(-2deg) scale(1.03); }
  .about { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
  .kicker { font-size: 13px; font-weight: 700; letter-spacing: 0.12em; text-transform: uppercase; color: var(--accent); }
  .about h2 { font-size: 38px; font-weight: 800; letter-spacing: -0.02em; line-height: 1.1; }
  .why { margin: 0; color: var(--soft); font-size: 17px; }
  .peek { display: flex; margin: 8px 0 4px; }
  .peek img {
    width: 64px; aspect-ratio: 2 / 3; object-fit: cover; border-radius: 8px; border: 2px solid var(--surface);
    box-shadow: 0 6px 16px rgba(0, 0, 0, 0.45); margin-inline-end: -14px;
    transition: transform var(--dur) var(--ease), margin var(--dur) var(--ease);
  }
  .pick:hover .peek img { margin-inline-end: 6px; }
  .peek img:nth-child(odd) { transform: rotate(-4deg); }
  .peek img:nth-child(even) { transform: rotate(3deg); }
  .acts { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 8px; }
  .big { min-height: 54px; padding: 0 30px; font-size: 17px; border-radius: 14px; }

  /* The continue strip. */
  .go { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
  .next { position: relative; display: block; border-radius: var(--radius); }
  .next :global(.poster) { transition: transform var(--dur) var(--ease), box-shadow var(--dur) var(--ease); }
  .next:hover :global(.poster) { transform: translateY(-4px) scale(1.03); box-shadow: var(--shadow-card), 0 0 0 2px var(--accent); }
  .play {
    position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; border-radius: var(--radius);
    background: color-mix(in srgb, var(--bg) 35%, transparent); color: var(--text); opacity: 0; transition: opacity var(--dur) var(--ease);
  }
  .next:hover .play { opacity: 1; }
  .which { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .which .name { font-size: 15px; font-weight: 600; line-height: 1.3; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; overflow-wrap: break-word; text-wrap: balance; }
  .sub { font-size: 13px; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .which:hover .name { color: var(--accent); }

  /* Each kind: a band, its name on one side, a strip of film on the other
     that runs while the mouse is over it. */
  .kinds { margin-top: var(--section-gap); display: flex; flex-direction: column; gap: 28px; }
  .kind {
    position: relative; overflow: hidden; display: grid; grid-template-columns: minmax(240px, 1fr) 2fr; align-items: center;
    min-height: 240px; border-radius: 24px; border: 1px solid var(--border);
    background: radial-gradient(120% 160% at 0% 50%, var(--accent-soft), transparent 55%), var(--surface);
    transition: transform var(--dur) var(--ease), box-shadow var(--dur) var(--ease), border-color var(--dur) var(--ease);
  }
  :global([dir='rtl']) .kind { background: radial-gradient(120% 160% at 100% 50%, var(--accent-soft), transparent 55%), var(--surface); }
  .kind:hover { color: inherit; transform: translateY(-3px); border-color: color-mix(in srgb, var(--accent) 50%, var(--border)); box-shadow: var(--shadow-card); }
  .kind:active { transform: scale(0.99); }
  .label { position: relative; z-index: 1; display: flex; flex-direction: column; gap: 6px; padding: 32px 36px; min-width: 0; }
  .icon {
    display: inline-flex; align-items: center; justify-content: center; width: 52px; height: 52px; margin-bottom: 8px;
    border-radius: 16px; background: var(--accent-soft); color: var(--accent);
    transition: transform var(--dur) var(--ease);
  }
  .kind:hover .icon { transform: rotate(-8deg) scale(1.08); }
  .name { font-size: 32px; font-weight: 800; letter-spacing: -0.02em; transition: color var(--dur) var(--ease); }
  .kind:hover .name { color: var(--accent); }
  .count { font-size: 15px; font-weight: 600; color: var(--soft); }
  .examples { margin-top: 6px; display: flex; flex-wrap: wrap; align-items: baseline; row-gap: 2px; font-size: 14px; line-height: 1.5; color: var(--muted); }
  .examples .dot { margin: 0 8px; }
  .examples bdi { white-space: nowrap; }
  .go-arrow {
    display: inline-flex; align-items: center; justify-content: center; width: 44px; height: 44px; margin-top: 12px;
    border-radius: 50%; border: 1px solid var(--border); color: var(--muted);
    transition: background var(--dur) var(--ease), color var(--dur) var(--ease), transform var(--dur) var(--ease), border-color var(--dur) var(--ease);
  }
  .kind:hover .go-arrow { background: var(--accent); border-color: var(--accent); color: var(--on-accent); transform: translateX(4px); }
  :global([dir='rtl']) .kind:hover .go-arrow { transform: translateX(-4px); }

  /* The film: sprocket holes along both edges, tilted a little; the reel
     holds the posters twice so it can loop without a seam. */
  .strip {
    position: relative; align-self: stretch; display: flex; align-items: center; overflow: hidden;
    mask-image: linear-gradient(90deg, transparent, #000 12%, #000 88%, transparent);
  }
  .reel {
    --cell: 112px; direction: ltr; display: flex; gap: 0; width: max-content; padding: 16px 0; transform: rotate(-3deg);
    background:
      radial-gradient(circle at 50% 50%, var(--surface) 3.2px, transparent 3.8px) 0 4px / 16px 10px repeat-x,
      radial-gradient(circle at 50% 50%, var(--surface) 3.2px, transparent 3.8px) 0 calc(100% - 4px) / 16px 10px repeat-x,
      #08080a;
    box-shadow: 0 18px 40px rgba(0, 0, 0, 0.5);
    animation: run 40s linear infinite; animation-play-state: paused;
  }
  .kind:hover .reel { animation-play-state: running; }
  @keyframes run { to { transform: rotate(-3deg) translateX(-50%); } }
  .cell { display: block; width: var(--cell); padding: 0 5px; }
  .cell img { width: 100%; aspect-ratio: 2 / 3; object-fit: cover; border-radius: 3px; display: block; }
  .empty { padding: 32px; font-size: 20px; font-weight: 700; color: var(--muted); }

  @media (max-width: 900px) {
    .kind { grid-template-columns: 1fr; }
    .label { padding: 24px 24px 8px; }
    .strip { min-height: 200px; }
  }
  @media (max-width: 720px) {
    h1 { font-size: 32px; }
    .road { height: 80px; }
    .hint { font-size: 15px; }
    .pick { grid-template-columns: 110px 1fr; gap: 18px; padding: 18px; border-radius: 18px; margin-top: 28px; }
    .about h2 { font-size: 24px; }
    .why { font-size: 14px; }
    .peek { display: none; }
    .big { min-height: 48px; padding: 0 22px; }
    .kinds { gap: 18px; }
    .kind { min-height: 0; border-radius: 18px; }
    .name { font-size: 24px; }
    .icon { width: 44px; height: 44px; }
    .go-arrow { display: none; }
    .reel { --cell: 84px; }
    .strip { min-height: 160px; }
  }
</style>
