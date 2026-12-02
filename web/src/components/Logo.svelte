<script>
  // openkino's mark: a frame of film with a play sign, in the theme's
  // accent. size is the mark's side in px.
  let { size = 32 } = $props();
</script>

<svg class="mark" width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
  <rect x="1" y="1" width="30" height="30" rx="9" fill="currentColor"></rect>
  <g fill="var(--on-accent)" opacity="0.5">
    <rect x="5.5" y="4.5" width="3" height="2.4" rx="1"></rect><rect x="11.5" y="4.5" width="3" height="2.4" rx="1"></rect>
    <rect x="17.5" y="4.5" width="3" height="2.4" rx="1"></rect><rect x="23.5" y="4.5" width="3" height="2.4" rx="1"></rect>
    <rect x="5.5" y="25.1" width="3" height="2.4" rx="1"></rect><rect x="11.5" y="25.1" width="3" height="2.4" rx="1"></rect>
    <rect x="17.5" y="25.1" width="3" height="2.4" rx="1"></rect><rect x="23.5" y="25.1" width="3" height="2.4" rx="1"></rect>
  </g>
  <path d="M13 11.2l8.4 4.8-8.4 4.8z" fill="var(--on-accent)" stroke="var(--on-accent)" stroke-width="2" stroke-linejoin="round"></path>
</svg>

<style>
  .mark { display: block; flex: 0 0 auto; filter: drop-shadow(0 4px 14px color-mix(in srgb, currentColor 35%, transparent)); }
</style>
