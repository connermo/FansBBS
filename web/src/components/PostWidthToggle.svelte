<script>
  import { tr } from '../lib/i18n.svelte.js'
  import MoveHorizontal from '@lucide/svelte/icons/move-horizontal'
  import Minimize2 from '@lucide/svelte/icons/minimize-2'
  import { ui, togglePostFitWidth } from '../lib/ui.svelte.js'
  const label = $derived(ui.postFitWidth ? tr('恢复阅读宽度') : tr('适应宽度'))
</script>

<button type="button" class="icon-btn" aria-label={label} title={label} aria-pressed={ui.postFitWidth} onclick={togglePostFitWidth}>
  {#if ui.postFitWidth}<Minimize2 size={19} />{:else}<MoveHorizontal size={19} />{/if}
</button>
