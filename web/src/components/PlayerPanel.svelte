<script>
  import { languageName, sourceName } from '../lib/catalog.js';
  import { audioLabel } from '../lib/media.js';
  import { languages, candidates, isConfirmed } from '../lib/subs.js';
  import { offset, subtitleTime, HOLD, SLIDE } from '../lib/syncmap.js';
  import { clockTenths } from '../lib/format.js';
  import { fonts, colors } from '../lib/substyle.js';

  // The player's side panel: subtitles (choose, sync, export, find more),
  // audio, and this profile's subtitle style. The player owns the state.
  let {
    video, language, sub, anchors, nowMs, style, audio, syncState, findState, exportState,
    onlanguage, onversion, onnudge, onanchors, onexport, onfind, onstyle, onaudio, onclose,
  } = $props();

  const here = $derived(language === 'off' || !sub ? 0 : offset(anchors, subtitleTime(anchors, nowMs)));
  const label = (ms) => (ms > 0 ? '+' : ms < 0 ? '−' : '±') + (Math.abs(ms) / 1000).toFixed(1) + 's';
  const pct = (x) => Math.round(x * 100) + '%';

  function toggleMode(i) {
    onanchors(anchors.map((a, j) => (j === i ? { ...a, mode: a.mode === SLIDE ? HOLD : SLIDE } : a)));
  }
  function remove(i) {
    onanchors(anchors.filter((_, j) => j !== i));
  }
</script>

