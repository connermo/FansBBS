<script>
  // Every tag, by group, with how many posts carry it. Moderators keep the
  // list here too.
  import Dialog from './Dialog.svelte'
  import Page from './Page.svelte'
  import Select from './Select.svelte'
  import { api } from '../lib/api.js'
  import { link } from '../lib/router.svelte.js'
  import { isStaff } from '../lib/session.svelte.js'
  import { tags, loadTags, tagPath } from '../lib/tags.svelte.js'
  import { toast } from '../lib/ui.svelte.js'

  loadTags({ again: true })

  // Grouped tags first, by group name; then those in no group.
  const sections = $derived([
    ...tags.groups.map((g) => ({ group: g, items: tags.items.filter((t) => t.group_id === g.id) })),
    { group: null, items: tags.items.filter((t) => !t.group_id || !tags.groups.some((g) => g.id === t.group_id)) },
  ].filter((s) => s.items.length > 0 || s.group))

  const groupOptions = $derived([{ value: 0, label: '不分组' }, ...tags.groups.map((g) => ({ value: g.id, label: g.name }))])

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
      if (editing.tag) await api('PATCH', `/api/v1/tags/${editing.tag.id}`, { body: { ...body, group_id: editing.groupId } })
      else await api('POST', '/api/v1/tags', { body: { ...body, ...(editing.groupId ? { group_id: editing.groupId } : {}) } })
      await loadTags({ again: true })
      editing.open = false
      toast(editing.tag ? '标签已修改' : '标签已添加')
    } catch (err) {
      editing.error = err.code === 'name_taken' ? '已经有同名的标签' : err.message
    } finally {
      editing.busy = false
    }
  }

  async function removeTag() {
    if (!window.confirm(`删除标签「${editing.tag.name}」？它会从所有帖子上去掉。`)) return
    try {
      await api('DELETE', `/api/v1/tags/${editing.tag.id}`)
      await loadTags({ again: true })
      editing.open = false
      toast('标签已删除')
    } catch (err) {
      editing.error = err.message
    }
  }

  async function saveGroup(event) {
    event.preventDefault()
    grouping.busy = true
    grouping.error = ''
    const body = { name: grouping.name.trim(), one_per_post: grouping.onePerPost }
    try {
      if (grouping.group) await api('PATCH', `/api/v1/tag-groups/${grouping.group.id}`, { body })
      else await api('POST', '/api/v1/tag-groups', { body })
      await loadTags({ again: true })
      grouping.open = false
      toast(grouping.group ? '分组已修改' : '分组已添加')
    } catch (err) {
      grouping.error = err.code === 'name_taken' ? '已经有同名的分组' : err.message
    } finally {
      grouping.busy = false
    }
  }

  async function removeGroup() {
    if (!window.confirm(`删除分组「${grouping.group.name}」？其中的标签会保留，改为不分组。`)) return
    try {
      await api('DELETE', `/api/v1/tag-groups/${grouping.group.id}`)
      await loadTags({ again: true })
      grouping.open = false
      toast('分组已删除')
    } catch (err) {
      grouping.error = err.message
    }
  }
</script>

