<script>
  // A card's ✕ that takes it off a list (Continue watching, Watch later):
  // over the poster's end corner, on hover (always on touch screens). Its
  // parent is position: relative and has the class "removable".
  let { label, onclick, ...rest } = $props();
</script>

<button class="remove" {onclick} aria-label={label} title={label} {...rest}>
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"></path></svg>
</button>

<style>
  .remove {
    position: absolute; top: 8px; inset-inline-end: 8px; z-index: 1; width: 44px; height: 44px; padding: 0;
    display: inline-flex; align-items: center; justify-content: center; border-radius: 50%;
    border: 1px solid rgba(255, 255, 255, 0.18); background: rgba(10, 10, 14, 0.72); color: #fff;
    backdrop-filter: blur(6px); opacity: 0; transform: scale(0.85);
    transition: opacity var(--dur) var(--ease), transform var(--dur) var(--ease), background var(--dur-fast);
  }
  :global(.removable:hover) .remove, .remove:focus-visible { opacity: 1; transform: scale(1); }
  .remove:hover { background: var(--bad); border-color: var(--bad); color: #111; }
  .remove:active { transform: scale(0.9); }
  @media (hover: none) and (pointer: coarse) {
    .remove { opacity: 1; transform: none; }
  }
</style>
