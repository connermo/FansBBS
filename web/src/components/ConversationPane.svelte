<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  import LogOut from '@lucide/svelte/icons/log-out'
  import Send from '@lucide/svelte/icons/send'
  import Trash from '@lucide/svelte/icons/trash'
  import UserPlus from '@lucide/svelte/icons/user-plus'
  import X from '@lucide/svelte/icons/x'
  import { untrack } from 'svelte'
  import Avatar from './Avatar.svelte'
  import Byline from './Byline.svelte'
  import Dialog from './Dialog.svelte'
  import Markdown from './Markdown.svelte'
  import Select from './Select.svelte'
  import UserPicker from './UserPicker.svelte'
  import { api } from '../lib/api.js'
  import { loadUnread } from '../lib/feed.svelte.js'
  import { route, link, navigate } from '../lib/router.svelte.js'
  import { session } from '../lib/session.svelte.js'
  import { toast, messagesChanged } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'
  import { randomId } from '../lib/browser.js'
  import EmojiPicker from './EmojiPicker.svelte'
  import { insertAtCaret } from '../lib/emoji.js'

  // One private conversation, beside the inbox: its messages, oldest first,
  // and a box to reply in.
  let conv = $state(null)
  let error = $state(null)
  let msgs = $state({ items: [], cursor: '', done: false, loading: false })
  let reply = $state({ body: '', key: randomId(), busy: false, error: '' })
  let replyBox = $state()
  let adding = $state({ open: false, people: [], groupIds: [], groups: [], busy: false, error: '' })
  let leaving = $state({ open: false, busy: false })
  let scroller = $state()
  let generation = 0

  $effect(() => {
    const id = route.conversationId
    const user = session.user?.id
    untrack(() => open(id, user))
  })

  async function open(id, user) {
    const mine = ++generation
    conv = null
    error = null
    msgs = { items: [], cursor: '', done: false, loading: false }
    reply = { body: '', key: randomId(), busy: false, error: '' }
    if (!id || !user) return
    try {
      const loaded = await api('GET', `/api/v1/messages/${id}`)
      if (mine !== generation) return
      conv = loaded
      await loadMore(mine)
      // Everything up to now has been seen.
      if (mine === generation && conv.unread_count > 0) {
        await api('POST', `/api/v1/messages/${id}/read`)
        loadUnread()
      }
    } catch (err) {
      if (mine === generation) error = err
    }
  }

  async function loadMore(mine = generation) {
    if (msgs.loading || msgs.done) return
    msgs.loading = true
    try {
      const page = await api('GET', `/api/v1/messages/${conv.id}/messages`, { query: { cursor: msgs.cursor, limit: 50 } })
      if (mine !== generation) return
      msgs.items.push(...page.items)
      msgs.cursor = page.next_cursor ?? ''
      msgs.done = !page.next_cursor
    } finally {
      if (mine === generation) msgs.loading = false
    }
  }

  async function send() {
    if (reply.busy || !reply.body.trim()) return
    reply.busy = true
    reply.error = ''
    try {
      const sent = await api('POST', `/api/v1/messages/${conv.id}/messages`, { body: { body: reply.body }, idempotencyKey: reply.key })
      // The list may not have reached the end; what was sent goes last.
      if (msgs.done) msgs.items.push(sent)
      reply = { body: '', key: randomId(), busy: false, error: '' }
      messagesChanged()
      requestAnimationFrame(() => scroller?.scrollTo({ top: scroller.scrollHeight, behavior: 'smooth' }))
    } catch (err) {
      reply.error = err.message
      reply.busy = false
    }
  }

  function replyKey(event) {
    if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault()
      send()
    }
  }

  async function remove(message) {
    try {
      await api('DELETE', `/api/v1/messages/${conv.id}/messages/${message.id}`)
      message.deleted = true
      message.body = ''
      messagesChanged()
    } catch (err) {
      toast(err.message)
    }
  }

  async function openAdding() {
    adding = { open: true, people: [], groupIds: [], groups: [], busy: false, error: '' }
    try {
      adding.groups = (await api('GET', '/api/v1/groups')).items
    } catch {
      // Users can still be added.
    }
  }

  async function addParticipants() {
    adding.busy = true
    adding.error = ''
    try {
      conv = await api('POST', `/api/v1/messages/${conv.id}/participants`, {
        body: { usernames: adding.people.map((u) => u.username), group_ids: adding.groupIds },
      })
      adding.open = false
      toast(tr('已加入对话'))
      messagesChanged()
    } catch (err) {
      adding.error = errorText(err)
    } finally {
      adding.busy = false
    }
  }

  async function leave() {
    leaving.busy = true
    try {
      await api('DELETE', `/api/v1/messages/${conv.id}/participants/me`)
      leaving = { open: false, busy: false }
      toast(tr('已离开对话'))
      messagesChanged()
      navigate('/messages')
    } catch (err) {
      leaving.busy = false
      toast(err.message)
    }
  }

  const named = $derived(conv?.users.some((u) => u.id === session.user?.id))
  const initialLoading = delayedLoading(() => !!route.conversationId && !conv && !error, () => route.conversationId)
  const messagesLoading = delayedLoading(() => msgs.loading, () => route.conversationId)
