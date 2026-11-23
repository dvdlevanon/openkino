<script>
  import { fontSize, shadow } from '../lib/substyle.js';
  // The subtitle lines showing now, drawn by openkino over the video.
  let { cues, style, rtl = false, lang = '', raised = false } = $props();
</script>

<div class="overlay" class:raised aria-live="off">
  {#each cues as cue (cue)}
    <p class="cue" dir={rtl ? 'rtl' : 'auto'} {lang} style:font-size={fontSize(style)} style:color={style.color}
      style:text-shadow={shadow(style.outline)} style:font-family={style.font}>
      {#each cue.lines as runs, i}
        {#if i > 0}<br />{/if}
        {#each runs as r}<span class:i={r.i} class:b={r.b} class:u={r.u}>{r.text}</span>{/each}
      {/each}
    </p>
  {/each}
</div>

<style>
  .overlay {
    position: absolute; left: 0; right: 0; bottom: 7%; padding: 0 6%;
    display: flex; flex-direction: column; align-items: center; gap: 0.2em;
    pointer-events: none; transition: bottom 0.2s;
  }
  .overlay.raised { bottom: max(7%, 150px); }
  .cue { margin: 0; text-align: center; font-weight: 600; line-height: 1.25; white-space: pre-wrap; unicode-bidi: plaintext; }
  .i { font-style: italic; }
  .b { font-weight: 800; }
  .u { text-decoration: underline; }
</style>
