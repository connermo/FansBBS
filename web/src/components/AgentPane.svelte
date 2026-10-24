<script>
  import X from '@lucide/svelte/icons/x'
  import Plus from '@lucide/svelte/icons/plus'
  import History from '@lucide/svelte/icons/history'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
  import Square from '@lucide/svelte/icons/square'
  import Copy from '@lucide/svelte/icons/copy'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Brain from '@lucide/svelte/icons/brain'
  import Wrench from '@lucide/svelte/icons/wrench'
  import Check from '@lucide/svelte/icons/check'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import Globe from '@lucide/svelte/icons/globe'
  import { tick, untrack } from 'svelte'
  import AgentAvatar from './AgentAvatar.svelte'
  import AgentEditor from './AgentEditor.svelte'
  import Dialog from './Dialog.svelte'
  import EmojiPicker from './EmojiPicker.svelte'
  import Markdown from './Markdown.svelte'
  import { api } from '../lib/api.js'
  import { streamAgent } from '../lib/agentstream.js'
  import { agents, agentsChanged, loadSiteModels, loadUsage, toolLabel } from '../lib/agents.svelte.js'
  import Select from './Select.svelte'
  import { copyText } from '../lib/browser.js'
  import { insertAtCaret } from '../lib/emoji.js'
  import { forums } from '../lib/feed.svelte.js'
  import { route, link, navigate } from '../lib/router.svelte.js'
  import { session } from '../lib/session.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'

  // Talking to an agent: its chat with the visitor, the latest one unless
  // the address names another, and a box to write in at the foot.
  let agent = $state(null)
  let error = $state(null)
  let chats = $state([])
  let chatId = $state(null)
  let msgs = $state([])
  let more = $state(false)
  let loading = $state(false)
  let streaming = $state(false)
  let running = $state(false)
  let text = $state('')
  let box = $state()
  let scroller = $state()
  let historyOpen = $state(false)
  let menuOpen = $state(false)
  let deleting = $state({ open: false, busy: false })
  // The site model this chat talks to instead of the agent's own; 0 for its
  // own. Chosen before the first message, it is kept for the chat made then.
  let chatModel = $state(0)
  let generation = 0
  // A chat this page just made: opening it in the address keeps what is shown.
  let adopted = null

  const mine = $derived(agent && session.user && agent.owner.id === session.user.id)

  $effect(() => {
    if (session.user?.id && !agents.site) untrack(loadSiteModels)
  })

  const modelOptions = $derived([
    { value: 0, label: `${agent?.model_name ?? ''}（默认）` },
    ...(agents.site?.items ?? []).filter((m) => m.name !== agent?.model_name).map((m) => ({ value: m.id, label: m.name })),
  ])

  const modelName = $derived((chatModel && agents.site?.items?.find((m) => m.id === chatModel)?.name) || agent?.model_name)

  async function pickModel(value) {
    if (!chatId) return
    try {
      const chat = await api('PUT', `/api/v1/agent-chats/${chatId}/model`, { body: value ? { model_id: value } : {} })
      const at = chats.findIndex((c) => c.id === chat.id)
      if (at >= 0) chats[at] = chat
    } catch (err) {
      toast(err.message)
      chatModel = chats.find((c) => c.id === chatId)?.model_id ?? 0
    }
  }

  $effect(() => {
    const id = route.agentId
    const edit = route.agentEdit
    session.user?.id
    untrack(() => {
      if (!id || edit) {
        agent = null
        return
      }
      if (agent?.id === id) return
      openAgent(id)
    })
  })

  $effect(() => {
    const id = route.chatId
    untrack(() => {
      if (!agent || route.agentEdit) return
      if (id && id === adopted) return
      if (id && id !== chatId) openChat(id)
    })
  })

  async function openAgent(id) {
    const mineGen = ++generation
    agent = null
    error = null
    chats = []
    chatId = null
    chatModel = 0
    msgs = []
    try {
      const [a, list] = await Promise.all([api('GET', `/api/v1/agents/${id}`), api('GET', `/api/v1/agents/${id}/chats`)])
      if (mineGen !== generation) return
      agent = a
      chats = list.items
      const want = route.chatId ?? chats[0]?.id ?? null
      if (want) await openChat(want)
      else focusBox()
    } catch (err) {
      if (mineGen === generation) error = err
    }
  }

  async function openChat(id) {
    const mineGen = ++generation
    chatId = id
    chatModel = chats.find((c) => c.id === id)?.model_id ?? 0
    msgs = []
    more = false
    loading = true
    historyOpen = false
    try {
      const page = await api('GET', `/api/v1/agent-chats/${id}/messages`, { query: { limit: 100 } })
      if (mineGen !== generation) return
      msgs = page.items
      more = page.more
      running = page.running
      if (running) watch(mineGen)
      await tick()
      toBottom(true)
      focusBox()
    } catch (err) {
      if (mineGen === generation) error = err
    } finally {
      if (mineGen === generation) loading = false
    }
  }

  // An answer written while the page was away: looked at until it ends.
  async function watch(mineGen) {
    while (mineGen === generation && running && !streaming) {
      await new Promise((r) => setTimeout(r, 1500))
      if (mineGen !== generation || streaming) return
      try {
        const page = await api('GET', `/api/v1/agent-chats/${chatId}/messages`, { query: { limit: 100 } })
        if (mineGen !== generation || streaming) return
        const near = nearBottom()
        msgs = page.items
        running = page.running
        if (near) {
          await tick()
          toBottom()
        }
      } catch {
        return
      }
    }
  }

  async function loadEarlier() {
    if (!msgs.length) return
    const height = scroller.scrollHeight
    const page = await api('GET', `/api/v1/agent-chats/${chatId}/messages`, { query: { limit: 100, before: msgs[0].id } })
    msgs = [...page.items, ...msgs]
    more = page.more
    await tick()
    scroller.scrollTop += scroller.scrollHeight - height
  }

  function newChat() {
    generation++
    chatId = null
    chatModel = 0
    msgs = []
    more = false
    running = false
    historyOpen = false
    navigate(`/agents/${agent.id}`)
    focusBox()
  }

  function focusBox() {
    tick().then(() => {
      if (matchMedia('(pointer: fine)').matches) box?.focus()
    })
  }

  const nearBottom = () => !scroller || scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 120

  function toBottom(now = false) {
    scroller?.scrollTo({ top: scroller.scrollHeight, behavior: now ? 'instant' : 'smooth' })
  }

  // Pieces of an answer are shown a frame at a time.
  let pending = new Map()
  let frame = 0
  function flush() {
    frame = 0
    const near = nearBottom()
    for (const [id, d] of pending) {
      const m = msgs.find((x) => x.id === id)
      if (!m) continue
      m.body += d.content
      m.reasoning = (m.reasoning ?? '') + d.reasoning
    }
    pending = new Map()
    if (near) tick().then(() => toBottom(true))
  }

  function onEvent(type, data) {
    if (type === 'delta') {
      const d = pending.get(data.id) ?? { content: '', reasoning: '' }
      d.content += data.content ?? ''
      d.reasoning += data.reasoning ?? ''
      pending.set(data.id, d)
      frame ||= requestAnimationFrame(flush)
    } else if (type === 'message') {
      if (frame) {
        cancelAnimationFrame(frame)
        flush()
      }
      const near = nearBottom()
      const at = msgs.findIndex((x) => x.id === data.id)
      if (at >= 0) msgs[at] = data
      else msgs.push(data)
      if (near) tick().then(() => toBottom())
    } else if (type === 'reset') {
      msgs = msgs.filter((m) => m.id <= data.after)
    }
  }

  async function run(path, body) {
    streaming = true
    const answering = agent.id
    agents.answering[answering] = true
    const mineGen = generation
    try {
      await streamAgent(path, body, (type, data) => mineGen === generation && onEvent(type, data))
      return true
    } catch (err) {
      toast(err.message)
      return false
    } finally {
      streaming = false
      delete agents.answering[answering]
      if (frame) {
        cancelAnimationFrame(frame)
        flush()
      }
      loadUsage()
      agentsChanged()
    }
  }

  async function send(words = text) {
    words = words.trim()
    if (!words || streaming) return
    text = ''
    try {
      if (!chatId) {
        let chat = await api('POST', `/api/v1/agents/${agent.id}/chats`)
        if (chatModel) chat = await api('PUT', `/api/v1/agent-chats/${chat.id}/model`, { body: { model_id: chatModel } })
        chats = [chat, ...chats]
        chatId = adopted = chat.id
        navigate(`/agents/${agent.id}/c/${chat.id}`, { replace: true })
      }
    } catch (err) {
      text = words
      toast(err.message)
      return
    }
    await tick()
    toBottom()
    const ok = await run(`/api/v1/agent-chats/${chatId}/messages`, { body: words })
    if (!ok && !msgs.some((m) => m.role === 'user' && m.body === words)) text = words
    const chat = chats.find((c) => c.id === chatId)
    if (chat && !chat.title) chat.title = words.slice(0, 40)
  }

  async function stop() {
    try {
      await api('POST', `/api/v1/agent-chats/${chatId}/stop`)
    } catch (err) {
      toast(err.message)
    }
  }

  function regenerate() {
    run(`/api/v1/agent-chats/${chatId}/regenerate`)
  }

  function confirm(message, approve) {
    run(`/api/v1/agent-chats/${chatId}/${approve ? 'approve' : 'decline'}`, { message_id: message.id })
  }

  function keydown(event) {
    if (event.key === 'Enter' && !event.shiftKey && !event.isComposing && !event.ctrlKey && !event.altKey) {
      event.preventDefault()
      send()
    }
  }

  // The box grows with what is written, up to a point.
  $effect(() => {
    text
    if (!box) return
    box.style.height = 'auto'
    box.style.height = Math.min(box.scrollHeight, 200) + 'px'
  })

  async function removeChat(chat) {
    try {
      await api('DELETE', `/api/v1/agent-chats/${chat.id}`)
      chats = chats.filter((c) => c.id !== chat.id)
      if (chat.id === chatId) newChat()
      agentsChanged()
    } catch (err) {
      toast(err.message)
    }
  }

  async function removeAgent() {
    deleting.busy = true
    try {
      await api('DELETE', `/api/v1/agents/${agent.id}`)
      deleting.open = false
      agentsChanged()
      navigate('/agents')
    } catch (err) {
      toast(err.message)
    } finally {
      deleting.busy = false
    }
  }

  // Turns shown: the person's, and the agent's with the results of the
  // tools it called beside each call.
  const shown = $derived.by(() => {
    const out = []
    for (let i = 0; i < msgs.length; i++) {
      const m = msgs[i]
      if (m.role === 'tool') continue
      if (m.role === 'user') {
        out.push({ m })
        continue
      }
      const results = {}
      for (let j = i + 1; j < msgs.length && msgs[j].role === 'tool'; j++) results[msgs[j].tool_call_id] = msgs[j]
      const calls = Array.isArray(m.tool_calls) ? m.tool_calls : []
      const prev = out.at(-1)
      out.push({ m, calls, results, first: !prev || prev.m.role === 'user' })
    }
    return out
  })
  const lastAgentId = $derived(msgs.findLast((m) => m.role === 'assistant')?.id)

  function args(call) {
    try {
      return JSON.parse(call.function.arguments || '{}')
    } catch {
      return {}
    }
  }

  function forumName(id) {
    return forums.items.find((f) => f.id === id)?.name ?? `版块 #${id}`
  }

  function pretty(body) {
    try {
      return JSON.stringify(JSON.parse(body), null, 2).slice(0, 4000)
    } catch {
      return body.slice(0, 4000)
    }
  }

  // Closes the menus on a click elsewhere.
  function outside(node, close) {
    const down = (event) => !node.contains(event.target) && close()
    document.addEventListener('pointerdown', down, true)
    return { destroy: () => document.removeEventListener('pointerdown', down, true) }
  }

  const placeholder = $derived(agent ? `给 ${agent.name} 发消息` : '')
