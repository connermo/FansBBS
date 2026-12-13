<script>
  import { tr } from '../lib/i18n.svelte.js'
  import X from '@lucide/svelte/icons/x'
  // A modal on the native <dialog>, which traps focus and closes on Escape.
  // It rises in and sinks away as its backdrop fades; large is for the few
  // that are a page of their own, such as signing in. onclosed runs once it
  // has gone and the browser has given focus back.
  let { open = $bindable(false), title, wide = false, large = false, onclosed, children } = $props()

  let el
  let closeButton
  let closing = $state(false)

  const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches

  $effect(() => {
    if (open && !el.open) {
      el.showModal()
      // The browser puts focus on the first thing it can, which here is the
      // close button, ringed as if tabbed to; the dialog itself takes it.
      if (document.activeElement === closeButton) el.focus()
    } else if (open) closing = false
    else if (el.open && !closing) {
      if (still()) el.close()
      // Closed once it has gone, unless opened again meanwhile.
      else closing = true
    }
  })

  // Closing still completes when animations are disabled or interrupted.
  $effect(() => {
    if (!closing) return
    const timer = setTimeout(() => { if (!open && el.open) {closing = false; el.close()} }, 220)
    return () => clearTimeout(timer)
  })

  function gone(event) {
    if (event.target !== el || !closing) return
    closing = false
    if (!open) el.close()
  }

  // Escape goes the same way as the close button.
  function cancel(event) {
    event.preventDefault()
    open = false
  }
</script>

<dialog bind:this={el} class:wide class:large class:closing onclose={() => {
    open = false
    onclosed?.()
  }} oncancel={cancel} onanimationend={gone} aria-label={title} tabindex="-1">
  <header>
    <h2>{title}</h2>
    <button class="btn plain small" type="button" bind:this={closeButton} onclick={() => (open = false)} aria-label={tr('关闭')}><X size={large ? 20 : 16} /></button>
  </header>
  {#if open || closing}
    <div class="body">{@render children()}</div>
  {/if}
</dialog>

<style>
  dialog {
    width: min(420px, calc(100vw - 32px));
    max-height: calc(100dvh - 48px);
    padding: 0;
    border: 0;
    border-radius: var(--radius-dialog);
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--shadow-dialog);
  }

  dialog:focus {
    outline: none;
  }

  dialog[open] {
    display: flex;
    flex-direction: column;
    animation: rise 0.2s cubic-bezier(0.2, 0.8, 0.2, 1);
  }

  dialog[open]::backdrop {
    animation: fade-in 0.2s ease-out;
  }

  dialog.closing {
    animation: sink 0.16s ease-in forwards;
    pointer-events: none;
  }

  dialog.closing::backdrop {
    animation: fade-out 0.16s ease-in forwards;
  }

  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(12px) scale(0.97);
    }
  }

  @keyframes sink {
    to {
      opacity: 0;
      transform: translateY(8px) scale(0.98);
    }
  }

  @keyframes fade-in {
    from {
      opacity: 0;
    }
  }

  @keyframes fade-out {
    to {
      opacity: 0;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    dialog[open],
    dialog[open]::backdrop {
      animation: none;
    }
  }

  dialog.wide {
    width: min(820px, calc(100vw - 32px));
  }

  dialog.large {
    width: min(440px, calc(100vw - 32px));
    border-radius: 16px;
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

  .large header {
    padding: 22px 16px 8px 24px;
  }

  h2 {
    font-size: var(--font-size-body, 15px);
  }

  .large h2 {
    font-size: 20px;
  }

  .body {
    min-height: 0;
    padding: 10px 20px 20px;
    overflow-y: auto;
  }

  .large .body {
    padding: 12px 24px 24px;
  }
</style>
