<script>
  import { api } from '../lib/api.js'
  import { loadForums } from '../lib/feed.svelte.js'
  import Dialog from './Dialog.svelte'
  import { toast } from '../lib/ui.svelte.js'

  let groups = $state({ items: [], loading: true, error: null })
  let form = $state({ name: '', description: '', messageable: false, busy: false, error: '' })
  // The group being edited, with its members once they are loaded.
  let editing = $state(null)
  let editOpen = $state(false)
  let removing = $state({ open: false, group: null, busy: false, error: '' })

  async function load() {
    groups.loading = true
    groups.error = null
    try {
      groups.items = (await api('GET', '/api/v1/groups')).items
    } catch (err) {
      groups.error = err
    } finally {
      groups.loading = false
    }
  }
  load()

  async function create(event) {
    event.preventDefault()
    if (form.busy) return
    form.busy = true
    form.error = ''
    try {
      await api('POST', '/api/v1/groups', { body: { name: form.name.trim(), description: form.description.trim(), messageable: form.messageable } })
      form = { name: '', description: '', messageable: false, busy: false, error: '' }
      toast('群组已创建')
      await load()
    } catch (err) {
      form.error = err.status === 409 ? '已有同名的群组' : err.message
    } finally {
      form.busy = false
    }
  }

  async function open(group) {
    editing = { group, name: group.name, description: group.description, messageable: group.messageable, members: null, adding: '', busy: false, error: '' }
    editOpen = true
    try {
      const members = (await api('GET', `/api/v1/groups/${group.id}/members`)).items
      if (editing?.group.id === group.id) editing.members = members
    } catch (err) {
      if (editing?.group.id === group.id) editing.error = err.message
    }
  }

  async function save() {
    editing.busy = true
    editing.error = ''
    try {
      await api('PATCH', `/api/v1/groups/${editing.group.id}`, {
        body: { name: editing.name.trim(), description: editing.description.trim(), messageable: editing.messageable },
      })
      editOpen = false
      toast('已保存')
      await load()
      // Forums name the groups they open to.
      loadForums()
    } catch (err) {
      editing.error = err.status === 409 ? '已有同名的群组' : err.message
    } finally {
      editing.busy = false
    }
  }

  async function addMember(event) {
    event.preventDefault()
    const username = editing.adding.trim().replace(/^@/, '')
    if (!username) return
    editing.error = ''
    try {
      await api('PUT', `/api/v1/groups/${editing.group.id}/members/${encodeURIComponent(username)}`)
      editing.adding = ''
      editing.members = (await api('GET', `/api/v1/groups/${editing.group.id}/members`)).items
      load()
    } catch (err) {
      editing.error = err.status === 422 ? `没有用户名为 ${username} 的用户` : err.message
    }
  }

  async function removeMember(member) {
    editing.error = ''
    try {
      await api('DELETE', `/api/v1/groups/${editing.group.id}/members/${encodeURIComponent(member.username)}`)
      editing.members = editing.members.filter((m) => m.id !== member.id)
      load()
    } catch (err) {
      editing.error = err.message
    }
  }

  async function remove() {
    removing.busy = true
    removing.error = ''
    try {
      await api('DELETE', `/api/v1/groups/${removing.group.id}`)
      removing.open = false
      toast('群组已删除')
      await load()
      loadForums()
    } catch (err) {
      removing.error = err.message
    } finally {
      removing.busy = false
    }
  }
</script>

<p class="muted intro">群组把用户归到一起。版块可以只对某些群组开放，或只让某些群组发帖、回复；私信也可以发给整个群组。</p>