<aside class="panel" aria-label="Audio and subtitles">
  <div class="top">
    <h2>Subtitles</h2>
    <button class="icon" onclick={onclose} aria-label="Close panel">
      <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"></path></svg>
    </button>
  </div>

  <div class="options" role="radiogroup" aria-label="Subtitle">
    {#each languages(video) as l}
      {#each candidates(video, l) as s, i (s.file)}
        <button class="opt" role="radio" aria-checked={language === l && sub?.file === s.file} onclick={() => (language === l ? onversion(s) : onlanguage(l, s))}>
          <span class="dot"></span>
          <span class="txt">
            <span class="n">{languageName(l)}{i > 0 ? ` (alternative ${i})` : ''}</span>
            <span class="d">{sourceName(s.source)} · {pct(s.score)} match{isConfirmed(video, s.file) ? ' · chosen' : ''}{s.sync?.length ? ' · synced' : ''}</span>
          </span>
        </button>
      {/each}
    {/each}
    <button class="opt" role="radio" aria-checked={language === 'off'} onclick={() => onlanguage('off')}>
      <span class="dot"></span><span class="txt"><span class="n">Off</span></span>
    </button>
  </div>

  {#if language !== 'off'}
    <div class="find">
      <button class="btn" onclick={() => onfind(language)} disabled={findState.busy}>
        {findState.busy ? 'Searching…' : `Search ${languageName(language)} subtitles again`}
      </button>
      <p class="hint">Finds new ones, and removes downloaded ones that turn out to be for another film.</p>
      {#if findState.message}<p class="msg" role="status">{findState.message}</p>{/if}
    </div>
  {/if}

  {#if sub}
    <section class="box sync" aria-labelledby="sync-h">
      <div class="row">
        <h3 id="sync-h">Sync</h3>
        <span class="offset" aria-label="Offset here">{label(here)}</span>
      </div>
      <div class="nudges">
        <button onclick={() => onnudge(-1000)} aria-label="Subtitles 1 second earlier">−1s</button>
        <button onclick={() => onnudge(-100)} aria-label="Subtitles 0.1 seconds earlier">−0.1s</button>
        <button onclick={() => onnudge(100)} aria-label="Subtitles 0.1 seconds later">+0.1s</button>
        <button onclick={() => onnudge(1000)} aria-label="Subtitles 1 second later">+1s</button>
      </div>
      <p class="hint">Pause where they're off. Too early? Press +. Each fix adds an anchor here; between anchors the offset holds (a different cut) or slides (drift).</p>
      {#if anchors.length}
        <ol class="anchors" aria-label="Sync anchors">
          {#each anchors as a, i (a.at_ms)}
            <li>
              <span class="at">{clockTenths(a.at_ms)}</span>
              <span class="off">{label(a.offset_ms)}</span>
              {#if i < anchors.length - 1}
                <button class="mode" onclick={() => toggleMode(i)} aria-label="Between this anchor and the next: {a.mode === SLIDE ? 'slides' : 'holds'}">
                  {a.mode === SLIDE ? 'slides' : 'holds'}
                </button>
              {:else}
                <span class="mode muted">then holds</span>
              {/if}
              <button class="x" onclick={() => remove(i)} aria-label="Remove anchor at {clockTenths(a.at_ms)}">✕</button>
            </li>
          {/each}
        </ol>
        <div class="row actions">
          <button class="btn" onclick={() => onanchors([])}>Reset</button>
          <button class="btn primary" onclick={onexport} disabled={exportState.busy}>{exportState.busy ? 'Saving…' : 'Save into the file'}</button>
        </div>
        <p class="hint" role="status">{syncState === 'saved' ? 'Saved for everyone.' : syncState.startsWith('not saved') ? syncState : 'Saving…'}
          "Save into the file" rewrites the subtitle file with these times and clears the anchors.</p>
      {/if}
      {#if exportState.message}<p class="msg" role="status">{exportState.message}</p>{/if}
    </section>

    <section class="box style" aria-labelledby="style-h">
      <h3 id="style-h">Your subtitle style</h3>
      <label>Size <span class="muted">{style.size_percent}%</span>
        <input type="range" min="50" max="300" step="10" value={style.size_percent} name="size"
          oninput={(e) => onstyle({ size_percent: Number(e.currentTarget.value) })} />
      </label>
      <label>Outline <span class="muted">{style.outline}px</span>
        <input type="range" min="0" max="10" step="1" value={style.outline} name="outline"
          oninput={(e) => onstyle({ outline: Number(e.currentTarget.value) })} />
      </label>
      <div class="colors" role="radiogroup" aria-label="Colour">
        {#each colors as c}
          <button class="swatch" role="radio" aria-checked={style.color.toLowerCase() === c} aria-label="Colour {c}" style:background={c}
            onclick={() => onstyle({ color: c })}></button>
        {/each}
      </div>
      <label>Font
        <select class="select" value={style.font} onchange={(e) => onstyle({ font: e.currentTarget.value })} name="font">
          {#each fonts as f}<option value={f.value}>{f.label}</option>{/each}
          {#if !fonts.some((f) => f.value === style.font)}<option value={style.font}>{style.font}</option>{/if}
        </select>
      </label>
    </section>
  {/if}

  <h2>Audio</h2>
  <div class="options" role="radiogroup" aria-label="Audio">
    {#each video.audio as a (a.index)}
      <button class="opt" role="radio" aria-checked={audio === a.index} onclick={() => onaudio(a.index)}>
        <span class="dot"></span><span class="txt"><span class="n">{audioLabel(a)}</span></span>
      </button>
    {/each}
  </div>
</aside>

<style>
  .panel {
    width: 400px; max-width: 100%; height: 100%; overflow-y: auto; background: var(--surface); border-left: 1px solid var(--border);
    padding: 24px; display: flex; flex-direction: column; gap: 18px;
  }
  .top, .row { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  h2 { font-size: 20px; }
  h3 { font-size: 16px; }
  .icon { width: 44px; height: 44px; border: 0; border-radius: 8px; background: transparent; display: flex; align-items: center; justify-content: center; }
  .icon:hover { background: var(--surface-2); }
  .options { display: flex; flex-direction: column; gap: 4px; }
  .opt {
    display: flex; align-items: center; gap: 12px; min-height: 52px; padding: 8px 12px; text-align: left;
    border: 1px solid var(--border); border-radius: var(--radius); background: transparent;
  }
  .opt:hover { background: var(--surface-2); }
  .opt[aria-checked='true'] { border-color: var(--accent); }
  .dot { width: 18px; height: 18px; flex: 0 0 auto; border-radius: 50%; border: 2px solid var(--border); }
  .opt[aria-checked='true'] .dot { border-color: var(--accent); background: var(--accent); }
  .txt { display: flex; flex-direction: column; gap: 2px; }
  .n { font-weight: 600; font-size: 15px; }
  .d { font-size: 12px; color: var(--muted); }
  .find { display: flex; flex-direction: column; gap: 8px; }
  .msg { margin: 0; font-size: 13px; color: var(--soft); }
  .box { display: flex; flex-direction: column; gap: 12px; padding: 16px; border-radius: 12px; background: var(--bg); border: 1px solid var(--border); }
  .offset { font-family: var(--display); font-size: 22px; color: var(--accent); }
  .nudges { display: grid; grid-template-columns: repeat(4, 1fr); gap: 8px; }
  .nudges button { min-height: 44px; border-radius: 8px; border: 1px solid var(--border); background: var(--surface); font-weight: 600; }
  .nudges button:hover { background: var(--surface-2); }
  .hint { margin: 0; font-size: 12px; color: var(--muted); line-height: 1.5; }
  .anchors { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  .anchors li { display: grid; grid-template-columns: 1fr auto auto 44px; align-items: center; gap: 8px; font-size: 14px; }
  .at { font-variant-numeric: tabular-nums; }
  .off { color: var(--accent); font-variant-numeric: tabular-nums; }
  .mode { min-height: 36px; padding: 0 10px; border-radius: 6px; border: 1px solid var(--border); background: var(--surface); font-size: 13px; }
  span.mode { border: 0; background: none; display: flex; align-items: center; }
  .x { width: 44px; height: 36px; border: 0; border-radius: 6px; background: transparent; color: var(--muted); }
  .x:hover { background: var(--surface-2); color: var(--text); }
  .actions { justify-content: flex-end; }
  .style label { display: flex; flex-direction: column; gap: 6px; font-size: 14px; font-weight: 600; }
  .style input[type='range'] { accent-color: var(--accent); min-height: 32px; }
  .colors { display: flex; gap: 8px; }
  .swatch { width: 44px; height: 44px; border-radius: 8px; border: 2px solid var(--border); }
  .swatch[aria-checked='true'] { outline: 3px solid var(--accent); outline-offset: 2px; }
  .style select { color: var(--text); }
</style>
