<script>
  import { t } from '../lib/i18n.js';
  // A shelf's stars: three, the earned ones filled; gold when the shelf
  // is complete and every title encoded and subtitled.
  let { stars = 0, gold = false, size = 18 } = $props();
  const label = $derived(gold ? t('shelves.stars', { n: stars }) + ' · ' + t('shelves.gold') : t('shelves.stars', { n: stars }));
</script>

<span class="stars" class:gold role="img" aria-label={label} title={label} data-stars={stars} data-gold={gold || undefined}>
  {#each [1, 2, 3] as i (i)}
    <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true" class:on={i <= stars}>
      <path d="M12 2.8l2.8 5.9 6.4.8-4.7 4.4 1.2 6.4L12 17.2l-5.7 3.1 1.2-6.4-4.7-4.4 6.4-.8z"></path>
    </svg>
  {/each}
</span>

<style>
  .stars { display: inline-flex; gap: 2px; vertical-align: middle; }
  svg { fill: none; stroke: var(--muted); stroke-width: 1.6; }
  svg.on { fill: var(--accent); stroke: var(--accent); }
  .gold svg.on { fill: #e8b93c; stroke: #c9971c; filter: drop-shadow(0 0 3px rgba(232, 185, 60, 0.6)); }
</style>
