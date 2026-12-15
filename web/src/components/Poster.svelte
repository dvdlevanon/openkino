<script>
  import { srcset, src, tint } from '../lib/format.js';
  // A title's poster, or its name on a steady colour when it has none.
  let { title, sizes = '176px', eager = false } = $props();
  let failed = $state(false);
  let loaded = $state(false);
</script>

<div class="poster" style:background={tint(title.id)}>
  {#if title.poster && !failed}
    <img src={src(title.poster, 400)} srcset={srcset(title.poster)} {sizes} alt="" loading={eager ? 'eager' : 'lazy'}
      class:loaded onload={() => (loaded = true)} onerror={() => (failed = true)} />
  {:else}
    <span>{title.title}</span>
  {/if}
</div>

<style>
  .poster {
    position: relative; aspect-ratio: 2 / 3; width: 100%; border-radius: var(--radius); overflow: hidden;
    display: flex; align-items: flex-end; padding: 12px;
  }
  img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; opacity: 0; transition: opacity var(--dur) var(--ease); }
  img.loaded { opacity: 1; }
  span { font-family: var(--display); font-size: 18px; font-weight: 700; line-height: 1.1; }
</style>
