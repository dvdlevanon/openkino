<script>
  // The missing films' names, a name per line: copied in each metadata
  // language (one button each), or downloaded in English as a .txt file.
  // A shelf's (shelf: its id) or, without one, the whole shopping list's.
  import { api } from '../lib/api.js';
  import { t } from '../lib/i18n.js';
  import { copyText, saveText } from '../lib/format.js';
  import { languageName } from '../lib/catalog.js';
  import { langs, loadLangs } from '../lib/langs.svelte.js';

  let { shelf = '', file = 'missing-movies.txt', onerror = () => {} } = $props();
  let copied = $state('');

  loadLangs();
  const path = (lang) => '/api/shelves/missing.txt?lang=' + encodeURIComponent(lang) + (shelf ? '&shelf=' + encodeURIComponent(shelf) : '');

  async function copy(lang) {
    try {
      copied = (await copyText(await api.text(path(lang)))) ? lang : '';
    } catch (e) {
      onerror(e.message);
    }
  }
  async function save() {
    try {
      saveText(file, await api.text(path('en')));
    } catch (e) {
      onerror(e.message);
    }
  }
</script>

<span class="names">
  {#each langs.metadata as l (l)}
    <button class="btn ghost" onclick={() => copy(l)} title={t('shelves.copy-names-hint')} data-copy-names={l}>
      {copied === l ? '✓ ' + t('shelves.copied') : t('shelves.copy-names', { lang: languageName(l) })}
    </button>
  {/each}
  <button class="btn ghost" onclick={save} title={t('shelves.export-hint')} data-export>{t('shelves.export')}</button>
</span>

<style>
  .names { display: inline-flex; flex-wrap: wrap; gap: 8px; }
</style>
