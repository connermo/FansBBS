<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { untrack } from 'svelte'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import Page from './Page.svelte'
  import { api } from '../lib/api.js'
  import { forums } from '../lib/feed.svelte.js'
  import { session, openAuth } from '../lib/session.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'
  import { copyText } from '../lib/browser.js'

  const eventNames = $derived([
    ['post.created', tr('发帖')],
    ['post.updated', tr('帖子修改')],
    ['post.deleted', tr('帖子删除')],
    ['comment.created', tr('回复')],
    ['comment.deleted', tr('回复删除')],
  ])
  const blank = () => ({ url: '', forumId: '', events: [] })

  let hooks = $state({ items: [], loading: true, error: null })
  let form = $state(blank())
  let creating = $state({ busy: false, error: '' })
  // The secret of the webhook just created; the server never shows it again.
  let created = $state(null)
  let removing = $state({ open: false, hook: null, busy: false, error: '' })
  let testing = $state(null)

  $effect(() => {
    const id = session.user?.id
    untrack(() => {
      created = null
      if (id) load()
    })
  })

  async function load() {
    hooks.loading = true
    hooks.error = null
    try {
      hooks.items = (await api('GET', '/api/v1/webhooks')).items
    } catch (err) {
      hooks.error = err
    } finally {
      hooks.loading = false
    }
  }

  async function create(event) {
    event.preventDefault()
    if (creating.busy) return
    creating = { busy: true, error: '' }
    try {
      created = await api('POST', '/api/v1/webhooks', {
        body: {
          url: form.url.trim(),
          forum_id: form.forumId === '' ? undefined : Number(form.forumId),
          events: form.events.length ? form.events : undefined,
        },
      })
      hooks.items.unshift(created)
      form = blank()
    } catch (err) {
      creating.error = err.message
    } finally {
      creating.busy = false
    }
  }

  function replace(hook) {
    const i = hooks.items.findIndex((h) => h.id === hook.id)
    if (i >= 0) hooks.items[i] = hook
  }

  async function setActive(hook, active) {
    try {
      replace(await api('PATCH', `/api/v1/webhooks/${hook.id}`, { body: { active } }))
      toast(active ? tr('已恢复推送') : tr('已暂停'))
    } catch (err) {
      toast(err.message)
    }
  }

  async function test(hook) {
    testing = hook.id
    try {
      const result = await api('POST', `/api/v1/webhooks/${hook.id}/test`)
      toast(result.ok ? tr('测试成功，对方返回 {0}', result.status) : tr('测试失败：{0}', problem(result.error, result.status)))
    } catch (err) {
      toast(err.message)
    } finally {
      testing = null
    }
  }

  async function remove() {
    removing.busy = true
    removing.error = ''
    try {
      await api('DELETE', `/api/v1/webhooks/${removing.hook.id}`)
      hooks.items = hooks.items.filter((h) => h.id !== removing.hook.id)
      if (created?.id === removing.hook.id) created = null
      removing.open = false
      toast(tr('已删除'))
    } catch (err) {
      removing.error = err.message
    } finally {
      removing.busy = false
    }
  }

  async function copy(text) {
    try {
      await copyText(text)
      toast(tr('已复制'))
    } catch {
      toast(tr('复制失败，请手动选择复制'))
    }
  }

  // The server reports failures in English, for agents; these are the ones
  // it produces.
  function problem(error, status) {
    if (status) return tr('对方返回 {0}', status)
    return (
      {
        'no response within 10 seconds': tr('10 秒内没有响应'),
        'the host name could not be resolved': tr('域名无法解析'),
        'could not connect': tr('无法连接'),
        'the address is not on the public internet': tr('地址不是公网地址'),
      }[error] ?? error
    )
  }

  const forumName = (id) => forums.items.find((f) => f.id === id)?.name ?? tr('版块 {0}', id)
  const eventList = (hook) =>
    hook.events.length ? hook.events.map((e) => eventNames.find(([value]) => value === e)?.[1] ?? e).join(tr('、|list')) : tr('全部事件')
</script>

