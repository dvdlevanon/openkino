<script>
  import Avatar from '../components/Avatar.svelte';
  import { api } from '../lib/api.js';
  import { session, choose } from '../lib/profile.svelte.js';
  import { router, navigate } from '../lib/router.svelte.js';

  const colors = ['#F2B33D', '#7FB7E8', '#9ED3A4', '#E89A7F', '#C7B8F0', '#E8D27F'];

  let profiles = $state(null);
  let error = $state('');
  let adding = $state(false);
  let name = $state('');
  let color = $state(colors[1]);

  async function load() {
    try {
      profiles = await api.get('/api/profiles');
    } catch (err) {
      error = err.message;
    }
  }
  load();

  function pick(p) {
    choose(p);
    navigate(router.path === '/profiles' ? '/' : router.path + router.search, { replace: true });
  }

  async function add(e) {
    e.preventDefault();
    error = '';
    try {
      const p = await api.post('/api/profiles', { name: name.trim(), color });
      profiles = [...profiles, p].sort((a, b) => a.name.localeCompare(b.name));
      adding = false;
      name = '';
    } catch (err) {
      error = err.message;
    }
  }
</script>

<div class="who">
  <h1>Who's watching?</h1>
  {#if profiles}
    <ul>
      {#each profiles as p (p.id)}
        <li>
          <button class="prof" class:current={session.profile?.id === p.id} onclick={() => pick(p)}>
            <Avatar profile={p} size={148} />
            <span class="name">{p.name}</span>
            <span class="note">{p.keep_history ? '' : 'History not saved'}</span>
          </button>
        </li>
      {/each}
      <li>
        <button class="prof" onclick={() => (adding = !adding)} aria-expanded={adding}>
          <span class="plus" aria-hidden="true">+</span>
          <span class="name">Add profile</span>
          <span class="note"></span>
        </button>
      </li>
    </ul>
  {/if}
  {#if adding}
    <form onsubmit={add}>
      <label>Name <input bind:value={name} maxlength="40" required autocomplete="off" /></label>
      <fieldset>
        <legend>Colour</legend>
        {#each colors as c}
          <label class="swatch" style:background={c}>
            <input type="radio" name="color" value={c} bind:group={color} aria-label={c} />
          </label>
        {/each}
      </fieldset>
      <button class="btn primary" disabled={!name.trim()}>Create</button>
    </form>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <p class="muted small">No passwords. Each profile keeps its own history, progress and subtitle style.</p>
</div>

<style>
  .who {
    min-height: 100vh; display: flex; flex-direction: column; align-items: center; justify-content: center;
    gap: 40px; padding: 48px 16px; text-align: center;
  }
  h1 { font-size: clamp(32px, 5vw, 48px); font-weight: 600; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; justify-content: center; gap: 32px; }
  .prof {
    display: flex; flex-direction: column; align-items: center; gap: 12px; width: 168px;
    background: none; border: 0; padding: 10px; border-radius: 16px;
  }
  .prof:hover :global(.av), .prof:hover .plus { outline: 4px solid var(--accent); outline-offset: 4px; }
  .current :global(.av) { outline: 2px solid var(--muted); outline-offset: 4px; }
  .plus {
    width: 148px; height: 148px; border-radius: 16%; border: 2px dashed var(--border);
    display: flex; align-items: center; justify-content: center; font-size: 56px; color: var(--muted);
  }
  .name { font-size: 20px; font-weight: 500; }
  .note { font-size: 13px; color: var(--muted); min-height: 16px; }
  form { display: flex; flex-wrap: wrap; align-items: end; justify-content: center; gap: 16px; }
  form > label { display: flex; flex-direction: column; gap: 6px; text-align: left; font-size: 13px; color: var(--muted); }
  form input:not([type='radio']) {
    min-height: 44px; padding: 0 12px; border-radius: 8px; border: 1px solid var(--border); background: var(--surface); font-size: 16px;
  }
  fieldset { border: 0; padding: 0; margin: 0; display: flex; gap: 8px; align-items: center; }
  legend { font-size: 13px; color: var(--muted); padding: 0 0 6px; }
  .swatch { width: 44px; height: 44px; border-radius: 8px; display: inline-block; position: relative; cursor: pointer; }
  .swatch input { position: absolute; inset: 0; opacity: 0; margin: 0; cursor: pointer; }
  .swatch:has(input:checked) { outline: 3px solid var(--text); outline-offset: 2px; }
  .small { font-size: 14px; margin: 0; }
</style>
