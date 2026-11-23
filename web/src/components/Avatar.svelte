<script>
  import { initial } from '../lib/profile.svelte.js';
  let { profile, size = 40 } = $props();
</script>

<span class="av" style:width="{size}px" style:height="{size}px" style:font-size="{size * 0.4}px" style:background={profile.color}
  aria-hidden="true">{initial(profile.name)}</span>

<style>
  .av {
    display: inline-flex; align-items: center; justify-content: center; flex: 0 0 auto;
    border-radius: 16%; color: var(--on-accent); font-weight: 700; font-family: var(--display);
  }
</style>