</script>

<section class="pane" aria-label="和 Agent 聊天">
  {#if route.agentEdit}
    {#key route.agentId}
      <AgentEditor agentId={route.agentId} />
    {/key}
  {:else if !route.agentId}
    <div class="guide state">
      <p>从左侧选择一个 Agent 开始聊天。</p>
      <p>Agent 由站点运行，可以搜索知识库、阅读帖子，帮你找答案、总结讨论。你可以给它写设定，也可以公开给大家用。</p>
      {#if session.user && agents.site?.enabled !== false}
        <a class="btn primary" href="/agents/new" onclick={link}><Plus size={15} />新建 Agent</a>
      {/if}
    </div>
  {:else if error}
    <div class="guide state">
      <p>{error.status === 404 ? '这个 Agent 不存在，或者没有公开。' : error.message}</p>
      <a class="btn plain" href="/agents" onclick={link}>返回</a>
    </div>
  {:else if !agent}
    <div class="bar">
      <a class="icon-btn" href="/agents" aria-label="返回 Agent 列表" title="关闭" onclick={link}><X size={20} /></a>
    </div>
    <div class="scroll" aria-busy="true" aria-label="加载中">
      <div class="content loading">
        <span class="skeleton" style:width="64px" style:height="64px" style:border-radius="20px" style:margin="40px auto 16px"></span>
        <span class="skeleton" style:width="40%" style:height="20px" style:margin="0 auto 10px"></span>
        <span class="skeleton" style:width="60%" style:height="14px" style:margin="0 auto"></span>
      </div>
    </div>
  {:else}
    <div class="bar">
      <a class="icon-btn" href="/agents" aria-label="返回 Agent 列表" title="关闭" onclick={link}><X size={20} /></a>
      <div class="who">
        <AgentAvatar {agent} size={28} />
        <span class="names">
          <strong>{agent.name}</strong>
          <span class="sub">{modelName}{#if !mine} · @{agent.owner.username}{/if}</span>
        </span>
      </div>
      <span class="spacer"></span>
      <button class="icon-btn" aria-label="新对话" title="新对话" onclick={newChat} disabled={!chatId && !msgs.length}><Plus size={19} /></button>
      <div class="menu-wrap" use:outside={() => (historyOpen = false)}>
        <button class="icon-btn" aria-label="历史对话" title="历史对话" aria-expanded={historyOpen} onclick={() => (historyOpen = !historyOpen)}><History size={18} /></button>
        {#if historyOpen}
          <div class="menu history" role="menu">
            {#if chats.length === 0}
              <p class="none">还没有对话。</p>
            {/if}
            {#each chats as chat (chat.id)}
              <div class="row" class:current={chat.id === chatId}>
                <a role="menuitem" href="/agents/{agent.id}/c/{chat.id}" onclick={link}>
                  <span class="title">{chat.title || '新对话'}</span>
                  <time datetime={chat.last_message_at} title={fullTime(chat.last_message_at)}>{relativeTime(chat.last_message_at)}</time>
                </a>
                <button class="icon-btn row danger" aria-label="删除这个对话" title="删除" onclick={() => removeChat(chat)}><Trash2 size={14} /></button>
              </div>
            {/each}
          </div>
        {/if}
      </div>
      {#if mine}
        <div class="menu-wrap" use:outside={() => (menuOpen = false)}>
          <button class="icon-btn" aria-label="更多" title="更多" aria-expanded={menuOpen} onclick={() => (menuOpen = !menuOpen)}><Ellipsis size={19} /></button>
          {#if menuOpen}
            <div class="menu" role="menu">
              <a role="menuitem" href="/agents/{agent.id}/edit" onclick={(e) => ((menuOpen = false), link(e))}><Pencil size={15} />编辑设定</a>
              <button role="menuitem" class="danger" onclick={() => ((menuOpen = false), (deleting = { open: true, busy: false }))}><Trash2 size={15} />删除 Agent</button>
            </div>
          {/if}
        </div>
      {/if}
    </div>

    <div class="scroll" bind:this={scroller}>
      <div class="content">
        {#if agent.disabled}
          <p class="notice">这个 Agent 已被管理员停用，不能再聊天。</p>
        {/if}
        {#if loading}
          <div class="loading" aria-busy="true" aria-label="加载中">
            {#each [1, 3, 1, 4] as lines, i}
              <span class="skeleton" class:right={i % 2 === 0} style:height="{24 + lines * 16}px"></span>
            {/each}
          </div>
        {:else if shown.length === 0}
          <div class="intro">
            <AgentAvatar {agent} size={68} />
            <h1>{agent.name}</h1>
            <p class="by">
              {#if mine}你的 Agent{:else}@{agent.owner.username} 创建{/if} · {agent.model_name}
              {#if agent.visibility === 'public'} · <Globe size={11} /> 公开{/if}
            </p>
            {#if agent.description}<p class="desc">{agent.description}</p>{/if}
            {#if agent.starters?.length}
              <div class="starters">
                {#each agent.starters as starter}
                  <button onclick={() => send(starter)} disabled={streaming || agent.disabled}>{starter}</button>
                {/each}
              </div>
            {/if}
          </div>
        {:else}
          {#if more}
            <button class="btn plain small earlier" onclick={loadEarlier}>加载更早的消息</button>
          {/if}
          <ol>
            {#each shown as turn (turn.m.id)}
              {@const m = turn.m}
              {#if m.role === 'user'}
                <li class="user"><div class="bubble">{m.body}</div></li>
              {:else}
                <li class="agent" class:follow={!turn.first}>
                  {#if turn.first}
                    <div class="head"><AgentAvatar {agent} size={24} /><span>{agent.name}</span></div>
                  {/if}
                  {#if m.reasoning}
                    <details class="thinking" open={m.status === 'streaming' && !m.body && !turn.calls.length}>
                      <summary><Brain size={13} />{m.status === 'streaming' && !m.body ? '思考中…' : '思考过程'}<ChevronDown size={13} /></summary>
                      <div class="thought">{m.reasoning}</div>
                    </details>
                  {/if}
                  {#if m.body}
                    <div class="answer" class:typing={m.status === 'streaming'}><Markdown source={m.body} /></div>
                  {:else if m.status === 'streaming' && !m.reasoning}
                    <div class="dots" aria-label="正在回答"><span></span><span></span><span></span></div>
                  {/if}
                  {#each turn.calls as call (call.id)}
                    {@const label = toolLabel(call.function.name, call.function.arguments)}
                    {@const result = turn.results[call.id]}
                    {@const a = args(call)}
                    {#if m.status === 'awaiting' && !result && (call.function.name === 'create_post' || call.function.name === 'create_comment')}
                      <div class="confirm">
                        <p class="ask">{agent.name} 想以你的名义{call.function.name === 'create_post' ? '发布帖子' : '回复帖子'}，内容会标注为 Agent 发布：</p>
                        <div class="draft">
                          {#if call.function.name === 'create_post'}
                            <p class="where">{forumName(a.forum_id)}</p>
                            <h3>{a.title}</h3>
                          {:else}
                            <p class="where">回复帖子 #{a.post_id}</p>
                          {/if}
                          <Markdown source={a.body ?? ''} />
                        </div>
                        <div class="actions">
                          <button class="btn" disabled={streaming} onclick={() => confirm(m, false)}>取消</button>
                          <button class="btn primary" disabled={streaming} onclick={() => confirm(m, true)}><Check size={15} />{call.function.name === 'create_post' ? '发布' : '回复'}</button>
                        </div>
                      </div>
                    {:else}
                      <details class="tool" class:failed={result && result.body.startsWith('{"error"')}>
                        <summary>
                          <Wrench size={13} />
                          <span>{label.words}{#if label.detail}「{label.detail}」{/if}</span>
                          {#if !result && m.status !== 'awaiting'}<span class="spin" aria-label="进行中"></span>{/if}
                          {#if result?.body.startsWith('{"declined"')}<span class="tag">未执行</span>{/if}
                          <ChevronDown size={13} />
                        </summary>
                        <pre>{pretty(call.function.arguments)}</pre>
                        {#if result}<pre class="result">{pretty(result.body)}</pre>{/if}
                      </details>
                    {/if}
                  {/each}
                  {#if m.status === 'error' || m.error}
                    <p class="failed-line">{m.error || '回复出错了'}{#if m.id === lastAgentId && !streaming && chatId}<button class="btn plain small" onclick={regenerate}>重试</button>{/if}</p>
                  {:else if m.status === 'stopped'}
                    <p class="note">已停止</p>
                  {/if}
                  {#if m.id === lastAgentId && m.body && !streaming && (m.status === 'done' || m.status === 'stopped')}
                    <div class="tools-row">
                      <button class="icon-btn row" title="复制" aria-label="复制" onclick={() => copyText(m.body).then(() => toast('已复制'))}><Copy size={14} /></button>
                      <button class="icon-btn row" title="重新回答" aria-label="重新回答" onclick={regenerate}><RefreshCw size={14} /></button>
                    </div>
                  {/if}
                </li>
              {/if}
            {/each}
          </ol>
        {/if}
      </div>
    </div>

    <form class="compose" onsubmit={(e) => (e.preventDefault(), send())}>
      <div class="field">
        <textarea
          rows="1"
          maxlength="8000"
          {placeholder}
          aria-label={placeholder}
          disabled={agent.disabled}
          bind:this={box}
          bind:value={text}
          onkeydown={keydown}
        ></textarea>
        <div class="row">
          <EmojiPicker class="icon-btn" onpick={(char) => insertAtCaret(box, char)} />
          {#if modelOptions.length > 1}
            <Select small label="模型" title="这个对话用的模型" bind:value={chatModel} options={modelOptions} disabled={streaming || running} onchange={pickModel} />
          {/if}
          <span class="hint">Enter 发送，Shift+Enter 换行</span>
          {#if streaming || running}
            <button type="button" class="send stop" aria-label="停止" title="停止" onclick={stop}><Square size={13} fill="currentColor" /></button>
          {:else}
            <button class="send" aria-label="发送" title="发送" disabled={!text.trim() || agent.disabled}><ArrowUp size={17} /></button>
          {/if}
        </div>
      </div>
      <p class="fine">Agent 的回答由 AI 生成，可能有误。对话只有你能看到。</p>
    </form>
  {/if}
</section>

<Dialog bind:open={deleting.open} title="删除 Agent">
  <p>删除「{agent?.name}」后，你和别人与它的对话都会消失；它发过的帖子和回复会保留。</p>
  <div class="actions">
    <button class="btn" onclick={() => (deleting.open = false)}>取消</button>
    <button class="btn danger" disabled={deleting.busy} onclick={removeAgent}>删除</button>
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
    max-width: 440px;
    margin: 18vh auto 0;
    line-height: 1.7;
  }

  .guide .btn {
    margin-top: 16px;
  }

  .bar {
    display: flex;
    flex: none;
    align-items: center;
    gap: 2px;
    height: 56px;
    padding: 0 12px;
  }

  .who {
    display: flex;
    align-items: center;
    gap: 9px;
    min-width: 0;
    margin-left: 6px;
  }

  .names {
    display: flex;
    flex-direction: column;
    min-width: 0;
    line-height: 1.25;
  }

  .names strong {
    overflow: hidden;
    font-size: 14px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .sub {
    overflow: hidden;
    color: var(--muted);
    font-size: 11px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .spacer {
    flex: 1;
  }

  .menu-wrap {
    position: relative;
  }

  .menu {
    position: absolute;
    z-index: 30;
    top: calc(100% + 4px);
    right: 0;
    min-width: 170px;
    padding: 5px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    box-shadow: 0 10px 30px rgb(0 0 0 / 12%);
  }

  .menu > a,
  .menu > button {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 7px 10px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: 13px;
    text-decoration: none;
    cursor: pointer;
  }

  .menu > a:hover,
  .menu > button:hover {
    background: var(--tint);
  }

  .menu > .danger {
    color: var(--danger);
  }

  .history {
    width: 290px;
    max-height: 60vh;
    overflow-y: auto;
  }

  .history .none {
    padding: 10px;
    color: var(--muted);
    font-size: 13px;
  }

  .history .row {
    display: flex;
    align-items: center;
    border-radius: 6px;
  }

  .history .row:hover,
  .history .row.current {
    background: var(--tint);
  }

  .history .row a {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-width: 0;
    padding: 6px 8px;
    color: var(--text);
    text-decoration: none;
  }

  .history .title {
    overflow: hidden;
    font-size: 13px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .history time {
    color: var(--muted);
    font-size: 11px;
  }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .content {
    max-width: 760px;
    margin: 0 auto;
    padding: 8px 40px 24px;
  }

  .loading {
    display: flex;
    flex-direction: column;
    gap: 18px;
    padding-top: 12px;
  }

  .loading .skeleton {
    display: block;
    width: 70%;
    border-radius: 14px;
  }

  .loading .skeleton.right {
    width: 40%;
    margin-left: auto;
  }

  .notice {
    margin: 4px 0 16px;
    padding: 10px 14px;
    border-radius: var(--radius);
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 13px;
  }

  .intro {
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 9vh 0 24px;
    text-align: center;
  }

  .intro h1 {
    margin-top: 14px;
    font-size: 22px;
    font-weight: 800;
  }

  .intro .by {
    display: flex;
    align-items: center;
    gap: 3px;
    margin-top: 4px;
    color: var(--muted);
    font-size: 12px;
  }

  .intro .desc {
    max-width: 460px;
    margin-top: 12px;
    color: var(--text);
    font-size: 14px;
    line-height: 1.7;
  }

  .starters {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 8px;
    width: 100%;
    max-width: 560px;
    margin-top: 28px;
  }

  .starters button {
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--surface);
    color: var(--text);
    font: inherit;
    font-size: 13px;
    line-height: 1.5;
    text-align: left;
    cursor: pointer;
    transition:
      border-color 0.15s,
      box-shadow 0.15s;
  }

  .starters button:hover:not(:disabled) {
    border-color: var(--accent);
    box-shadow: 0 2px 10px rgb(0 0 0 / 6%);
  }

  .earlier {
    display: block;
    margin: 0 auto 12px;
  }

  ol {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li.user {
    display: flex;
    justify-content: flex-end;
    margin: 18px 0 6px;
  }

  .bubble {
    max-width: min(80%, 560px);
    padding: 9px 14px;
    border-radius: 18px 18px 4px 18px;
    background: var(--accent-soft);
    font-size: 14px;
    line-height: 1.65;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }

  li.agent {
    margin: 14px 0 4px;
  }

  li.agent.follow {
    margin-top: 6px;
  }

  .head {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 6px;
    font-size: 13px;
    font-weight: 650;
  }

  .answer :global(.markdown > :first-child) {
    margin-top: 0;
  }

  .typing :global(.markdown > :last-child)::after {
    display: inline-block;
    width: 7px;
    height: 1.05em;
    margin-left: 2px;
    border-radius: 1px;
    background: var(--accent);
    content: '';
    vertical-align: -0.15em;
    animation: blink 1s steps(2) infinite;
  }

  @keyframes blink {
    50% {
      opacity: 0;
    }
  }

  .dots {
    display: flex;
    gap: 4px;
    padding: 8px 0;
  }

  .dots span {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--muted);
    opacity: 0.35;
    animation: dot 1.2s infinite ease-in-out;
  }

  .dots span:nth-child(2) {
    animation-delay: 0.15s;
  }

  .dots span:nth-child(3) {
    animation-delay: 0.3s;
  }

  @keyframes dot {
    40% {
      opacity: 1;
      transform: translateY(-3px);
    }
  }

  details {
    margin: 4px 0 8px;
  }

  summary {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    max-width: 100%;
    padding: 3px 10px;
    border-radius: 999px;
    background: var(--tint);
    color: var(--muted);
    font-size: 12px;
    cursor: pointer;
    list-style: none;
    user-select: none;
  }

  summary::-webkit-details-marker {
    display: none;
  }

  summary span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  details[open] summary :global(svg:last-child) {
    transform: rotate(180deg);
  }

  .thought {
    margin: 6px 0 4px;
    padding: 2px 0 2px 12px;
    border-left: 2px solid var(--border);
    color: var(--muted);
    font-size: 12.5px;
    line-height: 1.7;
    white-space: pre-wrap;
  }

  .tool.failed summary {
    color: var(--danger);
  }

  .tool .tag {
    padding: 0 5px;
    border-radius: 4px;
    background: rgb(0 0 0 / 7%);
    font-size: 10.5px;
  }

  pre {
    max-height: 260px;
    margin: 6px 0 0;
    padding: 8px 10px;
    overflow: auto;
    border-radius: 8px;
    background: var(--surface);
    color: var(--muted);
    font-family: var(--mono);
    font-size: 11.5px;
    line-height: 1.55;
    white-space: pre-wrap;
    word-break: break-all;
  }

  pre.result {
    color: var(--text);
  }

  .spin {
    flex: none;
    width: 11px;
    height: 11px;
    border: 2px solid currentColor;
    border-right-color: transparent;
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }

  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }

  .confirm {
    margin: 8px 0;
    padding: 14px 16px;
    border: 1px solid var(--agent-soft);
    border-radius: 12px;
    background: var(--surface);
    box-shadow: 0 0 0 3px var(--agent-soft);
  }

  .ask {
    color: var(--agent);
    font-size: 13px;
    font-weight: 600;
  }

  .draft {
    max-height: 280px;
    margin: 10px 0 12px;
    padding: 10px 12px;
    overflow: auto;
    border-radius: 8px;
    background: var(--bg);
  }

  .where {
    color: var(--muted);
    font-size: 11.5px;
  }

  .draft h3 {
    margin: 2px 0 6px;
    font-size: 15px;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }

  .confirm .actions {
    margin-top: 0;
  }

  .failed-line {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 6px 0;
    color: var(--danger);
    font-size: 13px;
  }

  .note {
    margin: 4px 0;
    color: var(--muted);
    font-size: 12px;
  }

  .tools-row {
    display: flex;
    gap: 2px;
    margin: 2px 0 0 -6px;
  }

  .compose {
    flex: none;
    width: 100%;
    max-width: 760px;
    margin: 0 auto;
    padding: 6px 40px 12px;
  }

  .field {
    padding: 10px 10px 6px 14px;
    border: 1px solid var(--border);
    border-radius: 18px;
    background: var(--surface);
    box-shadow: 0 4px 18px rgb(0 0 0 / 5%);
    transition: border-color 0.15s;
  }

  .field:focus-within {
    border-color: var(--accent);
  }

  textarea {
    display: block;
    width: 100%;
    max-height: 200px;
    padding: 2px 0;
    border: 0;
    outline: 0;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: 14px;
    line-height: 1.6;
    resize: none;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 4px;
  }

  .hint {
    flex: 1;
    color: var(--muted);
    font-size: 11px;
  }

  .send {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: 50%;
    background: var(--accent);
    color: #fff;
    cursor: pointer;
    transition: opacity 0.15s;
  }

  .send:disabled {
    opacity: 0.35;
    cursor: default;
  }

  .send.stop {
    background: var(--text);
  }

  .fine {
    margin-top: 6px;
    color: var(--muted);
    font-size: 11px;
    text-align: center;
  }

  @media (max-width: 767px) {
    .content {
      padding: 4px 16px 20px;
    }

    .compose {
      padding: 4px 12px 10px;
    }

    .hint {
      visibility: hidden;
    }

    .history {
      width: min(290px, calc(100vw - 32px));
    }
  }
</style>
