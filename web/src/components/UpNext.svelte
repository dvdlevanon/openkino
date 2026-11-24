<script>
  import Poster from './Poster.svelte';
  import { links } from '../lib/paths.js';
  import { meta } from '../lib/format.js';
  import { t } from '../lib/i18n.js';
  import { upNextReason, kindName } from '../lib/words.js';
  let { items } = $props();
</script>

<aside class="upnext" aria-labelledby="upnext-h">
  <h2 id="upnext-h">{t('upnext.title')}</h2>
  {#each items as it (it.title.id + (it.video_id || ''))}
    <a class="item" href={it.video_id ? links.watch(it.video_id) : links.title(it.title.id)}>
      <div class="thumb"><Poster title={it.title} sizes="72px" /></div>
      <div class="text">
        <span class="t">{it.title.title}</span>
        <span class="muted">{meta(it.title.year, kindName(it.title.kind))}</span>
        <span class="why">{upNextReason(it)}</span>
      </div>
    </a>
  {:else}
    <p class="muted">{t('upnext.none')}</p>
  {/each}
</aside>

<style>
  .upnext { display: flex; flex-direction: column; gap: 8px; }
  h2 { font-size: 20px; margin-bottom: 4px; }
  .item { display: flex; gap: 14px; padding: 8px; border-radius: var(--radius); }
  .item:hover { background: var(--surface-2); }
  .thumb { flex: 0 0 72px; }
  .thumb :global(.poster) { padding: 6px; }
  .thumb :global(.poster span) { font-size: 11px; }
  .text { display: flex; flex-direction: column; justify-content: center; gap: 4px; min-width: 0; }
  .t { font-weight: 600; }
  .text .muted { font-size: 13px; }
  .why { font-size: 12px; color: var(--accent); }
</style>
