<script>
  import { tr } from '../lib/i18n.svelte.js'
  import Check from '@lucide/svelte/icons/check'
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
  import { agentPostOptions, commonIcons, isBrand } from '../lib/forums.js'

  // Only a top-level forum other than this one, which has no sub-forums of
  // its own, can take it in.
  const parentOptions = (self) => [
    { value: 0, label: tr('无（顶级版块）') },
    ...forums.items.filter((f) => !f.parent_id && f.id !== self?.id).map((f) => ({ value: f.id, label: f.name })),
  ]
  const hasChildren = (forum) => forums.items.some((f) => f.parent_id === forum.id)
  const groupOptions = $derived([{ value: 0, label: tr('不分组') }, ...forums.groups.map((g) => ({ value: g.id, label: g.name }))])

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
      toast(tr('版块已创建'))
    } catch (err) {
      toast(tr('版块已创建，但版主或可见度没有保存：') + err.message)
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
      toast(tr('顺序没有保存：') + err.message)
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
      toast(grouping.group ? tr('分组已修改') : tr('分组已添加'))
      await loadForums()
    } catch (err) {
      grouping.error = err.code === 'name_taken' ? tr('已经有同名的分组') : err.message
    } finally {
      grouping.busy = false
    }
  }

  async function removeGroup(group) {
    if (!window.confirm(tr('删除分组「{0}」？其中的版块会保留，改为不分组。', group.name))) return
    try {
      await api('DELETE', `/api/v1/forum-groups/${group.id}`)
      toast(tr('分组已删除'))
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
      toast(tr('版块已删除'))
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
      toast(tr('版主已更新'))
      await loadForums()
    } catch (err) {
      naming.error = err.status === 422 ? tr('有用户名不存在，请检查拼写') : err.message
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
  const iconLabel = (name) => (!name ? tr('默认（#）') : (commonIcons().find(([n]) => n === name)?.[1] ?? (isBrand(name) ? name.slice(6) : name)))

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

  let editor = $state({ open: false, id: null, name: '', description: '', parentId: 0, groupId: 0, color: '', icon: '', kbExcluded: false, agentPosts: 'on', childless: true, busy: false, error: '' })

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
      kbExcluded: !!forum.kb_excluded,
      agentPosts: forum.agent_posts ?? 'on',
      was: forum.agent_posts ?? 'on',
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
      kb_excluded: editor.kbExcluded,
    }
    // A sub-forum is listed under its parent, whatever its group.
    const group = editor.parentId ? 0 : editor.groupId
    try {
      await api('PATCH', `/api/v1/forums/${editor.id}`, { body: { ...body, group_id: group, ...(editor.childless ? { parent_id: editor.parentId } : {}) } })
      if (editor.agentPosts !== editor.was) await api('PUT', `/api/v1/forums/${editor.id}/agent-posts`, { body: { agent_posts: editor.agentPosts } })
      toast(tr('已保存'))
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
    title={tr('版块')}
    description={tr('子版块的帖子也会出现在上级版块的列表里。版块版主只管理这个版块及其子版块；管理员和全站版主管理所有版块。')}
    create={tr('新建版块')}
    oncreate={() => list?.add()}
  >
    {#snippet actions()}
      <button class="btn" onclick={() => editGroup()}><Plus size={16} />{tr('新建分组')}</button>
    {/snippet}
  </AdminToolbar>

  <p class="hint muted">
    {tr('拖动')} <GripVertical size={14} /> {tr('调整顺序，左侧栏按这里的顺序显示：版块拖进别的分组即换组，子版块在上级版块内调整，分组也可以整组拖动。')}{forums.groups.length
      ? tr('「新建版块」先建在未分组里，要直接建在某个分组，点分组右侧的 +。')
      : ''}
  </p>

  {#if forums.loading && forums.items.length === 0}
    <p class="muted">{tr('加载中…')}</p>
  {:else if forums.error}
    <p class="error-text">{tr('版块加载失败。')}<button class="btn small" onclick={loadForums}>{tr('重试')}</button></p>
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
  <div class="name">{tr('名称')}</div>
  <div class="slug">{tr('标识')}</div>
  <div class="desc">{tr('简介')}</div>
  <div class="mods">{tr('版主')}</div>
  <div class="access">{tr('可见度')}</div>
  <span class="row-actions"></span>
{/snippet}

{#snippet newRow(where)}
  <form class="draft" onsubmit={(event) => createForum(where, event)}>
    <button class="icon-btn row icon-pick" type="button" aria-label={tr('选择图标')} title={tr('图标')} onclick={() => chooseIcon(draft)}
      ><span style:color={draft.color || null}><ForumIcon name={draft.icon} size={16} /></span></button
    >
    <input class="input name" bind:value={draft.name} required maxlength="64" placeholder={where.sub ? tr('子版块名称') : tr('名称')} aria-label={tr('名称')} onkeydown={giveUp} oninput={changed} use:focus />
    <input
      class="input slug"
      bind:value={draft.slug}
      required
      maxlength="64"
      pattern={'[a-z0-9]+(-[a-z0-9]+)*'}
      title={tr('小写字母、数字，可用连字符分隔，例如 kernel 或 front-end；创建后不能修改')}
      placeholder={tr('如 kernel')}
      aria-label={tr('标识')}
      autocapitalize="none"
      onkeydown={giveUp}
      oninput={changed}
    />
    <input class="input desc" bind:value={draft.description} maxlength="500" placeholder={tr('可选')} aria-label={tr('简介')} onkeydown={giveUp} oninput={changed} />
    <div class="people">
      {#each draft.moderators as person, i (person.username)}
        <span class="chip" title="{person.display_name || person.username} @{person.username}"
          ><Avatar user={person} size={20} /><button type="button" class="off" aria-label="{tr('移除')} {person.display_name || person.username}" onclick={() => draft.moderators.splice(i, 1)}
            ><X size={11} /></button
          ></span
        >
      {/each}
      <UserPicker label={tr('添加版主')} placeholder={tr('搜索添加')} exclude={draft.moderators.map((p) => p.username)} onpick={(user) => addPerson(draft.moderators, user)} />
    </div>
    <span class="access"><Select label={tr('可见度')} bind:value={draft.access} options={accessOptions} /></span>
    <span class="row-actions">
      <button class="icon-btn row make" aria-label={tr('创建')} title={tr('创建（回车）')} disabled={draft.busy || !draft.name.trim() || !draft.slug.trim()}><Check size={16} /></button>
      <button class="icon-btn row" type="button" aria-label={tr('取消')} title={tr('取消（Esc）')} onclick={() => list?.done()}><X size={16} /></button>
    </span>
    {#if draft.error}<p class="error-text" role="alert">{draft.error}</p>{/if}
  </form>
{/snippet}

{#snippet forumRow(forum)}
  <span class="icon" style:color={forum.color || null}><ForumIcon name={forum.icon} size={16} /></span>
  <div class="name" class:child={!!forum.parent_id} title={forum.name}>{forum.name}</div>
  <code class="slug" title={forum.slug}>{forum.slug}</code>
  <div class="desc muted" title={forum.description}>{forum.description}</div>
  <div class="mods" title={forum.moderators.map((m) => `${m.display_name} @${m.username}`).join('，')}>
    {#each forum.moderators as m (m.id)}<span class="person"><Avatar user={m} size={20} />{m.display_name}</span>{/each}
  </div>
  <div class="access muted" title={summary(forum.permissions, groups) || tr('公开')}>{summary(forum.permissions, groups) || tr('公开')}</div>
  <span class="row-actions">
    <button class="icon-btn row" aria-label={tr('编辑')} title={tr('编辑')} onclick={() => openEditor(forum)}><Pencil size={16} /></button>
    <Select
      icon={Ellipsis}
      action
      label="{forum.name} {tr('的更多操作')}"
      disabled={exporting === forum.id}
      title={exporting === forum.id ? tr('导出中…') : tr('更多操作')}
      options={[
        ...(forum.parent_id ? [] : [{ value: 'sub', label: tr('新建子版块…') }]),
        { value: 'moderators', label: tr('版主…') },
        { value: 'access', label: tr('权限…') },
        { value: 'export', label: tr('导出为 Markdown') },
        { value: 'delete', label: tr('删除…') },
      ]}
      onchange={(action) => act(forum, action)}
    />
  </span>
{/snippet}

<Dialog bind:open={grouping.open} title={grouping.group ? tr('修改分组') : tr('新建分组')}>
  <form onsubmit={saveGroup}>
    <label class="field">
      <span>{tr('名称')}</span>
      <input class="input" bind:value={grouping.name} required maxlength="50" placeholder={tr('例如 技术交流')} />
    </label>
    {#if grouping.error}
      <p class="error-text" role="alert">{grouping.error}</p>
    {/if}
    <div class="actions end">
      <button class="btn" type="button" onclick={() => (grouping.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={grouping.busy || !grouping.name.trim()}>{grouping.busy ? tr('请稍候…') : tr('保存')}</button>
    </div>
  </form>
</Dialog>

<IconPicker bind:open={picking} value={picked?.icon ?? ''} onpick={pickIcon} />

<Dialog bind:open={editor.open} title={tr('编辑「{0}」', editor.name || tr('版块'))}>
  <form onsubmit={save}>
    <label class="field">
      <span>{tr('名称')}</span>
      <input class="input" bind:value={editor.name} required maxlength="64" placeholder={tr('例如 内核技术')} />
    </label>
    <label class="field">
      <span>{tr('简介（可选）')}</span>
      <input class="input" bind:value={editor.description} maxlength="500" />
    </label>
    {#if editor.childless}
      <div class="field">
        <span>{tr('上级版块')}</span>
        <Select label={tr('上级版块')} bind:value={editor.parentId} options={parentOptions({ id: editor.id })} />
      </div>
    {/if}
    {#if !editor.parentId}
      <div class="field">
        <span>{tr('分组')}</span>
        <Select label={tr('分组')} bind:value={editor.groupId} options={groupOptions} />
      </div>
    {/if}
    <div class="row2">
      <div class="field">
        <span>{tr('图标')}</span>
        <span class="icon-choice">
          <button class="btn" type="button" aria-label={tr('选择图标')} onclick={() => chooseIcon(editor)}
            ><span style:color={editor.color || null}><ForumIcon name={editor.icon} size={18} /></span>{iconLabel(editor.icon)}</button
          >
          {#if editor.icon}<button class="btn plain small" type="button" onclick={() => (editor.icon = '')}>{tr('默认')}</button>{/if}
        </span>
      </div>
      <div class="field">
        <span>{tr('颜色')}</span>
        <span class="color">
          <input type="color" aria-label={tr('颜色')} value={editor.color || '#6b6b70'} oninput={(event) => (editor.color = event.currentTarget.value)} />
          {#if editor.color}
            <code>{editor.color}</code>
            <button class="btn plain small" type="button" onclick={() => (editor.color = '')}>{tr('不用颜色')}</button>
          {:else}
            <span class="muted">{tr('未设置')}</span>
          {/if}
        </span>
      </div>
    </div>
    <div class="field">
      <span>{tr('Agent 发帖')}</span>
      <Select label={tr('Agent 发帖')} bind:value={editor.agentPosts} options={agentPostOptions} />
      <small class="muted agent-hint">{agentPostOptions.find((o) => o.value === editor.agentPosts)?.hint}{tr('。无论哪种，Agent 都有每日上限，和本版近几天的帖子重复会被拒绝。')}</small>
    </div>
    <label class="check">
      <input type="checkbox" bind:checked={editor.kbExcluded} />
      <span>{tr('本版帖子不入知识库')}<span class="muted">{tr('适合闲聊、灌水、测试版块。Agent 检索不到，站内搜索仍能找到；加精的帖子照常收录。')}</span></span>
    </label>
    {#if editor.error}
      <p class="error-text" role="alert">{editor.error}</p>
    {/if}
    <div class="actions end">
      <button class="btn" type="button" onclick={() => (editor.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={editor.busy || !editor.name.trim()}>
        {editor.busy ? tr('保存中…') : tr('保存')}
      </button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={naming.open} title={tr('「{0}」的版主', naming.forum?.name)}>
  <p class="muted">{tr('版主可以置顶、关闭、隐藏、锁定和移动这个版块')}{naming.forum?.parent_id ? '' : tr('及其子版块')}{tr('的帖子，编辑或删除其中的内容，并处理相关举报。管理员和全站版主本来就管理所有版块，不用列在这里。')}</p>
  {#if naming.people.length}
    <ul class="names">
      {#each naming.people as person, i (person.username)}
        <li>
          <span class="person"
            ><Avatar user={person} size={24} /><span class="who">{person.display_name || person.username}</span><span class="muted">@{person.username}</span></span
          >
          <button class="btn plain small" aria-label="{tr('移除')} {person.display_name || person.username}" onclick={() => naming.people.splice(i, 1)}>{tr('移除')}</button>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="muted">{tr('还没有指定版主。')}</p>
  {/if}
  <div class="add">
    <UserPicker label={tr('添加版主的用户名')} exclude={naming.people.map((p) => p.username)} onpick={(user) => addPerson(naming.people, user)} />
  </div>
  {#if naming.error}
    <p class="error-text" role="alert">{naming.error}</p>
  {/if}
  <div class="actions end">
    <button class="btn" onclick={() => (naming.open = false)}>{tr('取消')}</button>
    <button class="btn primary" disabled={naming.busy} onclick={saveModerators}>{naming.busy ? tr('保存中…') : tr('保存')}</button>
  </div>
</Dialog>

<ForumPermissions
  bind:open={access.open}
  forum={access.forum}
  {groups}
  onsaved={() => {
    toast(tr('权限已更新'))
    loadForums()
  }}
/>

<Dialog bind:open={removing.open} title={tr('删除版块')}>
  <p>{tr('确定删除「{0}」吗？只有空版块可以删除；版块里还有帖子时，请先把帖子移走或删除。', removing.forum?.name)}</p>
  {#if removing.error}
    <p class="error-text" role="alert">{removing.error}</p>
  {/if}
  <div class="actions end">
    <button class="btn" onclick={() => (removing.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={removing.busy} onclick={remove}>{removing.busy ? tr('删除中…') : tr('删除')}</button>
  </div>
</Dialog>

<style>
  .hint {
    max-width: 760px;
    margin: -4px 0 14px;
    font-size: var(--font-size-secondary, 12px);
  }

  .hint :global(svg) {
    vertical-align: -2px;
  }

  /* Each of a forum's columns: the row, the heading over it and the form a
     new one is filled in on all place them the same, as one line. */
  .icon {
    display: inline-flex;
    flex: none;
    width: 30px;
    justify-content: center;
    color: var(--muted);
  }

  .name {
    flex: 1 1 0;
    min-width: 0;
    overflow: hidden;
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* A sub-forum's name sits in from its parent's. */
  .name.child {
    padding-left: 18px;
  }

  .name.child::before {
    content: '↳';
    margin-right: 5px;
    color: var(--muted);
    font-weight: 400;
  }

  .slug {
    flex: none;
    width: 110px;
    overflow: hidden;
    color: var(--muted);
    font-weight: 400;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .desc {
    flex: 1 1 0;
    min-width: 0;
    overflow: hidden;
    font-size: var(--font-size-secondary, 13px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .mods {
    display: flex;
    flex: none;
    align-items: center;
    gap: 10px;
    width: 200px;
    overflow: hidden;
    font-size: var(--font-size-secondary, 13px);
    white-space: nowrap;
  }

  .access {
    flex: none;
    width: 120px;
    overflow: hidden;
    font-size: var(--font-size-secondary, 13px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .row-actions {
    display: flex;
    flex: none;
    align-items: center;
    gap: 2px;
    /* Two buttons' worth, so that the heading over them is placed too. */
    width: 62px;
  }

  /* Narrow, a forum keeps its name and its actions to the row. */
  @media (max-width: 899px) {
    .desc,
    .mods,
    .access {
      display: none;
    }
  }

  /* The form a forum is filled in on: an input in each column. */
  .draft {
    display: flex;
    flex: 1;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  .icon-pick {
    width: 30px;
    margin: 0;
  }

  .draft .input {
    height: 32px;
    padding: 0 8px;
    font-size: var(--font-size-input, 13px);
  }

  .draft .name,
  .draft .desc {
    font-weight: 400;
  }

  .draft .slug {
    color: var(--text);
    font-family: var(--mono);
  }

  .people {
    display: flex;
    flex: none;
    align-items: center;
    gap: 4px;
    width: 200px;
    min-width: 0;
  }

  .people :global(.input) {
    flex: 1 1 0;
    min-width: 60px;
  }

  .chip {
    position: relative;
    display: inline-flex;
    flex: none;
  }

  .off {
    position: absolute;
    top: -5px;
    right: -5px;
    display: inline-flex;
    padding: 1px;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--surface);
    color: var(--muted);
    cursor: pointer;
  }

  .off:hover {
    background: var(--tint);
    color: var(--text);
  }

  .make:not(:disabled) {
    color: var(--accent);
  }

  .draft .error-text {
    flex-basis: 100%;
    margin: 0 0 4px 36px;
  }

  .person {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  .person .who {
    font-weight: 600;
  }

  code {
    font-family: var(--mono);
    font-size: var(--font-size-secondary, 12px);
  }

  .agent-hint {
    display: block;
    margin-top: 4px;
    font-size: var(--font-size-secondary, 12px);
  }

  .check {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin-top: 4px;
  }

  .check input {
    margin-top: 3px;
  }

  .check .muted {
    display: block;
    font-size: 0.85em;
    margin-top: 2px;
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
