<script>
  // A titled row of cards that scrolls sideways.
  import Scroller from './Scroller.svelte';
  // href makes the heading a link; more is an optional link at the end
  // of it ("See all 12").
  let { label, reason = '', children, id, href = '', more = null } = $props();
</script>

<section class="row" aria-labelledby={id}>
  <div class="head">
    <h2 {id}>{#if href}<a {href}>{label}</a>{:else}{label}{/if}</h2>
    {#if reason}<span class="muted">{reason}</span>{/if}
    {#if more}<a class="more" href={more.href}>{more.label}</a>{/if}
  </div>
  <Scroller>
    {@render children()}
  </Scroller>
</section>

<style>
  .row { margin-top: var(--section-gap); }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 14px; margin-bottom: 18px; }
  h2 { font-size: 24px; font-weight: 700; }
  h2 a { display: inline-flex; align-items: center; gap: 6px; }
  h2 a::after { content: '›'; color: var(--muted); font-weight: 400; transition: transform var(--dur) var(--ease), color var(--dur) var(--ease); }
  :global([dir='rtl']) h2 a::after { content: '‹'; }
  h2 a:hover::after { color: var(--accent); transform: translateX(3px); }
  :global([dir='rtl']) h2 a:hover::after { transform: translateX(-3px); }
  .head span { font-size: 14px; }
  .more {
    margin-inline-start: auto; display: inline-flex; align-items: center; min-height: 36px; padding: 0 14px; border-radius: 999px;
    font-size: 14px; font-weight: 600; color: var(--muted); transition: color var(--dur) var(--ease), background var(--dur) var(--ease);
  }
  .more:hover { color: var(--accent); background: var(--accent-soft); }
  @media (max-width: 720px) {
    h2 { font-size: 18px; }
    .head { margin-bottom: 12px; }
  }
</style>
