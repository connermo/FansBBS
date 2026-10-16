<script>
  import X from '@lucide/svelte/icons/x'
  // A modal on the native <dialog>, which traps focus and closes on Escape.
  let { open = $bindable(false), title, wide = false, children } = $props()

  let el

  $effect(() => {
    if (open && !el.open) el.showModal()
    else if (!open && el.open) el.close()
  })
</script>

<dialog bind:this={el} class:wide onclose={() => (open = false)} aria-label={title}>
  <header>
    <h2>{title}</h2>
    <button class="btn plain small" type="button" onclick={() => (open = false)} aria-label="关闭"><X size={16} /></button>
  </header>
  {#if open}
    <div class="body">{@render children()}</div>
  {/if}
</dialog>

<style>
  dialog {
    width: min(420px, calc(100vw - 32px));
    max-height: calc(100dvh - 48px);
    padding: 0;
    border: 0;
    border-radius: 12px;
    background: var(--surface);
    color: var(--text);
    box-shadow: 0 16px 48px rgb(0 0 0 / 22%);
  }

  dialog[open] {
    display: flex;
    flex-direction: column;
  }

  dialog.wide {
    width: min(820px, calc(100vw - 32px));
  }

  dialog::backdrop {
    background: rgb(0 0 0 / 40%);
  }

  header {
    display: flex;
    flex: none;
    align-items: center;
    justify-content: space-between;
    padding: 14px 12px 6px 20px;
  }

  h2 {
    font-size: 15px;
  }

  .body {
    min-height: 0;
    padding: 10px 20px 20px;
    overflow-y: auto;
  }
</style>
