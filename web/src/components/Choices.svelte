<script>
  import { api } from '../lib/api.js';
  import { languageName, sourceName } from '../lib/catalog.js';
  import { audioLabel } from '../lib/media.js';
  import { languages, candidates, chosen, pickLanguage } from '../lib/subs.js';
  import { getPref, setPref } from '../lib/prefs.js';
  import { session } from '../lib/profile.svelte.js';
  import { t } from '../lib/i18n.js';

  // Audio and subtitles of one video, chosen before playing. The language
  // shown is this profile's (per title); which file in that language is
  // shared by everyone.
  let { video, titleId, onchange = () => {} } = $props();

  const pid = session.profile.id;
  // Starting values; the selects own them afterwards.
  const startLanguage = () => pickLanguage(video, getPref(pid, 'subs.' + titleId, getPref(pid, 'subs', video.default_subtitle_language)));
  const startAudio = () => video.audio_choice ?? video.audio[0]?.index ?? 0;
  let language = $state(startLanguage());
  let error = $state('');
  let audio = $state(startAudio());

  const langs = $derived(languages(video));
  const versions = $derived(language === 'off' ? [] : candidates(video, language));
  const current = $derived(language === 'off' ? null : chosen(video, language));

  function setLanguage(e) {
    language = e.currentTarget.value;
    setPref(pid, 'subs.' + titleId, language);
    setPref(pid, 'subs', language);
  }
  async function setVersion(e) {
    const file = e.currentTarget.value;
    error = '';
    try {
      await api.put(`/api/subtitles/${encodeURIComponent(video.id)}/choice`, { language, file });
      onchange();
    } catch (err) {
      error = err.message;
    }
  }
  async function setAudio(e) {
    audio = Number(e.currentTarget.value);
    error = '';
    try {
      await api.put(`/api/audio/${encodeURIComponent(video.id)}`, { track: audio });
    } catch (err) {
      error = err.message;
    }
  }
  const versionLabel = (s, i) => `${i === 0 ? t('subs.best') : t('subs.alternative', { n: i })} · ${sourceName(s.source)} · ${Math.round(s.score * 100)}%`;
</script>

<div class="choices">
  <label class="audio">{t('audio.title')}
    {#if video.audio.length > 1}
      <select class="select" value={audio} onchange={setAudio}>
        {#each video.audio as a (a.index)}<option value={a.index}>{audioLabel(a)}</option>{/each}
      </select>
    {:else}
      <span class="fixed">{video.audio[0] ? audioLabel(video.audio[0]) : t('audio.none')}</span>
    {/if}
  </label>
  <label class="lang">{t('subs.title')}
    <select class="select" value={language} onchange={setLanguage} name="subtitle-language">
      {#each langs as l}<option value={l}>{languageName(l)}</option>{/each}
      <option value="off">{t('subs.off')}</option>
    </select>
  </label>
  {#if versions.length > 1}
    <label class="version">{t('subs.version')}
      <select class="select" value={current?.file} onchange={setVersion} name="subtitle-version">
        {#each versions as s, i (s.file)}<option value={s.file}>{versionLabel(s, i)}</option>{/each}
      </select>
    </label>
  {:else if current}
    <span class="version fixed-note">{sourceName(current.source)} · {t('subs.match', { n: Math.round(current.score * 100) })}</span>
  {/if}
  <p class="note">{t('subs.shared-note')}</p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</div>

<style>
  .choices {
    display: flex; flex-wrap: wrap; align-items: flex-end; gap: 16px; padding: 20px;
    border-radius: 12px; background: var(--surface); border: 1px solid var(--line);
  }
  label { display: flex; flex-direction: column; gap: 6px; font-size: 13px; color: var(--muted); }
  .audio { flex: 1 1 200px; }
  .lang { flex: 1 1 160px; }
  .version { flex: 2 1 280px; }
  select { color: var(--text); font-size: 15px; width: 100%; }
  .fixed { display: flex; align-items: center; min-height: 44px; color: var(--text); font-size: 15px; }
  .fixed-note { display: flex; align-items: center; min-height: 44px; font-size: 14px; color: var(--muted); }
  .note { flex: 1 1 100%; margin: 0; font-size: 13px; color: var(--muted); }
  .error { flex: 1 1 100%; margin: 0; }
</style>
