<script>
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Pencil from '@lucide/svelte/icons/pencil'
  import { api, download } from '../lib/api.js'
  import { forums, loadForums } from '../lib/feed.svelte.js'
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import UserPicker from './UserPicker.svelte'
  import { toast } from '../lib/ui.svelte.js'
  import { forumTree, forumIcons, iconOf } from '../lib/forums.js'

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

  // New forums go to the end unless a position is given.
  const nextPosition = $derived(Math.max(0, ...forums.items.map((f) => f.position)) + 1)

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

  function addModerator(user) {
    const name = user.username
    if (name && !naming.names.some((n) => n.toLowerCase() === name.toLowerCase())) naming.names.push(name)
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

  // The forum being made (id null) or changed, as a copy written back on
  // saving.
  let editor = $state({ open: false, id: null, name: '', slug: '', description: '', position: '', parentId: 0, color: '', icon: '', childless: true, busy: false, error: '' })

  function openEditor(forum = null) {
    editor = forum
      ? {
          open: true,
          id: forum.id,
          name: forum.name,
          slug: forum.slug,
          description: forum.description,
          position: forum.position,
          parentId: forum.parent_id ?? 0,
          color: forum.color ?? '',
          icon: forum.icon ?? '',
          childless: !hasChildren(forum),
          busy: false,
          error: '',
        }
      : { open: true, id: null, name: '', slug: '', description: '', position: '', parentId: 0, color: '', icon: '', childless: true, busy: false, error: '' }
  }

  async function save(event) {
    event.preventDefault()
    if (editor.busy) return
    editor.busy = true
    editor.error = ''
    const body = {
      name: editor.name.trim(),
      description: editor.description.trim(),
      position: editor.position === '' ? nextPosition : Number(editor.position),
      color: editor.color,
      icon: editor.icon,
    }
    try {
      if (editor.id) {
        await api('PATCH', `/api/v1/forums/${editor.id}`, { body: { ...body, ...(editor.childless ? { parent_id: editor.parentId } : {}) } })
      } else {
        await api('POST', '/api/v1/forums', { body: { ...body, slug: editor.slug.trim(), ...(editor.parentId ? { parent_id: editor.parentId } : {}) } })
      }
      toast(editor.id ? '已保存' : '版块已创建')
      editor.open = false
      await loadForums()
    } catch (err) {
      editor.error = err.message
    } finally {
      editor.busy = false
    }
  }

  // What the row's menu does.
  function act(forum, action) {
    if (action === 'moderators') nameModerators(forum)
    else if (action === 'access') editAccess(forum)
    else if (action === 'export') exportForum(forum)
    else if (action === 'delete') removing = { open: true, forum, busy: false, error: '' }
  }

  const columns = [
    { key: 'name', label: '名称' },
    { key: 'slug', label: '标识', width: '120px' },
    { key: 'position', label: '排序', width: '64px', align: 'right' },
    { key: 'moderators', label: '版主', width: '160px' },
    { key: 'access', label: '权限', width: '200px' },
  ]
  const rows = $derived(forumTree(forums.items).map(({ forum, depth }) => ({ ...forum, depth })))
</script>

<AdminToolbar
  title="版块"
  description="子版块的帖子也会出现在上级版块的列表里。版块版主只管理这个版块及其子版块；管理员和全站版主管理所有版块。"
  create="新建版块"
  oncreate={() => openEditor()}
/>

<DataTable
  label="版块"
  {columns}
  {rows}
  loading={forums.loading && forums.items.length === 0}
  error={forums.error}
  onretry={loadForums}
  empty="还没有版块。"
>
  {#snippet cell(forum, key)}
    {@const Icon = iconOf(forum)}
    {#if key === 'name'}
      <div class="name" class:sub={forum.depth > 0}>
        <span class="icon" style:color={forum.color || null}><Icon size={15} /></span>
        <div>
          <div class="title">{forum.name}{#if forum.everyone_access === 'none'}<span class="tag">不公开</span>{/if}</div>
          {#if forum.description}<div class="muted desc">{forum.description}</div>{/if}
        </div>
      </div>
    {:else if key === 'slug'}
      <code>{forum.slug}</code>
    {:else if key === 'position'}
      {forum.position}
    {:else if key === 'moderators'}
      {#if forum.moderators.length}{forum.moderators.map((m) => m.display_name).join('、')}{:else}<span class="muted">—</span>{/if}
    {:else if key === 'access'}
      {#if accessSummary(forum)}{accessSummary(forum)}{:else}<span class="muted">所有人可发帖</span>{/if}
    {/if}
  {/snippet}
  {#snippet actions(forum)}
    <button class="icon-btn row" aria-label="编辑" title="编辑" onclick={() => openEditor(forum)}><Pencil size={16} /></button>
    <Select
      icon={Ellipsis}
      action
      label="{forum.name} 的更多操作"
      disabled={exporting === forum.id}
      title={exporting === forum.id ? '导出中…' : '更多操作'}
      options={[
        { value: 'moderators', label: '版主…' },
        { value: 'access', label: '权限…' },
        { value: 'export', label: '导出为 Markdown' },
        { value: 'delete', label: '删除…' },
      ]}
      onchange={(action) => act(forum, action)}
    />
  {/snippet}
</DataTable>

<Dialog bind:open={editor.open} title={editor.id ? `编辑「${editor.name || '版块'}」` : '新建版块'}>
  <form onsubmit={save}>
    <label class="field">
      <span>名称</span>
      <input class="input" bind:value={editor.name} required maxlength="64" placeholder="例如 内核技术" />
    </label>
    {#if !editor.id}
      <label class="field">
        <span>标识（小写字母、数字和连字符，创建后不能修改）</span>
        <input
          class="input"
          bind:value={editor.slug}
          required
          maxlength="64"
          pattern={'[a-z0-9]+(-[a-z0-9]+)*'}
          title="小写字母、数字，可用连字符分隔，例如 kernel 或 front-end"
          placeholder="例如 kernel"
          autocapitalize="none"
        />
      </label>
    {/if}
    <label class="field">
      <span>简介（可选）</span>
      <input class="input" bind:value={editor.description} maxlength="500" />
    </label>
    <label class="field">
      <span>排序（数字小的排前面{editor.id ? '' : '，留空排在最后'}）</span>
      <input class="input narrow" type="number" step="1" bind:value={editor.position} placeholder={String(nextPosition)} required={!!editor.id} />
    </label>
    {#if editor.childless}
      <div class="field">
        <span>上级版块</span>
        <Select label="上级版块" bind:value={editor.parentId} options={parentOptions(editor.id ? { id: editor.id } : null)} />
      </div>
    {/if}
    <div class="row2">
      <div class="field">
        <span>图标</span>
        <Select label="图标" bind:value={editor.icon} options={iconOptions} />
      </div>
      <div class="field">
        <span>颜色</span>
        <span class="color">
          <input type="color" aria-label="颜色" value={editor.color || '#6b6b70'} oninput={(event) => (editor.color = event.currentTarget.value)} />
          {#if editor.color}
            <code>{editor.color}</code>
            <button class="btn plain small" type="button" onclick={() => (editor.color = '')}>不用颜色</button>
          {:else}
            <span class="muted">未设置</span>
          {/if}
        </span>
      </div>
    </div>
    {#if editor.error}
      <p class="error-text" role="alert">{editor.error}</p>
    {/if}
    <div class="actions end">
      <button class="btn" type="button" onclick={() => (editor.open = false)}>取消</button>
      <button class="btn primary" disabled={editor.busy || !editor.name.trim() || (!editor.id && !editor.slug.trim())}>
        {editor.busy ? '保存中…' : editor.id ? '保存' : '创建'}
      </button>
    </div>
  </form>
</Dialog>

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
  <div class="add">
    <UserPicker label="添加版主的用户名" exclude={naming.names} onpick={addModerator} />
  </div>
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
  .name {
    display: flex;
    align-items: flex-start;
    gap: 8px;
  }

  .name.sub {
    padding-left: 22px;
  }

  .icon {
    display: inline-flex;
    margin-top: 2px;
    color: var(--muted);
  }

  .icon[style] :global(svg) {
    color: inherit;
  }

  .title {
    font-weight: 600;
  }

  .desc {
    margin-top: 2px;
    font-size: 12px;
  }

  .tag {
    margin-left: 6px;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: 11px;
    font-weight: 600;
  }

  code {
    font-family: var(--mono);
    font-size: 13px;
  }

  .row2 {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }

  .narrow {
    width: 140px;
  }

  .color {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 34px;
  }

  .color input {
    width: 40px;
    height: 28px;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: none;
  }

  .names {
    margin: 0 0 12px;
    padding: 0;
    list-style: none;
  }

  .names li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 4px 0;
  }

  .level {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .add {
    display: flex;
    flex-direction: column;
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
