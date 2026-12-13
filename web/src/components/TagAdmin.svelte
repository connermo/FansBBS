<script>
  import { tr } from '../lib/i18n.svelte.js'
 import Field from './Field.svelte'
  // Tags and their groups, kept by moderators and administrators. Readers
  // find the tags in the forum column.
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash'
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { link } from '../lib/router.svelte.js'
  import { tags as postTags, loadTags as loadPostTags, tagPath } from '../lib/tags.svelte.js'
  import { tags as todoTags, loadTags as loadTodoTags } from '../lib/todo-tags.svelte.js'
  import { toast } from '../lib/ui.svelte.js'

  let { todo = false } = $props()
  const tags = $derived(todo ? todoTags : postTags)
  const loadTags = (options) => (todo ? loadTodoTags : loadPostTags)(options)
  const tagApi = (method, path, options) => api(method, todo ? path.replace('/api/v1/tag-groups','/api/v1/todo-label-groups').replace('/api/v1/tags','/api/v1/todo-labels') : path, options)
  loadTags({ again: true })

  const tagColumns = $derived([
    { key: 'name', label: tr('标签') },
    { key: 'group', label: tr('分组'), width: '160px' },
    { key: 'count', label: todo ? tr('待办数') : tr('帖子数'), width: '88px', align: 'right' },
  ])
  const groupColumns = $derived([
    { key: 'name', label: tr('分组') },
    { key: 'rule', label: tr('选用规则'), width: '220px' },
    { key: 'count', label: tr('标签数'), width: '88px', align: 'right' },
  ])
  const groupName = (id) => tags.groups.find((g) => g.id === id)?.name ?? ''
  const groupOptions = $derived([{ value: 0, label: tr('不分组') }, ...tags.groups.map((g) => ({ value: g.id, label: g.name }))])

  // One dialog adds or changes a tag; another adds or changes a group.
  let editing = $state({ open: false, tag: null, name: '', description: '', groupId: 0, busy: false, error: '' })
  let grouping = $state({ open: false, group: null, name: '', onePerPost: false, busy: false, error: '' })

  function editTag(tag = null) {
    editing = { open: true, tag, name: tag?.name ?? '', description: tag?.description ?? '', groupId: tag?.group_id ?? 0, busy: false, error: '' }
  }

  function editGroup(group = null) {
    grouping = { open: true, group, name: group?.name ?? '', onePerPost: group?.one_per_post ?? false, busy: false, error: '' }
  }

  async function saveTag(event) {
    event.preventDefault()
    editing.busy = true
    editing.error = ''
    const body = { name: editing.name.trim(), description: editing.description.trim() }
    try {
      if (editing.tag) await tagApi('PATCH', `/api/v1/tags/${editing.tag.id}`, { body: { ...body, group_id: editing.groupId } })
      else await tagApi('POST', '/api/v1/tags', { body: { ...body, ...(editing.groupId ? { group_id: editing.groupId } : {}) } })
      await loadTags({ again: true })
      editing.open = false
      toast(editing.tag ? tr('标签已修改') : tr('标签已添加'))
    } catch (err) {
      editing.error = err.code === 'name_taken' ? tr('已经有同名的标签') : err.message
    } finally {
      editing.busy = false
    }
  }

  async function removeTag(tag) {
    if (!window.confirm(tr('删除标签「{0}」？它会从所有{1}上去掉。', tag.name, todo ? tr('待办') : tr('帖子')))) return
    try {
      await tagApi('DELETE', `/api/v1/tags/${tag.id}`)
      await loadTags({ again: true })
      editing.open = false
      toast(tr('标签已删除'))
    } catch (err) {
      toast(err.message)
    }
  }

  async function saveGroup(event) {
    event.preventDefault()
    grouping.busy = true
    grouping.error = ''
    const body = { name: grouping.name.trim(), one_per_post: grouping.onePerPost }
    try {
      if (grouping.group) await tagApi('PATCH', `/api/v1/tag-groups/${grouping.group.id}`, { body })
      else await tagApi('POST', '/api/v1/tag-groups', { body })
      await loadTags({ again: true })
      grouping.open = false
      toast(grouping.group ? tr('分组已修改') : tr('分组已添加'))
    } catch (err) {
      grouping.error = err.code === 'name_taken' ? tr('已经有同名的分组') : err.message
    } finally {
      grouping.busy = false
    }
  }

  async function removeGroup(group) {
    if (!window.confirm(tr('删除分组「{0}」？其中的标签会保留，改为不分组。', group.name))) return
    try {
      await tagApi('DELETE', `/api/v1/tag-groups/${group.id}`)
      await loadTags({ again: true })
      grouping.open = false
      toast(tr('分组已删除'))
    } catch (err) {
      toast(err.message)
    }
  }
</script>

<AdminToolbar
  title={todo ? tr('待办标签') : tr('帖子标签')}
  description={todo ? tr('待办使用独立的分类、优先级和协作标签，与帖子标签分别管理。') : tr('作者发帖时从这里的标签里选用；读者在左侧栏按标签浏览帖子。分组用来归类标签，也可以限定每篇帖子只能选组里的一个，比如「已解决」「待解决」。')}
  create={tr('新建标签')}
  oncreate={() => editTag()}
