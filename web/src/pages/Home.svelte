<script>
  import { session } from '../lib/profile.svelte.js';
</script>

<div class="page">
  <h1>Home</h1>
  <p class="muted">Watching as {session.profile.name}.</p>
</div>
