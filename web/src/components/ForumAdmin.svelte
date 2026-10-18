<script>
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash'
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
  import { forumSections, commonIcons, isBrand } from '../lib/forums.js'

  // Only a top-level forum other than this one, which has no sub-forums of
  // its own, can take it in.
  const parentOptions = (self) => [
    { value: 0, label: '无（顶级版块）' },
    ...forums.items.filter((f) => !f.parent_id && f.id !== self?.id).map((f) => ({ value: f.id, label: f.name })),
  ]
  const hasChildren = (forum) => forums.items.some((f) => f.parent_id === forum.id)
  const groupOptions = $derived([{ value: 0, label: '不分组' }, ...forums.groups.map((g) => ({ value: g.id, label: g.name }))])
  const groupName = (forum) => {
    const top = (forum.parent_id && forums.items.find((f) => f.id === forum.parent_id)) || forum
    return forums.groups.find((g) => g.id === top.group_id)?.name ?? ''
  }

  // A group being added (group null) or changed.
  let grouping = $state({ open: false, group: null, name: '', position: '', busy: false, error: '' })
  const nextGroupPosition = $derived(Math.max(0, ...forums.groups.map((g) => g.position)) + 1)

  function editGroup(group = null) {
    grouping = { open: true, group, name: group?.name ?? '', position: group?.position ?? '', busy: false, error: '' }
  }

  async function saveGroup(event) {
    event.preventDefault()
    if (grouping.busy) return
    grouping.busy = true
    grouping.error = ''
    const body = { name: grouping.name.trim(), position: grouping.position === '' ? nextGroupPosition : Number(grouping.position) }
    try {
      if (grouping.group) await api('PATCH', `/api/v1/forum-groups/${grouping.group.id}`, { body })
      else await api('POST', '/api/v1/forum-groups', { body })
      grouping.open = false
      toast(grouping.group ? '分组已修改' : '分组已添加')
      await loadForums()
    } catch (err) {
      grouping.error = err.code === 'name_taken' ? '已经有同名的分组' : err.message
    } finally {
      grouping.busy = false
    }
  }

  async function removeGroup(group) {
    if (!window.confirm(`删除分组「${group.name}」？其中的版块会保留，改为不分组。`)) return
    try {
      await api('DELETE', `/api/v1/forum-groups/${group.id}`)
      toast('分组已删除')
      await loadForums()
    } catch (err) {
      toast(err.message)
    }
  }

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

  let editor = $state({ open: false, id: null, name: '', slug: '', description: '', position: '', parentId: 0, groupId: 0, color: '', icon: '', childless: true, busy: false, error: '' })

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
          groupId: forum.group_id ?? 0,
          color: forum.color ?? '',
          icon: forum.icon ?? '',
          childless: !hasChildren(forum),
          busy: false,
          error: '',
        }
      : { open: true, id: null, name: '', slug: '', description: '', position: '', parentId: 0, groupId: 0, color: '', icon: '', childless: true, busy: false, error: '' }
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
    // A sub-forum is listed under its parent, whatever its group.
    const group = editor.parentId ? 0 : editor.groupId
    try {
      if (editor.id) {
        await api('PATCH', `/api/v1/forums/${editor.id}`, { body: { ...body, group_id: group, ...(editor.childless ? { parent_id: editor.parentId } : {}) } })
      } else {
        const placed = { ...(editor.parentId ? { parent_id: editor.parentId } : {}), ...(group ? { group_id: group } : {}) }
        await api('POST', '/api/v1/forums', { body: { ...body, slug: editor.slug.trim(), ...placed } })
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
    { key: 'group', label: '分组', width: '110px' },
    { key: 'description', label: '简介' },
    { key: 'slug', label: '标识', width: '130px' },
    { key: 'position', label: '排序', width: '56px', align: 'right' },
    { key: 'moderators', label: '版主', width: '220px' },
    { key: 'access', label: '权限', width: '180px' },
  ]
  // In the order the forum column shows them.
  const rows = $derived(forumSections(forums.items, forums.groups).flatMap(({ entries }) => entries.map(({ forum, depth }) => ({ ...forum, depth }))))
  const groupColumns = [
    { key: 'name', label: '分组' },
    { key: 'position', label: '排序', width: '56px', align: 'right' },
    { key: 'count', label: '版块', width: '80px', align: 'right' },
  ]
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
    {:else if key === 'group'}
      {#if groupName(forum)}{groupName(forum)}{:else}<span class="muted">—</span>{/if}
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

<div class="groups">
  <div class="head">
    <div>
      <h3>分组</h3>
      <p class="muted">左侧栏里，不分组的版块列在「版块」下，其余按分组各列在分组名下；子版块跟随上级版块。</p>
    </div>
    <button class="btn" onclick={() => editGroup()}><Plus size={16} />新建分组</button>
  </div>
  <DataTable label="版块分组" columns={groupColumns} rows={forums.groups} loading={forums.loading && forums.items.length === 0} empty="还没有分组。">
    {#snippet cell(group, key)}
      {#if key === 'name'}
        <span class="group-name">{group.name}</span>
      {:else if key === 'position'}
        {group.position}
      {:else if key === 'count'}
        {forums.items.filter((f) => !f.parent_id && f.group_id === group.id).length}
      {/if}
    {/snippet}
    {#snippet actions(group)}
      <button class="icon-btn row" aria-label="修改分组 {group.name}" title="修改" onclick={() => editGroup(group)}><Pencil size={16} /></button>
      <button class="icon-btn row danger" aria-label="删除分组 {group.name}" title="删除" onclick={() => removeGroup(group)}><Trash size={16} /></button>
    {/snippet}
  </DataTable>
</div>

<Dialog bind:open={grouping.open} title={grouping.group ? '修改分组' : '新建分组'}>
  <form onsubmit={saveGroup}>
    <label class="field">
      <span>名称</span>
      <input class="input" bind:value={grouping.name} required maxlength="50" placeholder="例如 技术交流" />
    </label>
    <label class="field">
      <span>排序（数字小的排前面{grouping.group ? '' : '，留空排在最后'}）</span>
      <input class="input narrow" type="number" step="1" bind:value={grouping.position} placeholder={String(nextGroupPosition)} required={!!grouping.group} />
    </label>
    {#if grouping.error}
      <p class="error-text" role="alert">{grouping.error}</p>
    {/if}
    <div class="actions end">
      <button class="btn" type="button" onclick={() => (grouping.open = false)}>取消</button>
      <button class="btn primary" disabled={grouping.busy || !grouping.name.trim()}>{grouping.busy ? '请稍候…' : '保存'}</button>
    </div>
  </form>
</Dialog>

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
    {#if !editor.parentId}
      <div class="field">
        <span>分组</span>
        <Select label="分组" bind:value={editor.groupId} options={groupOptions} />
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

  .groups {
    margin-top: 28px;
  }

  .groups .head {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 16px;
    margin-bottom: 10px;
  }

  .groups h3 {
    font-size: 14px;
    font-weight: 700;
  }

  .groups .head p {
    margin-top: 2px;
    font-size: 12px;
  }

  .groups .btn {
    flex: none;
    gap: 4px;
  }

  .group-name {
    font-weight: 600;
  }

  .actions.end {
    justify-content: flex-end;
    margin-top: 20px;
  }
</style>
