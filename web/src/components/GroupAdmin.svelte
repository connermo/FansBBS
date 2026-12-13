<script>
  import { tr } from '../lib/i18n.svelte.js'
  import Settings2 from '@lucide/svelte/icons/settings-2'
  import Trash from '@lucide/svelte/icons/trash'
  import { api } from '../lib/api.js'
  import { loadForums } from '../lib/feed.svelte.js'
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Dialog from './Dialog.svelte'
  import UserPicker from './UserPicker.svelte'
  import { toast } from '../lib/ui.svelte.js'

  let groups = $state({ items: [], loading: true, error: null })
  let form = $state({ open: false, name: '', description: '', messageable: false, busy: false, error: '' })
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
      form = { open: false, name: '', description: '', messageable: false, busy: false, error: '' }
      toast(tr('群组已创建'))
      await load()
    } catch (err) {
      form.error = err.status === 409 ? tr('已有同名的群组') : err.message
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
      toast(tr('已保存'))
      await load()
      // Forums name the groups they open to.
      loadForums()
    } catch (err) {
      editing.error = err.status === 409 ? tr('已有同名的群组') : err.message
    } finally {
      editing.busy = false
    }
  }

  async function addMember(user) {
    const username = user.username
    editing.error = ''
    try {
      await api('PUT', `/api/v1/groups/${editing.group.id}/members/${encodeURIComponent(username)}`)
      editing.members = (await api('GET', `/api/v1/groups/${editing.group.id}/members`)).items
      load()
    } catch (err) {
      editing.error = err.status === 422 ? tr('没有用户名为 {0} 的用户', username) : err.message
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
      toast(tr('群组已删除'))
      await load()
      loadForums()
    } catch (err) {
      removing.error = err.message
    } finally {
      removing.busy = false
    }
  }

  const columns = $derived([
    { key: 'name', label: tr('名称') },
    { key: 'members', label: tr('成员'), width: '72px', align: 'right' },
    { key: 'messages', label: tr('私信'), width: '140px' },
  ])
</script>


<AdminToolbar
  title={tr('群组')}
  description={tr('群组把用户归到一起。版块可以只对某些群组开放，或只让某些群组发帖、回复；私信也可以发给整个群组。')}
  create={tr('新建群组')}
  oncreate={() => (form = { open: true, name: '', description: '', messageable: false, busy: false, error: '' })}
/>

<DataTable label={tr('群组')} {columns} rows={groups.items} loading={groups.loading && groups.items.length === 0} error={groups.error} onretry={load} empty={tr('还没有群组。')}>
  {#snippet cell(group, key)}
    {#if key === 'name'}
      <div class="name">{group.name}</div>
      {#if group.description}<div class="muted desc">{group.description}</div>{/if}
    {:else if key === 'members'}
      {group.member_count}
    {:else if key === 'messages'}
      {group.messageable ? tr('接受所有人的私信') : tr('只接受成员的')}
    {/if}
  {/snippet}
  {#snippet actions(group)}
    <button class="icon-btn row" aria-label={tr('成员和设置')} title={tr('成员和设置')} onclick={() => open(group)}><Settings2 size={16} /></button>
    <button class="icon-btn row danger" aria-label={tr('删除')} title={tr('删除')} onclick={() => (removing = { open: true, group, busy: false, error: '' })}><Trash size={16} /></button>
  {/snippet}
</DataTable>

<Dialog bind:open={form.open} title={tr('新建群组')}>
  <form onsubmit={create}>
    <label class="field">
      <span>{tr('名称')}</span>
      <input class="input" bind:value={form.name} required maxlength="40" placeholder={tr('例如 内核维护者')} />
    </label>
    <label class="field">
      <span>{tr('简介（可选）')}</span>
      <input class="input" bind:value={form.description} maxlength="500" />
    </label>
    <label class="check"><input type="checkbox" bind:checked={form.messageable} /> {tr('任何人都可以给这个群组发私信（否则只有成员可以）')}</label>
    {#if form.error}
      <p class="error-text" role="alert">{form.error}</p>
    {/if}
    <div class="actions end">
      <button class="btn" type="button" onclick={() => (form.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={form.busy || !form.name.trim()}>{form.busy ? tr('创建中…') : tr('创建')}</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={editOpen} title={tr('群组「{0}」', editing?.group.name)}>
  {#if editing}
    <label class="field">
      <span>{tr('名称')}</span>
      <input class="input" bind:value={editing.name} required maxlength="40" />
    </label>
    <label class="field">
      <span>{tr('简介')}</span>
      <input class="input" bind:value={editing.description} maxlength="500" />
    </label>
    <label class="check"><input type="checkbox" bind:checked={editing.messageable} /> {tr('任何人都可以给这个群组发私信')}</label>
    <h3>{tr('成员')}</h3>
    {#if editing.members === null}
      <p class="muted" aria-busy="true">{tr('加载中…')}</p>
    {:else if editing.members.length === 0}
      <p class="muted">{tr('还没有成员。')}</p>
    {:else}
      <ul class="members">
        {#each editing.members as member (member.id)}
          <li>
            <span>{member.display_name} <span class="muted">@{member.username}</span></span>
            <button class="btn plain small" aria-label="{tr('移出')} {member.username}" onclick={() => removeMember(member)}>{tr('移出')}</button>
          </li>
        {/each}
      </ul>
    {/if}
    <div class="add">
      <UserPicker label={tr('添加成员的用户名')} placeholder={tr('输入用户名或昵称，选中即加入')} exclude={editing.members?.map((m) => m.username) ?? []} onpick={addMember} />
    </div>
    {#if editing.error}
      <p class="error-text" role="alert">{editing.error}</p>
    {/if}
    <div class="actions end">
      <button class="btn" onclick={() => (editOpen = false)}>{tr('关闭')}</button>
      <button class="btn primary" disabled={editing.busy || !editing.name.trim()} onclick={save}>{editing.busy ? tr('保存中…') : tr('保存设置')}</button>
    </div>
  {/if}
</Dialog>

<Dialog bind:open={removing.open} title={tr('删除群组')}>
  <p>{tr('确定删除「{0}」吗？成员不会被删除，但会失去版块给这个群组的权限。', removing.group?.name)}</p>
  {#if removing.error}
    <p class="error-text" role="alert">{removing.error}</p>
  {/if}
  <div class="actions end">
    <button class="btn" onclick={() => (removing.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={removing.busy} onclick={remove}>{removing.busy ? tr('删除中…') : tr('删除')}</button>
  </div>
</Dialog>

<style>
  .name {
    font-weight: 600;
  }

  .desc {
    margin-top: 2px;
    font-size: var(--font-size-secondary, 11px);
  }

  h3 {
    margin: 16px 0 8px;
    font-size: var(--font-size-secondary, 13px);
  }

  .check {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 4px 0 14px;
    font-size: var(--font-size-secondary, 13px);
  }

  .members {
    margin: 0 0 12px;
    padding: 0;
    list-style: none;
  }

  .members li {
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
