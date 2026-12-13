<script>
  import { tr } from '../lib/i18n.svelte.js'
  // A bar over text selected in a post or a reply: quote it in a reply, or
  // copy it as a Markdown quote or as plain text with a link. Text counts as
  // selected in one place when it lies within one element marked
  // data-quote, "post" or "comment" with the comment's data-id and
  // data-author.
  import Copy from '@lucide/svelte/icons/copy'
  import Link from '@lucide/svelte/icons/link'
  import Quote from '@lucide/svelte/icons/quote'
  import { onMount } from 'svelte'
  import { copyText } from '../lib/browser.js'
  import { toast } from '../lib/ui.svelte.js'

  // root is the element posts scroll in; onquote, when replying is open,
  // takes { text, commentId } with commentId null for the post itself.
  let { root, post, author, onquote = null } = $props()

  const maxText = 1000
  let bar = $state(null)

  function read() {
    const selection = getSelection()
    if (!selection || selection.isCollapsed || selection.rangeCount === 0) return (bar = null)
    const range = selection.getRangeAt(0)
    const node = range.commonAncestorContainer
    const source = (node.nodeType === Node.ELEMENT_NODE ? node : node.parentElement)?.closest('[data-quote]')
    const text = selection.toString().trim()
    if (!source || !root?.contains(source) || !text) return (bar = null)
    const rects = [...range.getClientRects()].filter((r) => r.width > 0)
    const first = rects[0] ?? range.getBoundingClientRect()
    const comment = source.dataset.quote === 'comment'
    bar = {
      text: text.slice(0, maxText),
      commentId: comment ? Number(source.dataset.id) : null,
      who: comment ? source.dataset.author : author,
      // Above the first line selected, kept on the screen.
      top: first.top < 56 ? first.bottom + 8 : first.top - 44,
      left: Math.max(8, Math.min(first.left, innerWidth - 300)),
    }
  }

  onMount(() => {
    // Read once the selection settles: while dragging it changes every move.
    let timer
    const later = () => {
      clearTimeout(timer)
      timer = setTimeout(read, 120)
    }
    document.addEventListener('selectionchange', later)
    return () => {
      clearTimeout(timer)
      document.removeEventListener('selectionchange', later)
    }
  })

  // The bar keeps to the text as the post scrolls under it.
  $effect(() => {
    const node = root
    if (!node) return
    node.addEventListener('scroll', read, { passive: true })
    return () => node.removeEventListener('scroll', read)
  })

  const url = () => `${location.origin}/f/${post.forum_id}/p/${post.id}`

  // The selection as Markdown: quoted lines, who wrote them, where.
  function markdown() {
    const lines = bar.text.split('\n').map((line) => ('> ' + line).trimEnd())
    return `> **${bar.who}**：\n${lines.join('\n')}\n\n—— [${post.title}](${url()})\n`
  }

  function quote() {
    onquote({ text: bar.text, commentId: bar.commentId })
    clear()
  }

  async function copy(text, done) {
    try {
      await copyText(text)
      toast(done)
    } catch {
      toast(tr('复制失败'))
    }
    clear()
  }

  function clear() {
    getSelection()?.removeAllRanges()
    bar = null
  }

  const excerpt = () => (bar.text.length > 200 ? bar.text.slice(0, 200) + '…' : bar.text)
  // For chat apps, which show Markdown as it is.
  const plain = () => `“${excerpt()}”\n—— ${post.title} ${url()}`
</script>

<svelte:window onresize={() => (bar = null)} />

{#if bar}
  <!-- Pressing a button must not clear the selection it acts on. -->
  <div class="quote-menu" role="toolbar" tabindex="-1" aria-label={tr('选中的文字')} style:top="{bar.top}px" style:left="{bar.left}px" onmousedown={(e) => e.preventDefault()}>
    {#if onquote}<button onclick={quote}><Quote size={14} />{tr('引用')}</button>{/if}
    <button onclick={() => copy(markdown(), tr('已复制引用'))}><Copy size={14} />{tr('复制引用')}</button>
    <button onclick={() => copy(plain(), tr('已复制文字和链接'))}><Link size={14} />{tr('复制链接')}</button>
  </div>
{/if}

<style>
  .quote-menu {
    position: fixed;
    z-index: 30;
    display: flex;
    align-items: center;
    gap: 2px;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    box-shadow: 0 4px 16px rgb(0 0 0 / 12%);
  }

  /* Touch browsers own the selection menu. Keep native text selection and
     avoid placing a second toolbar above the same selection handles. */
  @media (hover: none), (max-width: 767px) {
    .quote-menu {
      display: none;
    }
  }

  button {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 28px;
    padding: 0 9px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: var(--font-size-secondary, 13px);
    text-decoration: none;
    cursor: pointer;
  }

  button:hover {
    background: var(--tint);
    color: var(--text);
  }
</style>
