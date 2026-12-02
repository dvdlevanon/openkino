<script>
  // A responsive grid of cards.
  let { children, min = 160 } = $props();
</script>

<div class="grid" style:--min="{min}px">{@render children()}</div>

<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(var(--min), 1fr)); gap: 36px 24px; }
  @media (max-width: 720px) {
    .grid { grid-template-columns: repeat(auto-fill, minmax(104px, 1fr)); gap: 20px 12px; }
  }
</style>
