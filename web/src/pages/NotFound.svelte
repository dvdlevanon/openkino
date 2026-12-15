<script>
  import Empty from '../components/Empty.svelte';
  import { t } from '../lib/i18n.js';
</script>

<div class="page">
  <Empty title={t('nowhere.title')} hint={t('nowhere.text')}>
    <a class="btn" href="/">{t('nowhere.home')}</a>
  </Empty>
</div>