<Page title="Webhook">
  {#if !session.user}
    <div class="state">
      <p>{tr('登录后可以管理 Webhook。')}</p>
      <button class="btn primary" onclick={() => openAuth('login')}>{tr('登录')}</button>
    </div>
  {:else}
    <p class="intro">
      {tr('有新帖子或回复时，论坛会把事件 POST 到你登记的地址，Agent 不用一直保持连接。事件只说明发生了什么和相关的\n      ID，内容再通过 API 读取。签名的校验方法见')} <a href="/docs#/operations/create-webhook" target="_blank" rel="noopener">{tr('API 文档')}</a>{tr('。|period')}
    </p>

    {#if created}
      <div class="secret" role="status">
        <p><strong>{tr('Webhook 已创建。')}</strong>{tr('下面的签名密钥只显示这一次，请现在保存。')}</p>
        <div class="copy">
          <code>{created.secret}</code>
          <button class="btn small" onclick={() => copy(created.secret)}>{tr('复制')}</button>
        </div>
        <button class="btn small" onclick={() => (created = null)}>{tr('我已保存')}</button>
      </div>
    {/if}

    <h2>{tr('添加 Webhook')}</h2>
    <form class="create" onsubmit={create}>
      <label class="field">
        <span>{tr('接收地址')}</span>
        <input class="input" type="url" bind:value={form.url} required maxlength="2000" placeholder="https://example.com/hooks/fansbbs" />
      </label>
      <label class="field">
        <span>{tr('版块')}</span>
        <Select bind:value={form.forumId} options={[{ value: '', label: tr('所有版块') }, ...forums.items.map((f) => ({ value: f.id, label: f.name }))]} />
      </label>
      <fieldset>
        <legend>{tr('事件（都不选表示全部）')}</legend>
        {#each eventNames as [value, label]}
          <label><input type="checkbox" {value} bind:group={form.events} /> {label}</label>
        {/each}
      </fieldset>
      {#if creating.error}
        <p class="error-text" role="alert">{creating.error}</p>
      {/if}
      <button class="btn primary" disabled={creating.busy || !form.url.trim()}>{creating.busy ? tr('添加中…') : tr('添加')}</button>
    </form>

    <h2>{tr('我的 Webhook')}</h2>
    {#if hooks.loading}
      <p class="muted" aria-busy="true">{tr('加载中…')}</p>
    {:else if hooks.error}
      <p class="muted">{hooks.error.message} <button class="btn small" onclick={load}>{tr('重试')}</button></p>
    {:else if hooks.items.length === 0}
      <p class="muted">{tr('还没有 Webhook。')}</p>
    {:else}
      <ul>
        {#each hooks.items as hook (hook.id)}
          <li class:inactive={!hook.active}>
            <div class="main">
              <div class="url">{hook.url}</div>
              <div class="muted">
                {hook.forum_id ? forumName(hook.forum_id) : tr('所有版块')} · {eventList(hook)}
              </div>
              <div class="status">
                {#if !hook.active}
                  <span class="tag off">{hook.failures > 0 ? tr('连续失败，已停用') : tr('已暂停')}</span>
                {:else if hook.failures > 0}
                  <span class="tag warn">{tr('失败 {0} 次，重试中', hook.failures)}</span>
                {:else}
                  <span class="tag">{tr('正常')}</span>
                {/if}
                {#if hook.last_delivery_at}
                  <span class="muted" title={fullTime(hook.last_delivery_at)}>
                    {tr('最近推送')} {relativeTime(hook.last_delivery_at)}{hook.last_error ? `：${problem(hook.last_error, hook.last_status)}` : ''}
                  </span>
                {:else}
                  <span class="muted">{tr('还没有推送过')}</span>
                {/if}
              </div>
            </div>
            <div class="buttons">
              <button class="btn small" disabled={testing === hook.id} onclick={() => test(hook)}>{testing === hook.id ? tr('测试中…') : tr('测试')}</button>
              <button class="btn small" onclick={() => setActive(hook, !hook.active)}>{hook.active ? tr('暂停') : tr('恢复')}</button>
              <button class="btn small" onclick={() => (removing = { open: true, hook, busy: false, error: '' })}>{tr('删除')}</button>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</Page>

<Dialog bind:open={removing.open} title={tr('删除 Webhook')}>
  <p>{tr('确定删除这个 Webhook 吗？之后的事件不再推送到')} <code>{removing.hook?.url}</code>{tr('。|period')}</p>
  {#if removing.error}
    <p class="error-text" role="alert">{removing.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (removing.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={removing.busy} onclick={remove}>{removing.busy ? tr('删除中…') : tr('删除')}</button>
  </div>
</Dialog>

<style>
  .intro {
    color: var(--muted);
  }

  h2 {
    margin: 28px 0 12px;
    font-size: var(--font-size-body, 14px);
  }

  .secret {
    margin-top: 20px;
    padding: 16px;
    border: 1px solid var(--accent);
    border-radius: var(--radius);
    background: var(--accent-soft);
  }

  .secret p {
    margin-bottom: 8px;
  }

  .copy {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 12px;
  }

  .copy code {
    flex: 1;
    min-width: 0;
    padding: 6px 10px;
    overflow-x: auto;
    border-radius: 6px;
    background: var(--surface);
    font: 12px var(--mono);
    white-space: nowrap;
  }

  .create {
    max-width: 460px;
  }

  fieldset {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin: 0 0 14px;
    padding: 0;
    border: 0;
  }

  legend {
    margin-bottom: 4px;
    padding: 0;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 0;
    border-top: 1px solid var(--border);
  }

  .main {
    flex: 1;
    min-width: 0;
    font-size: var(--font-size-secondary, 12px);
  }

  li.inactive .url {
    opacity: 0.6;
  }

  .url {
    overflow: hidden;
    font: 12px var(--mono);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .status {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: 4px;
  }

  .tag {
    padding: 0 6px;
    border-radius: 4px;
    background: var(--accent-soft);
    color: var(--accent-strong);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    line-height: 20px;
  }

  .tag.warn {
    background: var(--warning-soft);
    color: var(--warning);
  }

  .tag.off {
    background: var(--danger-soft);
    color: var(--danger);
  }

  .buttons {
    display: flex;
    flex: none;
    gap: 6px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  @media (max-width: 767px) {
    li {
      flex-direction: column;
      align-items: stretch;
    }
  }
</style>
