<script>
  // Browse's picker of people or companies: a grid of photos (or logos),
  // by name, a box that narrows it as you type, and a bar of letters that
  // jumps inside the grid. A click picks (or unpicks) one.
  import { src, initials } from '../lib/format.js';
  import { groupByLetter, barLetters } from '../lib/people.js';
  import { fold } from '../lib/browse.js';
  import { t } from '../lib/i18n.js';
  import { typing } from '../lib/osk.svelte.js';

  // items: [{ id, name, image, titles }] in name order (null: loading);
  // logos: company logos rather than photos.
  let { items, logos = false, picked, onpick, placeholder } = $props();

  let typed = $state('');
  const shown = $derived(items && typed.trim() ? items.filter((x) => fold(x.name).includes(fold(typed.trim()))) : items || []);
  const groups = $derived(groupByLetter(shown));
  const bar = $derived(barLetters(groups));
  let box = $state();

  function jump(letter) {
    const h = box?.querySelector(`[data-letter="${CSS.escape(letter)}"]`);
    if (h) box.scrollTo({ top: h.offsetTop - 4, behavior: 'smooth' });
  }
</script>

<div class="picker">
  <div class="tools">
    <input type="search" use:typing bind:value={typed} {placeholder} aria-label={placeholder} />
    {#if items}<span class="muted">{t('browse.picker-count', { n: shown.length })}</span>{/if}
  </div>
  {#if !items}
    <p class="muted" aria-busy="true">{t('loading')}</p>
  {:else}
    <div class="letters" role="navigation" aria-label={t('people.letters')}>
      {#each bar as b (b.letter)}
        <button disabled={!b.on} onclick={() => jump(b.letter)} aria-label={t('people.jump', { letter: b.letter })}>{b.letter}</button>
      {/each}
    </div>
    <div class="box" bind:this={box}>
      {#each groups as g (g.letter)}
        <h3 data-letter={g.letter}>{g.letter}</h3>
        <div class="grid" class:logos>
          {#each g.people as x (x.id)}
            <button class="item" aria-pressed={picked(x.id)} data-pick={x.id} onclick={() => onpick(x)} title={x.name}>
              <span class="pic">
                {#if x.image}<img src={src(x.image, 200)} alt="" loading="lazy" />
                {:else if logos}<span class="word"><bdi>{x.name}</bdi></span>
                {:else}<span class="ini">{initials(x.name)}</span>{/if}
                {#if picked(x.id)}<span class="tick" aria-hidden="true">✓</span>{/if}
              </span>
              <span class="n"><bdi>{x.name}</bdi></span>
              <span class="c">{t('people.titles', { n: x.titles })}</span>
            </button>
          {/each}
        </div>
      {:else}
        <p class="muted">{t('browse.no-match')}</p>
      {/each}
    </div>
  {/if}
</div>

<style>
  .picker { display: flex; flex-direction: column; gap: 8px; width: 100%; }
  .tools { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; font-size: 13px; }
  .tools input {
    min-height: 44px; width: 320px; max-width: 100%; padding: 0 12px; border-radius: 8px;
    border: 1px solid var(--border); background: var(--surface); color: var(--text);
  }
  .letters { display: flex; flex-wrap: wrap; gap: 2px; }
  .letters button {
    min-width: 30px; min-height: 34px; padding: 0 5px; border: 0; border-radius: 6px;
    background: transparent; font-weight: 600; color: var(--text);
  }
  .letters button:hover:not(:disabled) { background: var(--surface-2); color: var(--accent); }
  .letters button:disabled { color: var(--border); cursor: default; }
  .box {
    position: relative; max-height: min(380px, calc(50vh / var(--zoom, 1))); overflow-y: auto; padding: 4px 4px 12px;
    border: 1px solid var(--line); border-radius: 12px; background: color-mix(in srgb, var(--bg) 60%, transparent);
  }
  h3 { margin: 10px 4px 8px; font-size: 16px; color: var(--accent); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(104px, 1fr)); gap: 10px; }
  .grid.logos { grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); }
  .item {
    display: flex; flex-direction: column; gap: 4px; min-width: 0; padding: 6px; border-radius: 10px;
    border: 2px solid transparent; background: transparent; color: var(--text); text-align: start;
  }
  .item:hover { background: var(--surface-2); }
  .item[aria-pressed='true'] { border-color: var(--accent); }
  .pic {
    position: relative; aspect-ratio: 4 / 5; border-radius: 8px; overflow: hidden; background: var(--surface-2);
    display: flex; align-items: center; justify-content: center;
  }
  .pic img { width: 100%; height: 100%; object-fit: cover; }
  /* Logos are mostly dark on clear: a light tile, like a banner. */
  .logos .pic { aspect-ratio: 16 / 9; background: #ececef; padding: 10px; }
  .logos .pic img { object-fit: contain; }
  .ini { font-size: 28px; font-weight: 700; color: var(--muted); }
  .word { font-size: 14px; font-weight: 700; color: #2a2d36; text-align: center; line-height: 1.2; overflow: hidden; }
  .tick {
    position: absolute; top: 6px; inset-inline-end: 6px; width: 24px; height: 24px; border-radius: 50%;
    display: flex; align-items: center; justify-content: center; background: var(--accent); color: var(--on-accent); font-weight: 700; font-size: 14px;
  }
  .n { font-size: 13px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .c { font-size: 12px; color: var(--muted); }
  @media (max-width: 720px) {
    .grid { grid-template-columns: repeat(auto-fill, minmax(88px, 1fr)); gap: 6px; }
    .grid.logos { grid-template-columns: repeat(auto-fill, minmax(120px, 1fr)); }
  }
</style>
