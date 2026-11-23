<script>
  import { initial } from '../lib/profile.svelte.js';
  // A profile's picture: its icon (an emoji) or its initial, on its colour.
  let { profile, size = 40 } = $props();
</script>

<span class="av" class:icon={!!profile.icon} style:width="{size}px" style:height="{size}px"
  style:font-size="{size * (profile.icon ? 0.6 : 0.4)}px" style:background={profile.color} aria-hidden="true"
  >{profile.icon || initial(profile.name)}</span>

<style>
  .av {
    display: inline-flex; align-items: center; justify-content: center; flex: 0 0 auto;
    border-radius: 16%; color: var(--on-accent); font-weight: 700; font-family: var(--display); line-height: 1;
  }
  .icon { font-family: 'Noto Color Emoji', 'Apple Color Emoji', 'Segoe UI Emoji', sans-serif; font-weight: 400; }
</style>
