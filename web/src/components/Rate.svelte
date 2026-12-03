<script>
  import { api } from '../lib/api.js';
  import { session } from '../lib/profile.svelte.js';
  import { t } from '../lib/i18n.js';
  // The profile's rating of a movie, a series or an episode: ten stars.
  // A click rates; a click on the rating it has takes it back. compact is
  // a small "★ 8" button that opens the stars, for rows with little room.
  // The guest keeps no ratings, so sees none.
  let { id, value = 0, compact = false, size = 22, onchange = () => {} } = $props();
  let mine = $state(0);
  let hover = $state(0);
  let open = $state(false);
  let error = $state('');
  $effect(() => {
    mine = value || 0;
  });
  const shown = $derived(hover || mine);

  async function rate(n) {
    const before = mine;
    error = '';
    mine = n === before ? 0 : n;
    try {
      const path = '/api/ratings/' + encodeURIComponent(id);
      if (mine) await api.put(path, { rating: mine });
      else await api.del(path);
      open = false;
      onchange(mine);
    } catch (e) {
      mine = before;
      error = e.message;
    }
  }
  // Leaving the open stars (a click or a tab elsewhere) closes them. The
  // small button going away as they open is no leaving.
  let box = $state();
  function out(e) {
    if (e.relatedTarget && !box?.contains(e.relatedTarget)) open = false;
  }
  function away(e) {
    if (open && !box?.contains(e.target)) open = false;
  }
</script>

<svelte:window onpointerdown={away} />

{#if session.profile?.keep_history}
  <span class="rate" class:compact data-rate={id} data-mine={mine} onfocusout={out} bind:this={box}>
    {#if compact && !open}
      <button class="chip" class:set={mine} onclick={() => (open = true)} aria-label={mine ? t('rate.yours', { n: mine }) : t('rate.prompt')} title={mine ? t('rate.yours', { n: mine }) : t('rate.prompt')}>
        <svg width="15" height="15" viewBox="0 0 24 24" aria-hidden="true" class:on={mine}><path d="M12 2.8l2.8 5.9 6.4.8-4.7 4.4 1.2 6.4L12 17.2l-5.7 3.1 1.2-6.4-4.7-4.4 6.4-.8z"></path></svg>
        {#if mine}<b>{mine}</b>{:else}<span class="muted">{t('rate.short')}</span>{/if}
      </button>
    {:else}
      <span class="stars" role="group" aria-label={t('rate.label')} onmouseleave={() => (hover = 0)}>
        {#each [1, 2, 3, 4, 5, 6, 7, 8, 9, 10] as n (n)}
          <button class="star" onclick={() => rate(n)} onmouseenter={() => (hover = n)} onfocus={() => (hover = n)} onblur={() => (hover = 0)}
            aria-label={n === mine ? t('rate.clear', { n }) : t('rate.set', { n })} aria-pressed={n === mine} data-star={n}>
            <svg width={compact ? 16 : size} height={compact ? 16 : size} viewBox="0 0 24 24" aria-hidden="true" class:on={n <= shown} class:preview={hover && n <= hover}>
              <path d="M12 2.8l2.8 5.9 6.4.8-4.7 4.4 1.2 6.4L12 17.2l-5.7 3.1 1.2-6.4-4.7-4.4 6.4-.8z"></path>
            </svg>
          </button>
        {/each}
      </span>
      <span class="num" aria-live="polite">{shown ? t('rate.of-ten', { n: shown }) : compact ? '' : t('rate.prompt')}</span>
    {/if}
    {#if error}<span class="error" role="alert">{error}</span>{/if}
  </span>
{/if}

<style>
  .rate { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 4px 10px; }
  .stars { display: inline-flex; direction: ltr; }
  .star { background: none; border: 0; padding: 2px 1px; cursor: pointer; color: inherit; line-height: 0; border-radius: 4px; }
  .star:focus-visible { outline: 2px solid var(--accent); }
  svg { fill: none; stroke: var(--muted); stroke-width: 1.6; transition: transform var(--dur-fast, 0.1s); }
  svg.on { fill: #e8b93c; stroke: #c9971c; }
  svg.preview { fill: var(--accent); stroke: var(--accent); }
  .star:hover svg { transform: scale(1.18); }
  .num { font-size: 14px; font-weight: 700; min-width: 3.5em; font-variant-numeric: tabular-nums; }
  .chip {
    display: inline-flex; align-items: center; gap: 5px; min-height: 32px; padding: 4px 10px; border-radius: 999px;
    background: none; border: 1px solid var(--line, var(--border)); color: inherit; font: inherit; font-size: 13px; cursor: pointer;
  }
  .chip:hover { border-color: var(--accent); }
  .chip.set { border-color: transparent; background: var(--surface-2); }
  .compact .num { font-size: 13px; min-width: 2.8em; }
  .error { font-size: 13px; }
</style>
