<script>
  import Select from './Select.svelte'
  import { language, languages, setLanguage, tr } from '../lib/i18n.svelte.js'

  let { showLabel = true } = $props()
  const current = $derived(languages.find(option => option.value === language.locale)?.label)
  const options = $derived([
    { value: 'auto', label: tr('跟随浏览器') },
    ...languages,
  ])
</script>

<Select
  triggerLabel={showLabel ? current : undefined}
  label="语言 / Language"
  align="end"
  value={language.preference}
  {options}
  onchange={setLanguage}
/>
