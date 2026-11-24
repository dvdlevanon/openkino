<script>
  // A titled row of cards that scrolls sideways.
  import Scroller from './Scroller.svelte';
  let { label, reason = '', children, id } = $props();
</script>

<section class="row" aria-labelledby={id}>
  <div class="head">
    <h2 {id}>{label}</h2>
    {#if reason}<span class="muted">{reason}</span>{/if}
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
  @media (max-width: 720px) {
    h2 { font-size: 17px; }
  }
</style>
