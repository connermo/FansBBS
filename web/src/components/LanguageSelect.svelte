<script>
  import Languages from '@lucide/svelte/icons/languages'
  import Select from './Select.svelte'
  import { language, languages, setLanguage, tr } from '../lib/i18n.svelte.js'

  const options = $derived([
    { value: 'auto', label: tr('跟随浏览器') },
    ...languages,
  ])
</script>

<Select icon={Languages} label="语言 / Language" value={language.preference} {options} onchange={setLanguage} />
