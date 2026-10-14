<script>
  import { api, download } from '../lib/api.js'
  import { forums, loadForums } from '../lib/feed.svelte.js'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import { toast } from '../lib/ui.svelte.js'
  import { forumTree, forumIcons, iconOf } from '../lib/forums.js'

  const blank = () => ({ name: '', slug: '', description: '', position: '', parentId: 0, color: '', icon: '' })

  const iconNames = {
    '': '默认（#）',
    hash: '井号',
    terminal: '终端',
    cpu: '芯片',
    monitor: '显示器',
    code: '代码',
    server: '服务器',
    book: '书',
    'message-circle': '对话',
    wrench: '扳手',
    shield: '盾牌',
    globe: '地球',
    cloud: '云',
    database: '数据库',
    gamepad: '游戏手柄',
    music: '音乐',
    camera: '相机',
    package: '软件包',
    bug: '虫子',
    lightbulb: '灯泡',
  }
  const iconOptions = ['', ...Object.keys(forumIcons)].map((value) => ({ value, label: iconNames[value] ?? value }))
  // Only a top-level forum other than this one, which has no sub-forums of
  // its own, can take it in.
  const parentOptions = (self) => [
    { value: 0, label: '无（顶级版块）' },
    ...forums.items.filter((f) => !f.parent_id && f.id !== self?.id).map((f) => ({ value: f.id, label: f.name })),
  ]
  const hasChildren = (forum) => forums.items.some((f) => f.parent_id === forum.id)

  let form = $state(blank())
  let creating = $state({ busy: false, error: '' })
  // The forum being edited, as a copy that is written back on save.
  let editing = $state(null)
  let saving = $state({ busy: false, error: '' })

  // New forums go to the end unless a position is given.
  const nextPosition = $derived(Math.max(0, ...forums.items.map((f) => f.position)) + 1)

  async function create(event) {
    event.preventDefault()
    if (creating.busy) return
    creating = { busy: true, error: '' }
    try {
      await api('POST', '/api/v1/forums', {
        body: {
          name: form.name.trim(),
          slug: form.slug.trim(),
          description: form.description.trim() || undefined,
          position: form.position === '' ? nextPosition : Number(form.position),
          ...(form.parentId ? { parent_id: form.parentId } : {}),
          color: form.color,
          icon: form.icon,
        },
      })
      form = blank()
      toast('版块已创建')
      await loadForums()
    } catch (err) {
      creating.error = err.message
    } finally {
      creating.busy = false
    }
  }

  let removing = $state({ open: false, forum: null, busy: false, error: '' })

  async function remove() {
    removing.busy = true
    removing.error = ''
    try {
      await api('DELETE', `/api/v1/forums/${removing.forum.id}`)
      removing.open = false
      toast('版块已删除')
      await loadForums()
    } catch (err) {
      removing.error = err.message
    } finally {
      removing.busy = false
    }
  }

  // The moderators being chosen for a forum, saved all at once.
  let naming = $state({ open: false, forum: null, names: [], adding: '', busy: false, error: '' })

  function nameModerators(forum) {
    naming = { open: true, forum, names: forum.moderators.map((m) => m.username), adding: '', busy: false, error: '' }
  }

  function addModerator(event) {
    event.preventDefault()
    const name = naming.adding.trim().replace(/^@/, '')
    if (name && !naming.names.some((n) => n.toLowerCase() === name.toLowerCase())) naming.names.push(name)
    naming.adding = ''
  }

  async function saveModerators() {
    naming.busy = true
    naming.error = ''
    try {
      await api('PUT', `/api/v1/forums/${naming.forum.id}/moderators`, { body: { usernames: naming.names } })
      naming.open = false
      toast('版主已更新')
      await loadForums()
    } catch (err) {
      naming.error = err.status === 422 ? '有用户名不存在，请检查拼写' : err.message
    } finally {
      naming.busy = false
    }
  }

  // Who may read, reply and post: everyone at one level, some groups at
  // their own.
  const everyoneLevels = [
    { value: 'post', label: '所有人可以发帖和回复' },
    { value: 'reply', label: '所有人可以回复，不能发帖' },
    { value: 'read', label: '所有人只能阅读' },
    { value: 'none', label: '不公开，只有下面的群组和版主能看到' },
  ]
  const groupLevels = [
    { value: 'read', label: '可以阅读' },
    { value: 'reply', label: '可以回复' },
    { value: 'post', label: '可以发帖' },
  ]
  const levelNames = { none: '不公开', read: '只读', reply: '可回复', post: '可发帖' }
  let access = $state({ open: false, forum: null, everyone: 'post', groups: [], all: [], busy: false, error: '' })

  async function editAccess(forum) {
    access = {
      open: true,
      forum,
      everyone: forum.everyone_access,
      groups: forum.group_access.map((g) => ({ group_id: g.group_id, level: g.level })),
      all: [],
      busy: false,
      error: '',
    }
    try {
      access.all = (await api('GET', '/api/v1/groups')).items
    } catch (err) {
      access.error = err.message
    }
  }

  const groupName = (id) => access.all.find((g) => g.id === id)?.name ?? `#${id}`

  async function saveAccess() {
    access.busy = true
    access.error = ''
    try {
      await api('PUT', `/api/v1/forums/${access.forum.id}/access`, {
        body: { everyone_access: access.everyone, group_access: access.groups },
      })
      access.open = false
      toast('权限已更新')
      await loadForums()
    } catch (err) {
      access.error = err.message
    } finally {
      access.busy = false
    }
  }

  // One line that says who may do what, for the list.
  function accessSummary(forum) {
    if (forum.everyone_access === 'post' && forum.group_access.length === 0) return ''
    const groups = forum.group_access.map((g) => `${g.group_name}${levelNames[g.level]}`)
    return [`所有人${levelNames[forum.everyone_access]}`, ...groups].join('，')
  }

  let exporting = $state(null)

  async function exportForum(forum) {
    exporting = forum.id
    try {
      await download(`/api/v1/forums/${forum.id}/export`, `${forum.slug}.zip`)
    } catch (err) {
      toast(err.message)
    } finally {
      exporting = null
    }
  }

  function edit(forum) {
    editing = {
      id: forum.id,
      name: forum.name,
      description: forum.description,
      position: forum.position,
      parentId: forum.parent_id ?? 0,
      color: forum.color ?? '',
      icon: forum.icon ?? '',
      childless: !hasChildren(forum),
    }
    saving = { busy: false, error: '' }
  }

  async function save(event) {
    event.preventDefault()
    if (saving.busy) return
    saving = { busy: true, error: '' }
    try {
      await api('PATCH', `/api/v1/forums/${editing.id}`, {
        body: {
          name: editing.name.trim(),
          description: editing.description.trim(),
          position: Number(editing.position),
          ...(editing.childless ? { parent_id: editing.parentId } : {}),
          color: editing.color,
          icon: editing.icon,
        },
      })
      editing = null
      toast('已保存')
      await loadForums()
    } catch (err) {
      saving.error = err.message
    } finally {
      saving.busy = false
    }
  }
