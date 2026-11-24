<script>
  // A titled row of cards that scrolls sideways.
  import Scroller from './Scroller.svelte';
  // href makes the heading a link; more is an optional link at the end
  // of it ("See all 12").
  let { label, reason = '', children, id, href = '', more = null } = $props();
</script>

<section class="row" aria-labelledby={id}>
  <div class="head">
    <h2 {id}>{#if href}<a {href}>{label}</a>{:else}{label}{/if}</h2>
    {#if reason}<span class="muted">{reason}</span>{/if}
    {#if more}<a class="more" href={more.href}>{more.label}</a>{/if}
  </div>
  <Scroller>
    {@render children()}
  </Scroller>
</section>

<style>
  .row { margin-top: 40px; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 12px; margin-bottom: 14px; }
  h2 { font-size: 22px; font-weight: 600; }
  .head span { font-size: 13px; }
  .more { margin-inline-start: auto; font-size: 14px; color: var(--muted); }
  .more:hover { color: var(--accent); }
  @media (max-width: 720px) {
    h2 { font-size: 17px; }
  }
</style>
