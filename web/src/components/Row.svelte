<script>
  // A titled row of cards that scrolls sideways.
  let { label, reason = '', children, id } = $props();
</script>

<section class="row" aria-labelledby={id}>
  <div class="head">
    <h2 {id}>{label}</h2>
    {#if reason}<span class="muted">{reason}</span>{/if}
  </div>
  <div class="items">
    {@render children()}
  </div>
</section>

<style>
  .row { margin-top: 40px; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 12px; margin-bottom: 14px; }
  h2 { font-size: 22px; font-weight: 600; }
  .head span { font-size: 13px; }
  .items {
    display: grid; grid-auto-flow: column; grid-auto-columns: 176px; gap: 20px;
    overflow-x: auto; padding: 6px 4px 12px; margin: 0 -4px; scroll-snap-type: x proximity;
  }
  .items > :global(*) { scroll-snap-align: start; }
  @media (max-width: 720px) {
    .items { grid-auto-columns: 120px; gap: 12px; }
    h2 { font-size: 17px; }
  }
</style>
