<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  import X from '@lucide/svelte/icons/x'
  import NotebookText from '@lucide/svelte/icons/notebook-text'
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
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import ImagePlus from '@lucide/svelte/icons/image-plus'
  import FileText from '@lucide/svelte/icons/file-text'
  import ChevronsDown from '@lucide/svelte/icons/chevrons-down'
  import Download from '@lucide/svelte/icons/download'
  import Search from '@lucide/svelte/icons/search'
  import AlarmClock from '@lucide/svelte/icons/alarm-clock'
  import ScrollText from '@lucide/svelte/icons/scroll-text'
  import Landmark from '@lucide/svelte/icons/landmark'
  import { tick, untrack, onDestroy } from 'svelte'
  import { scheduleWords } from '../lib/agenttasks.js'
  import AgentAvatar from './AgentAvatar.svelte'
  import AgentHome from './AgentHome.svelte'
  import Avatar from './Avatar.svelte'
  import AgentEditor from './AgentEditor.svelte'
  import Dialog from './Dialog.svelte'
  import Markdown from './Markdown.svelte'
  import { api } from '../lib/api.js'
  import { agentMemory } from '../lib/agentMemory.js'
  import { streamAgent } from '../lib/agentstream.js'
  import { createScrollFollow, chatBottomMargin } from '../lib/chatScroll.js'
  import { agents, agentsChanged, askFor, loadSiteModels, loadUsage, moderationWords, shortLink, toolLabel, waits, watchWords } from '../lib/agents.svelte.js'
  import Select from './Select.svelte'
  import { copyText, randomId } from '../lib/browser.js'
  import { forums } from '../lib/feed.svelte.js'
  import { route as pageRoute, link, navigate } from '../lib/router.svelte.js'
  import { session, isAdmin } from '../lib/session.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { relativeTime, fullTime, chatTime, showChatTime } from '../lib/time.js'
  import {
    attachmentName,
    byteLength,
    chatMarkdown,
    groupChats,
    groupToolActivity,
    toolActivityCounts,
    maxAttachmentBytes,
    maxAttachments,
    pasteLimit,
    readableFile,
    sizeWords,
    thoughtWords,
  } from '../lib/agentchat.js'

  // Embedded chats own their selection and never change the forum route.
  let { embeddedAgentId = null, writingDraftId = 'standalone', initialChatId = null, getWritingContext, onWritingChat, onAppend, appendLabel = tr('追加到正文'), appendDisabled = false, writingSelection = null, onClearWritingSelection, onWritingApply, onWritingDraft } = $props()
  const embedded = $derived(embeddedAgentId !== null)
  const route = $derived(embedded ? { agentId: embeddedAgentId, chatId: initialChatId } : pageRoute)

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
  let memoryOpen = $state(false)
  let deleting = $state({ open: false, busy: false })
  // The site model this chat talks to instead of the agent's own; 0 for its
  // own. Chosen before the first message, it is kept for the chat made then.
  let chatModel = $state(0)
  // Text attached to what is being written: files, or long text pasted.
  let files = $state([])
  let fileInput = $state()
  let dragging = $state(false)
  // The message just copied, for its button to say so a moment.
  let copied = $state(0)
  // A message of the person's being written again in place.
  let editing = $state({ id: 0, text: '' })
  let atBottom = $state(true)
  const follow = createScrollFollow()
  let historyQuery = $state('')
  const historyDefault = 230
  const historyMinimum = 190
  const historyMaximum = 420
  function storedHistoryWidth() {
    try {
      const value = localStorage.getItem('fansbbs.agent-history-width')
      const width = value === null ? historyDefault : Number(value)
      return Number.isFinite(width) ? Math.min(historyMaximum, Math.max(historyMinimum, width)) : historyDefault
    } catch { return historyDefault }
  }
  let historyWidth = $state(storedHistoryWidth())
  let historyAvailable = $state(860)
  let historyDrag = $state(null)
  const historyLimit = $derived(Math.min(historyMaximum, Math.max(historyMinimum, historyAvailable - 600)))
  const historyShownWidth = $derived(Math.min(historyLimit, historyWidth))

  function measureHistory(node) {
    historyAvailable = node.clientWidth
    const observer = new ResizeObserver(() => historyAvailable = node.clientWidth)
    observer.observe(node)
    return { destroy: () => { observer.disconnect(); historyDrag = null } }
  }
  function saveHistoryWidth() {
    try { localStorage.setItem('fansbbs.agent-history-width', String(historyWidth)) } catch { /* Session only. */ }
  }
  function sizeHistory(width, save = true) {
    historyWidth = Math.round(Math.min(historyLimit, Math.max(historyMinimum, width)))
    if (save) saveHistoryWidth()
  }
  function startHistoryResize(event) {
    if (event.button !== 0) return
    event.preventDefault()
    event.currentTarget.setPointerCapture(event.pointerId)
    historyDrag = { x: event.clientX, width: historyShownWidth }
  }
  function moveHistoryResize(event) {
    if (historyDrag) sizeHistory(historyDrag.width + event.clientX - historyDrag.x, false)
  }
  function finishHistoryResize() {
    if (!historyDrag) return
    historyDrag = null
    saveHistoryWidth()
  }
  function historyResizeKey(event) {
    const width = {
      ArrowLeft: historyShownWidth - 16, ArrowRight: historyShownWidth + 16,
      Home: historyMinimum, End: historyLimit,
    }[event.key]
    if (width === undefined) return
    event.preventDefault()
    event.stopPropagation()
    sizeHistory(width)
  }
  let renaming = $state({ open: false, chat: null, title: '', busy: false })
  let removing = $state({ open: false, chat: null, busy: false })
  let preview = $state({ open: false, name: '', text: '' })
  let imageMode = $state(false)
  let imageModels = $state([])
  let imageModel = $state(null)
  let imageLoading = $state(false)
  let imageSubmitting = $state(false)
  let imageRequestKey = ''
  let imageRequestSpec = ''

  const imageModelKey = () => `fansbbs.image-model:${session.user?.id}`
  async function enterImageMode() {
    imageMode = true
    imageLoading = true
    try {
      const result = await api('GET', '/api/v1/llm-models', { query: { kind: 'image' } })
      imageModels = result.enabled ? result.items : []
      let saved
      try { saved = Number(localStorage.getItem(imageModelKey())) } catch { /* Storage unavailable. */ }
      imageModel = imageModels.find((m) => m.id === saved)?.id ?? imageModels[0]?.id ?? null
      if (!imageModel) toast(tr('还没有可用的生图模型，请联系管理员配置或开放权限'))
    } catch (err) { toast(err.message) }
    finally { imageLoading = false }
    focusBox()
  }

  function rememberImageModel(value) {
    try { localStorage.setItem(imageModelKey(), String(value)) } catch { /* Storage unavailable. */ }
  }

  async function sendImage(prompt) {
    if (!prompt || !imageModel || imageLoading || imageSubmitting || streaming || running) return
    if (files.length) { toast(tr('生图暂不支持参考附件，请先移除附件')); return }
    imageSubmitting = true
    let id
    try {
      id = await ensureImageChat()
      const spec = JSON.stringify([id, imageModel, prompt])
      if (spec !== imageRequestSpec || !imageRequestKey) {
        imageRequestSpec = spec
        imageRequestKey = randomId()
      }
      rememberImageModel(imageModel)
      const result = await api('POST', `/api/v1/agent-chats/${id}/images`, {
        body: { model_id: imageModel, prompt, request_key: imageRequestKey },
      })
      imageRequestKey = ''
      imageUpdate(result)
      if (id === chatId) {
        if (running) watch(generation)
        await tick()
        toBottom()
      }
    } catch (err) {
      toast(err.message)
      if (id) recoverImageChat(id)
    } finally { imageSubmitting = false }
  }
  // When each answer began and stopped thinking, as seen here.
  let thinking = $state({})
  let now = $state(Date.now())
  let generation = 0
  // A chat this page just made: opening it in the address keeps what is shown.

  // Whether the visitor looks after it: their own, or one of the site's
  // for an administrator.
  const mine = $derived(agent && session.user && (agent.owner.id === session.user.id || (agent.site && isAdmin())))
  const ownedByMe = $derived(agent && session.user && agent.owner.id === session.user.id)

  $effect(() => {
    if (session.user?.id && !agents.site) untrack(loadSiteModels)
  })

  const modelOptions = $derived([
    { value: 0, label: tr('{0}（默认）', agent?.model_name ?? '') },
    ...(agents.site?.items ?? []).filter((m) => m.name !== agent?.model_name).map((m) => ({ value: m.id, label: m.name })),
  ])

  const modelName = $derived((chatModel && agents.site?.items?.find((m) => m.id === chatModel)?.name) || agent?.model_name)

  const currentChat = $derived(chats.find((c) => c.id === chatId))

  // What is written is kept for each chat until it is sent.
  const draftKey = () => (agent ? `fansbbs.agent-draft:${agent.id}:${chatId ?? (embedded ? `writing:${writingDraftId}` : 'new')}` : '')
  function restoreDraft() {
    try {
      text = localStorage.getItem(draftKey()) ?? ''
    } catch {
      text = ''
    }
    files = []
    editing = { id: 0, text: '' }
  }
  $effect(() => {
    const key = draftKey()
    const words = text
    if (!key) return
    try {
      if (words.trim()) localStorage.setItem(key, words)
      else localStorage.removeItem(key)
    } catch {
      // Private windows may not keep it.
    }
  })

  // The time an answer has been thinking, counted while it does.
  $effect(() => {
    if (!streaming && !running) return
    const timer = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(timer)
  })

  async function pickModel(value) {
    if (!chatId) return
    try {
      const chat = await api('PUT', `/api/v1/agent-chats/${chatId}/model`, { body: value ? { model_id: value } : {} })
      const at = chats.findIndex((c) => c.id === chat.id)
      if (at >= 0) chats[at] = { ...chats[at], model_id: chat.model_id }
    } catch (err) {
      toast(err.message)
      chatModel = chats.find((c) => c.id === chatId)?.model_id ?? 0
    }
  }

  $effect(() => {
    const id = route.agentId
    const edit = route.agentEdit || (route.agentTasks || route.agentLogs)
    session.user?.id
    untrack(() => {
      if (recentOwner !== session.user?.id) {
        agentMemory.clear()
        recentOwner = session.user?.id
        generation++
        agent = null
        chatId = null
        msgs = []
      }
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
      if (!agent || route.agentEdit || (route.agentTasks || route.agentLogs)) return
      if (id && id !== chatId) openChat(id)
    })
  })

  // The shared cache survives leaving this component. Session changes
  // clear it centrally; this owner guard also rejects a departing page.
  let recentOwner = session.user?.id
  function rememberChat() {
    if (!chatId || loading || error || recentOwner !== session.user?.id) return
    agentMemory.putChat(chatId, { items: $state.snapshot(msgs).filter((m) => !m.local), more, running: running || streaming })
  }
  function rememberAgent() {
    if (!agent || error || recentOwner !== session.user?.id) return
    agentMemory.putAgent(agent.id, { agent: $state.snapshot(agent), chats: $state.snapshot(chats) })
  }
  onDestroy(() => {
    rememberChat()
    rememberAgent()
    generation++
    dropPending()
  })

  async function openAgent(id) {
    rememberChat()
    rememberAgent()
    const mineGen = ++generation
    agent = null
    historyQuery = ''
    error = null
    chats = []
    chatId = null
    chatModel = 0
    msgs = []
    dropPending()
    const cachedAgent = agentMemory.getAgent(id)
    if (cachedAgent) {
      agent = cachedAgent.agent
      chats = cachedAgent.chats
      const want = route.chatId ?? (embedded ? null : chats[0]?.id) ?? null
      if (want) openChat(want)
      else { restoreDraft(); focusBox() }
      const metadataGen = generation
      try {
        const [a, list] = await Promise.all([api('GET', `/api/v1/agents/${id}`), api('GET', `/api/v1/agents/${id}/chats`)])
        if (metadataGen !== generation) return
        agent = a
        chats = list.items
        rememberAgent()
      } catch (err) {
        if (metadataGen !== generation) return
        if ([401, 403, 404].includes(err.status)) {
          generation++
          agentMemory.deleteAgent(id)
          if (chatId) agentMemory.deleteChat(chatId)
          msgs = []
          agent = null
          error = err
        } else toast(tr('Agent 信息更新失败，暂时显示已加载的内容'))
      }
      return
    }
    try {
      // A direct history link already identifies the messages: fetch them
      // alongside metadata instead of paying for another network round trip.
      const requestedChat = route.chatId
      const firstPage = requestedChat ? api('GET', `/api/v1/agent-chats/${requestedChat}/messages`, { query: { limit: 100 } })
        .then((page) => ({ page }), (err) => ({ err })) : null
      const [a, list] = await Promise.all([api('GET', `/api/v1/agents/${id}`), api('GET', `/api/v1/agents/${id}/chats`)])
      if (mineGen !== generation) return
      agent = a
      chats = list.items
      rememberAgent()
      const want = route.chatId ?? (embedded ? null : chats[0]?.id) ?? null
      if (want) await openChat(want, want === requestedChat ? firstPage : null)
      else {
        restoreDraft()
        focusBox()
      }
    } catch (err) {
      if (mineGen === generation) error = err
    }
  }

  async function openChat(id, pendingPage = null) {
    rememberChat()
    if (recentOwner !== session.user?.id) agentMemory.clear()
    recentOwner = session.user?.id
    const cached = agentMemory.getChat(id)
    const mineGen = ++generation
    error = null
    chatId = id
    chatModel = chats.find((c) => c.id === id)?.model_id ?? 0
    msgs = cached ? structuredClone(cached.items) : []
    more = cached?.more ?? false
    running = cached?.running ?? false
    loading = !cached
    dropPending()
    historyOpen = false
    thinking = {}
    restoreDraft()
    atBottom = true
    follow.reset()
    jumpOffered = false
    if (cached) {
      await tick()
      if (mineGen !== generation) return
      if (!goBack(id)) toBottom(true)
      focusBox()
    }
    const beforeRefresh = JSON.stringify(msgs)
    try {
      const result = pendingPage ? await pendingPage : { page: await api('GET', `/api/v1/agent-chats/${id}/messages`, { query: { limit: 100 } }) }
      if (mineGen !== generation) return
      if (result.err) throw result.err
      const page = result.page
      // A send, edit or image update while the cached chat was visible
      // takes precedence over the older GET response.
      if (cached && (streaming || JSON.stringify(msgs) !== beforeRefresh)) return
      if (cached) {
        const earliest = page.items[0]?.id
        const older = earliest ? msgs.filter((m) => m.id < earliest) : []
        const fresh = [...older, ...page.items]
        if (JSON.stringify(msgs) !== JSON.stringify(fresh)) msgs = fresh
        more = older.length ? more : page.more
        running = page.running
        rememberChat()
        if (running) watch(mineGen)
        followAfterRender()
        return
      }
      msgs = page.items
      more = page.more
      running = page.running
      if (running) watch(mineGen)
      // The messages are drawn first, and then gone back to where they were
      // left, or else to the last of them.
      loading = false
      atBottom = true
      follow.reset()
      jumpOffered = false
      await tick()
      if (!goBack(id)) toBottom(true)
      focusBox()
    } catch (err) {
      if (mineGen === generation) {
        if ([401, 403, 404].includes(err.status)) {
          agentMemory.deleteChat(id)
          msgs = []
          more = false
          running = false
          error = err
        } else if (cached) {
          toast(tr('对话更新失败，暂时显示已加载的消息'))
          if (running && !streaming) watch(mineGen)
        } else error = err
      }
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
        msgs = page.items
        running = page.running
        if (!running) refreshChats(chatId)
        followAfterRender()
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
    rememberChat()
    generation++
    follow.reset()
    jumpOffered = false
    chatId = null
    chatModel = 0
    msgs = []
    more = false
    running = false
    dropPending()
    historyOpen = false
    thinking = {}
    if (!embedded) navigate(`/agents/${agent.id}`)
    else onWritingChat?.(null)
    restoreDraft()
    focusBox()
  }

  function focusBox() {
    if (embedded) return
    tick().then(() => {
      if (matchMedia('(pointer: fine)').matches) box?.focus()
    })
  }

  const nearBottom = () => !scroller || scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight <= chatBottomMargin

  // Only an explicit jump or a sent message forces following back on.
  function toBottom(instant = false) {
    follow.reset(scroller?.scrollTop ?? 0)
    jumpOffered = false
    const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches
    scroller?.scrollTo({ top: scroller.scrollHeight, behavior: instant || reduced ? 'instant' : 'smooth' })
  }

  function followAfterRender() {
    if (!follow.following) return
    const ticket = follow.ticket()
    const mine = generation
    tick().then(() => {
      if (mine !== generation || !follow.allows(ticket) || loading) return
      scroller?.scrollTo({ top: scroller.scrollHeight, behavior: 'instant' })
    })
  }

  // Offered only when restoring a saved reading position, never merely
  // because the reader scrolls up during the current visit.
  let jumpOffered = $state(false)
  function pauseFollowing() {
    follow.pause(scroller?.scrollTop ?? 0)
    // Cancel a smooth jump already in progress as soon as input arrives.
    scroller?.scrollTo({ top: scroller.scrollTop, behavior: 'instant' })
  }

  function scrolled() {
    if (!scroller) return
    atBottom = nearBottom()
    follow.scrolled(scroller.scrollTop, scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight)
    if (follow.following) jumpOffered = false
    if (!loading && chatId) keepPlace(chatId)
  }

  let touchY = null
  function touchMoved(event) {
    const y = event.touches[0]?.clientY
    if (y != null && touchY != null && y > touchY) pauseFollowing()
    touchY = y ?? null
  }

  function readingKeys(event) {
    if (event.target.closest?.('input, textarea, select, [contenteditable="true"]')) return
    if (['ArrowUp', 'PageUp', 'Home'].includes(event.key) || (event.key === ' ' && event.shiftKey)) {
      pauseFollowing()
      event.stopPropagation()
    }
  }

  // Where each chat was left is kept, as the message at the top and how far
  // it is from the top, so that coming back goes there; nothing is kept for
  // a chat left at its latest.
  const placeKey = (id) => `fansbbs.agent-place:${id}`
  let placeTimer
  function keepPlace(id) {
    clearTimeout(placeTimer)
    placeTimer = setTimeout(() => {
      if (id !== chatId || loading || !scroller) return
      try {
        if (atBottom) return localStorage.removeItem(placeKey(id))
        const top = scroller.getBoundingClientRect().top
        const at = [...scroller.querySelectorAll('li[data-mid]')].find((li) => li.getBoundingClientRect().bottom > top)
        if (at) localStorage.setItem(placeKey(id), JSON.stringify({ id: Number(at.dataset.mid), offset: Math.round(at.getBoundingClientRect().top - top) }))
      } catch {
        // Not kept; the chat opens at its latest.
      }
    }, 250)
  }

  function goBack(id) {
    let place
    try {
      place = JSON.parse(localStorage.getItem(placeKey(id)) ?? 'null')
    } catch {
      return false
    }
    const go = () => {
      const li = place && scroller?.querySelector(`li[data-mid="${place.id}"]`)
      if (!li) return false
      scroller.scrollTop += li.getBoundingClientRect().top - scroller.getBoundingClientRect().top - place.offset
      if (!nearBottom()) follow.pause(scroller.scrollTop)
      scrolled()
      return true
    }
    if (!go()) return false
    jumpOffered = !follow.following
    // What is drawn late above it moves it; put back once more.
    const at = scroller.scrollTop
    setTimeout(() => id === chatId && scroller?.scrollTop === at && go(), 400)
    return true
  }

  // What is drawn after the messages, such as highlighted code, link cards
  // and pictures, makes them taller: kept at the last while one is there.
  let content = $state()
  // The box floats over the messages; they run on under it, and end above it.
  let composeHeight = $state(0)
  $effect(() => {
    if (!content) return
    const seen = new ResizeObserver(() => {
      if (follow.following && !loading) followAfterRender()
    })
    seen.observe(content)
    return () => seen.disconnect()
  })

  // Pieces of an answer are revealed smoothly using elapsed frame time, catching
  // up quickly when tokens arrive fast or when the turn finishes, so the display
  // stays fluid without lagging behind the stream.
  let pending = new Map()
  let finals = new Map()
  let frame = 0
  let lastStepAt = 0

  function take(text, dtMs, finishing) {
    const chars = Array.from(text)
    const len = chars.length
    if (!len) return ['', '']
    if (dtMs > 400 && len > 200) return [text, '']
    const baseRate = finishing ? 420 : 180
    const catchupMs = finishing ? 120 : 180
    const rate = Math.max(baseRate, (len * 1000) / catchupMs)
    const n = Math.min(len, Math.max(1, Math.ceil((rate * dtMs) / 1000)))
    return [chars.slice(0, n).join(''), chars.slice(n).join('')]
  }

  function step(now = performance.now()) {
    frame = 0
    const dtMs = lastStepAt ? Math.min(Math.max(now - lastStepAt, 8), 500) : 16
    lastStepAt = now
    for (const [id, d] of pending) {
      const m = msgs.find((x) => x.id === id)
      if (!m) {
        pending.delete(id)
        continue
      }
      const finishing = finals.has(id)
      // Once answer content arrives, flush any remaining reasoning immediately
      // so the reasoning tail never blocks the visible reply.
      if (d.reasoning && d.content) {
        m.reasoning = (m.reasoning ?? '') + d.reasoning
        d.reasoning = ''
      }
      if (d.reasoning) {
        const [shown, rest] = take(d.reasoning, dtMs, finishing)
        m.reasoning = (m.reasoning ?? '') + shown
        d.reasoning = rest
      } else if (d.content) {
        const [shown, rest] = take(d.content, dtMs, finishing)
        m.body += shown
        d.content = rest
      }
      if (!d.content && !d.reasoning) pending.delete(id)
    }
    for (const [id, data] of finals) {
      if (pending.has(id)) continue
      finals.delete(id)
      place(data)
    }
    followAfterRender()
    if (pending.size || finals.size) frame = requestAnimationFrame(step)
    else lastStepAt = 0
  }

  // Drops what was still to be shown, as when another chat opens.
  function dropPending() {
    if (frame) cancelAnimationFrame(frame)
    frame = 0
    lastStepAt = 0
    pending = new Map()
    finals = new Map()
  }

  function place(data) {
    const at = msgs.findIndex((x) => x.id === data.id)
    if (data.status !== 'streaming' && thinking[data.id] && !thinking[data.id].end) thinking[data.id].end = Date.now()
    if (at >= 0) msgs[at] = data
    else msgs.push(data)
    followAfterRender()
  }

  function onEvent(type, data) {
    if (type === 'editor_draft' && embedded) {
      const target = activeWritingTarget
      activeWritingTarget = null
      if (target && typeof data.body === 'string') onWritingApply?.(data.body, target)
      else onWritingDraft?.(data)
    } else if (type === 'delta') {
      if (data.reasoning && !thinking[data.id]) thinking[data.id] = { start: Date.now(), end: 0 }
      if (data.content && thinking[data.id] && !thinking[data.id].end) thinking[data.id].end = Date.now()
      const d = pending.get(data.id) ?? { content: '', reasoning: '' }
      d.content += data.content ?? ''
      d.reasoning += data.reasoning ?? ''
      pending.set(data.id, d)
      frame ||= requestAnimationFrame(step)
    } else if (type === 'message') {
      if (data.role === 'assistant') latestWritingAnswer = data
      // What the person said is in, in place of what was shown at once.
      if (data.role === 'user') msgs = msgs.filter((m) => !m.local)
      if (pending.has(data.id)) {
        finals.set(data.id, data)
        frame ||= requestAnimationFrame(step)
      } else place(data)
    } else if (type === 'reset') {
      dropPending()
      msgs = msgs.filter((m) => m.id <= data.after || m.local)
    }
  }

  let activeWritingTarget = null
  let latestWritingAnswer = null

  async function run(path, body) {
    latestWritingAnswer = null
    streaming = true
    const answering = agent.id
    agents.answering[answering] = true
    const mineGen = generation
    try {
      await streamAgent(embedded ? `${path}${path.includes('?') ? '&' : '?'}editor=1` : path, body, (type, data) => mineGen === generation && onEvent(type, data))
      if (mineGen === generation && activeWritingTarget && latestWritingAnswer?.status === 'done' && latestWritingAnswer.body?.trim() && !latestWritingAnswer.tool_calls?.length) {
        const target = activeWritingTarget
        activeWritingTarget = null
        onWritingApply?.(latestWritingAnswer.body, target)
      }
      return true
    } catch (err) {
      toast(err.message)
      return false
    } finally {
      streaming = false
      delete agents.answering[answering]
      msgs = msgs.filter((m) => !m.local)
      loadUsage()
      agentsChanged()
    }
  }

  let instructions = $state([])
  let instructionBusy = $state(false)
  let instructionEdit = $state({ id: 0, body: '' })
  const pendingInstructions = $derived(instructions.filter((q) => q.status === 'pending'))
  const receivedInstructionIds = $derived(new Set(instructions.filter((q) => q.message_id).map((q) => q.message_id)))

  async function refreshInstructions(id) {
    try {
      const page = await api('GET', `/api/v1/agent-chats/${id}/instructions`)
      if (id === chatId) instructions = page.items
    } catch { /* Keep pending instructions visible during a network interruption. */ }
  }
  $effect(() => {
    const id = chatId
    untrack(() => { instructions = []; instructionEdit = { id: 0, body: '' } })
    if (!id) return
    refreshInstructions(id)
    const timer = setInterval(() => {
      if (untrack(() => streaming || running || pendingInstructions.length)) refreshInstructions(id)
    }, 1500)
    return () => clearInterval(timer)
  })

  async function queueInstruction(interrupt = false) {
    const id = chatId
    const words = text.trim()
    if (!id || instructionBusy || (!words && !files.length)) return
    const originalFiles = files.map(({ name, text }) => ({ name, text }))
    const attached = [...originalFiles]
    if (getWritingContext) attached.push({ name: tr('当前文章草稿.md'), text: getWritingContext() })
    instructionBusy = true
    try {
      const q = await api('POST', `/api/v1/agent-chats/${id}/instructions`, { body: { body: words, attachments: attached, interrupt } })
      if (id !== chatId) return
      if (text.trim() === words) text = ''
      if (JSON.stringify(files) === JSON.stringify(originalFiles)) files = []
      instructions = [...instructions.filter((item) => item.id !== q.id), q]
      await refreshInstructions(id)
      // A run may have finished just after accepting the instruction. Refresh
      // its persisted state without replacing a still-streaming answer.
      if (!streaming && !running) {
        const page = await api('GET', `/api/v1/agent-chats/${id}/messages`, { query: { limit: 100 } })
        if (id === chatId) { msgs = page.items; running = page.running; if (running) watch(generation) }
      }
    } catch (err) {
      toast(err.message)
    } finally { instructionBusy = false }
  }
  async function changeInstruction(q, remove = false) {
    const id = chatId
    if (instructionBusy) return
    instructionBusy = true
    try {
      await api(remove ? 'DELETE' : 'PUT', `/api/v1/agent-chats/${id}/instructions/${q.id}`, remove ? undefined : { body: { body: instructionEdit.body } })
      if (id === chatId) instructionEdit = { id: 0, body: '' }
    } catch (err) { toast(err.message) }
    finally { await refreshInstructions(id); instructionBusy = false }
  }

  async function send(words = text) {
    words = words.trim()
    if (imageMode) return sendImage(words)
    if (streaming || running) return queueInstruction()
    const originalFiles = files.map(({ name, text }) => ({ name, text }))
    const attached = [...originalFiles]
    if ((!words && !attached.length) || streaming || running || imageSubmitting) return
    if (getWritingContext) {
      const context = getWritingContext()
      if (attached.length >= maxAttachments || byteLength(context) + attached.reduce((n, f) => n + byteLength(f.text), 0) > maxAttachmentBytes) {
        toast(tr('草稿和附件过大，请缩短内容或减少附件后再发送'))
        return
      }
      attached.push({ name: tr('当前文章草稿.md'), text: context })
    }
    const selectedTarget = writingSelection ? structuredClone($state.snapshot(writingSelection)) : null
    const fresh = !msgs.some((m) => m.role === 'user')
    text = ''
    files = []
    try {
      if (!chatId) {
        try {
          localStorage.removeItem(draftKey())
        } catch {
          // Nothing kept.
        }
        let chat = await api('POST', `/api/v1/agents/${agent.id}/chats`)
        if (chatModel) chat = await api('PUT', `/api/v1/agent-chats/${chat.id}/model`, { body: { model_id: chatModel } })
        chats = [chat, ...chats]
        chatId = chat.id
        if (!embedded) navigate(`/agents/${agent.id}/c/${chat.id}`, { replace: true })
        else onWritingChat?.(chat.id)
      }
    } catch (err) {
      text = words
      files = originalFiles
      toast(err.message)
      return
    }
    // Shown at once, as it will be once the site has it.
    msgs.push({ id: -Date.now(), local: true, role: 'user', body: words, attachments: attached, status: 'done', created_at: new Date().toISOString() })
    await tick()
    toBottom()
    activeWritingTarget = selectedTarget
    const ok = await run(`/api/v1/agent-chats/${chatId}/messages`, { body: words, attachments: attached })
    if (!ok && !msgs.some((m) => m.role === 'user' && m.body === words)) {
      text = words
      files = originalFiles
    }
    const chat = chats.find((c) => c.id === chatId)
    if (chat && !chat.title) chat.title = (words || attached[0]?.name || '').slice(0, 40)
    // Its model names the chat once it first answered, and sums up its
    // earlier part once it grows long.
    if (ok) for (const wait of fresh ? [2500, 7000] : [6000, 25000]) setTimeout(() => refreshChats(chat?.id), wait)
  }

  async function ensureImageChat() {
    if (!chatId) {
      let chat = await api('POST', `/api/v1/agents/${agent.id}/chats`)
      if (chatModel) chat = await api('PUT', `/api/v1/agent-chats/${chat.id}/model`, { body: { model_id: chatModel } })
      chats = [chat, ...chats]
      chatId = chat.id
      if (!embedded) navigate(`/agents/${agent.id}/c/${chat.id}`, { replace: true })
      else onWritingChat?.(chat.id)
    }
    return chatId
  }

  function imageUpdate(result) {
    if (result.job.chat_id !== chatId) return
    running = result.job.status === 'pending'
    for (const m of result.messages) place(m)
    if (text.trim() === result.job.prompt) text = ''
    if (!running) {
      agentsChanged()
      refreshChats(chatId)
    }
  }

  async function recoverImageChat(id) {
    try {
      const page = await api('GET', `/api/v1/agent-chats/${id}/messages`, { query: { limit: 100 } })
      if (id !== chatId) return
      msgs = page.items
      running = page.running
      if (running) watch(generation)
    } catch { /* A reload will recover the persisted job when the connection returns. */ }
  }

  let historyRequest = 0
  async function refreshChats() {
    const aid = agent?.id, uid = session.user?.id
    if (!aid || !uid) return
    const request = ++historyRequest
    const snapshot = chats.map((c) => `${c.id}:${c.title}`).join('|')
    try {
      const list = await api('GET', `/api/v1/agents/${aid}/chats`)
      if (request !== historyRequest || aid !== agent?.id || uid !== session.user?.id || snapshot !== chats.map((c) => `${c.id}:${c.title}`).join('|')) return
      chats = list.items.map((chat) => {
        const read = readThrough.get(`${uid}:${chat.id}`) || 0
        return chat.last_received_id && chat.last_received_id <= read ? { ...chat, unread: false } : chat
      })
    } catch { /* Keep the last known states while disconnected. */ }
  }

  let historyVersion = agents.version
  $effect(() => {
    const version = agents.version
    untrack(() => {
      if (version === historyVersion) return
      historyVersion = version
      refreshChats()
    })
  })
  const chatStates = $derived({ running: [tr('执行中'), 'busy'], awaiting: [tr('待确认'), 'wait'], error: [tr('出错'), 'error'], stopped: [tr('已停止'), 'muted'] })

  function startEdit(m) {
    if (streaming || running) return
    editing = { id: m.id, text: m.body }
  }

  function saveEdit(m) {
    const words = editing.text.trim()
    if ((!words && !m.attachments?.length) || streaming) return
    editing = { id: 0, text: '' }
    if (words === m.body) return
    // What followed goes at once, and the words take their place.
    msgs = [...msgs.filter((x) => x.id < m.id), { ...m, id: -Date.now(), local: true, body: words }]
    const id = chatId
    run(`/api/v1/agent-chats/${id}/edit`, { message_id: m.id, body: words }).then((ok) => (ok ? refreshChats(id) : openChat(id)))
  }

  function editKeys(event, m) {
    if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
      event.preventDefault()
      saveEdit(m)
    } else if (event.key === 'Escape') {
      event.preventDefault()
      event.stopPropagation()
      editing = { id: 0, text: '' }
    }
  }

  async function copy(m) {
    await copyText(m.body)
    copied = m.id
    setTimeout(() => copied === m.id && (copied = 0), 1600)
  }

  // Files the person picks, drops or pastes: text only, a few at a time.
  async function addFiles(list) {
    for (const file of list) {
      if (files.length >= maxAttachments) {
        toast(tr('最多附上 {0} 个文件', maxAttachments))
        return
      }
      if (!readableFile(file)) {
        toast(tr('「{0}」不是文本文件。目前只能附上文本、Markdown、代码和日志等文件', file.name))
        continue
      }
      if (file.size > maxAttachmentBytes) {
        toast(tr('「{0}」太大了，每个文件不超过 {1}', file.name, sizeWords(maxAttachmentBytes)))
        continue
      }
      const words = await file.text()
      if (words.includes('\0')) {
        toast(tr('「{0}」不是文本文件', file.name))
        continue
      }
      files.push({ name: file.name, text: words })
    }
    box?.focus()
  }

  function paste(event) {
    const data = event.clipboardData
    if (data?.files?.length) {
      event.preventDefault()
      addFiles(data.files)
      return
    }
    const words = data?.getData('text/plain') ?? ''
    if (words.length > pasteLimit) {
      event.preventDefault()
      if (byteLength(words) > maxAttachmentBytes) {
        toast(tr('粘贴的文本太长了，不超过 {0}', sizeWords(maxAttachmentBytes)))
        return
      }
      if (files.length >= maxAttachments) {
        toast(tr('最多附上 {0} 个文件', maxAttachments))
        return
      }
      files.push({ name: '', text: words })
    }
  }

  const withFiles = (event) => [...(event.dataTransfer?.types ?? [])].includes('Files')

  function dragOver(event) {
    if (!withFiles(event) || !agent || agent.disabled) return
    event.preventDefault()
    dragging = true
  }

  function dragLeave(event) {
    if (!event.currentTarget.contains(event.relatedTarget)) dragging = false
  }

  function drop(event) {
    if (!withFiles(event)) return
    event.preventDefault()
    dragging = false
    if (agent && !agent.disabled) addFiles(event.dataTransfer.files)
  }

  function exportChat() {
    menuOpen = false
    const md = chatMarkdown(agent, currentChat, msgs)
    const url = URL.createObjectURL(new Blob([md], { type: 'text/markdown;charset=utf-8' }))
    const a = document.createElement('a')
    a.href = url
    a.download = `${(currentChat?.title || agent.name).replace(/[\\/:*?"<>|]/g, ' ').trim() || 'chat'}.md`
    a.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  function openRename(chat) {
    menuOpen = historyOpen = false
    renaming = { open: true, chat, title: chat.title, busy: false }
  }

  async function rename() {
    const title = renaming.title.trim()
    if (!title) return
    renaming.busy = true
    try {
      const chat = await api('PUT', `/api/v1/agent-chats/${renaming.chat.id}`, { body: { title } })
      const at = chats.findIndex((c) => c.id === chat.id)
      if (at >= 0) chats[at] = { ...chats[at], title: chat.title }
      renaming.open = false
    } catch (err) {
      toast(err.message)
    } finally {
      renaming.busy = false
    }
  }

  function askRemove(chat) {
    menuOpen = historyOpen = false
    removing = { open: true, chat, busy: false }
  }

  // Typing anywhere writes in the box; Escape stops an answer.
  function windowKeys(event) {
    if (embedded) return
    if (!agent || route.agentEdit || (route.agentTasks || route.agentLogs) || document.querySelector('dialog[open]')) return
    if (event.key === 'Escape' && (streaming || running) && !editing.id) {
      stop()
      return
    }
    const t = event.target
    if (event.ctrlKey || event.metaKey || event.altKey || event.isComposing || event.key.length !== 1) return
    if (t.closest?.('input, textarea, select, [contenteditable="true"], [role="menu"], [role="listbox"]')) return
    if (agent.disabled || !box) return
    box.focus()
  }

  async function stop() {
    try {
      await api('POST', `/api/v1/agent-chats/${chatId}/stop`)
    } catch (err) {
      toast(err.message)
    }
  }

  function regenerate() {
    if (embedded) getWritingContext?.()
    run(`/api/v1/agent-chats/${chatId}/regenerate`)
  }

  let confirmationSelection = $state({})
  function selectedActions(turn) {
    return (confirmationSelection[turn.m.id] ?? []).filter((id) => turn.pending.some((call) => call.id === id))
  }
  function selectAction(turn, id, checked) {
    const ids = selectedActions(turn)
    confirmationSelection[turn.m.id] = checked ? [...ids.filter((one) => one !== id), id] : ids.filter((one) => one !== id)
  }
  function confirm(message, approve, ids) {
    if (streaming) return
    if (embedded) getWritingContext?.()
    const body = { message_id: message.id }
    if (ids !== undefined) body.tool_call_ids = ids
    run(`/api/v1/agent-chats/${chatId}/${approve ? 'approve' : 'decline'}`, body)
  }

  function keydown(event) {
    if (event.key === 'Enter' && !event.shiftKey && !event.isComposing && !event.ctrlKey && !event.altKey) {
      event.preventDefault()
      send()
    } else if (event.key === 'ArrowUp' && !text && !files.length && !event.isComposing) {
      // Up in an empty box writes the last thing said again.
      const last = msgs.findLast((m) => m.role === 'user')
      if (last && last.body) {
        event.preventDefault()
        startEdit(last)
      }
    }
  }

  // The box grows with what is written, up to a point.
  $effect(() => {
    text
    if (!box) return
    box.style.height = 'auto'
    box.style.height = Math.min(box.scrollHeight, 240) + 'px'
  })

  async function removeChat() {
    const chat = removing.chat
    removing.busy = true
    try {
      await api('DELETE', `/api/v1/agent-chats/${chat.id}`)
      chats = chats.filter((c) => c.id !== chat.id)
      removing.open = false
      if (chat.id === chatId) newChat()
      agentMemory.deleteChat(chat.id)
      agentsChanged()
    } catch (err) {
      toast(err.message)
    } finally {
      removing.busy = false
    }
  }

  const historyGroups = $derived.by(() => {
    const q = historyQuery.trim().toLowerCase()
    return groupChats(q ? chats.filter((c) => (c.title || tr('新对话')).toLowerCase().includes(q)) : chats)
  })

  // An administrator's own agent becomes one of the site's.
  let moving = $state({ open: false, busy: false })
  async function moveToSite() {
    moving.busy = true
    try {
      agent = await api('POST', `/api/v1/agents/${agent.id}/to-site`)
      moving.open = false
      agentsChanged()
      toast(tr('「{0}」已转为站点 Agent，到「编辑 Agent 设定」里选它分管的版块', agent.name))
    } catch (err) {
      toast(err.message)
    } finally {
      moving.busy = false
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
  // Where the summary of a long chat's earlier part ends: before the first
  // message after it, as far as it is shown.
  const summedBefore = $derived.by(() => {
    const upto = currentChat?.summary_upto
    if (!upto) return 0
    return shown.find((t) => t.m.id > upto)?.m.id ?? 0
  })

  // A long chat is said to be so once, until it is put away.
  let longSeen = $state({})
  const longKey = (id) => `fansbbs.agent-long:${id}`
  const longShown = $derived.by(() => {
    if (!currentChat?.summary_upto || longSeen[chatId]) return false
    try {
      return !localStorage.getItem(longKey(chatId))
    } catch {
      return true
    }
  })
  function putLongAway() {
    longSeen[chatId] = true
    try {
      localStorage.setItem(longKey(chatId), '1')
    } catch {
      // Shown again next time.
    }
  }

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
      const pending = m.status === 'awaiting' ? calls.filter((call) => !results[call.id] && waits(call.function.name)) : []
      out.push({ m, calls, results, pending, first: !prev || prev.m.role === 'user' })
    }
    return groupToolActivity(out)
  })
  const lastUserId = $derived(msgs.findLast((m) => m.role === 'user')?.id ?? null)
  const lastAgentId = $derived(msgs.findLast((m) => m.role === 'assistant')?.id)

  function args(call) {
    try {
      return JSON.parse(call.function.arguments || '{}')
    } catch {
      return {}
    }
  }

  // What a web search found, or the page read, as links to open; null for
  // other tools and for failures, shown as they came.
  function webSources(name, result) {
    if (!result || (name !== 'web_search' && name !== 'fetch_url')) return null
    try {
      const out = JSON.parse(result.body)
      if (out.error) return null
      if (name === 'web_search') return out.results ?? []
      return [{ url: out.url, title: out.title }]
    } catch {
      return null
    }
  }

  function forumName(id) {
    return forums.items.find((f) => f.id === id)?.name ?? tr('版块 #{0}', id)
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

  const placeholder = $derived(imageMode ? tr('描述你想生成的图片…') : agent ? (shown.length ? tr('回复 {0}…', agent.name) : tr('给 {0} 发消息', agent.name)) : '')
  const blank = $derived(!!agent && !route.agentEdit && !(route.agentTasks || route.agentLogs) && !loading && shown.length === 0)

  function thoughtLabel(m, turn) {
    const t = thinking[m.id]
    if (m.status === 'streaming' && !m.body?.trim() && !turn.calls.length) return t ? tr('思考中 · {0}', thoughtWords(now - t.start)) : tr('思考中…')
    if (t?.end) return tr('已思考 {0}', thoughtWords(t.end - t.start))
    return tr('思考过程')
  }
  const initialLoading = delayedLoading(() => !!route.agentId && !agent && !error, () => route.agentId)
  const messagesLoading = delayedLoading(() => loading, () => `${route.agentId}:${chatId}`)
  let pageVisible = $state(!document.hidden)
  const readThrough = new Map()
  const reading = new Set()
  async function markVisibleRead() {
    if (!pageVisible || !atBottom || loading || streaming || !chatId) return
    const latest = msgs.filter((m) => !m.local && m.role === 'assistant' && m.status !== 'streaming').at(-1)
    if (!latest?.id) return
    const id = chatId, upto = latest.id, key = `${session.user?.id}:${id}`
    if (upto <= (readThrough.get(key) || 0) || reading.has(key)) return
    reading.add(key)
    try {
      await api('POST', `/api/v1/agent-chats/${id}/read`, { body: { message_id: upto } })
      readThrough.set(key, upto)
      const chat = chats.find((c) => c.id === id)
      if (chat && (!chat.last_received_id || chat.last_received_id <= upto)) chat.unread = false
      agentsChanged()
    } catch { /* Retry on the next poll or when the reader returns. */ }
    finally { reading.delete(key) }
  }
  $effect(() => {
    msgs.map((m) => [m.id, m.status]), atBottom, loading, streaming, chatId, pageVisible
    untrack(markVisibleRead)
  })
  // A scheduled task can post into an idle chat while it is open.
  $effect(() => {
    const id = chatId, uid = session.user?.id
    if (!id || !uid) return
    const timer = setInterval(async () => {
      if (document.hidden) return
      refreshChats()
      if (loading || streaming || running) return
      const mine = generation
      try {
        const page = await api('GET', `/api/v1/agent-chats/${id}/messages`, { query: { limit: 100 } })
        if (mine !== generation || streaming || loading) return
        const known = new Map(msgs.filter((m) => !m.local).map((m) => [m.id, m]))
        for (const message of page.items) known.set(message.id, message)
        msgs = [...known.values()].sort((a,b) => a.id-b.id)
        running = page.running
        if (running) watch(mine)
        followAfterRender()
        markVisibleRead()
      } catch {}
    }, 15000)
    return () => clearInterval(timer)
  })

</script>

{#snippet toolResult(entry, active)}
  {@const { call, result } = entry}
  {@const label = embedded && ['create_post', 'update_post'].includes(call.function.name) ? { words: tr('填入编辑器'), detail: '' } : toolLabel(call.function.name, call.function.arguments)}
  <details class="tool" class:failed={result && result.body.startsWith('{"error"')}>
    <summary>
      <Wrench size={13} />
      <span>{label.words}{#if label.detail}「{label.detail}」{/if}</span>
      {#if !result && active}<span class="spin" aria-label={tr('进行中')}></span>{/if}
      {#if result?.body.startsWith('{"declined"')}<span class="tag">{tr('未执行')}</span>{/if}
      <ChevronDown size={13} />
    </summary>
    {#if webSources(call.function.name, result)}
      <ul class="sources">
        {#each webSources(call.function.name, result) as src (src.url)}
          <li>
            <a href={src.url} target="_blank" rel="noopener noreferrer">{src.title || src.url}</a>
            <span class="host">{shortLink(src.url) + (src.published ? ` · ${src.published}` : '')}</span>
          </li>
        {:else}
          <li class="none">{tr('没有搜到结果')}</li>
        {/each}
      </ul>
    {:else}
      <pre>{pretty(call.function.arguments)}</pre>
      {#if result}<pre class="result">{pretty(result.body)}</pre>{/if}
    {/if}
  </details>
{/snippet}

{#snippet historyItems(menu = false)}
            {#if chats.length === 0}
              <p class="none">{tr('还没有对话。')}</p>
            {:else if historyGroups.length === 0}
              <p class="none">{tr('没有找到。')}</p>
            {/if}
            {#each historyGroups as group (group.label)}
              <p class="group">{group.label}</p>
              {#each group.chats as chat (chat.id)}
                {@const state = chatStates[chat.id === chatId && (streaming || running) ? 'running' : chat.status]}
                <div class="row" class:current={chat.id === chatId} class:unread={chat.unread}>
                  <a role={menu ? 'menuitem' : undefined} aria-current={chat.id === chatId ? 'page' : undefined} href="/agents/{agent.id}/c/{chat.id}" onclick={link}>
                    <span class="history-title">
                      {#if chat.unread}<span class="chat-unread-dot" role="img" aria-label={tr('有未读消息')} title={tr('有未读消息')}></span>{/if}
                      <span class="title" title={chat.title || tr('新对话')}>{chat.title || tr('新对话')}</span>
                    </span>
                    <span class="history-meta">
                      {#if chat.unread}<span class="chat-unread-label">{tr('未读')}</span>{/if}
                      {#if state}<span class="chat-state {state[1]}">{state[0]}</span>{/if}
                      <time datetime={chat.last_message_at} title={fullTime(chat.last_message_at)}>{relativeTime(chat.last_message_at)}</time>
                    </span>
                  </a>
                  <div class="history-actions">
                    <button class="icon-btn row" aria-label={tr('重命名这个对话')} title={tr('重命名')} onclick={() => openRename(chat)}><Pencil size={13} /></button>
                    <button class="icon-btn row danger" aria-label={tr('删除这个对话')} title={tr('删除')} onclick={() => askRemove(chat)}><Trash2 size={13} /></button>
                  </div>
                </div>
              {/each}
            {/each}
{/snippet}

<svelte:window onkeydown={windowKeys} onfocus={() => { pageVisible = true; markVisibleRead(); refreshChats() }} />
<svelte:document onvisibilitychange={() => { pageVisible = !document.hidden }} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<section class="pane" class:embedded class:blank aria-label={tr('和 Agent 聊天')} ondragover={dragOver} ondragleave={dragLeave} ondrop={drop}>
  {#if route.agentEdit}
    {#key route.agentId}
      <AgentEditor agentId={route.agentId} siteAgent={route.siteAgent} />
    {/key}
  {:else if route.agentTaskEdit}
    {#key `${route.agentId}:${route.agentTaskId ?? 'new'}`}
      {#await import('./AgentTaskEditor.svelte') then { default: AgentTaskEditor }}
        <AgentTaskEditor agentId={route.agentId} taskId={route.agentTaskId} />
      {/await}
    {/key}
  {:else if route.agentTasks}
    {#key route.agentId}
      <!-- Few open it, so it is loaded when they do. -->
      {#await import('./AgentTasks.svelte') then { default: AgentTasks }}
        <AgentTasks agentId={route.agentId} />
      {/await}
    {/key}
  {:else if route.agentLogs}
    {#key route.agentId}
      {#await import('./AgentLogs.svelte') then { default: AgentLogs }}
        <AgentLogs agentId={route.agentId} />
      {/await}
    {/key}
  {:else if !route.agentId && session.user && agents.site?.enabled !== false}
    <div class="scroll"><AgentHome /></div>
  {:else if !route.agentId}
    <div class="guide state">
      <p>{tr('从左侧选择一个 Agent 开始聊天。')}</p>
      <p>{tr('Agent 由站点运行，可以搜索知识库、阅读帖子，帮你找答案、总结讨论。你可以给它写设定，也可以公开给大家用。')}</p>
      {#if session.user && agents.site?.enabled !== false}
        <a class="btn primary" href="/agents/new" onclick={link}><Plus size={15} />{tr('新建 Agent')}</a>
      {/if}
    </div>
  {:else if error}
    <div class="guide state">
      <p>{error.status === 404 ? tr('这个 Agent 不存在，或者没有公开。') : error.message}</p>
      {#if !embedded}<a class="btn plain" href="/agents" onclick={link}>{tr('返回')}</a>{/if}
    </div>
  {:else if !agent}
    <div class="bar">
      {#if !embedded}<a class="icon-btn" href="/agents" aria-label={tr('返回 Agent 列表')} title={tr('关闭')} onclick={link}><X size={20} /></a>{/if}
    </div>
    <div class="scroll" aria-busy="true" aria-label={tr('加载中')}>
      {#if initialLoading.visible}
        <div class="content loading">
          <span class="skeleton" style:width="64px" style:height="64px" style:border-radius="20px" style:margin="40px auto 16px"></span>
          <span class="skeleton" style:width="40%" style:height="20px" style:margin="0 auto 10px"></span>
          <span class="skeleton" style:width="60%" style:height="14px" style:margin="0 auto"></span>
        </div>
      {/if}
    </div>
  {:else}
    <div class="chat-layout" class:history-resizing={!!historyDrag} style:--history-width="{historyShownWidth}px" use:measureHistory>
      {#if !embedded}
      <aside id="agent-chat-history" class="history-sidebar" aria-label={tr('历史话题')}>
        <div class="history-heading">
          <h2>{tr('历史话题')}</h2>
          <button class="btn small" onclick={newChat} disabled={!chatId && !msgs.length}><Plus size={15} />{tr('新对话')}</button>
        </div>
        <label class="find sidebar-search">
          <Search size={14} />
          <input type="search" placeholder={tr('搜索历史话题')} aria-label={tr('搜索历史话题')} bind:value={historyQuery} />
        </label>
        <nav class="history history-list" aria-label={tr('选择历史对话')}>
          {@render historyItems()}
        </nav>
      </aside>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions (Focusable separators support keyboard resizing.) -->
      <div class="history-resizer" role="separator" tabindex="0" aria-label={tr('调整历史话题宽度')}
        aria-orientation="vertical" aria-controls="agent-chat-history" aria-valuemin={historyMinimum}
        aria-valuemax={historyLimit} aria-valuenow={historyShownWidth} aria-valuetext={tr('{0} 像素', historyShownWidth)}
        title={tr('拖动调整宽度，双击恢复默认；方向键微调')}
        onpointerdown={startHistoryResize} onpointermove={moveHistoryResize}
        onpointerup={finishHistoryResize} onpointercancel={finishHistoryResize} onlostpointercapture={finishHistoryResize}
        onkeydown={historyResizeKey} ondblclick={() => sizeHistory(historyDefault)}></div>
      {/if}
      <div class="chat-main">
    {#if !embedded}
    <div class="bar">
      <a class="icon-btn" href="/agents" aria-label={tr('返回 Agent 列表')} title={tr('关闭')} onclick={link}><X size={20} /></a>
      <div class="who">
        {#if agent.profile_url}<a href={agent.profile_url} onclick={link} aria-label="{tr('查看')} {agent.name} {tr('的主页')}" title={tr('查看 Agent 主页')}><AgentAvatar {agent} size={28} /></a>{:else}<AgentAvatar {agent} size={28} />{/if}
        <span class="names">
          <strong>{agent.name}</strong>
          <span class="sub">{currentChat?.title || modelName}{#if !mine && !currentChat?.title} · @{agent.owner.username}{/if}</span>
        </span>
      </div>
      <span class="spacer"></span>
      <button class="icon-btn compact-new" aria-label={tr('新对话')} title={tr('新对话')} onclick={newChat} disabled={!chatId && !msgs.length}><Plus size={19} /></button>
      <div class="menu-wrap compact-history" use:outside={() => (historyOpen = false)}>
        <button class="icon-btn" aria-label={tr('历史对话')} title={tr('历史对话')} aria-expanded={historyOpen} onclick={() => (historyOpen = !historyOpen)}><History size={18} /></button>
        {#if historyOpen}
          <div class="menu history" role="menu">
            {#if chats.length > 6}
              <label class="find">
                <Search size={13} />
                <input type="search" placeholder={tr('搜索对话')} aria-label={tr('搜索对话')} bind:value={historyQuery} />
              </label>
            {/if}
            {@render historyItems(true)}
          </div>
        {/if}
      </div>
      {#if agent}
        <div class="menu-wrap" use:outside={() => (menuOpen = false)}>
          <button class="icon-btn" aria-label={tr('更多')} title={tr('更多')} aria-expanded={menuOpen} onclick={() => (menuOpen = !menuOpen)}><Ellipsis size={19} /></button>
          {#if menuOpen}
            <div class="menu" role="menu">
              <button role="menuitem" onclick={() => { menuOpen = false; memoryOpen = true }}><Brain size={15} />{tr('跨对话记忆')}</button>
              {#if currentChat}
                <button role="menuitem" onclick={() => openRename(currentChat)}><Pencil size={15} />{tr('重命名对话')}</button>
                <button role="menuitem" onclick={exportChat} disabled={!msgs.length}><Download size={15} />{tr('导出为 Markdown')}</button>
                <button role="menuitem" class="danger" onclick={() => askRemove(currentChat)}><Trash2 size={15} />{tr('删除对话')}</button>
              {/if}
              {#if currentChat && mine}<hr />{/if}
              {#if mine}
                <a role="menuitem" href="/agents/{agent.id}/edit" onclick={(e) => ((menuOpen = false), link(e))}><Pencil size={15} />{tr('编辑 Agent 设定')}</a>
                <a role="menuitem" href="/agents/{agent.id}/tasks" onclick={(e) => ((menuOpen = false), link(e))}><AlarmClock size={15} />{tr('定时任务')}</a>
                <a role="menuitem" href="/agents/{agent.id}/logs" onclick={(e) => ((menuOpen = false), link(e))}><ScrollText size={15} />{tr('运行日志')}</a>
                {#if ownedByMe && !agent.site && isAdmin()}
                  <button role="menuitem" onclick={() => ((menuOpen = false), (moving = { open: true, busy: false }))}><Landmark size={15} />{tr('转为站点 Agent')}</button>
                {/if}
                <button role="menuitem" class="danger" onclick={() => ((menuOpen = false), (deleting = { open: true, busy: false }))}><Trash2 size={15} />{tr('删除 Agent')}</button>
              {/if}
            </div>
          {/if}
        </div>
      {/if}
    </div>

    {/if}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions (Keyboard scrolling region.) -->
    <div class="scroll" bind:this={scroller} onscroll={scrolled}
      onwheel={(event) => { if (event.deltaY < 0) pauseFollowing() }}
      ontouchstart={(event) => touchY = event.touches[0]?.clientY ?? null}
      ontouchmove={touchMoved} ontouchend={() => touchY = null} ontouchcancel={() => touchY = null}
      onkeydown={readingKeys} tabindex="0" role="region" aria-label={tr('Agent 对话内容')}>
      <div class="content" bind:this={content} style:padding-bottom={blank ? undefined : `${composeHeight + 16}px`}>
        {#if agent.disabled}
          <p class="notice">{tr('这个 Agent 已被管理员停用，不能再聊天。')}</p>
        {/if}
        {#if loading}
          {#if messagesLoading.visible}
            <div class="loading" aria-busy="true" aria-label={tr('加载中')}>
              {#each [1, 3, 1, 4] as lines, i}
                <span class="skeleton" class:right={i % 2 === 0} style:height="{24 + lines * 16}px"></span>
              {/each}
            </div>
          {/if}
        {:else if shown.length === 0}
          <div class="intro">
            <AgentAvatar {agent} size={68} />
            <h1>{agent.name}</h1>
            <p class="by">
              {#if agent.site}{tr('站点 Agent · 管理员共同维护')}{:else if mine}{tr('你的 Agent')}{:else}@{agent.owner.username} {tr('创建')}{/if} · {agent.model_name}
              {#if agent.visibility === 'public'} · <Globe size={11} /> {tr('公开')}{/if}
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
            <button class="btn plain small earlier" onclick={loadEarlier}>{tr('加载更早的消息')}</button>
          {/if}
          <ol>
            {#each shown as turn, index (turn.m.id)}
              {@const m = turn.m}
              {@const hasBody = !!m.body?.trim()}
              {@const hasReasoning = !!m.reasoning?.trim()}
              {#if m.id === summedBefore}
                <li class="summed">
                  <details>
                    <summary><NotebookText size={14} />{tr('较早的对话已整理成摘要，Agent 按摘要记得其中的要点')}</summary>
                    <div class="summary-text"><Markdown source={currentChat.summary} /></div>
                  </details>
                </li>
              {/if}
              {#if showChatTime(m.created_at, shown[index - 1]?.m.created_at)}
                <li class="message-time"><time datetime={m.created_at} title={fullTime(m.created_at)}>{chatTime(m.created_at)}</time></li>
              {/if}
              {#if m.role === 'user'}
                <li class="user" class:editing={editing.id === m.id} data-mid={m.id > 0 ? m.id : undefined}>
                  {#if session.user}<span class="face"><Avatar user={session.user} size={44} /></span>{/if}
                  {#if m.attachments?.length}
                    <div class="files sent">
                      {#each m.attachments as f, i}
                        <button class="file" onclick={() => (preview = { open: true, name: attachmentName(f, i), text: f.text })}>
                          <FileText size={15} /><span class="fname">{attachmentName(f, i)}</span><span class="fsize">{sizeWords(byteLength(f.text))}</span>
                        </button>
                      {/each}
                    </div>
                  {/if}
                  {#if editing.id === m.id}
                    <div class="edit">
                      <!-- svelte-ignore a11y_autofocus -->
                      <textarea aria-label={tr('修改这条消息')} maxlength="8000" autofocus bind:value={editing.text} onkeydown={(e) => editKeys(e, m)}></textarea>
                      <div class="edit-actions">
                        <span class="note">{tr('修改后会从这里重新回答，之后的对话将被替换。')}</span>
                        <button class="btn small" onclick={() => (editing = { id: 0, text: '' })}>{tr('取消')}</button>
                        <button class="btn primary small" disabled={streaming || (!editing.text.trim() && !m.attachments?.length)} onclick={() => saveEdit(m)}>{tr('发送')}</button>
                      </div>
                    </div>
                  {:else}
                    {#if m.body}<div class="bubble" title={fullTime(m.created_at)}>{m.body}</div>{/if}
                    {#if receivedInstructionIds.has(m.id)}<span class="instruction-status">{tr('补充指令 · 已接收')}</span>{/if}
                    <div class="tools-row hover" class:gone={m.local}>
                      {#if m.body}
                        <button class="icon-btn row" title={copied === m.id ? tr('已复制') : tr('复制')} aria-label={tr('复制')} onclick={() => copy(m)}>
                          {#if copied === m.id}<Check size={14} />{:else}<Copy size={14} />{/if}
                        </button>
                      {/if}
                      {#if !streaming && !running && !agent.disabled && !m.image_generated}
                        <button class="icon-btn row" title={tr('修改')} aria-label={tr('修改')} onclick={() => startEdit(m)}><Pencil size={14} /></button>
                      {/if}
                    </div>
                  {/if}
                </li>
              {:else if hasBody || turn.toolGroup || turn.pending.length || m.status === 'error' || m.status === 'stopped' || m.error || (m.status === 'streaming' && m.image_generated)}
                <li class="agent" class:follow={!turn.first} data-mid={m.id > 0 ? m.id : undefined}>
                  {#if turn.first}
                    <a class="face" href={agent.profile_url || "/agents"} onclick={link} title="{tr('查看')} {agent.name} {tr('的主页')}" aria-label="{tr('查看')} {agent.name} {tr('的主页')}"><AgentAvatar {agent} size={44} /></a>
                  {/if}
                  {#if turn.toolGroup}
                    {@const active = (streaming || running) && turn.toolGroup.userID === lastUserId}
                    {@const activity = toolActivityCounts(turn.toolGroup, active)}
                    {@const thinkingNow = active && turn.toolGroup.thoughts.some((message) => message.status === 'streaming')}
                    <details class="tool-group" class:failed={activity.failed > 0}>
                      <summary>
                        <Brain size={13} />
                        <span>{tr('思考过程')}{#if activity.total} {tr('· 工具调用')} {activity.total} {tr('次')}{/if}{#if activity.running} · {activity.running} {tr('项执行中')}{/if}{#if activity.failed} · {activity.failed} {tr('项失败')}{/if}{#if activity.declined} · {activity.declined} {tr('项未执行')}{/if}{#if activity.unfinished} · {activity.unfinished} {tr('项未完成')}{/if}</span>
                        {#if activity.running || thinkingNow}<span class="spin" aria-label={tr('处理中')}></span>{/if}
                        <ChevronDown size={13} />
                      </summary>
                      <div class="tool-group-details">
                        {#each turn.toolGroup.steps as entry (entry.key)}
                          {#if entry.kind === 'thought'}
                            {#if entry.m.reasoning?.trim()}
                              <details class="thinking">
                                <summary><Brain size={13} /><span class:live={entry.m.status === 'streaming'}>{tr('第 {0} 轮 ·', entry.round)} {thoughtLabel(entry.m, { calls: [] })}</span><ChevronDown size={13} /></summary>
                                <div class="thought">{entry.m.reasoning}</div>
                              </details>
                            {/if}
                          {:else}
                            {@render toolResult(entry, active)}
                          {/if}
                        {/each}
                      </div>
                    </details>
                  {/if}
                  {#if hasBody}
                    <div class="answer" class:typing={m.status === 'streaming'} title={m.status === 'streaming' ? undefined : fullTime(m.updated_at)}><Markdown source={m.body} /></div>
                  {:else if m.status === 'streaming' && !hasReasoning && !turn.calls.length && !turn.toolGroup}
                    {#if m.image_generated}<p class="image-status" role="status">{tr('正在生成图片…')}</p>{:else}<div class="dots" aria-label={tr('正在回答')}><span></span><span></span><span></span></div>{/if}
                  {/if}
                  {#if turn.pending.length > 1}
                    <div class="batch-heading">
                      <strong>{tr('待确认的动作（{0} 项）', turn.pending.length)}</strong>
                      <label><input type="checkbox" checked={selectedActions(turn).length === turn.pending.length}
                        indeterminate={selectedActions(turn).length > 0 && selectedActions(turn).length < turn.pending.length}
                        disabled={streaming} onchange={(event) => confirmationSelection[m.id] = event.currentTarget.checked ? turn.pending.map((call) => call.id) : []} />{tr('全选')}</label>
                    </div>
                  {/if}
                  {#each turn.pending as call (call.id)}
                    {@const result = turn.results[call.id]}
                    {@const a = args(call)}
                    {#if m.status === 'awaiting' && !result && waits(call.function.name)}
                      {@const name = call.function.name}
                      {@const ask = embedded && ['create_post', 'update_post'].includes(name) ? { what: tr('填入文章编辑器'), button: tr('填入编辑器'), danger: false } : askFor(name)}
                      <div class="confirm" class:danger={ask.danger}>
                        {#if turn.pending.length > 1}
                          <label class="ask"><input type="checkbox" checked={selectedActions(turn).includes(call.id)} disabled={streaming}
                            onchange={(event) => selectAction(turn, call.id, event.currentTarget.checked)} />
                            <span>{agent.name} {tr('想以你的名义')}{ask.what}{!embedded && (name === 'create_post' || name === 'create_comment') ? tr('，内容会标注为 Agent 发布') : ''}：</span></label>
                        {:else}
                          <p class="ask">{agent.name} {tr('想以你的名义')}{ask.what}{!embedded && (name === 'create_post' || name === 'create_comment') ? tr('，内容会标注为 Agent 发布') : ''}：</p>
                        {/if}
                        <div class="draft">
                          {#if name === 'create_post'}
                            <p class="where">{forumName(a.forum_id)}</p>
                            <h3>{a.title}</h3>
                            <Markdown source={a.body ?? ''} />
                          {:else if name === 'create_comment'}
                            <p class="where">{tr('回复帖子 #')}{a.post_id}</p>
                            <Markdown source={a.body ?? ''} />
                          {:else if name === 'update_post'}
                            <p class="where">{tr('帖子 #')}{a.id}{a.tags ? tr('· 标签改为 {0}', a.tags.join(tr('、|list')) || '无') : ''}</p>
                            {#if a.title}<h3>{a.title}</h3>{/if}
                            {#if a.body}<Markdown source={a.body} />{:else if !a.title && !a.tags}<p class="where">{tr('（没有要改的内容）')}</p>{/if}
                          {:else if name === 'update_comment'}
                            <p class="where">{tr('回复 #')}{a.id}</p>
                            <Markdown source={a.body ?? ''} />
                          {:else if name === 'delete_post' || name === 'delete_comment'}
                            <p class="where">{name === 'delete_post' ? tr('帖子') : tr('回复')} #{a.id}{tr('，删除后不能恢复')}</p>
                          {:else if name === 'moderate_post'}
                            <p class="where">{tr('帖子 #')}{a.id}</p>
                            <p>{moderationWords(a, forumName).join('，') || tr('（没有要改的）')}</p>
                          {:else if name === 'watch'}
                            <p>{a.forum_id ? tr('版块「{0}」', forumName(a.forum_id)) : tr('帖子 #{0}', a.post_id)}：{watchWords(a.level)}</p>
                          {:else if name === 'send_message'}
                            <p class="where">{a.conversation_id ? tr('回复私信 #{0}', a.conversation_id) : tr('发给 {0}', [...(a.usernames ?? []).map((u) => '@' + u), ...(a.group_ids ?? []).map((g) => `用户组 #${g}`)].join(tr('、|list')))}</p>
                            {#if a.title}<h3>{a.title}</h3>{/if}
                            <Markdown source={a.body ?? ''} />
                          {:else if name === 'create_todo' || name === 'update_todo'}
                            <p class="where">{name === 'create_todo' ? tr('版块「{0}」', forumName(a.forum_id)) : tr('待办 #{0} · 版本 {1}', a.id, a.version)}</p>
                            {#if a.title}<h3>{a.title}</h3>{/if}
                            {#if a.assignees || a.assignee}<p>{tr('负责人：')}{(a.assignees || [a.assignee]).map((u) => '@' + u).join(tr('、|list'))}</p>{/if}
                            {#if a.tags}<p>{tr('待办标签：')}{a.tags.join(tr('、|list')) || tr('无')}</p>{/if}
                            {#if a.due_at !== undefined}<p>{tr('截止时间：')}{a.due_at || tr('未设置')}</p>{/if}
                            {#if a.post_id !== undefined}<p>{tr('关联帖子：')}{a.post_id ? '#' + a.post_id : tr('无')}</p>{/if}
                            {#if a.body}<Markdown source={a.body} />{/if}
                          {:else if name === 'delete_todo'}
                            <p class="where">{tr('待办 #')}{a.id} {tr('· 版本')} {a.version}{tr('，将连同回复、处理记录和提醒一起删除，无法恢复。')}</p>
                          {:else if name === 'act_on_todo'}
                            <p class="where">{tr('待办 #')}{a.id} · {{comment:tr('回复'),accept:tr('接收任务'),reject:tr('拒绝任务'),submit:tr('提交成果|verb'),approve:tr('验收通过'),return:tr('退回补充'),cancel:tr('取消任务')}[a.action] || a.action}</p>
                            {#if a.body}<Markdown source={a.body} />{/if}
                          {:else if name === 'create_task' || name === 'update_task'}
                            <h3>{a.name}</h3>
                            <p class="where">{scheduleWords({ hour: 0, minute: 0, interval_hours: 24, ...a })}{tr('（北京时间）')}{a.auto_approve ? tr('· 发帖和回复不用等你确认') : ''}{a.enabled === false ? tr('· 先不启用') : ''}</p>
                            <p>{a.prompt}</p>
                          {:else if name === 'delete_task'}
                            <p class="where">{tr('定时任务 #')}{a.id}{tr('，它的对话会保留')}</p>
                          {:else if name === 'create_forum_group'}
                            <h3>{a.name}</h3>
                            <p class="where">{tr('版块组 · 排序')} {a.position ?? 0}</p>
                          {:else if name === 'create_forum'}
                            <h3>{a.name}</h3>
                            <p class="where">/{a.slug}{a.group_id ? tr('· 分组 #{0}', a.group_id) : ''}{a.parent_id ? tr('· 放在「{0}」下', forumName(a.parent_id)) : ''}</p>
                            {#if a.description}<p>{a.description}</p>{/if}
                          {:else}
                            {#if name === 'update_forum'}<p class="where">{tr('版块「{0}」',forumName(a.id))}</p>{/if}
                            <pre>{pretty(call.function.arguments)}</pre>
                          {/if}
                        </div>
                        {#if turn.pending.length === 1}
                          <div class="actions">
                            <button class="btn" disabled={streaming} onclick={() => confirm(m, false)}>{tr('取消')}</button>
                            <button class="btn primary" class:danger={ask.danger} disabled={streaming} onclick={() => confirm(m, true)}><Check size={15} />{ask.button}</button>
                          </div>
                        {/if}
                      </div>
                    {/if}
                  {/each}
                  {#if turn.pending.length > 1}
                    <div class="batch-footer">
                      <p>{tr('已选 {0} / {1} 项。未勾选的动作将取消，不会执行。', selectedActions(turn).length, turn.pending.length)}</p>
                      <div class="actions">
                        <button class="btn" disabled={streaming} onclick={() => confirm(m, false)}>{tr('全部取消')}</button>
                        <button class="btn primary" class:danger={turn.pending.some((call) => selectedActions(turn).includes(call.id) && askFor(call.function.name).danger)}
                          disabled={streaming || !selectedActions(turn).length} onclick={() => confirm(m, true, selectedActions(turn))}>
                          <Check size={15} />{tr('确认执行所选（{0}）',selectedActions(turn).length)}</button>
                      </div>
                    </div>
                  {/if}
                  {#if m.status === 'error' || m.error}
                    <p class="failed-line">{m.error || tr('回复出错了')}{#if m.id === lastAgentId && !streaming && chatId && !m.image_generated}<button class="btn plain small" onclick={regenerate}>{tr('重试')}</button>{/if}</p>
                  {:else if m.status === 'stopped'}
                    <p class="note">{tr('已停止')}</p>
                  {/if}
                  {#if hasBody && !turn.calls.length && (m.status === 'done' || m.status === 'stopped') && !(m.id === lastAgentId && streaming)}
                    <div class="tools-row" class:hover={m.id !== lastAgentId}>
                      <button class="icon-btn row" title={copied === m.id ? tr('已复制') : tr('复制')} aria-label={tr('复制')} onclick={() => copy(m)}>
                        {#if copied === m.id}<Check size={14} />{:else}<Copy size={14} />{/if}
                      </button>
                      {#if onAppend && !m.image_generated}
                        <button class="btn plain small" disabled={appendDisabled} onclick={() => onAppend(m.body)}>{appendLabel}</button>
                      {/if}
                      {#if m.id === lastAgentId && !running && !agent.disabled && !m.image_generated}
                        <button class="icon-btn row" title={tr('重新回答')} aria-label={tr('重新回答')} onclick={regenerate}><RefreshCw size={14} /></button>
                      {/if}
                    </div>
                  {/if}
                </li>
              {/if}
            {/each}
          </ol>
        {/if}
      </div>
    </div>

    <form class="compose" class:float={!blank} bind:offsetHeight={composeHeight} onsubmit={(e) => (e.preventDefault(), send())}>
    {#if pendingInstructions.length}
      <div class="instruction-queue" aria-label={tr('待接收的补充指令')} aria-live="polite">
        {#each pendingInstructions as q (q.id)}
          <div class="queued-instruction">
            <span class="instruction-status">{q.interrupt ? tr('停止并发送') : tr('补充指令')} {tr('· 等待接收')}</span>
            {#if instructionEdit.id === q.id}
              <textarea class="input" aria-label={tr('修改补充指令')} maxlength="8000" bind:value={instructionEdit.body}></textarea>
              <div class="queue-actions"><button type="button" class="btn small plain" onclick={() => instructionEdit = { id: 0, body: '' }}>{tr('取消')}</button><button type="button" class="btn small" disabled={instructionBusy || !instructionEdit.body.trim()} onclick={() => changeInstruction(q)}>{tr('保存')}</button></div>
            {:else}
              <p>{q.body || tr('附件指令')}{q.attachments?.length ? tr('（{0} 个附件）', q.attachments.length) : ''}</p>
              <div class="queue-actions"><button type="button" class="btn small plain" disabled={instructionBusy} onclick={() => instructionEdit = { id: q.id, body: q.body }}>{tr('修改')}</button><button type="button" class="btn small plain" disabled={instructionBusy} onclick={() => changeInstruction(q, true)}>{tr('撤回')}</button></div>
            {/if}
          </div>
        {/each}
        {#if !streaming && !running}<button type="button" class="btn small" onclick={() => run(`/api/v1/agent-chats/${chatId}/messages`, { body: tr('继续处理尚未接收的补充指令') })}>{tr('继续处理')}</button>{/if}
      </div>
    {/if}
      {#if jumpOffered && !blank}
        <button type="button" class="to-bottom" onclick={() => toBottom()}><ChevronsDown size={17} strokeWidth={2.4} />{tr('跳转到最新消息')}</button>
      {/if}
      {#if longShown && !streaming}
        <div class="long">
          <span>{tr('这个对话已经很长，较早的内容已整理成摘要。开个新对话，回答更准，也更省额度。')}</span>
          <button type="button" class="btn small" onclick={newChat}>{tr('新对话')}</button>
          <button type="button" class="icon-btn" aria-label={tr('不再提示')} title={tr('不再提示')} onclick={putLongAway}><X size={14} /></button>
        </div>
      {/if}
      {#if writingSelection}
        <div class="writing-selection" role="status">
          <span>{tr('已选择')} {writingSelection.chars} {tr('字')}{#if writingSelection.images} / {writingSelection.images} {tr('张图片')}{/if} {tr('· 回复后自动修改')}</span>
          <button type="button" class="icon-btn" aria-label={tr('清除文章选区')} onclick={onClearWritingSelection}><X size={14} /></button>
        </div>
      {/if}
      <div class="field">
        {#if files.length}
          <div class="files">
            {#each files as f, i}
              <span class="file">
                <button type="button" class="open" onclick={() => (preview = { open: true, name: attachmentName(f, i), text: f.text })}>
                  <FileText size={15} /><span class="fname">{attachmentName(f, i)}</span><span class="fsize">{sizeWords(byteLength(f.text))}</span>
                </button>
                <button type="button" class="remove" aria-label="{tr('移除')} {attachmentName(f, i)}" title={tr('移除')} onclick={() => files.splice(i, 1)}><X size={12} /></button>
              </span>
            {/each}
          </div>
        {/if}
        <textarea
          rows="1"
          maxlength="8000"
          {placeholder}
          aria-label={placeholder}
          disabled={agent.disabled}
          bind:this={box}
          bind:value={text}
          onkeydown={keydown}
          onpaste={paste}
        ></textarea>
        <div class="controls">
          <Select
            icon={Plus}
            label={tr('添加')}
            title={tr('生成图片')}
            action
            options={[{ value: 'image', label: tr('生成图片'), icon: ImagePlus }]}
            disabled={agent.disabled || streaming || running || imageSubmitting}
            onchange={enterImageMode}
          />
          <input
            type="file"
            multiple
            hidden
            aria-label={tr('选择文本文件')}
            bind:this={fileInput}
            onchange={(e) => (addFiles([...e.currentTarget.files]), (e.currentTarget.value = ''))}
          />
          {#if imageMode}
            <button type="button" class="btn plain small image-mode" aria-label={tr('退出生图')} disabled={imageSubmitting || streaming || running} onclick={() => (imageMode = false)}><ImagePlus size={14} />{tr('生成图片')}<X size={12} /></button>
          {/if}
          <span class="spacer"></span>
          {#if imageMode}
            <span class="model">
              <Select small label={tr('生图模型')} title={tr('生成图片使用的模型')} bind:value={imageModel} options={imageModels.map((m) => ({ value: m.id, label: m.name }))} placeholder={imageLoading ? tr('加载中…') : tr('暂无可用模型')} disabled={imageLoading || imageSubmitting || streaming || running} onchange={rememberImageModel} />
            </span>
          {:else if modelOptions.length > 1}
            <span class="model">
              <Select small label={tr('模型')} title={tr('这个对话用的模型')} bind:value={chatModel} options={modelOptions} disabled={streaming || running} onchange={pickModel} />
            </span>
          {/if}
          {#if streaming || running}
            {#if !imageMode && (text.trim() || files.length)}
              <button type="button" class="btn small plain" disabled={instructionBusy || agent.disabled} onclick={() => queueInstruction(true)}>{tr('停止并发送')}</button>
              <button type="button" class="btn small" disabled={instructionBusy || agent.disabled} onclick={() => queueInstruction()}>{tr('补充指令')}</button>
            {/if}
            <button type="button" class="send stop" aria-label={tr('停止')} title={tr('停止（Esc）')} onclick={stop}><Square size={13} fill="currentColor" /></button>
          {:else}
            <button class="send" aria-label={tr('发送')} title={tr('发送（Enter）')} disabled={(!text.trim() && !files.length) || agent.disabled || imageSubmitting || (imageMode && (imageLoading || !imageModel || !text.trim()))}><ArrowUp size={17} /></button>
          {/if}
        </div>
      </div>
    </form>
    {#if dragging}
      <div class="drop" aria-hidden="true"><Paperclip size={22} /><span>{tr('松开以附上文件')}</span></div>
    {/if}
      </div>
    </div>
  {/if}
</section>

{#if agent}
  {#key agent.id}
    <Dialog bind:open={memoryOpen} title={tr('跨对话记忆')} wide>
      {#await import('./AgentMemory.svelte') then { default: AgentMemory }}
        <AgentMemory agentId={agent.id} />
      {/await}
    </Dialog>
  {/key}
{/if}

<Dialog bind:open={moving.open} title={tr('转为站点 Agent')}>
  <p>{tr('「{0}」将属于站点自己，不再属于你：之后以「站务」的名义发帖，所有管理员都能修改它、和它对话，它的定时任务也会交给管理员们共同查看。', agent?.name)}</p>
  <p>{tr('它以前发的内容仍然署你的名字，你和它的对话也仍然只有你能看到。转过去以后，它只在分管的版块里有版主权限，记得去设定里选版块。')}</p>
  <div class="actions">
    <button class="btn" onclick={() => (moving.open = false)}>{tr('取消')}</button>
    <button class="btn primary" disabled={moving.busy} onclick={moveToSite}>{tr('转为站点 Agent')}</button>
  </div>
</Dialog>

<Dialog bind:open={deleting.open} title={tr('删除 Agent')}>
  <p>{tr('删除「{0}」后，你和别人与它的对话都会消失；它发过的帖子和回复会保留。', agent?.name)}</p>
  <div class="actions">
    <button class="btn" onclick={() => (deleting.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={deleting.busy} onclick={removeAgent}>{tr('删除')}</button>
  </div>
</Dialog>

<Dialog bind:open={renaming.open} title={tr('重命名对话')}>
  <form onsubmit={(e) => (e.preventDefault(), rename())}>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="input" maxlength="80" aria-label={tr('对话名称')} autofocus bind:value={renaming.title} />
    <div class="actions">
      <button type="button" class="btn" onclick={() => (renaming.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={renaming.busy || !renaming.title.trim()}>{tr('保存')}</button>
    </div>
  </form>
</Dialog>

<Dialog bind:open={removing.open} title={tr('删除对话')}>
  <p>{tr('删除「{0}」后不能恢复。', removing.chat?.title || tr('新对话'))}</p>
  <div class="actions">
    <button class="btn" onclick={() => (removing.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={removing.busy} onclick={removeChat}>{tr('删除')}</button>
  </div>
</Dialog>

<Dialog bind:open={preview.open} title={preview.name} wide>
  <pre class="preview">{preview.text}</pre>
</Dialog>

<style>
  .instruction-queue { flex:none; max-height:220px; overflow:auto; margin:0 0 8px; background:var(--surface); border:1px solid var(--border); border-radius:var(--radius-sm,6px); padding:8px 12px; }
  .queued-instruction + .queued-instruction { border-top:1px solid var(--border); padding-top:8px; margin-top:8px; }
  .queued-instruction p { margin:4px 0; font-size:13px; white-space:pre-wrap; overflow-wrap:anywhere; max-height:64px; overflow:auto; }
  .instruction-status { color:var(--muted); font-size:12px; }
  .queue-actions { display:flex; justify-content:flex-end; gap:6px; }
  .queued-instruction textarea { width:100%; min-height:64px; }

  .writing-selection { display: flex; align-items: center; justify-content: space-between; gap: 6px; margin-bottom: 6px; padding: 4px 10px; border-radius: 8px; background: var(--agent-soft); color: var(--agent); font-size: var(--font-size-secondary, 12px); }
  .pane.embedded { flex: 1; }
  .embedded .content { padding-left: 16px; padding-right: 16px; }
  .embedded .compose { padding-left: 12px; padding-right: 12px; }
  .embedded .intro { padding-top: 16px; }

  .pane {
    container: agent-pane / inline-size;
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--bg);
  }

  .chat-layout { position: relative; display: flex; flex: 1; min-width: 0; min-height: 0; }
  .chat-main { position: relative; display: flex; flex-direction: column; flex: 1; min-width: 0; min-height: 0; }
  .history-sidebar { display: none; flex: none; width: var(--history-width, 230px); min-width: 0; min-height: 0; flex-direction: column; border-right: 1px solid var(--border); background: var(--bg-side); }
  .history-resizer { display: none; position: absolute; z-index: 5; top: 0; bottom: 0; left: calc(var(--history-width, 230px) - 5px); width: 9px; cursor: col-resize; touch-action: none; outline: none; }
  .history-resizer::after { content: ''; position: absolute; top: 0; bottom: 0; left: 4px; width: 2px; background: transparent; }
  .history-resizer:hover::after, .history-resizer:focus-visible::after, .history-resizing .history-resizer::after { background: var(--accent); }
  .history-resizing { cursor: col-resize; user-select: none; }
  .history-heading { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 56px; padding: 0 12px; }
  .history-heading h2 { margin: 0; font-size: var(--font-size-secondary, 13px); font-weight: 600; }
  .history-sidebar .sidebar-search { margin: 0 12px 8px; }
  .history-sidebar .history-list { flex: 1; width: auto; max-height: none; min-height: 0; padding: 0 8px 12px; overflow-y: auto; }
  .history-sidebar .history-list .row.current { background: var(--selected); }
  .history-sidebar .row.current .title { font-weight: 600; }

  /* Use the pane's available width, including when the other columns are
     resized or collapsed, so the conversation keeps at least 600px. */
  @container agent-pane (min-width: 860px) {
    .history-sidebar { display: flex; }
    .history-resizer { display: block; }
    .compact-history, .compact-new { display: none; }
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
    font-size: var(--font-size-body, 14px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .sub {
    overflow: hidden;
    color: var(--muted);
    font-size: var(--font-size-secondary, 11px);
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
    font-size: var(--font-size-secondary, 13px);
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

  .find {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 2px 2px 6px;
    padding: 0 8px;
    border: 1px solid var(--border);
    border-radius: 8px;
    color: var(--muted);
  }

  .find input {
    flex: 1;
    min-width: 0;
    height: 30px;
    border: 0;
    outline: 0;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: var(--font-size-input, 13px);
  }

  .group {
    padding: 8px 8px 3px;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  .history .history-actions {
    position: absolute;
    right: 8px;
    bottom: 7px;
    display: flex;
    gap: 2px;
    opacity: 0;
    pointer-events: none;
  }
  .history .history-actions .icon-btn { width: 24px; height: 24px; }
  .history .history-meta { display: flex; align-items: center; flex-wrap:wrap; gap:4px 6px; min-height: 26px; padding-right: 54px; }
  .history-title { display:flex; align-items:center; gap:6px; min-width:0; }
  .history-title .title { flex:1; min-width:0; }
  .history .row.unread .title { font-weight:600; }
  .chat-unread-dot { flex:none; width:6px; height:6px; border-radius:50%; background:#22a06b; }
  .chat-unread-label { color:#22a06b; font-size:var(--font-size-caption,11px); }
  .chat-state { font-size:var(--font-size-caption,11px); }
  .chat-state.busy { color:var(--info); }
  .chat-state.wait { color:var(--warning); }
  .chat-state.error { color:var(--danger); }
  .chat-state.muted { color:var(--muted); }
  .history .row:hover .history-actions,
  .history .row:focus-within .history-actions {
    opacity: 1;
    pointer-events: auto;
  }
  @media (hover: none) {
    .history .history-actions { opacity: 1; pointer-events: auto; }
  }

  .menu hr {
    margin: 4px 2px;
    border: 0;
    border-top: 1px solid var(--border);
  }

  .menu > button:disabled {
    opacity: 0.5;
    cursor: default;
  }

  .history .none {
    padding: 10px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
  }

  .history .row {
    position: relative;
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
    font-size: var(--font-size-body, 14px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .history time {
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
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
    font-size: var(--font-size-body, 14px);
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
    font-size: 24px;
    font-weight: 800;
  }

  .intro .by {
    display: flex;
    align-items: center;
    gap: 3px;
    margin-top: 4px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
  }

  .intro .desc {
    max-width: 460px;
    margin-top: 12px;
    color: var(--text);
    font-size: var(--font-size-body, 15px);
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
    font-size: var(--font-size-body, 14px);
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

  /* The two sides of a chat alike: each one's picture beside what it says,
     the agent's on the left, the person's on the right. */
  li.user {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 4px;
    margin: 18px 0 6px;
    padding-right: 56px;
  }

  .face {
    position: absolute;
    top: 0;
    display: flex;
  }

  li.user .face {
    right: 0;
  }

  li.agent .face {
    left: 0;
  }

  li.user .tools-row {
    margin: 0 -6px 0 0;
  }

  .tools-row.gone {
    visibility: hidden;
  }

  .tools-row.hover {
    opacity: 0;
    transition: opacity 0.12s;
  }

  li:hover .tools-row.hover,
  .tools-row.hover:focus-within {
    opacity: 1;
  }

  @media (hover: none) {
    .tools-row.hover {
      opacity: 1;
    }
  }

  .edit {
    width: min(100%, 560px);
    padding: 10px 12px 8px;
    border: 1px solid var(--accent);
    border-radius: 14px;
    background: var(--surface);
  }

  .edit textarea {
    min-height: 60px;
    max-height: 260px;
    field-sizing: content;
  }

  .edit-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 6px;
  }

  .edit-actions .note {
    flex: 1;
    margin: 0;
    font-size: var(--font-size-secondary, 12px);
  }

  .files {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 8px;
  }

  .files.sent {
    justify-content: flex-end;
    max-width: min(80%, 560px);
    margin-bottom: 0;
  }

  .file {
    display: inline-flex;
    align-items: center;
    max-width: 240px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg);
    color: var(--text);
    font: inherit;
  }

  button.file,
  .file .open {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    padding: 6px 10px;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--font-size-secondary, 13px);
    text-align: left;
    cursor: pointer;
  }

  button.file {
    border: 1px solid var(--border);
    background: var(--surface);
  }

  .file :global(svg) {
    flex: none;
    color: var(--muted);
  }

  .fname {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .fsize {
    flex: none;
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
  }

  .file .remove {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    margin-right: 4px;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--muted);
    cursor: pointer;
  }

  .file .remove:hover {
    background: var(--tint);
    color: var(--text);
  }

  .to-bottom {
    position: absolute;
    z-index: 5;
    top: -50px;
    left: 50%;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 38px;
    padding: 0 18px 0 14px;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--surface);
    color: var(--accent);
    font: inherit;
    font-size: var(--font-size-body, 14px);
    font-weight: 650;
    white-space: nowrap;
    box-shadow: 0 6px 20px rgb(0 0 0 / 12%);
    cursor: pointer;
    transform: translateX(-50%);
    animation: rise 0.18s ease-out;
  }

  .to-bottom:hover {
    background: var(--accent-soft);
  }

  @keyframes rise {
    from {
      opacity: 0;
      transform: translate(-50%, 6px);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .to-bottom {
      animation: none;
    }
  }

  .drop {
    position: absolute;
    z-index: 40;
    inset: 8px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    border: 2px dashed var(--accent);
    border-radius: 16px;
    background: color-mix(in srgb, var(--bg) 88%, transparent);
    color: var(--accent);
    font-size: var(--font-size-body, 14px);
    font-weight: 600;
    pointer-events: none;
  }

  .preview {
    max-height: 62vh;
    margin: 0;
    color: var(--text);
    font-size: var(--font-size-secondary, 13px);
  }

  summary .live {
    background: linear-gradient(90deg, var(--muted) 30%, var(--text) 50%, var(--muted) 70%);
    background-size: 200% 100%;
    background-clip: text;
    color: transparent;
    animation: shimmer 1.6s linear infinite;
  }

  @keyframes shimmer {
    from {
      background-position: 100% 0;
    }
    to {
      background-position: -100% 0;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    summary .live {
      animation: none;
    }
  }

  .bubble {
    /* One line is as tall as the pictures beside it. */
    max-width: min(80%, 600px);
    padding: 9px 16px;
    border-radius: 18px 18px 4px 18px;
    background: var(--accent-soft);
    font-size: var(--font-size-body, 16px);
    line-height: 26px;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }

  li.agent {
    position: relative;
    margin: 14px 0 4px;
    padding-left: 56px;
  }

  li.agent.follow {
    margin-top: 6px;
  }


  /* An answer reads as a post does. */
  .answer :global(.markdown) {
    color: var(--text-body);
    font-size: var(--font-size-body, 16px);
    line-height: 1.7;
    overflow-wrap: anywhere;
  }

  li.message-time {
    margin: 20px 0 12px;
    padding: 0;
    text-align: center;
    color: var(--muted);
    font-size: var(--font-size-caption, 12px);
    line-height: 20px;
    list-style: none;
  }

  li.summed {
    margin: 18px 0;
  }

  li.summed details {
    text-align: center;
  }

  .summary-text {
    margin: 8px 0 0;
    padding: 12px 14px;
    border-radius: 12px;
    background: var(--surface);
    color: var(--muted);
    font-size: var(--font-size-body, 14px);
    line-height: 1.7;
    text-align: left;
  }

  .long {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 0 0 8px;
    padding: 8px 8px 8px 14px;
    border-radius: 12px;
    background: var(--surface);
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
    line-height: 1.5;
  }

  .long span {
    flex: 1;
  }

  .long .btn {
    flex: none;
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

  .image-status { padding: 8px 0; color: var(--muted); font-size: var(--font-size-body, 14px); }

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
    font-size: var(--font-size-secondary, 13px);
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

  details[open] > summary :global(svg:last-child) {
    transform: rotate(180deg);
  }

  .thought {
    margin: 6px 0 4px;
    padding: 2px 0 2px 12px;
    border-left: 2px solid var(--border);
    color: var(--muted);
    font-size: var(--font-size-body, 14px);
    line-height: 1.7;
    white-space: pre-wrap;
  }

  .tool-group-details { margin:6px 0 0 8px; padding-left:10px; border-left:2px solid var(--border); }
  .tool-group.failed > summary { color:var(--danger); }

  .tool.failed summary {
    color: var(--danger);
  }

  .tool .tag {
    padding: 0 5px;
    border-radius: 4px;
    background: var(--selected);
    font-size: var(--font-size-caption, 11px);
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
    font-size: var(--font-size-secondary, 12.5px);
    line-height: 1.55;
    white-space: pre-wrap;
    word-break: break-all;
  }

  .sources {
    display: flex;
    flex-direction: column;
    gap: 6px;
    max-height: 260px;
    margin: 6px 0 0;
    padding: 8px 12px;
    overflow: auto;
    border-radius: 8px;
    background: var(--surface);
    list-style: none;
    font-size: var(--font-size-secondary, 13.5px);
  }

  .sources li {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .sources a {
    overflow: hidden;
    color: var(--text);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .sources a:hover {
    color: var(--accent);
  }

  .sources .host,
  .sources .none {
    color: var(--muted);
    font-size: var(--font-size-label, 12px);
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

  .batch-heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin: 16px 0 8px; font-size: var(--font-size-body, 14px); }
  .batch-heading label, label.ask { display: flex; align-items: flex-start; gap: 8px; cursor: pointer; }
  .batch-heading input, .ask input { flex: none; margin-top: 3px; accent-color: var(--agent); }
  .batch-footer { margin: 12px 0 16px; }
  .batch-footer p { color: var(--muted); font-size: var(--font-size-secondary, 12px); }
  .batch-footer .actions { flex-wrap: wrap; margin-top: 10px; }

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
    font-size: var(--font-size-body, 14px);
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
    font-size: var(--font-size-secondary, 12.5px);
  }

  .draft h3 {
    margin: 2px 0 6px;
    font-size: 18px;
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

  .confirm .btn.danger:hover:not(:disabled) {
    border-color: #96201a;
    background: #96201a;
  }

  .draft > p:not(.where) {
    margin: 4px 0 0;
    font-size: var(--font-size-secondary, 14px);
  }

  .draft pre {
    margin: 4px 0 0;
    font-family: var(--mono);
    font-size: var(--font-size-secondary, 12px);
    white-space: pre-wrap;
  }

  .failed-line {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 6px 0;
    color: var(--danger);
    font-size: var(--font-size-body, 14px);
  }

  .note {
    margin: 4px 0;
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
  }

  .tools-row {
    display: flex;
    gap: 2px;
    margin: 2px 0 0 -6px;
  }

  /* A chat not begun has its box under the agent's card, in the middle. */
  .pane.blank .scroll {
    flex: 0 1 auto;
    margin-top: auto;
  }

  .pane.blank .compose {
    margin-bottom: auto;
  }

  .pane.blank .intro {
    padding: 24px 0 20px;
  }

  .compose {
    position: relative;
    flex: none;
    width: 100%;
    max-width: 760px;
    margin: 0 auto;
    padding: 6px 40px 12px;
  }

  /* The model is named plainly, as in Codex: a pill shows only when it is
     pointed at or open. */
  .model {
    margin-right: 6px;
    min-width: 0;
  }

  .image-mode { flex: none; }

  .compose .model :global(.select .trigger) {
    gap: 6px;
    height: 32px;
    padding: 0 10px 0 12px;
    border-radius: 999px;
    background: none;
    color: var(--text);
    font-size: var(--font-size-input, 14px);
    transition: background 0.12s;
  }

  .compose .model :global(.select .trigger:hover:not(:disabled)),
  .compose .model :global(.select .trigger.open) {
    background: var(--tint);
  }

  .compose.float {
    position: absolute;
    z-index: 4;
    right: 0;
    bottom: 0;
    left: 0;
    background: linear-gradient(transparent, var(--bg) 40px);
    pointer-events: none;
  }

  .compose.float > * {
    pointer-events: auto;
  }

  .field {
    padding: 10px 10px 6px 14px;
    border: 1px solid var(--border);
    border-radius: 18px;
    background: var(--surface);
    box-shadow: 0 1px 2px rgb(0 0 0 / 3%);
    transition: box-shadow 0.2s;
  }

  /* Focus lifts the box with a shadow; its border stays as it is. */
  .field:focus-within {
    box-shadow: var(--focus-shadow);
  }

  textarea {
    display: block;
    width: 100%;
    max-height: 240px;
    padding: 2px 0;
    border: 0;
    outline: 0;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: var(--font-size-input, 16px);
    line-height: 1.6;
    resize: none;
  }

  .controls {
    flex-wrap: wrap;
    display: flex;
    align-items: center;
    gap: 2px;
    margin: 4px -4px 0 -6px;
  }

  .send {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: 50%;
    background: var(--accent-fill);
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

  @media (max-width: 767px) {
    .names strong { font-size: var(--font-size-body, 16px); }
    .sub { font-size: var(--font-size-secondary, 13px); }
    .menu > a, .menu > button { min-height: 36px; font-size: var(--font-size-body, 14px); }
    .find input { height: 36px; font-size: var(--font-size-input, 16px); }
    .history .title { font-size: var(--font-size-body, 15px); }
    .history time, .group, .tool .tag, .fsize { font-size: var(--font-size-label, 12px); }
    .history .none, .intro .by, summary, .note, .sources,
    .where, button.file, .file .open { font-size: var(--font-size-secondary, 14px); }
    .thought { font-size: var(--font-size-body, 15px); }
    pre, .draft pre { font-size: var(--font-size-secondary, 14px); }
    .sources .host, .sources .none, .edit-actions,
    .writing-selection, .batch-footer p { font-size: var(--font-size-label, 13px); }

    .content {
      padding: 4px 18px 20px;
    }

    /* Match the mobile post margins; alignment and bubble colour identify
       the speaker without reserving a separate avatar column. */
    li.user, li.agent { padding-left: 0; padding-right: 0; }
    li.user { padding-left: 16px; }

    .face { display: none; }

    .bubble {
      max-width: 100%;
      padding-left: 12px;
      padding-right: 12px;
    }

    .answer {
      width: fit-content;
      max-width: 100%;
      padding: 9px 12px;
      border: 1px solid var(--border);
      border-radius: 18px 18px 18px 4px;
      background: var(--surface);
    }

    .answer :global(.markdown > :first-child) { margin-top: 0; }
    .answer :global(.markdown > :last-child) { margin-bottom: 0; }

    .files.sent { max-width: 100%; }

    .compose {
      padding: 4px 12px max(4px, env(safe-area-inset-bottom, 0px));
    }

    .compose .field { margin-bottom: 0; }

    .history {
      width: min(290px, calc(100vw - 32px));
    }
  }
</style>
