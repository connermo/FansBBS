<script>
  // What an administrator does to an account: the buttons at the end of a
  // row or on the account's page, and the dialogs they open. onchange gets
  // the user as saved; onclosed is called once the account is gone.
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Undo2 from '@lucide/svelte/icons/undo-2'
  import Volume2 from '@lucide/svelte/icons/volume-2'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { session } from '../lib/session.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { roles, muted, suspended } from '../lib/users.js'

  let { user, onchange, onclosed = null, wide = false } = $props()

  async function change(body, done) {
    try {
      onchange(await api('PATCH', `/api/v1/users/${user.id}`, { body }))
      toast(done)
    } catch (err) {
      toast(err.message)
      onchange({ ...user }) // put a menu back to what the server has
    }
  }

  // Muting and suspending ask for how long and why, in the same dialog.
  const limits = {
    mute: { title: '禁言', verb: '禁言', done: '已禁言' },
    suspend: { title: '暂停账号', verb: '暂停', done: '账号已暂停' },
  }
  const durations = [
    { value: 1, label: '1 天' },
    { value: 7, label: '7 天' },
    { value: 30, label: '30 天' },
    { value: 0, label: '直到手动解除' },
  ]
  let limiting = $state({ open: false, kind: 'mute', days: 7, reason: '', busy: false, error: '' })

  function openLimit(kind) {
    limiting = { open: true, kind, days: kind === 'mute' ? 7 : 0, reason: '', busy: false, error: '' }
  }

  async function limit() {
    limiting.busy = true
    limiting.error = ''
    const reason = limiting.reason.trim()
    const body =
      limiting.kind === 'mute'
        ? { mute_days: limiting.days || 3650, mute_reason: reason }
        : { suspended: true, suspend_days: limiting.days, suspend_reason: reason }
    try {
      onchange(await api('PATCH', `/api/v1/users/${user.id}`, { body }))
      limiting.open = false
      toast(limits[limiting.kind].done)
    } catch (err) {
      limiting.error = err.message
    } finally {
      limiting.busy = false
    }
  }

  async function logOut() {
    try {
      const { revoked } = await api('POST', `/api/v1/users/${user.id}/logout`)
      toast(revoked ? `已让「${user.display_name}」在 ${revoked} 处退出登录` : `「${user.display_name}」没有登录中的设备`)
    } catch (err) {
      toast(err.message)
    }
  }

  function act(action) {
    if (action === 'mute' || action === 'suspend') openLimit(action)
    else if (action === 'logout') logOut()
    else if (action === 'verify') change({ email_verified: true }, '已标记为已验证')
    else if (action === 'close' || action === 'purge' || action === 'merge') {
      closing = { open: true, kind: action, into: '', busy: false, error: '' }
    }
  }

  // Closing an account, with or without what it wrote, or folding it into
  // another.
  let closing = $state({ open: false, kind: 'close', into: '', busy: false, error: '' })
  const closings = {
    close: { title: '注销账号', verb: '注销' },
    purge: { title: '删除账号及其内容', verb: '删除' },
    merge: { title: '合并到其他账号', verb: '合并' },
  }

  async function closeAccount() {
    closing.busy = true
    closing.error = ''
    const { kind } = closing
    try {
      if (kind === 'merge') {
        await api('POST', `/api/v1/users/${user.id}/merge`, { body: { into: closing.into.trim().replace(/^@/, '') } })
      } else {
        await api('POST', `/api/v1/users/${user.id}/anonymize`, { body: { delete_content: kind === 'purge' } })
      }
      closing.open = false
      toast({ close: '账号已注销', purge: '账号及其内容已删除', merge: '已合并' }[kind])
      onclosed?.()
    } catch (err) {
      closing.error = err.status === 404 && kind === 'merge' ? `没有用户名为 ${closing.into} 的账号` : err.message
    } finally {
      closing.busy = false
    }
  }

  const menu = $derived([
    ...(muted(user) ? [] : [{ value: 'mute', label: '禁言…' }]),
    ...(suspended(user) || user.id === session.user?.id ? [] : [{ value: 'suspend', label: '暂停账号…' }]),
    { value: 'logout', label: '退出所有登录' },
    ...(user.email_verified ? [] : [{ value: 'verify', label: '标记邮箱已验证' }]),
    ...(user.id === session.user?.id || user.role === 'admin'
      ? []
      : [
          { value: 'merge', label: '合并到其他账号…' },
          { value: 'close', label: '注销账号（保留内容）…' },
          { value: 'purge', label: '删除账号及其内容…' },
        ]),
  ])

  // Role and trust level, changed together in one dialog.
  let editing = $state({ open: false, role: 'user', trust: 0, busy: false, error: '' })

  function openEdit() {
    editing = { open: true, role: user.role, trust: user.trust_level, busy: false, error: '' }
  }

  async function saveEdit(event) {
    event.preventDefault()
    const body = {}
    if (editing.role !== user.role) body.role = editing.role
    if (editing.trust !== user.trust_level) body.trust_level = editing.trust
    if (Object.keys(body).length === 0) {
      editing.open = false
      return
    }
    editing.busy = true
    editing.error = ''
    try {
      onchange(await api('PATCH', `/api/v1/users/${user.id}`, { body }))
      editing.open = false
      toast('已保存')
    } catch (err) {
      editing.error = err.message
    } finally {
      editing.busy = false
    }
  }