</script>

<!-- Where a forum sits and how it looks, in both forms. -->
{#snippet placement(target, self)}
  {#if !self || target.childless}
    <div class="field">
      <span>上级版块（子版块的帖子也会出现在上级版块的列表里）</span>
      <Select label="上级版块" bind:value={target.parentId} options={parentOptions(self)} />
    </div>
  {/if}
  <div class="field">
    <span>图标</span>
    <Select label="图标" bind:value={target.icon} options={iconOptions} />
  </div>
  <div class="field">
    <span>颜色</span>
    <span class="color">
      <input type="color" aria-label="颜色" value={target.color || '#6b6b70'} oninput={(event) => (target.color = event.currentTarget.value)} />
      {#if target.color}
        <code>{target.color}</code>
        <button class="btn plain small" type="button" onclick={() => (target.color = '')}>不用颜色</button>
      {:else}
        <span class="muted">未设置</span>
      {/if}
    </span>
  </div>
{/snippet}

  <h2>添加版块</h2>
  <form class="create" onsubmit={create}>
    <label class="field">
      <span>名称</span>
      <input class="input" bind:value={form.name} required maxlength="64" placeholder="例如 内核技术" />
    </label>
    <label class="field">
      <span>标识（小写字母、数字和连字符，创建后不能修改）</span>
      <input
        class="input"
        bind:value={form.slug}
        required
        maxlength="64"
        pattern={'[a-z0-9]+(-[a-z0-9]+)*'}
        title="小写字母、数字，可用连字符分隔，例如 kernel 或 front-end"
        placeholder="例如 kernel"
        autocapitalize="none"
      />
    </label>
    <label class="field">
      <span>简介（可选）</span>
      <input class="input" bind:value={form.description} maxlength="500" />
    </label>
    <label class="field">
      <span>排序（数字小的排前面，留空排在最后）</span>
      <input class="input narrow" type="number" step="1" bind:value={form.position} placeholder={String(nextPosition)} />
    </label>
    {@render placement(form, null)}
    {#if creating.error}
      <p class="error-text" role="alert">{creating.error}</p>
    {/if}
    <button class="btn primary" disabled={creating.busy || !form.name.trim() || !form.slug.trim()}>
      {creating.busy ? '创建中…' : '添加版块'}
    </button>
  </form>

  <h2>现有版块</h2>
  {#if forums.loading && forums.items.length === 0}
    <p class="muted" aria-busy="true">加载中…</p>
  {:else if forums.error}
    <p class="muted">{forums.error.message} <button class="btn small" onclick={loadForums}>重试</button></p>
  {:else if forums.items.length === 0}
    <p class="muted">还没有版块。</p>
  {:else}
    <ul>
      {#each forumTree(forums.items) as { forum, depth } (forum.id)}
        {@const Icon = iconOf(forum)}
        <li class:sub={depth > 0}>
          {#if editing?.id === forum.id}
            <form class="edit" onsubmit={save}>
              <label class="field">
                <span>名称</span>
                <input class="input" bind:value={editing.name} required maxlength="64" />
              </label>
              <label class="field">
                <span>简介</span>
                <input class="input" bind:value={editing.description} maxlength="500" />
              </label>
              <label class="field">
                <span>排序</span>
                <input class="input narrow" type="number" step="1" bind:value={editing.position} required />
              </label>
              {@render placement(editing, forum)}
              {#if saving.error}
                <p class="error-text" role="alert">{saving.error}</p>
              {/if}
              <div class="actions">
                <button class="btn small" type="button" onclick={() => (editing = null)}>取消</button>
                <button class="btn primary small" disabled={saving.busy || !editing.name.trim()}>
                  {saving.busy ? '保存中…' : '保存'}
                </button>
              </div>
            </form>
          {:else}
            <div class="main">
              <div class="name"><span class="icon" style:color={forum.color || null}><Icon size={15} /></span>{forum.name}</div>
              <div class="detail">
                <code>{forum.slug}</code>
                <span>排序 {forum.position}</span>
                {#if forum.description}<span>{forum.description}</span>{/if}
                {#if forum.moderators.length}<span>版主 {forum.moderators.map((m) => m.display_name).join('、')}</span>{/if}
                {#if accessSummary(forum)}<span>权限：{accessSummary(forum)}</span>{/if}
              </div>
            </div>
            <button class="btn small" disabled={exporting === forum.id} title="把这个版块的帖子打包成 Markdown 文件下载" onclick={() => exportForum(forum)}>
              {exporting === forum.id ? '导出中…' : '导出'}
            </button>
            <button class="btn small" onclick={() => nameModerators(forum)}>版主</button>
            <button class="btn small" onclick={() => editAccess(forum)}>权限</button>
            <button class="btn small" onclick={() => edit(forum)}>编辑</button>
            <button class="btn small" onclick={() => (removing = { open: true, forum, busy: false, error: '' })}>删除</button>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}

<Dialog bind:open={naming.open} title="「{naming.forum?.name}」的版主">
  <p class="muted">版主可以置顶、关闭、隐藏、锁定和移动这个版块{naming.forum?.parent_id ? '' : '及其子版块'}的帖子，编辑或删除其中的内容，并处理相关举报。管理员和全站版主本来就管理所有版块，不用列在这里。</p>
  {#if naming.names.length}
    <ul class="names">
      {#each naming.names as name, i (name)}
        <li>
          <span>@{name}</span>
          <button class="btn plain small" aria-label="移除 {name}" onclick={() => naming.names.splice(i, 1)}>移除</button>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="muted">还没有指定版主。</p>
  {/if}
  <form class="add" onsubmit={addModerator}>
    <input class="input" bind:value={naming.adding} placeholder="用户名" aria-label="添加版主的用户名" autocapitalize="none" />
    <button class="btn" disabled={!naming.adding.trim()}>添加</button>
  </form>
  {#if naming.error}
    <p class="error-text" role="alert">{naming.error}</p>
  {/if}
  <div class="actions end">
    <button class="btn" onclick={() => (naming.open = false)}>取消</button>
    <button class="btn primary" disabled={naming.busy} onclick={saveModerators}>{naming.busy ? '保存中…' : '保存'}</button>
  </div>
</Dialog>

<Dialog bind:open={access.open} title="「{access.forum?.name}」的权限" wide>
  <p class="muted">每个人的权限取下面适用的最高一级。未登录的访客最多只能阅读。版主和管理员不受限制。{access.forum?.parent_id
      ? '看不到上级版块的人也看不到这个子版块。'
      : ''}</p>
  <div class="field">
    <span>所有人</span>
    <Select label="所有人的权限" bind:value={access.everyone} options={everyoneLevels} />
  </div>
  <div class="field">
    <span>群组</span>
    {#if access.groups.length === 0}
      <p class="muted">没有单独给群组的权限。</p>
    {:else}
      <ul class="names">
        {#each access.groups as entry, i (entry.group_id)}
          <li>
            <span>{groupName(entry.group_id)}</span>
            <span class="level">
              <Select small label="{groupName(entry.group_id)} 的权限" bind:value={entry.level} options={groupLevels} />
              <button class="btn plain small" aria-label="移除 {groupName(entry.group_id)}" onclick={() => access.groups.splice(i, 1)}>移除</button>
            </span>
          </li>
        {/each}
      </ul>
    {/if}
    {#if access.all.some((g) => !access.groups.some((e) => e.group_id === g.id))}
      <Select
        small
        action
        label="添加群组"
        placeholder="+ 添加群组"
        options={access.all.filter((g) => !access.groups.some((e) => e.group_id === g.id)).map((g) => ({ value: g.id, label: g.name }))}
        onchange={(id) => access.groups.push({ group_id: id, level: 'post' })}
      />
    {:else if access.all.length === 0}
      <p class="muted">还没有群组，可以在「群组」页创建。</p>
    {/if}
  </div>
  {#if access.error}
    <p class="error-text" role="alert">{access.error}</p>
  {/if}
  <div class="actions end">
    <button class="btn" onclick={() => (access.open = false)}>取消</button>
    <button class="btn primary" disabled={access.busy} onclick={saveAccess}>{access.busy ? '保存中…' : '保存'}</button>
  </div>
</Dialog>

<Dialog bind:open={removing.open} title="删除版块">
  <p>确定删除「{removing.forum?.name}」吗？只有空版块可以删除；版块里还有帖子时，请先把帖子移走或删除。</p>
  {#if removing.error}
    <p class="error-text" role="alert">{removing.error}</p>
  {/if}
  <div class="actions end">
    <button class="btn" onclick={() => (removing.open = false)}>取消</button>
    <button class="btn danger" disabled={removing.busy} onclick={remove}>{removing.busy ? '删除中…' : '删除'}</button>
  </div>
</Dialog>

<style>
  .names {
    margin: 0 0 12px;
  }

  .names li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 4px 0;
    border: 0;
  }

  .level {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .add {
    display: flex;
    gap: 8px;
  }

  .add .input {
    flex: 1;
  }

  li.sub {
    padding-left: 24px;
  }

  .icon {
    display: inline-flex;
    margin-right: 6px;
    color: var(--muted);
    vertical-align: -2px;
  }

  .color {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .color input {
    width: 40px;
    height: 28px;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: none;
  }

  h2 {
    margin: 20px 0 12px;
    font-size: 15px;
  }

  h2:first-child {
    margin-top: 0;
  }

  .create,
  .edit {
    max-width: 420px;
  }

  .edit {
    flex: 1;
  }

  .narrow {
    width: 120px;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 12px 0;
    border-top: 1px solid var(--border);
  }

  .main {
    flex: 1;
    min-width: 0;
  }

  .name {
    font-weight: 600;
  }

  .detail {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
    color: var(--muted);
    font-size: 13px;
  }

  .detail code {
    font-family: var(--mono);
  }

  .actions {
    display: flex;
    gap: 8px;
  }

  .actions.end {
    justify-content: flex-end;
    margin-top: 20px;
  }
</style>
