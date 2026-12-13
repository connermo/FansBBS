<script>
  import { tr } from '../lib/i18n.svelte.js'
  // The site's outgoing mail: what waits, what went out, what failed and
  // can be tried again; and a test mail to see that sending works.
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { toast } from '../lib/ui.svelte.js'
  import { fullTime, relativeTime } from '../lib/time.js'

  const states = $derived([
    { value: 'queued', label: tr('待发送') },
    { value: 'sent', label: tr('已发送') },
    { value: 'failed', label: tr('发送失败') },
  ])
  let status = $state(null)
  let state = $state('queued')
  let list = $state({ items: [], cursor: '', loading: false, error: null })
  let generation = 0
  let test = $state({ to: '', busy: false })
  const columns = $derived([
    { key: 'time', label: tr('时间'), width: '110px' },
    { key: 'to', label: tr('收件人'), width: '26%' },
    { key: 'subject', label: tr('主题') },
    { key: 'result', label: tr('结果'), width: '30%' },
  ])

  loadStatus()
  load(true)

  async function loadStatus() {
    try {
      status = await api('GET', '/api/v1/admin/mail/status')
    } catch (err) {
      toast(err.message)
    }
  }

  async function load(reset) {
    const mine = reset ? ++generation : generation
    if (reset) list = { items: [], cursor: '', loading: false, error: null }
    list.loading = true
    list.error = null
    try {
      const page = await api('GET', '/api/v1/admin/mail', { query: { state, cursor: list.cursor, limit: 50 } })
      if (mine !== generation) return
      list.items.push(...page.items)
      list.cursor = page.next_cursor ?? ''
    } catch (err) {
      if (mine === generation) list.error = err
    } finally {
      if (mine === generation) list.loading = false
    }
  }

  async function sendTest(event) {
    event.preventDefault()
    test.busy = true
    try {
      await api('POST', '/api/v1/admin/mail/test', { body: { to: test.to.trim() } })
      toast(tr('测试邮件已发往 {0}，稍后在「已发送」或「发送失败」里查看', test.to.trim()))
      test.to = ''
      setTimeout(() => {
        loadStatus()
        load(true)
      }, 1500)
    } catch (err) {
      toast(err.message)
    } finally {
      test.busy = false
    }
  }

  async function retry(m) {
    try {
      await api('POST', `/api/v1/admin/mail/${m.id}/retry`)
      list.items = list.items.filter((x) => x.id !== m.id)
      toast(tr('已重新排入队列'))
      loadStatus()
    } catch (err) {
      toast(err.message)
    }
  }
</script>

<AdminToolbar
  title={tr('邮件')}
  description={status === null
    ? '…'
    : status.configured
      ? tr('发信已配置。待发送 {0} 封，发送失败 {1} 封。已发送的记录保留 30 天，失败的保留 90 天。', status.queued, status.failed)
      : tr('站点没有配置发信（FANSBBS_MAIL_URL 未设置）：不发送邮件，注册也不验证邮箱。')}
>
  <Select label={tr('邮件状态')} bind:value={state} options={states} onchange={() => load(true)} />
</AdminToolbar>

{#if status?.configured}
  <form class="test" onsubmit={sendTest}>
    <input class="input" type="email" bind:value={test.to} placeholder={tr('收件地址')} aria-label={tr('测试邮件收件地址')} required />
    <button class="btn" disabled={test.busy || !test.to.trim()}>{test.busy ? tr('发送中…') : tr('发测试邮件')}</button>
  </form>
{/if}

<DataTable
  label={tr('邮件')}
  {columns}
  rows={list.items}
  loading={list.loading}
  error={list.error}
  onretry={() => load(false)}
  empty={{ queued: tr('没有等待发送的邮件。'), sent: tr('最近 30 天没有发出邮件。'), failed: tr('没有发送失败的邮件。') }[state]}
  more={!!list.cursor}
  onmore={() => load(false)}
  actions={state === 'failed' ? retryAction : null}
>
  {#snippet cell(m, key)}
    {#if key === 'time'}
      <span class="time" title={fullTime(m.sent_at ?? m.failed_at ?? m.created_at)}>{relativeTime(m.sent_at ?? m.failed_at ?? m.created_at)}</span>
    {:else if key === 'to'}
      <span class="to">{m.to}</span>
    {:else if key === 'subject'}
      {m.subject}
    {:else if key === 'result'}
      {#if m.sent_at}
        <span class="muted">{tr('已发送')}</span>
      {:else if m.failed_at}
        <span class="error">{tr('已放弃，')}{m.attempts} {tr('次都失败')}</span>
        {#if m.last_error}<span class="muted why">{m.last_error}</span>{/if}
      {:else}
        <span class="muted">{m.attempts ? tr('已尝试 {0} 次，', m.attempts) : ''}{m.next_attempt_at ? tr('{0}再试', relativeTime(m.next_attempt_at)) : tr('等待发送')}</span>
        {#if m.last_error}<span class="muted why">{m.last_error}</span>{/if}
      {/if}
    {/if}
  {/snippet}
</DataTable>

{#snippet retryAction(m)}
  <button class="icon-btn row" aria-label={tr('重发')} title={tr('重新排入队列')} onclick={() => retry(m)}><RotateCcw size={16} /></button>
{/snippet}

<style>
  .test {
    display: flex;
    gap: 8px;
    max-width: 480px;
    margin-bottom: 14px;
  }

  .test .input {
    flex: 1;
  }

  .time {
    white-space: nowrap;
  }

  .to {
    overflow-wrap: anywhere;
  }

  .error {
    color: var(--danger);
  }

  .why {
    display: block;
    font-size: var(--font-size-caption, 11px);
    overflow-wrap: anywhere;
  }
</style>