/>

<DataTable label={tr('标签')} columns={tagColumns} rows={tags.items} loading={!tags.loaded && !tags.error} error={tags.error} onretry={() => loadTags({ again: true })} empty={todo ? tr('还没有待办标签。') : tr('还没有标签。新建一个，作者发帖时就可以选用。')}>
  {#snippet cell(tag, key)}
    {#if key === 'name'}
      {#if todo}<span class="name">#{tag.name}</span>{:else}<a class="name" href={tagPath(tag.name)} onclick={link}>#{tag.name}</a>{/if}
      {#if tag.description}<div class="muted desc">{tag.description}</div>{/if}
    {:else if key === 'group'}
      {groupName(tag.group_id) || '—'}
    {:else if key === 'count'}
      {todo ? (tag.todo_count || 0) : tag.post_count}
    {/if}
  {/snippet}
  {#snippet actions(tag)}
    <button class="icon-btn row" aria-label="{tr('修改标签')} {tag.name}" title={tr('修改')} onclick={() => editTag(tag)}><Pencil size={16} /></button>
    <button class="icon-btn row danger" aria-label="{tr('删除标签')} {tag.name}" title={tr('删除')} onclick={() => removeTag(tag)}><Trash size={16} /></button>
  {/snippet}
</DataTable>

<div class="groups">
  <div class="head">
    <h3>{tr('分组')}</h3>
    <button class="btn" onclick={() => editGroup()}><Plus size={16} />{tr('新建分组')}</button>
  </div>
  <DataTable label={tr('标签分组')} columns={groupColumns} rows={tags.groups} loading={!tags.loaded && !tags.error} empty={tr('还没有分组。')}>
    {#snippet cell(group, key)}
      {#if key === 'name'}
        <span class="name">{group.name}</span>
      {:else if key === 'rule'}
        {group.one_per_post ? tr('每{0}只能选其中一个', todo ? tr('个待办') : tr('篇帖子')) : tr('可以选多个')}
      {:else if key === 'count'}
        {tags.items.filter((t) => t.group_id === group.id).length}
      {/if}
    {/snippet}
    {#snippet actions(group)}
      <button class="icon-btn row" aria-label="{tr('修改分组')} {group.name}" title={tr('修改')} onclick={() => editGroup(group)}><Pencil size={16} /></button>
      <button class="icon-btn row danger" aria-label="{tr('删除分组')} {group.name}" title={tr('删除')} onclick={() => removeGroup(group)}><Trash size={16} /></button>
    {/snippet}
  </DataTable>
</div>

<Dialog bind:open={editing.open} title={editing.tag ? tr('修改标签') : tr('新建标签')}>
  <form onsubmit={saveTag}>
    <Field label={tr('名称')} hint={tr('不含空格，最多 30 个字符')} required>
     {#snippet children(attributes)}<input {...attributes} class="input" bind:value={editing.name} required maxlength="30" />{/snippet}
    </Field>
    <Field label={tr('说明（可留空）')}>
     {#snippet children(attributes)}<input {...attributes} class="input" bind:value={editing.description} maxlength="300" />{/snippet}
    </Field>
    <div class="field">
      <span>{tr('分组')}</span>
      <Select label={tr('分组')} bind:value={editing.groupId} options={groupOptions} />
    </div>
    {#if editing.error}
      <p class="error-text" role="alert">{editing.error}</p>
    {/if}
    <div class="actions">
      <button class="btn" type="button" onclick={() => (editing.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={editing.busy || !editing.name.trim()}>{editing.busy ? tr('请稍候…') : tr('保存')}</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={grouping.open} title={grouping.group ? tr('修改分组') : tr('新建分组')}>
  <form onsubmit={saveGroup}>
    <Field label={tr('名称')} required>
     {#snippet children(attributes)}<input {...attributes} class="input" bind:value={grouping.name} required maxlength="50" />{/snippet}
    </Field>
    <label class="check">
      <input type="checkbox" bind:checked={grouping.onePerPost} />
      {tr('每')}{todo ? tr('个待办') : tr('篇帖子')}{tr('只能选这个分组里的一个标签')}
    </label>
    {#if grouping.error}
      <p class="error-text" role="alert">{grouping.error}</p>
    {/if}
    <div class="actions">
      <button class="btn" type="button" onclick={() => (grouping.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={grouping.busy || !grouping.name.trim()}>{grouping.busy ? tr('请稍候…') : tr('保存')}</button>
    </div>
  </form>
</Dialog>

<style>
  .name {
    color: var(--text);
    font-weight: 600;
    text-decoration: none;
  }

  a.name:hover {
    text-decoration: underline;
  }

  .desc {
    margin-top: 2px;
    font-size: var(--font-size-secondary, 11px);
  }

  .groups {
    margin-top: 28px;
  }

  .groups .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 10px;
  }

  h3 {
    font-size: var(--font-size-body, 14px);
    font-weight: 700;
  }

  .groups .btn {
    gap: 4px;
  }

  .check {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }
</style>
