<script>
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import GripVertical from '@lucide/svelte/icons/grip-vertical'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash'
  import X from '@lucide/svelte/icons/x'
  import { api, download } from '../lib/api.js'
  import { forums, loadForums } from '../lib/feed.svelte.js'
  import AdminToolbar from './AdminToolbar.svelte'
  import ForumList from './ForumList.svelte'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import ForumPermissions from './ForumPermissions.svelte'
  import UserPicker from './UserPicker.svelte'
  import Avatar from './Avatar.svelte'
  import { preset, presets, summary } from '../lib/permissions.js'
  import { toast } from '../lib/ui.svelte.js'
  import ForumIcon from './ForumIcon.svelte'
  import IconPicker from './IconPicker.svelte'
  import { commonIcons, isBrand } from '../lib/forums.js'

  // Only a top-level forum other than this one, which has no sub-forums of
  // its own, can take it in.
  const parentOptions = (self) => [
    { value: 0, label: '无（顶级版块）' },
    ...forums.items.filter((f) => !f.parent_id && f.id !== self?.id).map((f) => ({ value: f.id, label: f.name })),
  ]
  const hasChildren = (forum) => forums.items.some((f) => f.parent_id === forum.id)
  const groupOptions = $derived([{ value: 0, label: '不分组' }, ...forums.groups.map((g) => ({ value: g.id, label: g.name }))])

  // A forum filled in in place in the list, last in its group or under its
  // parent, with all a row shows: its icon, who moderates it and who may
  // see it, as one of the presets; a private one has its groups chosen
  // once made.
  let list = $state()
  const fresh = () => ({ name: '', slug: '', description: '', icon: '', color: '', access: 'public', moderators: [], busy: false, error: '' })
  let draft = $state(fresh())
  const accessOptions = presets.filter((p) => p.key !== 'custom').map((p) => ({ value: p.key, label: p.label }))
  const focus = (node) => node.focus()
  const giveUp = (event) => event.key === 'Escape' && list?.done()
  // An error stands until what it is about is changed.
  const changed = () => (draft.error = '')

  async function createForum({ groupId, parentId }, event) {
    event.preventDefault()
    if (draft.busy) return
    draft.busy = true
    draft.error = ''
    let made
    try {
      made = await api('POST', '/api/v1/forums', {
        body: {
          name: draft.name.trim(),
          slug: draft.slug.trim(),
          description: draft.description.trim(),
          icon: draft.icon,
          color: draft.color,
          position: nextPosition,
          ...(parentId ? { parent_id: parentId } : groupId ? { group_id: groupId } : {}),
        },
      })
    } catch (err) {
      draft.error = err.message
      draft.busy = false
      return
    }
    // Made, it is in the list whatever else fails.
    const { moderators, access } = draft
    list?.done()
    try {
      if (moderators.length) await api('PUT', `/api/v1/forums/${made.id}/moderators`, { body: { usernames: moderators.map((p) => p.username) } })
      if (access !== 'public' && access !== 'private') await api('PUT', `/api/v1/forums/${made.id}/access`, { body: { permissions: preset(access) } })
      toast('版块已创建')
    } catch (err) {
      toast('版块已创建，但版主或可见度没有保存：' + err.message)
    }
    await loadForums()
    if (access === 'private') editAccess(forums.items.find((f) => f.id === made.id) ?? made)
  }

  // A new order from dragging, shown at once and saved whole; put back as
  // it was if saving fails.
  async function arrange({ groups: groupIds, forums: placed }) {
    const before = { items: forums.items, groups: forums.groups }
    const byId = new Map(forums.items.map((f) => [f.id, f]))
    forums.items = placed.map(({ id, group_id }, position) => ({ ...byId.get(id), position, group_id: group_id ?? undefined }))
    forums.groups = groupIds.map((id, position) => ({ ...forums.groups.find((g) => g.id === id), position }))
    try {
      await api('PUT', '/api/v1/forums/order', {
        body: { groups: groupIds, forums: placed.map(({ id, group_id }) => (group_id ? { id, group_id } : { id })) },
      })
    } catch (err) {
      Object.assign(forums, before)
      toast('顺序没有保存：' + err.message)
    }
  }

  // A group being added (group null) or changed.
  let grouping = $state({ open: false, group: null, name: '', busy: false, error: '' })
  const nextGroupPosition = $derived(Math.max(0, ...forums.groups.map((g) => g.position)) + 1)

  function editGroup(group = null) {
    grouping = { open: true, group, name: group?.name ?? '', busy: false, error: '' }
  }

  async function saveGroup(event) {
    event.preventDefault()
    if (grouping.busy) return
    grouping.busy = true
    grouping.error = ''
    // A new group goes last; groups are put in order by dragging.
    const body = { name: grouping.name.trim(), ...(grouping.group ? {} : { position: nextGroupPosition }) }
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

  // Adds a user to a list of people, once.
  function addPerson(people, user) {
    const name = user.username
    if (name && !people.some((p) => p.username.toLowerCase() === name.toLowerCase())) people.push({ id: 0, ...user })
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

  // Choosing the icon of the forum being edited or made: for is the one
  // the choice is written to. A brand brings its own colour, unless one was
  // set by hand.
  let picking = $state(false)
  let picked = $state(null)
  let brandColor = ''
  const iconLabel = (name) => (!name ? '默认（#）' : (commonIcons.find(([n]) => n === name)?.[1] ?? (isBrand(name) ? name.slice(6) : name)))

  function chooseIcon(target) {
    picked = target
    picking = true
  }

  function pickIcon({ name, hex }) {
    const to = picked
    if (hex && (!to.color || to.color === brandColor)) to.color = hex
    else if (!hex && to.color && to.color === brandColor) to.color = ''
    brandColor = hex
    to.icon = name
  }

  let editor = $state({ open: false, id: null, name: '', description: '', parentId: 0, groupId: 0, color: '', icon: '', childless: true, busy: false, error: '' })

  // New forums are filled in in place in the list; this edits one.
  function openEditor(forum) {
    editor = {
      open: true,
      id: forum.id,
      name: forum.name,
      description: forum.description,
      parentId: forum.parent_id ?? 0,
      groupId: forum.group_id ?? 0,
      color: forum.color ?? '',
      icon: forum.icon ?? '',
      childless: !hasChildren(forum),
      busy: false,
      error: '',
    }
  }

  async function save(event) {
    event.preventDefault()
    if (editor.busy) return
    editor.busy = true
    editor.error = ''
    const body = {
      name: editor.name.trim(),
      description: editor.description.trim(),
      color: editor.color,
      icon: editor.icon,
    }
    // A sub-forum is listed under its parent, whatever its group.
    const group = editor.parentId ? 0 : editor.groupId
    try {
      await api('PATCH', `/api/v1/forums/${editor.id}`, { body: { ...body, group_id: group, ...(editor.childless ? { parent_id: editor.parentId } : {}) } })
      toast('已保存')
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
    if (action === 'sub') list?.add({ parentId: forum.id })
    else if (action === 'moderators') nameModerators(forum)
    else if (action === 'access') editAccess(forum)
    else if (action === 'export') exportForum(forum)
    else if (action === 'delete') removing = { open: true, forum, busy: false, error: '' }
  }

</script>


<div class="forums">
  <AdminToolbar
    title="版块"
    description="子版块的帖子也会出现在上级版块的列表里。版块版主只管理这个版块及其子版块；管理员和全站版主管理所有版块。"
    create="新建版块"
    oncreate={() => list?.add()}
  />

  <div class="hint">
    <p class="muted">拖动 <GripVertical size={14} /> 调整顺序：版块拖到别的分组下即可换组，子版块在上级版块内调整，分组标题也可以拖动。左侧栏按这里的顺序显示。</p>
    <button class="btn" onclick={() => editGroup()}><Plus size={16} />新建分组</button>
  </div>

  {#if forums.loading && forums.items.length === 0}
    <p class="muted">加载中…</p>
  {:else if forums.error}
    <p class="error-text">版块加载失败。<button class="btn small" onclick={loadForums}>重试</button></p>
  {:else}
    <ForumList
      items={forums.items}
      groups={forums.groups}
      row={forumRow}
      {head}
      {newRow}
      onarrange={arrange}
      bind:this={list}
      onadd={() => (draft = fresh())}
      oneditgroup={editGroup}
      onremovegroup={removeGroup}
    />
  {/if}
</div>

{#snippet head()}
  <span class="icon"></span>
  <div class="main">版块</div>
  <div class="mods">版主</div>
  <div class="access">可见度</div>
  <span class="row-actions"></span>
{/snippet}

{#snippet newRow(where)}
  <form class="draft" onsubmit={(event) => createForum(where, event)}>
    <div class="line">
      <button class="btn icon-pick" type="button" aria-label="选择图标" title="图标" onclick={() => chooseIcon(draft)}
        ><span style:color={draft.color || null}><ForumIcon name={draft.icon} size={18} /></span></button
      >
      <input class="input name" bind:value={draft.name} required maxlength="64" placeholder={where.sub ? '子版块名称' : '版块名称，如 内核技术'} aria-label="名称" onkeydown={giveUp} oninput={changed} use:focus />
      <input
        class="input slug"
        bind:value={draft.slug}
        required
        maxlength="64"
        pattern={'[a-z0-9]+(-[a-z0-9]+)*'}
        title="小写字母、数字，可用连字符分隔，例如 kernel 或 front-end；创建后不能修改"
        placeholder="标识，如 kernel"
        aria-label="标识"
        autocapitalize="none"
        onkeydown={giveUp}
        oninput={changed}
      />
      <span class="choice"><Select label="可见度" bind:value={draft.access} options={accessOptions} /></span>
      <button class="btn primary small" disabled={draft.busy || !draft.name.trim() || !draft.slug.trim()}>{draft.busy ? '创建中…' : '创建'}</button>
      <button class="btn plain small" type="button" onclick={() => list?.done()}>取消</button>
    </div>
    <div class="line">
      <input class="input desc" bind:value={draft.description} maxlength="500" placeholder="简介（可选）" aria-label="简介" onkeydown={giveUp} oninput={changed} />
      <div class="people">
        {#each draft.moderators as person, i (person.username)}
          <span class="chip"
            ><Avatar user={person} size={18} />{person.display_name || person.username}<button type="button" class="off" aria-label="移除 {person.display_name || person.username}" onclick={() => draft.moderators.splice(i, 1)}
              ><X size={12} /></button
            ></span
          >
        {/each}
        <UserPicker label="添加版主" placeholder="版主：输入用户名搜索添加" exclude={draft.moderators.map((p) => p.username)} onpick={(user) => addPerson(draft.moderators, user)} />
      </div>
    </div>
    {#if draft.error}<p class="error-text" role="alert">{draft.error}</p>{/if}
  </form>
{/snippet}

{#snippet forumRow(forum)}
  <span class="icon" style:color={forum.color || null}><ForumIcon name={forum.icon} size={16} /></span>
  <div class="main">
    <div class="title">
      {forum.name}<code class="slug">{forum.slug}</code>{#if !forum.permissions.view.includes('everyone')}<span class="tag">不公开</span>{/if}
    </div>
    {#if forum.description}<div class="desc">{forum.description}</div>{/if}
  </div>
  <div class="mods" title="版主">
    {#each forum.moderators as m (m.id)}<span class="person" title="@{m.username}"><Avatar user={m} size={20} />{m.display_name}</span>{/each}
  </div>
  <div class="access muted" title="可见度">{summary(forum.permissions, groups) || '公开'}</div>
  <span class="row-actions">
    <button class="icon-btn row" aria-label="编辑" title="编辑" onclick={() => openEditor(forum)}><Pencil size={16} /></button>
    <Select
      icon={Ellipsis}
      action
      label="{forum.name} 的更多操作"
      disabled={exporting === forum.id}
      title={exporting === forum.id ? '导出中…' : '更多操作'}
      options={[
        ...(forum.parent_id ? [] : [{ value: 'sub', label: '新建子版块…' }]),
        { value: 'moderators', label: '版主…' },
        { value: 'access', label: '权限…' },
        { value: 'export', label: '导出为 Markdown' },
        { value: 'delete', label: '删除…' },
      ]}
      onchange={(action) => act(forum, action)}
    />
  </span>
{/snippet}

<Dialog bind:open={grouping.open} title={grouping.group ? '修改分组' : '新建分组'}>
  <form onsubmit={saveGroup}>
    <label class="field">
      <span>名称</span>
      <input class="input" bind:value={grouping.name} required maxlength="50" placeholder="例如 技术交流" />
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

<IconPicker bind:open={picking} value={picked?.icon ?? ''} onpick={pickIcon} />

<Dialog bind:open={editor.open} title={`编辑「${editor.name || '版块'}」`}>
  <form onsubmit={save}>
    <label class="field">
      <span>名称</span>
      <input class="input" bind:value={editor.name} required maxlength="64" placeholder="例如 内核技术" />
    </label>
    <label class="field">
      <span>简介（可选）</span>
      <input class="input" bind:value={editor.description} maxlength="500" />
    </label>
    {#if editor.childless}
      <div class="field">
        <span>上级版块</span>
        <Select label="上级版块" bind:value={editor.parentId} options={parentOptions({ id: editor.id })} />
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
          <button class="btn" type="button" aria-label="选择图标" onclick={() => chooseIcon(editor)}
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
      <button class="btn primary" disabled={editor.busy || !editor.name.trim()}>
        {editor.busy ? '保存中…' : '保存'}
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
    <UserPicker label="添加版主的用户名" exclude={naming.people.map((p) => p.username)} onpick={(user) => addPerson(naming.people, user)} />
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
  .hint {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    margin-bottom: 14px;
  }

  .hint p {
    font-size: 13px;
  }

  .hint p :global(svg) {
    vertical-align: -2px;
  }

  .hint .btn {
    flex: none;
    gap: 4px;
  }

  .icon {
    display: inline-flex;
    flex: none;
    width: 20px;
    justify-content: center;
    color: var(--muted);
  }

  .main {
    flex: 1;
    min-width: 0;
  }

  .slug {
    margin-left: 8px;
    color: var(--muted);
    font-weight: 400;
  }

  .access {
    flex: none;
    width: 160px;
    font-size: 13px;
  }

  .row-actions {
    display: flex;
    flex: none;
    align-items: center;
    gap: 2px;
    /* Two buttons' worth, so that the heading over them is placed too. */
    min-width: 62px;
  }

  /* The form a forum is filled in on, in two lines: what names it and who
     sees it, then what it is about and who moderates it. */
  .draft {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 8px;
    min-width: 0;
    padding: 4px 0;
  }

  .line {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .icon-pick {
    flex: none;
    width: 34px;
    padding: 0;
  }

  .draft .name {
    flex: 1 1 160px;
    min-width: 0;
  }

  .draft .slug {
    flex: 0 1 150px;
    min-width: 0;
    font-family: var(--mono);
  }

  .choice {
    flex: none;
    width: 112px;
  }

  .draft .desc {
    flex: 1 1 200px;
    min-width: 0;
  }

  .people {
    display: flex;
    flex: 1 1 260px;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  .people :global(.input) {
    flex: 1 1 160px;
    min-width: 0;
  }

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 2px 4px 2px 3px;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--surface);
    font-size: 12px;
  }

  .off {
    display: inline-flex;
    padding: 2px;
    border: 0;
    border-radius: 999px;
    background: none;
    color: var(--muted);
    cursor: pointer;
  }

  .off:hover {
    background: var(--tint);
    color: var(--text);
  }

  .draft .error-text {
    margin: 0;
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
    flex: none;
    flex-wrap: wrap;
    gap: 4px 12px;
    width: 200px;
    font-size: 13px;
  }

  /* Narrow, a forum keeps its name and its actions to the row. */
  @media (max-width: 899px) {
    .mods,
    .access {
      display: none;
    }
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
