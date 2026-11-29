<script>
  import { src } from '../lib/format.js';
  // Up to four posters in a 2 × 2 tile; a person's photo instead when
  // there is one.
  let { posters = [], photo = null, label = '' } = $props();
  const four = $derived(posters.slice(0, 4));
</script>

<div class="collage" class:photo={!!photo} aria-hidden="true">
  {#if photo}
    <img src={src(photo, 400)} alt="" loading="lazy" />
  {:else if four.length}
    {#each four as p, i (i)}
      <img src={src(p, 200)} alt="" loading="lazy" class:wide={four.length === 1} />
    {/each}
  {:else}
    <span>{label}</span>
  {/if}
</div>

<style>
  .collage {
    aspect-ratio: 4 / 3; width: 100%; border-radius: var(--radius); overflow: hidden; background: var(--surface);
    display: grid; grid-template-columns: 1fr 1fr; grid-auto-rows: 1fr; gap: 2px;
  }
  .collage.photo { grid-template-columns: 1fr; }
  img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .photo img { object-position: center 20%; }
  img.wide { grid-column: 1 / -1; grid-row: 1 / 3; }
  span {
    grid-column: 1 / -1; display: flex; align-items: center; justify-content: center; padding: 12px;
    font-family: var(--display); font-size: 18px; font-weight: 700; text-align: center;
  }
</style>
