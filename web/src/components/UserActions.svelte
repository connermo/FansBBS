<script>
  import { tr } from '../lib/i18n.svelte.js'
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
  const limits = $derived({
    mute: { title: tr('禁言'), verb: tr('禁言'), done: tr('已禁言') },
    suspend: { title: tr('暂停账号'), verb: tr('暂停'), done: tr('账号已暂停') },
  })
  const durations = $derived([
    { value: 1, label: tr('1 天') },
    { value: 7, label: tr('7 天') },
    { value: 30, label: tr('30 天') },
    { value: 0, label: tr('直到手动解除') },
  ])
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
      toast(revoked ? tr('已让「{0}」在 {1} 处退出登录', user.display_name, revoked) : tr('「{0}」没有登录中的设备', user.display_name))
    } catch (err) {
      toast(err.message)
    }
  }

  function act(action) {
    if (action === 'mute' || action === 'suspend') openLimit(action)
    else if (action === 'logout') logOut()
    else if (action === 'verify') change({ email_verified: true }, tr('已标记为已验证'))
    else if (action === 'close' || action === 'purge' || action === 'merge') {
      closing = { open: true, kind: action, into: '', busy: false, error: '' }
    }
  }

  // Closing an account, with or without what it wrote, or folding it into
  // another.
  let closing = $state({ open: false, kind: 'close', into: '', busy: false, error: '' })
  const closings = $derived({
    close: { title: tr('注销账号'), verb: tr('注销') },
    purge: { title: tr('删除账号及其内容'), verb: tr('删除') },
    merge: { title: tr('合并到其他账号'), verb: tr('合并') },
  })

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
      toast({ close: tr('账号已注销'), purge: tr('账号及其内容已删除'), merge: tr('已合并') }[kind])
      onclosed?.()
    } catch (err) {
      closing.error = err.status === 404 && kind === 'merge' ? tr('没有用户名为 {0} 的账号', closing.into) : err.message
    } finally {
      closing.busy = false
    }
  }

  const menu = $derived([
    ...(muted(user) ? [] : [{ value: 'mute', label: tr('禁言…') }]),
    ...(suspended(user) || user.id === session.user?.id ? [] : [{ value: 'suspend', label: tr('暂停账号…') }]),
    { value: 'logout', label: tr('退出所有登录') },
    ...(user.email_verified ? [] : [{ value: 'verify', label: tr('标记邮箱已验证') }]),
    ...(user.id === session.user?.id || user.role === 'admin'
      ? []
      : [
          { value: 'merge', label: tr('合并到其他账号…') },
          { value: 'close', label: tr('注销账号（保留内容）…') },
          { value: 'purge', label: tr('删除账号及其内容…') },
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
      toast(tr('已保存'))
    } catch (err) {
      editing.error = err.message
    } finally {
      editing.busy = false
    }
  }
</script>

{#if !user.anonymized}
  {#if suspended(user)}
    <button class="icon-btn row" class:wide aria-label={tr('恢复账号')} title={tr('恢复账号')} onclick={() => change({ suspended: false }, tr('已恢复账号'))}><Undo2 size={16} />{#if wide}{tr('恢复账号')}{/if}</button>
  {/if}
  {#if muted(user)}
    <button class="icon-btn row" class:wide aria-label={tr('解除禁言')} title={tr('解除禁言')} onclick={() => change({ mute_days: 0 }, tr('已解除禁言'))}><Volume2 size={16} />{#if wide}{tr('解除禁言')}{/if}</button>
  {/if}
  <button
    class="icon-btn row"
    class:wide
    aria-label={tr('编辑')}
    disabled={user.id === session.user?.id}
    title={user.id === session.user?.id ? tr('不能修改自己的角色') : tr('编辑角色和信任等级')}
    onclick={openEdit}><Pencil size={16} />{#if wide}{tr('编辑角色和信任等级')}{/if}</button
  >
  <Select icon={Ellipsis} label="{tr('处理')} {user.display_name}" action options={menu} onchange={act} />
{/if}

<Dialog bind:open={editing.open} title={tr('编辑「{0}」', user.display_name)}>
  <form onsubmit={saveEdit}>
    <div class="field">
      <span>{tr('角色')}</span>
      <Select label={tr('角色')} bind:value={editing.role} options={Object.entries(roles).map(([value, label]) => ({ value, label }))} />
    </div>
    <div class="field">
      <span>{tr('信任等级（0 为新用户；改动后系统不再自动调整）')}</span>
      <Select label={tr('信任等级')} bind:value={editing.trust} options={[0, 1, 2, 3, 4].map((value) => ({ value, label: tr('{0} 级', value) }))} />
    </div>
    {#if editing.error}
      <p class="error-text" role="alert">{editing.error}</p>
    {/if}
    <div class="actions">
      <button type="button" class="btn" onclick={() => (editing.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={editing.busy}>{editing.busy ? tr('保存中…') : tr('保存')}</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={limiting.open} title={limits[limiting.kind].title}>
  {#if limiting.kind === 'mute'}
    <p>{tr('禁言期间，「{0}」和其 Agent 不能发帖和回复，但可以登录和浏览。', user.display_name)}</p>
  {:else}
    <p>{tr('暂停期间，「{0}」不能登录，其 Agent 令牌也一并失效；已发布的内容保留。随时可以恢复。', user.display_name)}</p>
  {/if}
  <div class="field">
    <span>{tr('期限')}</span>
    <Select label={tr('期限')} value={limiting.days} options={durations} onchange={(days) => (limiting.days = days)} />
  </div>
  <label class="field">
    <span>{tr('原因（会显示给对方，可留空）')}</span>
    <input class="input" bind:value={limiting.reason} maxlength="500" />
  </label>
  {#if limiting.error}
    <p class="error-text" role="alert">{limiting.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (limiting.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={limiting.busy} onclick={limit}>{limiting.busy ? tr('处理中…') : limits[limiting.kind].verb}</button>
  </div>
</Dialog>

<Dialog bind:open={closing.open} title={closings[closing.kind].title}>
  {#if closing.kind === 'merge'}
    <p>{tr('「{0}」的帖子、回复、私信、点赞、收藏、关注、群组、Agent 令牌和 Webhook 都会转到下面的账号，然后注销这个账号。用于同一个人有两个账号的情况。', user.display_name)}</p>
    <label class="field">
      <span>{tr('合并到（用户名）')}</span>
      <input class="input" bind:value={closing.into} autocapitalize="none" />
    </label>
  {:else if closing.kind === 'purge'}
    <p>{tr('注销「{0}」，并删除其全部帖子、回复和私信。不能撤销。', user.display_name)}</p>
  {:else}
    <p>{tr('注销「{0}」。其帖子和回复保留，显示为「已注销用户」；个人信息、令牌和订阅都会删除。不能撤销。', user.display_name)}</p>
  {/if}
  {#if closing.error}
    <p class="error-text" role="alert">{closing.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (closing.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={closing.busy || (closing.kind === 'merge' && !closing.into.trim())} onclick={closeAccount}>
      {closing.busy ? tr('处理中…') : closings[closing.kind].verb}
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
