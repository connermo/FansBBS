<script>
  import { api } from '../lib/api.js'
  import { forums, loadForums } from '../lib/feed.svelte.js'
  import { link } from '../lib/router.svelte.js'
  import { session, openAuth } from '../lib/session.svelte.js'
  import { ui, toast } from '../lib/ui.svelte.js'

  const blank = () => ({ name: '', slug: '', description: '', position: '' })

  let form = $state(blank())
  let creating = $state({ busy: false, error: '' })
  // The forum being edited, as a copy that is written back on save.
  let editing = $state(null)
  let saving = $state({ busy: false, error: '' })

  const admin = $derived(session.user?.role === 'admin')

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

<section class="page" aria-label="版块管理">
  <header>
    <button class="btn plain small drawer" onclick={() => (ui.drawer = true)} aria-label="打开版块列表">☰</button>
    <h1>版块管理</h1>
    <a class="btn small" href="/" onclick={link}>返回论坛</a>
  </header>

  <div class="scroll">
    <div class="inner">
      {#if !session.user}
        <div class="state">
          <p>请先登录管理员账号。</p>
          <button class="btn primary" onclick={() => openAuth('login')}>登录</button>
        </div>
      {:else if !admin}
        <div class="state"><p>只有管理员可以管理版块。</p></div>
      {:else}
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
                  <button class="btn small" onclick={() => edit(forum)}>编辑</button>
                {/if}
              </li>
            {/each}
          </ul>
        {/if}
      {/if}
    </div>
  </div>
</section>

<style>
  .page {
    display: flex;
    grid-column: span 2;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--surface);
  }

  header {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    height: 56px;
    padding: 0 20px;
    border-bottom: 1px solid var(--border);
  }

  h1 {
    flex: 1;
    font-size: 16px;
  }

  .drawer {
    display: none;
    margin-left: -8px;
    font-size: 16px;
  }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .inner {
    max-width: 720px;
    margin: 0 auto;
    padding: 4px 32px 48px;
  }

  h2 {
    margin: 24px 0 12px;
    font-size: 15px;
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
    gap: 12px;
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

  @media (max-width: 1199px) {
    .drawer {
      display: inline-flex;
    }
  }

  @media (max-width: 767px) {
    .page {
      grid-column: auto;
    }

    .inner {
      padding: 4px 16px 40px;
    }
  }
</style>