</script>

<script module>
  export function errorText(err) {
    switch (err.code) {
      case 'unknown_user':
        return tr('有用户名不存在，请检查拼写')
      case 'group_closed':
        return tr('这个群组只接受成员的私信')
      default:
        return err.message
    }
  }
</script>

<section class="pane" aria-label={tr('对话')}>
  {#if !route.conversationId}
    <div class="guide state">
      <p>{tr('从左侧选择一个对话。')}</p>
      <p>{tr('私信只有参与对话的人能看到，不会出现在帖子列表、检索、事件流和 Webhook 里。')}</p>
    </div>
  {:else if error}
    <div class="guide state">
      <p>{error.status === 404 ? tr('这个对话不存在，或者你不在其中。') : error.message}</p>
      <a class="btn plain" href="/messages" onclick={link}>{tr('返回私信')}</a>
    </div>
  {:else if !conv}
    <!-- Laid out as the conversation will be. -->
    <div class="bar">
      <a class="icon-btn" href="/messages" aria-label={tr('返回私信')} title={tr('关闭')} onclick={link}><X size={20} /></a>
    </div>
    <div class="scroll" aria-busy="true" aria-label={tr('加载中')}>
      {#if initialLoading.visible}
        <div class="content loading">
          <span class="skeleton title"></span>
          <span class="skeleton people-line"></span>
          {#each [3, 2, 3] as lines}
            <span class="skeleton message" style:height="{56 + lines * 14}px"></span>
          {/each}
        </div>
      {/if}
    </div>
  {:else}
    <div class="bar">
      <a class="icon-btn" href="/messages" aria-label={tr('返回私信')} title={tr('关闭')} onclick={link}><X size={20} /></a>
      <span class="spacer"></span>
      <button class="icon-btn" aria-label={tr('添加成员')} title={tr('添加成员')} onclick={openAdding}><UserPlus size={19} /></button>
      {#if named}
        <button class="icon-btn" aria-label={tr('离开对话')} title={tr('离开对话')} onclick={() => (leaving = { open: true, busy: false })}><LogOut size={19} /></button>
      {/if}
    </div>

    <div class="scroll" bind:this={scroller}>
      <div class="content">
        <h1>{conv.title}</h1>
        <p class="people">
          {conv.users.map((u) => u.display_name).join(tr('、|list'))}{#each conv.groups as g}<span class="group">{g.name}</span>{/each}
        </p>

        <ol>
          {#each msgs.items as message (message.id)}
            <li class:mine={message.author.id === session.user?.id && message.author_type === 'human'}>
              <div class="head">
                <Avatar item={message} size={24} />
                <Byline item={message} linked />
                <time datetime={message.created_at} title={fullTime(message.created_at)}>{relativeTime(message.created_at)}</time>
                {#if message.author.id === session.user?.id && !message.deleted}
                  <button class="text" aria-label={tr('删除这条私信')} onclick={() => remove(message)}><Trash size={13} />{tr('删除')}</button>
                {/if}
              </div>
              {#if message.deleted}
                <p class="deleted">{tr('这条消息已删除。')}</p>
              {:else}
                <Markdown source={message.body} />
              {/if}
            </li>
          {/each}
        </ol>
        {#if msgs.loading}
          {#if messagesLoading.visible}<p class="muted" aria-busy="true">{tr('加载中…')}</p>{/if}
        {:else if !msgs.done}
          <button class="btn small" onclick={() => loadMore()}>{tr('加载更多')}</button>
        {/if}

        <form
          class="reply"
          onsubmit={(event) => {
            event.preventDefault()
            send()
          }}
        >
          <textarea
            class="input"
            rows="3"
            maxlength="20000"
            placeholder={tr('回复这个对话，支持 Markdown')}
            aria-label={tr('私信内容')}
            bind:this={replyBox}
            bind:value={reply.body}
            onkeydown={replyKey}
          ></textarea>
          {#if reply.error}
            <p class="error-text" role="alert">{reply.error}</p>
          {/if}
          <div class="send">
            <EmojiPicker class="icon-btn emoji" onpick={(char) => insertAtCaret(replyBox, char)} />
            <span class="muted">{tr('Ctrl+Enter 发送')}</span>
            <button class="btn primary small" disabled={reply.busy || !reply.body.trim()}><Send size={14} />{reply.busy ? tr('发送中…') : tr('发送')}</button>
          </div>
        </form>
      </div>
    </div>
  {/if}
</section>

<Dialog bind:open={adding.open} title={tr('添加成员')}>
  <p class="muted">{tr('加入的人能看到整个对话，包括之前的消息。')}</p>
  <div class="field">
    <span>{tr('用户')}</span>
    {#if adding.people.length}
      <div class="chips">
        {#each adding.people as user, i (user.username)}
          <span class="chip">{user.display_name || '@' + user.username}<button type="button" aria-label="{tr('移除')} {user.username}" onclick={() => adding.people.splice(i, 1)}
              ><X size={12} /></button
            ></span>
        {/each}
      </div>
    {/if}
    <UserPicker
      label={tr('要加入的用户')}
      exclude={[...adding.people.map((u) => u.username), ...(conv?.users.map((u) => u.username) ?? [])]}
      onpick={(user) => adding.people.push(user)}
    />
  </div>
  {#if adding.groups.length}
    <div class="field">
      <span>{tr('群组')}</span>
      <div class="chips">
        {#each adding.groupIds as id, i (id)}
          <span class="chip">{adding.groups.find((g) => g.id === id)?.name}<button
              type="button"
              aria-label={tr('移除群组')}
              onclick={() => adding.groupIds.splice(i, 1)}><X size={12} /></button
            ></span>
        {/each}
        <Select
          small
          action
          label={tr('添加群组')}
          placeholder={tr('+ 群组')}
          options={adding.groups.filter((g) => !adding.groupIds.includes(g.id) && !conv?.groups.some((c) => c.id === g.id)).map((g) => ({ value: g.id, label: g.name }))}
          onchange={(id) => adding.groupIds.push(id)}
        />
      </div>
    </div>
  {/if}
  {#if adding.error}
    <p class="error-text" role="alert">{adding.error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (adding.open = false)}>{tr('取消')}</button>
    <button class="btn primary" disabled={adding.busy || (!adding.people.length && !adding.groupIds.length)} onclick={addParticipants}>
      {adding.busy ? tr('请稍候…') : tr('添加')}
    </button>
  </div>
</Dialog>

<Dialog bind:open={leaving.open} title={tr('离开对话')}>
  <p>{tr('离开后你不再收到这个对话的消息，也看不到它。')}{conv?.groups.length ? ' ' + tr('如果你在参与对话的群组里，仍然能通过群组看到。') : ''}</p>
  <div class="actions">
    <button class="btn" onclick={() => (leaving.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={leaving.busy} onclick={leave}>{tr('离开')}</button>
  </div>
</Dialog>

<style>
  .pane {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--bg);
  }

  .guide {
    max-width: 420px;
    margin: 18vh auto 0;
  }

  .bar {
    display: flex;
    flex: none;
    align-items: center;
    gap: 2px;
    height: 56px;
    padding: 0 12px;
  }

  .spacer {
    flex: 1;
  }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .content {
    max-width: 740px;
    margin: 0 auto;
    padding: 4px 40px 40px;
  }

  .loading .skeleton {
    display: block;
  }

  .loading .title {
    width: 60%;
    height: 28px;
    margin: 3.5px 0;
  }

  .loading .people-line {
    width: 35%;
    height: 14px;
    margin: 10px 0 30px;
  }

  .loading .message {
    margin-bottom: 10px;
    border-radius: var(--radius);
  }

  h1 {
    font-size: 24px;
    font-weight: 800;
    letter-spacing: -0.015em;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }

  .people {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: 8px 0 28px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .group {
    padding: 0 8px;
    border-radius: 999px;
    background: var(--tint);
  }

  ol {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    padding: 14px 16px;
    margin-bottom: 10px;
    border-radius: var(--radius);
    background: var(--surface);
  }

  li.mine {
    background: var(--accent-soft);
  }

  .head {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 6px;
    font-size: var(--font-size-secondary, 12px);
  }

  .head time {
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
  }

  .text {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    margin-left: auto;
    padding: 0;
    border: 0;
    background: none;
    color: var(--muted);
    font: inherit;
    font-size: var(--font-size-caption, 11px);
    cursor: pointer;
  }

  .text:hover {
    color: var(--danger);
  }

  .deleted {
    color: var(--muted);
    font-style: italic;
  }

  .reply {
    margin-top: 20px;
  }

  .reply textarea {
    width: 100%;
    resize: vertical;
  }

  .send {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-top: 8px;
    font-size: var(--font-size-caption, 11px);
  }

  /* The emoji button at the start of the row, the rest at its end. */
  .send :global(.emoji) {
    margin-right: auto;
  }

  .chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    padding: 1px 4px 1px 10px;
    border-radius: 999px;
    background: var(--tint);
    font-size: var(--font-size-secondary, 12px);
  }

  .chip button {
    display: inline-flex;
    padding: 2px;
    border: 0;
    background: none;
    color: var(--muted);
    cursor: pointer;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  @media (max-width: 767px) {
    .content {
      padding: 4px 16px 32px;
    }
  }
</style>
