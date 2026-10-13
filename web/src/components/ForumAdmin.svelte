<script>
  import { api, download } from '../lib/api.js'
  import { forums, loadForums } from '../lib/feed.svelte.js'
  import Dialog from './Dialog.svelte'
  import { toast } from '../lib/ui.svelte.js'

  const blank = () => ({ name: '', slug: '', description: '', position: '' })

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
    editing = { id: forum.id, name: forum.name, description: forum.description, position: forum.position }
    saving = { busy: false, error: '' }
  }

  async function save(event) {
    event.preventDefault()
    if (saving.busy) return
    saving = { busy: true, error: '' }
    try {
      await api('PATCH', `/api/v1/forums/${editing.id}`, {
        body: { name: editing.name.trim(), description: editing.description.trim(), position: Number(editing.position) },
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
      {#each forums.items as forum (forum.id)}
        <li>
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
              <div class="name">{forum.name}</div>
              <div class="detail">
                <code>{forum.slug}</code>
                <span>排序 {forum.position}</span>
                {#if forum.description}<span>{forum.description}</span>{/if}
              </div>
            </div>
            <button class="btn small" disabled={exporting === forum.id} title="把这个版块的帖子打包成 Markdown 文件下载" onclick={() => exportForum(forum)}>
              {exporting === forum.id ? '导出中…' : '导出'}
            </button>
            <button class="btn small" onclick={() => edit(forum)}>编辑</button>
    <button class="btn small" onclick={() => (removing = { open: true, forum, busy: false, error: '' })}>删除</button>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}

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