<Page title="标签">
  {#if isStaff()}
    <div class="tools">
      <button class="btn small" onclick={() => editTag()}>新建标签</button>
      <button class="btn small" onclick={() => editGroup()}>新建分组</button>
    </div>
  {/if}
  {#if !tags.loaded && !tags.error}
    <p class="muted" aria-busy="true">加载中…</p>
  {:else if tags.error}
    <p class="muted">{tags.error.message} <button class="btn small" onclick={() => loadTags({ again: true })}>重试</button></p>
  {:else if tags.items.length === 0 && tags.groups.length === 0}
    <p class="muted">还没有标签。{isStaff() ? '新建一个，作者发帖时就可以选用。' : ''}</p>
  {:else}
    {#each sections as section (section.group?.id ?? 0)}
      <section>
        <h2>
          {section.group ? section.group.name : tags.groups.length ? '未分组' : '全部标签'}
          {#if section.group?.one_per_post}<span class="muted note">每篇帖子只能选其中一个</span>{/if}
          {#if section.group && isStaff()}<button class="btn plain small" onclick={() => editGroup(section.group)}>修改</button>{/if}
        </h2>
        <ul>
          {#each section.items as tag (tag.id)}
            <li>
              <a href={tagPath(tag.name)} onclick={link}><span class="name">#{tag.name}</span><span class="count">{tag.post_count}</span></a>
              {#if tag.description}<span class="desc">{tag.description}</span>{/if}
              {#if isStaff()}<button class="btn plain small" aria-label="修改标签 {tag.name}" onclick={() => editTag(tag)}>修改</button>{/if}
            </li>
          {:else}
            <li class="muted">这个分组里还没有标签。</li>
          {/each}
        </ul>
      </section>
    {/each}
  {/if}
</Page>

<Dialog bind:open={editing.open} title={editing.tag ? '修改标签' : '新建标签'}>
  <form onsubmit={saveTag}>
    <label class="field">
      <span>名称（不含空格，最多 30 个字符）</span>
      <input class="input" bind:value={editing.name} required maxlength="30" />
    </label>
    <label class="field">
      <span>说明（可留空）</span>
      <input class="input" bind:value={editing.description} maxlength="300" />
    </label>
    <div class="field">
      <span>分组</span>
      <Select label="分组" bind:value={editing.groupId} options={groupOptions} />
    </div>
    {#if editing.error}
      <p class="error-text" role="alert">{editing.error}</p>
    {/if}
    <div class="actions">
      {#if editing.tag}<button class="btn plain danger-text" type="button" onclick={removeTag}>删除</button>{/if}
      <span class="spacer"></span>
      <button class="btn" type="button" onclick={() => (editing.open = false)}>取消</button>
      <button class="btn primary" disabled={editing.busy || !editing.name.trim()}>{editing.busy ? '请稍候…' : '保存'}</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={grouping.open} title={grouping.group ? '修改分组' : '新建分组'}>
  <form onsubmit={saveGroup}>
    <label class="field">
      <span>名称</span>
      <input class="input" bind:value={grouping.name} required maxlength="50" />
    </label>
    <label class="check">
      <input type="checkbox" bind:checked={grouping.onePerPost} />
      每篇帖子只能选这个分组里的一个标签
    </label>
    {#if grouping.error}
      <p class="error-text" role="alert">{grouping.error}</p>
    {/if}
    <div class="actions">
      {#if grouping.group}<button class="btn plain danger-text" type="button" onclick={removeGroup}>删除</button>{/if}
      <span class="spacer"></span>
      <button class="btn" type="button" onclick={() => (grouping.open = false)}>取消</button>
      <button class="btn primary" disabled={grouping.busy || !grouping.name.trim()}>{grouping.busy ? '请稍候…' : '保存'}</button>
    </div>
  </form>
</Dialog>

<style>
  .tools {
    display: flex;
    gap: 8px;
    margin-bottom: 20px;
  }

  section + section {
    margin-top: 28px;
  }

  h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 10px;
    font-size: 15px;
  }

  .note {
    font-size: 12px;
    font-weight: normal;
  }

  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 4px 4px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  li.muted {
    border: 0;
    padding: 0;
  }

  li a {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--text);
    text-decoration: none;
  }

  li a:hover .name {
    text-decoration: underline;
  }

  .name {
    font-weight: 600;
  }

  .count {
    color: var(--muted);
    font-size: 12px;
  }

  .desc {
    max-width: 240px;
    overflow: hidden;
    color: var(--muted);
    font-size: 12px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .check {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .actions {
    display: flex;
    gap: 8px;
    margin-top: 20px;
  }

  .spacer {
    flex: 1;
  }

  .danger-text {
    color: var(--danger);
  }
</style>
