<script>
  // What a page shows when it has nothing: a drawing, what is so, and what
  // to do about it (children: a link or a button).
  let { icon = 'film', title, hint = '', children } = $props();
  const paths = {
    bookmark: 'M6 3h12v18l-6-4.5L6 21z',
    clock: 'M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18zM12 7.5V12l3 2',
    search: 'M10.5 4a6.5 6.5 0 1 0 0 13a6.5 6.5 0 0 0 0-13zM15.5 15.5L21 21',
    film: 'M4 4h16v16H4zM8 4v16M16 4v16M4 9h4M4 15h4M16 9h4M16 15h4',
  };
</script>

<div class="empty">
  <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true"><path d={paths[icon]}></path></svg>
  <p class="what">{title}</p>
  {#if hint}<p class="hint">{hint}</p>{/if}
  {#if children}<div class="do">{@render children()}</div>{/if}
</div>

<style>
  .empty {
    display: flex; flex-direction: column; align-items: center; gap: 6px; text-align: center;
    margin-top: 40px; padding: 56px 24px; color: var(--muted);
  }
  p { margin: 0; max-width: 52ch; line-height: 1.5; }
  svg { color: var(--accent); opacity: 0.8; }
  .what { margin-top: 10px; color: var(--text); font-size: 18px; font-weight: 600; }
  .do { margin-top: 16px; }
</style>
