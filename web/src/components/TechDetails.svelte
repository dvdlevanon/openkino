<script>
  import { techGroups } from '../lib/tech.js';
  // A video's technical details (file, video, colour, audio, subtitles,
  // ids), each value with a line on what it means.
  let { video } = $props();
  const groups = $derived(techGroups(video));
</script>

<div class="tech">
  {#each groups as g (g.name)}
    <section>
      <h3>{g.name}</h3>
      <dl>
        {#each g.rows as [label, value, hint]}
          <dt>{label}</dt>
          <dd><span dir="auto">{value}</span>{#if hint}<small>{hint}</small>{/if}</dd>
        {/each}
      </dl>
    </section>
  {/each}
</div>

<style>
  .tech { display: grid; grid-template-columns: repeat(auto-fill, minmax(340px, 1fr)); gap: 22px 32px; }
  h3 { font-size: 13px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); margin-bottom: 8px; }
  dl { margin: 0; display: grid; grid-template-columns: max-content 1fr; gap: 6px 14px; font-size: 14px; }
  dt { color: var(--muted); }
  dd { margin: 0; color: var(--soft); overflow-wrap: anywhere; font-variant-numeric: tabular-nums; display: flex; flex-direction: column; gap: 2px; }
  small { font-size: 12px; line-height: 1.45; color: var(--muted); }
</style>
