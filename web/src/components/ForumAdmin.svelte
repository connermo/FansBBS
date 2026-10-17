<script>
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Pencil from '@lucide/svelte/icons/pencil'
  import { api, download } from '../lib/api.js'
  import { forums, loadForums } from '../lib/feed.svelte.js'
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import ForumPermissions from './ForumPermissions.svelte'
  import UserPicker from './UserPicker.svelte'
  import Avatar from './Avatar.svelte'
  import { summary } from '../lib/permissions.js'
  import { toast } from '../lib/ui.svelte.js'
  import ForumIcon from './ForumIcon.svelte'
  import IconPicker from './IconPicker.svelte'
  import { forumTree, commonIcons, isBrand } from '../lib/forums.js'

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

  // The moderators being chosen for a forum, saved all at once: users as
  // the picker and the forum give them.
  let naming = $state({ open: false, forum: null, people: [], adding: '', busy: false, error: '' })

  function nameModerators(forum) {
    naming = { open: true, forum, people: forum.moderators.map((m) => ({ ...m })), adding: '', busy: false, error: '' }
  }

  function addModerator(user) {
    const name = user.username
    if (name && !naming.people.some((p) => p.username.toLowerCase() === name.toLowerCase())) naming.people.push({ id: 0, ...user })
  }

  async function saveModerators() {
    naming.busy = true
    naming.error = ''
    try {
      await api('PUT', `/api/v1/forums/${naming.forum.id}/moderators`, { body: { usernames: naming.people.map((p) => p.username) } })
      naming.open = false
      toast('版主已更新')
      await loadForums()
    } catch (err) {
      naming.error = err.status === 422 ? '有用户名不存在，请检查拼写' : err.message
    } finally {
      naming.busy = false
    }
  }

  // Who may do what; groups are for their names.
  let access = $state({ open: false, forum: null })
  let groups = $state([])

  async function loadGroups() {
    try {
      groups = (await api('GET', '/api/v1/groups')).items
    } catch {
      // Groups then show by number.
    }
  }
  loadGroups()

  async function editAccess(forum) {
    await loadGroups()
    access = { open: true, forum }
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
  // Choosing the icon of the forum being edited. A brand brings its own
  // colour, unless one was set by hand.
  let picking = $state(false)
  let brandColor = ''
  const iconLabel = (name) => (!name ? '默认（#）' : (commonIcons.find(([n]) => n === name)?.[1] ?? (isBrand(name) ? name.slice(6) : name)))

  function pickIcon({ name, hex }) {
    if (hex && (!editor.color || editor.color === brandColor)) editor.color = hex
    else if (!hex && editor.color && editor.color === brandColor) editor.color = ''
    brandColor = hex
    editor.icon = name
  }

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
    { key: 'name', label: '名称', width: '200px' },
    { key: 'description', label: '简介' },
    { key: 'slug', label: '标识', width: '130px' },
    { key: 'position', label: '排序', width: '56px', align: 'right' },
    { key: 'moderators', label: '版主', width: '220px' },
    { key: 'access', label: '权限', width: '180px' },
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
    {#if key === 'name'}
      <div class="name" class:sub={forum.depth > 0}>
        <span class="icon" style:color={forum.color || null}><ForumIcon name={forum.icon} size={15} /></span>
        <div>
          <div class="title">{forum.name}{#if !forum.permissions.view.includes('everyone')}<span class="tag">不公开</span>{/if}</div>
        </div>
      </div>
    {:else if key === 'description'}
      {#if forum.description}<span class="desc">{forum.description}</span>{:else}<span class="muted">—</span>{/if}
    {:else if key === 'slug'}
      <code>{forum.slug}</code>
    {:else if key === 'position'}
      {forum.position}
    {:else if key === 'moderators'}
      {#if forum.moderators.length}
        <div class="mods">
          {#each forum.moderators as m (m.id)}<span class="person" title="@{m.username}"><Avatar user={m} size={20} />{m.display_name}</span>{/each}
        </div>
      {:else}<span class="muted">—</span>{/if}
    {:else if key === 'access'}
      {#if summary(forum.permissions, groups)}{summary(forum.permissions, groups)}{:else}<span class="muted">公开</span>{/if}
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

<IconPicker bind:open={picking} value={editor.icon} onpick={pickIcon} />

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
        <span class="icon-choice">
          <button class="btn" type="button" aria-label="选择图标" onclick={() => (picking = true)}
            ><span style:color={editor.color || null}><ForumIcon name={editor.icon} size={18} /></span>{iconLabel(editor.icon)}</button
          >
          {#if editor.icon}<button class="btn plain small" type="button" onclick={() => (editor.icon = '')}>默认</button>{/if}
        </span>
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
  {#if naming.people.length}
    <ul class="names">
      {#each naming.people as person, i (person.username)}
        <li>
          <span class="person"
            ><Avatar user={person} size={24} /><span class="who">{person.display_name || person.username}</span><span class="muted">@{person.username}</span></span
          >
          <button class="btn plain small" aria-label="移除 {person.display_name || person.username}" onclick={() => naming.people.splice(i, 1)}>移除</button>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="muted">还没有指定版主。</p>
  {/if}
  <div class="add">
    <UserPicker label="添加版主的用户名" exclude={naming.people.map((p) => p.username)} onpick={addModerator} />
  </div>
  {#if naming.error}
    <p class="error-text" role="alert">{naming.error}</p>
  {/if}
  <div class="actions end">
    <button class="btn" onclick={() => (naming.open = false)}>取消</button>
    <button class="btn primary" disabled={naming.busy} onclick={saveModerators}>{naming.busy ? '保存中…' : '保存'}</button>
  </div>
</Dialog>

<ForumPermissions
  bind:open={access.open}
  forum={access.forum}
  {groups}
  onsaved={() => {
    toast('权限已更新')
    loadForums()
  }}
/>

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

  .title {
    font-weight: 600;
  }

  .desc {
    color: var(--muted);
    font-size: 12px;
  }

  .mods {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
  }

  .person {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  .person .who {
    font-weight: 600;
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
    font-size: 12px;
  }

  .row2 {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }

  .narrow {
    width: 140px;
  }

  .icon-choice {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 34px;
  }

  .icon-choice .btn {
    gap: 8px;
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