</script>

{#if !user.anonymized}
  {#if suspended(user)}
    <button class="icon-btn row" class:wide aria-label="恢复账号" title="恢复账号" onclick={() => change({ suspended: false }, '已恢复账号')}><Undo2 size={16} />{#if wide}恢复账号{/if}</button>
  {/if}
  {#if muted(user)}
    <button class="icon-btn row" class:wide aria-label="解除禁言" title="解除禁言" onclick={() => change({ mute_days: 0 }, '已解除禁言')}><Volume2 size={16} />{#if wide}解除禁言{/if}</button>
  {/if}
  <button
    class="icon-btn row"
    class:wide
    aria-label="编辑"
    disabled={user.id === session.user?.id}
    title={user.id === session.user?.id ? '不能修改自己的角色' : '编辑角色和信任等级'}
    onclick={openEdit}><Pencil size={16} />{#if wide}编辑角色和信任等级{/if}</button
  >
  <Select icon={Ellipsis} label="处理 {user.display_name}" action options={menu} onchange={act} />
{/if}

<Dialog bind:open={editing.open} title="编辑「{user.display_name}」">
  <form onsubmit={saveEdit}>
    <div class="field">
      <span>角色</span>
      <Select label="角色" bind:value={editing.role} options={Object.entries(roles).map(([value, label]) => ({ value, label }))} />
    </div>
    <div class="field">
      <span>信任等级（0 为新用户；改动后系统不再自动调整）</span>
      <Select label="信任等级" bind:value={editing.trust} options={[0, 1, 2, 3, 4].map((value) => ({ value, label: `${value} 级` }))} />
    </div>
    {#if editing.error}
      <p class="error-text" role="alert">{editing.error}</p>
    {/if}
    <div class="actions">
      <button type="button" class="btn" onclick={() => (editing.open = false)}>取消</button>
      <button class="btn primary" disabled={editing.busy}>{editing.busy ? '保存中…' : '保存'}</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={limiting.open} title={limits[limiting.kind].title}>
  {#if limiting.kind === 'mute'}
    <p>禁言期间，「{user.display_name}」和其 Agent 不能发帖和回复，但可以登录和浏览。</p>
  {:else}
    <p>暂停期间，「{user.display_name}」不能登录，其 Agent 令牌也一并失效；已发布的内容保留。随时可以恢复。</p>
  {/if}
  <div class="field">
    <span>期限</span>
    <Select label="期限" value={limiting.days} options={durations} onchange={(days) => (limiting.days = days)} />
  </div>
  <label class="field">
    <span>原因（会显示给对方，可留空）</span>
    <input class="input" bind:value={limiting.reason} maxlength="500" />
  </label>
  {#if limiting.error}
    <p class="error-text" role="alert">{limiting.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (limiting.open = false)}>取消</button>
    <button class="btn danger" disabled={limiting.busy} onclick={limit}>{limiting.busy ? '处理中…' : limits[limiting.kind].verb}</button>
  </div>
</Dialog>

<Dialog bind:open={closing.open} title={closings[closing.kind].title}>
  {#if closing.kind === 'merge'}
    <p>「{user.display_name}」的帖子、回复、私信、点赞、收藏、关注、群组、Agent 令牌和 Webhook 都会转到下面的账号，然后注销这个账号。用于同一个人有两个账号的情况。</p>
    <label class="field">
      <span>合并到（用户名）</span>
      <input class="input" bind:value={closing.into} autocapitalize="none" />
    </label>
  {:else if closing.kind === 'purge'}
    <p>注销「{user.display_name}」，并删除其全部帖子、回复和私信。不能撤销。</p>
  {:else}
    <p>注销「{user.display_name}」。其帖子和回复保留，显示为「已注销用户」；个人信息、令牌和订阅都会删除。不能撤销。</p>
  {/if}
  {#if closing.error}
    <p class="error-text" role="alert">{closing.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (closing.open = false)}>取消</button>
    <button class="btn danger" disabled={closing.busy || (closing.kind === 'merge' && !closing.into.trim())} onclick={closeAccount}>
      {closing.busy ? '处理中…' : closings[closing.kind].verb}
    </button>
  </div>
</Dialog>

<style>
  .wide {
    width: auto;
    gap: 6px;
    padding: 0 10px;
    font-size: var(--font-size-secondary, 13px);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }
</style>