<h2>添加群组</h2>
<form class="create" onsubmit={create}>
  <label class="field">
    <span>名称</span>
    <input class="input" bind:value={form.name} required maxlength="40" placeholder="例如 内核维护者" />
  </label>
  <label class="field">
    <span>简介（可选）</span>
    <input class="input" bind:value={form.description} maxlength="500" />
  </label>
  <label class="check"><input type="checkbox" bind:checked={form.messageable} /> 任何人都可以给这个群组发私信（否则只有成员可以）</label>
  {#if form.error}
    <p class="error-text" role="alert">{form.error}</p>
  {/if}
  <button class="btn primary" disabled={form.busy || !form.name.trim()}>{form.busy ? '创建中…' : '添加群组'}</button>
</form>

<h2>现有群组</h2>
{#if groups.loading && groups.items.length === 0}
  <p class="muted" aria-busy="true">加载中…</p>
{:else if groups.error}
  <p class="muted">{groups.error.message} <button class="btn small" onclick={load}>重试</button></p>
{:else if groups.items.length === 0}
  <p class="muted">还没有群组。</p>
{:else}
  <ul>
    {#each groups.items as group (group.id)}
      <li>
        <div class="main">
          <div class="name">{group.name}</div>
          <div class="detail">
            <span>{group.member_count} 名成员</span>
            {#if group.messageable}<span>接受所有人的私信</span>{/if}
            {#if group.description}<span>{group.description}</span>{/if}
          </div>
        </div>
        <button class="btn small" onclick={() => open(group)}>成员和设置</button>
        <button class="btn small" onclick={() => (removing = { open: true, group, busy: false, error: '' })}>删除</button>
      </li>
    {/each}
  </ul>
{/if}

<Dialog bind:open={editOpen} title="群组「{editing?.group.name}」">
  {#if editing}
    <label class="field">
      <span>名称</span>
      <input class="input" bind:value={editing.name} required maxlength="40" />
    </label>
    <label class="field">
      <span>简介</span>
      <input class="input" bind:value={editing.description} maxlength="500" />
    </label>
    <label class="check"><input type="checkbox" bind:checked={editing.messageable} /> 任何人都可以给这个群组发私信</label>
    <h3>成员</h3>
    {#if editing.members === null}
      <p class="muted" aria-busy="true">加载中…</p>
    {:else if editing.members.length === 0}
      <p class="muted">还没有成员。</p>
    {:else}
      <ul class="members">
        {#each editing.members as member (member.id)}
          <li>
            <span>{member.display_name} <span class="muted">@{member.username}</span></span>
            <button class="btn plain small" aria-label="移出 {member.username}" onclick={() => removeMember(member)}>移出</button>
          </li>
        {/each}
      </ul>
    {/if}
    <form class="add" onsubmit={addMember}>
      <input class="input" bind:value={editing.adding} placeholder="用户名" aria-label="添加成员的用户名" autocapitalize="none" />
      <button class="btn" disabled={!editing.adding.trim()}>添加成员</button>
    </form>
    {#if editing.error}
      <p class="error-text" role="alert">{editing.error}</p>
    {/if}
    <div class="actions end">
      <button class="btn" onclick={() => (editOpen = false)}>关闭</button>
      <button class="btn primary" disabled={editing.busy || !editing.name.trim()} onclick={save}>{editing.busy ? '保存中…' : '保存设置'}</button>
    </div>
  {/if}
</Dialog>

<Dialog bind:open={removing.open} title="删除群组">
  <p>确定删除「{removing.group?.name}」吗？成员不会被删除，但会失去版块给这个群组的权限。</p>
  {#if removing.error}
    <p class="error-text" role="alert">{removing.error}</p>
  {/if}
  <div class="actions end">
    <button class="btn" onclick={() => (removing.open = false)}>取消</button>
    <button class="btn danger" disabled={removing.busy} onclick={remove}>{removing.busy ? '删除中…' : '删除'}</button>
  </div>
</Dialog>

<style>
  .intro {
    margin: 0 0 16px;
  }

  h2 {
    margin: 20px 0 12px;
    font-size: 15px;
  }

  h3 {
    margin: 16px 0 8px;
    font-size: 14px;
  }

  .create {
    max-width: 420px;
  }

  .check {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 4px 0 14px;
    font-size: 14px;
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

  .members {
    margin-bottom: 12px;
  }

  .members li {
    justify-content: space-between;
    padding: 4px 0;
    border: 0;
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

  .add {
    display: flex;
    gap: 8px;
  }

  .add .input {
    flex: 1;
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
