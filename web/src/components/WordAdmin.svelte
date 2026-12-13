<script>
  import { tr } from '../lib/i18n.svelte.js'
  // Words watched for in posts and replies: added a batch at a time with
  // what to do about them, tried out on a text, and taken off the list.
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { toast } from '../lib/ui.svelte.js'
  import { fullTime } from '../lib/time.js'

  const actions = $derived([
    { value: 'block', label: tr('拦截') },
    { value: 'review', label: tr('送审') },
    { value: 'censor', label: tr('打码') },
  ])
  const explain = $derived({
    block: tr('含有这个词的帖子和回复会被拒绝，并告知是哪个词。'),
    review: tr('含有这个词的帖子和回复先进审核队列，通过后才公开；版主和管理员不受影响。'),
    censor: tr('这个词在发布时被替换成同样长度的星号。'),
  })
  const label = (action) => actions.find((a) => a.value === action)?.label ?? action

  let list = $state({ items: [], loading: true, error: null })
  let filter = $state('')
  let form = $state({ words: '', action: 'block', busy: false, error: '' })
  let trial = $state({ text: '', result: null, busy: false })
  const shown = $derived(filter ? list.items.filter((w) => w.action === filter) : list.items)
  const columns = $derived([
    { key: 'word', label: tr('词语') },
    { key: 'action', label: tr('动作'), width: '90px' },
    { key: 'added', label: tr('添加于'), width: '110px' },
  ])

  load()

  async function load() {
    list.loading = true
    try {
      list.items = (await api('GET', '/api/v1/admin/watched-words')).items
      list.error = null
    } catch (err) {
      list.error = err
    } finally {
      list.loading = false
    }
  }

  async function add(event) {
    event.preventDefault()
    if (form.busy || !form.words.trim()) return
    form.busy = true
    form.error = ''
    try {
      const { items } = await api('POST', '/api/v1/admin/watched-words', { body: { words: form.words, action: form.action } })
      toast(tr('已添加 {0} 个词', items.length))
      form.words = ''
      await load()
    } catch (err) {
      form.error = err.message
    } finally {
      form.busy = false
    }
  }

  async function remove(word) {
    try {
      await api('DELETE', `/api/v1/admin/watched-words/${word.id}`)
      list.items = list.items.filter((w) => w.id !== word.id)
      toast(tr('已删除「{0}」', word.word))
    } catch (err) {
      toast(err.message)
    }
  }

  async function run(event) {
    event.preventDefault()
    if (trial.busy || !trial.text.trim()) return
    trial.busy = true
    try {
      trial.result = await api('POST', '/api/v1/admin/watched-words/test', { body: { text: trial.text } })
    } catch (err) {
      toast(err.message)
    } finally {
      trial.busy = false
    }
  }
</script>

<AdminToolbar
  title={tr('敏感词')}
  description={tr('发帖和回复时查找这些词：拦截、送审或打码。英文单词按整词匹配，中文和其他文字只要出现就算，不分大小写。')}
/>

<div class="panels">
  <form class="panel" onsubmit={add}>
    <h3>{tr('添加')}</h3>
    <textarea class="input" rows="4" bind:value={form.words} aria-label={tr('词语')} placeholder={tr('一行一个，或用逗号分开')} required></textarea>
    <div class="row">
      <Select label={tr('动作')} bind:value={form.action} options={actions} />
      <button class="btn primary" disabled={form.busy || !form.words.trim()}>{tr('添加')}</button>
    </div>
    <p class="muted">{explain[form.action]}</p>
    {#if form.error}<p class="error-text" role="alert">{form.error}</p>{/if}
  </form>

  <form class="panel" onsubmit={run}>
    <h3>{tr('试一试')}</h3>
    <textarea class="input" rows="4" bind:value={trial.text} aria-label={tr('测试文本')} placeholder={tr('贴一段文字，看会被怎样处理')}></textarea>
    <div class="row">
      <button class="btn" disabled={trial.busy || !trial.text.trim()}>{tr('测试')}</button>
    </div>
    {#if trial.result}
      {@const r = trial.result}
      <div class="verdict" role="status">
        {#if r.block.length}<p><span class="tag danger">{tr('拦截')}</span>{r.block.join('、')}</p>{/if}
        {#if r.review.length}<p><span class="tag warn">{tr('送审')}</span>{r.review.join('、')}</p>{/if}
        {#if r.censor.length}<p><span class="tag">{tr('打码')}</span>{r.censor.join('、')}{tr('，显示为：')}<q>{r.text}</q></p>{/if}
        {#if !r.block.length && !r.review.length && !r.censor.length}<p class="muted">{tr('没有匹配的词。')}</p>{/if}
      </div>
    {/if}
  </form>
</div>

<div class="filter">
  <Select label={tr('只看')} bind:value={filter} options={[{ value: '', label: tr('全部动作') }, ...actions]} />
</div>

<DataTable label={tr('敏感词')} {columns} rows={shown} loading={list.loading} error={list.error} onretry={load} empty={tr('还没有敏感词。')}>
  {#snippet cell(w, key)}
    {#if key === 'word'}
      <span class="word">{w.word}</span>
    {:else if key === 'action'}
      <span class="tag" class:danger={w.action === 'block'} class:warn={w.action === 'review'}>{label(w.action)}</span>
    {:else if key === 'added'}
      {fullTime(w.created_at).slice(0, 10)}
    {/if}
  {/snippet}
  {#snippet actions(w)}
    <button class="icon-btn row danger" aria-label="{tr('删除')} {w.word}" title={tr('删除')} onclick={() => remove(w)}><Trash2 size={16} /></button>
  {/snippet}
</DataTable>

<style>
  .panels {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 20px;
    margin-bottom: 20px;
  }

  .panel {
    padding: 14px 16px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  h3 {
    margin: 0 0 10px;
    font-size: var(--font-size-body, 14px);
  }

  textarea {
    width: 100%;
    resize: vertical;
  }

  .row {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-top: 8px;
  }

  .panel .muted {
    margin: 8px 0 0;
    font-size: var(--font-size-secondary, 12px);
  }

  .verdict {
    margin-top: 10px;
    font-size: var(--font-size-secondary, 13px);
  }

  .verdict p {
    margin: 4px 0;
  }

  .filter {
    display: flex;
    justify-content: flex-end;
    margin-bottom: 10px;
  }

  .word {
    font-weight: 600;
  }

  .tag {
    display: inline-block;
    margin-right: 6px;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  .tag.warn {
    background: var(--warning-soft);
    color: var(--warning);
  }

  .tag.danger {
    background: var(--danger-soft);
    color: var(--danger);
  }

  @media (max-width: 767px) {
    .panels {
      grid-template-columns: 1fr;
    }
  }
</style>
