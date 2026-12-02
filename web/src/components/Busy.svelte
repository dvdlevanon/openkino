<script>
  // A thin bar along the top while the app waits for the server, so a
  // click that takes a moment shows it was heard. Quick answers (under
  // 150ms) show nothing.
  import { onMount } from 'svelte';
  let shown = $state(false);
  let timer;
  onMount(() => {
    const on = (e) => {
      clearTimeout(timer);
      if (e.detail > 0) timer = setTimeout(() => (shown = true), 150);
      else shown = false;
    };
    window.addEventListener('openkino:busy', on);
    return () => {
      clearTimeout(timer);
      window.removeEventListener('openkino:busy', on);
    };
  });
</script>

{#if shown}<div class="busy" role="progressbar" aria-label="Loading"></div>{/if}

<style>
  .busy {
    position: fixed; top: 0; inset-inline: 0; z-index: 100; height: 3px; overflow: hidden;
    background: color-mix(in srgb, var(--accent) 20%, transparent);
  }
  .busy::after {
    content: ''; position: absolute; top: 0; bottom: 0; width: 35%; border-radius: 3px;
    background: var(--accent); box-shadow: 0 0 12px var(--accent);
    animation: slide 1s var(--ease) infinite;
  }
  @keyframes slide { from { left: -35%; } to { left: 100%; } }
</style>
