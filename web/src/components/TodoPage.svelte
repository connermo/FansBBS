<script>
  import { tr } from '../lib/i18n.svelte.js'
 import Tabs from './Tabs.svelte'
 import Avatar from './Avatar.svelte'
 import TodoAssigneeAvatar from './TodoAssigneeAvatar.svelte'
 import ForumListHeader from './ForumListHeader.svelte'
 import Select from './Select.svelte'
 import ArrowUpDown from '@lucide/svelte/icons/arrow-up-down'
 import { untrack, tick, onDestroy } from 'svelte'
 import Ellipsis from '@lucide/svelte/icons/ellipsis'
 import Send from '@lucide/svelte/icons/send'
 import Menu from '@lucide/svelte/icons/menu'
 import X from '@lucide/svelte/icons/x'
 import SquarePen from '@lucide/svelte/icons/square-pen'
 import Search from '@lucide/svelte/icons/search'
 import Settings from '@lucide/svelte/icons/settings-2'
 import ChevronUp from '@lucide/svelte/icons/chevron-up'
 import ChevronDown from '@lucide/svelte/icons/chevron-down'
 import Share from '@lucide/svelte/icons/share-2'
 import { copyText } from '../lib/browser.js'
 import Dialog from './Dialog.svelte'
 import ClipboardList from '@lucide/svelte/icons/clipboard-list'
 import { fullTime } from '../lib/time.js'
 import { api } from '../lib/api.js'
 import { route, link, navigate } from '../lib/router.svelte.js'
 import { session, openAuth, moderatesForum } from '../lib/session.svelte.js'
 import { forums } from '../lib/feed.svelte.js'
 import { ui, toast } from '../lib/ui.svelte.js'
 import { todoLabels, todoActionLabel, todoActivityText, todoPath, loadTodoInbox, todoView, todoListMemory, matchesTodoSearch, mergeTodoDescription, todoAssignees, assignedTo } from '../lib/todos.svelte.js'
 import Markdown from './Markdown.svelte'
 import { displayTodoTag, todoLabelOptions, isTodoPriority, replaceTodoPriority } from '../lib/todo-labels.js'
 import { tags, loadTags } from '../lib/todo-tags.svelte.js'
 loadTags()
 const categoryItems = $derived(tags.items.filter((t) => !isTodoPriority(t,tags.groups)))
 const priorityItems = $derived(tags.items.filter((t) => isTodoPriority(t,tags.groups)))
 const tagOptions = $derived(todoLabelOptions(categoryItems,tags.groups,form.tags))
 const tagName = name => displayTodoTag(tags.items.find(t => t.name === name) || {name}).name
 const categoryNames = $derived(form.tags.filter((name) => !priorityItems.some((t) => t.name.toLowerCase() === name.toLowerCase())))
 const priority = $derived(priorityItems.find((t) => form.tags.some((name) => name.toLowerCase() === t.name.toLowerCase()))?.name || 'P1')
 const priorityOptions = $derived(priorityItems.map((t) => ({value:t.name,label:({P0:tr('P0 · 紧急'),P1:tr('P1 · 高'),P2:tr('P2 · 正常'),P3:tr('P3 · 低')})[t.name.toUpperCase()] || t.name})))
 $effect(() => { form.title; const box = titleInput; if (box) tick().then(() => { if (box !== titleInput) return; box.style.height='auto'; box.style.height=box.scrollHeight+'px' }) })
 import MultiUserPicker from './MultiUserPicker.svelte'

 let items = $state([]), loading = $state(true), error = $state('')
 let detail = $state(null), detailError = $state(''), detailLoading = $state(false)
 let mode = $state(''), busy = $state(false), note = $state(''), actionError = $state('')
 let statusMenuKey = $state(0), statusConfirm = $state(false), statusChoice = $state(''), statusReason = $state(''), statusAction = $state(''), statusError = $state('')
 let restoredDraft = false
 let activityTab = $state('replies'), replyPreview = $state(false)
 const replies = $derived((detail?.activities || []).filter((a) => ['comment','submit'].includes(a.action)))
 const records = $derived((detail?.activities || []).filter((a) => !['comment','submit'].includes(a.action)))
 const activityItems = $derived(activityTab === 'replies' ? replies : records)
 let filter = $state('all'), search = $state(''), showSettings = $state(false)
 let settings = $state({ auto_accept: false, agent_id: null }), agents = $state([])
 let form = $state(emptyForm()), formForum = $state(''), savedVersion = $state(0)
 let panel = $state(), titleInput = $state(), bodyInput = $state(), richEditor = $state(), opener
 let closingDraft = $state(false), initialForm = ''
 let deleteConfirm = $state(false)
 const formSignature = () => JSON.stringify([form,formForum])
 function storedEditorMode() { try { return localStorage.getItem('fansbbs.editor') === 'markdown' ? 'markdown' : 'rich' } catch { return 'rich' } }
 let editorMode = $state(storedEditorMode())
 function setEditorMode(next) { editorMode = next; try { localStorage.setItem('fansbbs.editor',next) } catch {} }
 let draftKey = $state('')
 let listScroller = $state(), shownKey = '', shownOwner = null, listScroll = 0
 function rememberList() { if (shownKey && shownOwner === session.user?.id && !error && !loading) todoListMemory.set(shownKey,{ items:$state.snapshot(items),filter,search,scrollTop:listScroll }) }
 onDestroy(() => { rememberList(); todoView.editing = false; listGeneration++; detailGeneration++ })
 $effect(() => { todoView.editing = mode === 'create' || mode === 'edit' })
 $effect(() => {
  if (!mode || !draftKey) return
  if (mode === 'create' && !restoredDraft && formSignature() === initialForm) return
  const saved = { form, forumId: formForum, version: savedVersion }
  try { localStorage.setItem(draftKey, JSON.stringify(saved)) } catch {}
 })
 const forum = $derived(forums.items.find((f) => f.id === route.forumId))
 const canCreate = $derived(!!session.user && (route.forumId ? moderatesForum(route.forumId) : forums.items.some((f) => moderatesForum(f.id))))
 const base = $derived(todoPath(route.forumId))
 const visible = $derived(items.filter((t) => (filter !== 'mine' || assignedTo(t,session.user?.id)) && (filter === 'all' || filter === 'mine' || t.status === filter) && matchesTodoSearch(t,search)).sort((a,b) => Number(overdue(b)) - Number(overdue(a)) || b.id - a.id))
 const selectedIndex = $derived(visible.findIndex((t) => t.id === route.todoId))
 const task = $derived(detail?.todo)
 const myTask = $derived(assignedTo(task,session.user?.id))
 const isOpen = $derived(!!route.todoId || mode === 'create')
 const overdue = (t) => t.due_at && new Date(t.due_at) < new Date() && ['pending', 'active'].includes(t.status)
 const deadlineLabel = (t) => { if (overdue(t)) return tr('{0} 已逾期', fullTime(t.due_at).slice(5,10)); const full = fullTime(t.due_at); return full ? tr('{0} 截止', new Date(t.due_at).getFullYear() === new Date().getFullYear() ? full.slice(5,10) : full.slice(0,10)) : '' }
 const date = (v) => fullTime(v) || tr('未设截止时间')
 function emptyForm() { return { title: '', body: '', tags: ['P1'], assignees: [], due_at: '', post_id: '' } }
 function localDate(v) { if (!v) return ''; const d = new Date(v); return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16) }
 let listGeneration = 0, detailGeneration = 0
 $effect(() => {
  const uid = session.user?.id, fid = route.forumId
  untrack(() => {
   rememberList()
   shownKey = `${uid || 0}:${session.user?.role || ''}:${fid || 0}`; shownOwner = uid
   const saved = uid ? todoListMemory.get(shownKey) : null
   mode = ''; showSettings = false; detail = null; filter = saved?.filter || 'all'; search = saved?.search || ''; items = saved?.items || []; loading = !saved
   listScroll = saved?.scrollTop || 0
   tick().then(() => { if (listScroller) listScroller.scrollTop = listScroll })
   reload(uid,fid,!!saved)
  })
 })
 $effect(() => {
  const id = route.todoId, uid = session.user?.id
  untrack(() => { mode = ''; activityTab = 'replies'; replyPreview = false; note = ''; actionError = ''; loadDetail(id, uid) })
 })
 $effect(() => {
  const editing = mode
  if (!isOpen) return
  untrack(async () => { opener = document.activeElement; await tick(); if (editing) titleInput?.focus({ preventScroll: true }); else panel?.focus({ preventScroll: true }) })
 })
 async function reload(uid = session.user?.id, fid = route.forumId, quiet = false) {
  const gen = ++listGeneration; if (!quiet) { items = []; error = ''; loading = true }
  if (!uid) { loading = false; return }
  try { const page = await api('GET', '/api/v1/me/todos', { query: { forum_id: fid } }); if (gen === listGeneration) items = page.items }
  catch (e) { if (gen === listGeneration) { if (!quiet || [401,403,404].includes(e.status)) error = e.message; if ([401,403,404].includes(e.status)) { items = []; todoListMemory.delete(shownKey) } } }
  finally { if (gen === listGeneration) loading = false }
 }
 $effect(() => {
  const uid = session.user?.id, fid = route.forumId
  if (!uid) return
  const timer = setInterval(() => { if (!document.hidden && !busy) reload(uid, fid, true) }, 15000)
  return () => clearInterval(timer)
 })
 async function loadDetail(id, uid) {
  const gen = ++detailGeneration; detail = null; detailError = ''; detailLoading = !!id
  if (!id || !uid) { detailLoading = false; return }
  try { const result = await api('GET', `/api/v1/todos/${id}`); if (gen !== detailGeneration) return; detail = result; await api('POST', `/api/v1/todos/${id}/read`); await loadTodoInbox() }
  catch (e) { if (gen === detailGeneration) detailError = e.message }
  finally { if (gen === detailGeneration) detailLoading = false }
 }
 function close() { if (busy) return; if (mode === 'create' && formSignature() !== initialForm) { closingDraft = true; return }; finishClose() }
 function finishClose() { const wasEditing = !!mode; mode = ''; actionError = ''; if (route.todoId && !wasEditing) navigate(base); tick().then(() => opener?.focus({ preventScroll: true })) }
 function restoreDraft(key) {
  restoredDraft = false
  draftKey = key
  try { const saved = JSON.parse(localStorage.getItem(key)); if (saved && (mode === 'create' || saved.version === savedVersion)) { restoredDraft = true; form = { ...saved.form, tags:saved.form.tags || [], body: mergeTodoDescription(saved.form.body,saved.form.requirements) }; delete form.requirements; form.assignees = saved.form.assignees || (saved.form.assignee ? [{username:saved.form.assignee}] : []); delete form.assignee; formForum = saved.forumId; toast(tr('已恢复待办草稿')) } } catch {}
  initialForm = formSignature()
 }
 function create() { form = emptyForm(); formForum = String(route.forumId || forums.items.find((f) => moderatesForum(f.id))?.id || ''); mode = 'create'; actionError = ''; restoreDraft(`fansbbs.todo-draft:${session.user.id}:${route.forumId || 'all'}:new`) }
 function edit() { form = { ...task, tags:[...(task.tags || [])], assignees:todoAssignees(task).map((u) => ({...u})), body: mergeTodoDescription(task.body,task.requirements), due_at: localDate(task.due_at), post_id: task.post_id || '' }; savedVersion = task.version; mode = 'edit'; actionError = ''; restoreDraft(`fansbbs.todo-draft:${session.user.id}:${task.id}`) }
 async function save(event) {
  event.preventDefault(); busy = true; actionError = ''
  const editing = mode === 'edit', id = task?.id
  try {
   if (!form.assignees.length) throw new Error(tr('请至少添加一位负责人'))
   const body = { title: form.title.trim(), body: form.body, tags:replaceTodoPriority(form.tags,tags.items,tags.groups,priority), assignees: form.assignees.map((u) => u.username), due_at: form.due_at ? new Date(form.due_at).toISOString() : null, post_id: form.post_id ? Number(form.post_id) : null }
   if (editing) body.version = savedVersion
   const result = await api(editing ? 'PUT' : 'POST', editing ? `/api/v1/todos/${id}` : `/api/v1/forums/${formForum}/todos`, { body })
   try { localStorage.removeItem(draftKey) } catch {}
   mode = ''; detail = result; navigate(todoPath(route.forumId, result.todo.id)); await reload(session.user?.id, route.forumId, true); await loadTodoInbox(); toast(editing ? tr('任务已更新') : tr('任务已派发'))
  } catch (e) { actionError = e.message } finally { busy = false }
 }
 function requestStatus(next, action = '') {
  statusChoice = next; statusAction = action; statusReason = note; statusError = ''; statusConfirm = true
 }
 async function confirmStatus() {
  if (busy) return
  if (statusAction === 'return' && !statusReason.trim()) { statusError = tr('请填写退回原因'); return }
  busy = true; statusError = ''
  const id = task.id, version = task.version
  try {
   detail = await api('POST', statusAction ? `/api/v1/todos/${id}/actions` : `/api/v1/todos/${id}/status`, { body: statusAction ? { action: statusAction,version,body:statusReason } : { status:statusChoice,version,confirmed:true,reason:statusReason } })
   statusConfirm = false; statusMenuKey++; note = ''; await reload(session.user?.id,route.forumId,true); await loadTodoInbox(); toast(tr('状态已更新'))
  } catch (e) { statusError = e.message; if (e.code === 'todo_conflict') await loadDetail(id,session.user?.id) }
  finally { busy = false }
 }
 async function act(action) {
  if (busy) return
  if (['approve','return','cancel'].includes(action)) { requestStatus({approve:'done',return:'active',cancel:'cancelled'}[action],action); return }
  if (['reject', 'submit', 'return', 'comment'].includes(action) && !note.trim()) { actionError = action === 'comment' ? tr('请先填写回复内容') : tr('请先填写成果或原因'); return }
  busy = true; actionError = ''; const id = task.id
  try { detail = await api('POST', `/api/v1/todos/${id}/actions`, { body: { action, version: task.version, body: note } }); if (action !== 'accept') note = ''; if (action === 'comment') { activityTab = 'replies'; replyPreview = false }; await reload(session.user?.id, route.forumId, true); await loadTodoInbox(); toast(todoActionLabel(action)) }
  catch (e) { actionError = e.message; if (e.code === 'todo_conflict') await loadDetail(id, session.user?.id) }
  finally { busy = false }
 }
 async function configure() {
  try { const [v, a] = await Promise.all([api('GET', '/api/v1/me/todo-settings'), api('GET', '/api/v1/agents', { query: { scope: 'mine' } })]); settings = v; agents = a.items.filter((a) => !a.site && !a.disabled); showSettings = true }
  catch (e) { toast(e.message) }
 }
 async function deleteTask() {
  if (busy) return
  busy = true; actionError = ''
  try {
   await api('DELETE', `/api/v1/todos/${task.id}`, {query:{version:task.version}})
   deleteConfirm = false; mode = ''; detail = null; navigate(base)
   await reload(session.user?.id,route.forumId,true); await loadTodoInbox(); toast(tr('待办已删除'))
  } catch(e) { deleteConfirm = false; actionError = e.message }
  finally { busy = false }
 }
 async function saveSettings(event) {
  event.preventDefault(); busy = true
  try { settings = await api('PUT', '/api/v1/me/todo-settings', { body: { auto_accept: settings.auto_accept, agent_id: settings.agent_id ? Number(settings.agent_id) : null } }); showSettings = false; toast(tr('接单设置已保存')) }
  catch (e) { toast(e.message) } finally { busy = false }
 }
 function keys(event) {
  if (event.defaultPrevented || showSettings || closingDraft || statusConfirm) return
  if (event.key === 'Escape') close()
  if ((event.ctrlKey || event.metaKey) && event.key === 'Enter' && mode) { event.preventDefault(); document.getElementById('todo-editor')?.requestSubmit() }
 }
 async function share() { try { await copyText(location.href); toast(tr('任务链接已复制')) } catch { toast(tr('复制失败，请复制地址栏链接')) } }

</script>

<svelte:window onkeydown={keys} />
{#snippet taskFilters()}
 <Select value={filter} options={[{value:'all',label:tr('全部待办')}, ...(route.forumId && moderatesForum(route.forumId) ? [{value:'mine',label:tr('分配给我')}] : []), ...Object.entries(todoLabels).map(([value,label]) => ({value,label}))]} label={tr('筛选待办')} icon={ArrowUpDown} onchange={(value) => filter = value} />
{/snippet}

<section class="column" aria-label={tr('待办列表')}>
 {#if route.forumId}
  <ForumListHeader forumId={route.forumId} active="todos" bind:query={search} oncreate={create} canCreate={canCreate}>
   {#snippet filters()}{@render taskFilters()}{/snippet}
   {#snippet settings()}<button class="icon-btn" title={tr('接单设置')} aria-label={tr('接单设置')} onclick={configure}><Settings size={19} /></button>{/snippet}
  </ForumListHeader>
 {:else}
 <header class="list-header">
  <button class="icon-btn drawer" onclick={() => ui.drawer = true} aria-label={tr('打开版块列表')}><Menu size={19} /></button>
  <div class="search"><Search size={15} /><input type="search" placeholder={tr('搜索待办')} aria-label={tr('搜索待办')} bind:value={search} /></div>
  {@render taskFilters()}
  {#if session.user}<button class="icon-btn" title={tr('接单设置')} aria-label={tr('接单设置')} onclick={configure}><Settings size={18} /></button>{/if}
  {#if canCreate}<button class="icon-btn" title={tr('新建待办')} aria-label={tr('新建待办')} onclick={create}><SquarePen size={19} /></button>{/if}
 </header>
 <div class="heading"><h1>{tr('我的待办')}</h1><p>{tr('各版块分配给我的任务')}</p></div>
 {/if}
 <div class="task-list" bind:this={listScroller} onscroll={(event) => listScroll = event.currentTarget.scrollTop}>
 {#if !session.user}<div class="state"><p>{tr('登录后查看分配给你的任务。')}</p><button class="btn" onclick={() => openAuth()}>{tr('登录')}</button></div>
 {:else if error}<div class="state" role="alert">{error}<button class="btn" onclick={() => reload()}>{tr('重试')}</button></div>
 {:else if loading}<div class="state" role="status">{tr('正在加载待办…')}</div>
 {:else}
  {#each visible as t (t.id)}
   <a class="task-row" class:open-task={['pending','active','review'].includes(t.status)} class:current={route.todoId === t.id} href={todoPath(route.forumId,t.id)} onclick={link} aria-current={route.todoId === t.id ? 'page' : undefined}>
    <TodoAssigneeAvatar todo={t} />
    <div class="row-text">
     <div class="row-meta"><span class="assignee" title={todoAssignees(t).map((u) => `${u.display_name || u.username}（@${u.username}）`).join(tr('、|list'))}>{todoAssignees(t).map((u) => u.username).join(tr('、|list'))}</span><time datetime={t.due_at || undefined} title={t.due_at ? tr('截止时间：{0}', fullTime(t.due_at)) : tr('未设截止时间')} class:overdue={overdue(t)}>{t.due_at ? deadlineLabel(t) : tr('无截止时间')}</time></div>
     <h2 title={t.title}>{t.title}</h2>
     <p class="preview">{!route.forumId ? `${t.forum_name} · ` : ''}{t.excerpt || tr('暂无简介')}</p>
    </div>
   </a>
  {:else}<div class="state empty"><ClipboardList size={28} /><p>{search || filter !== 'all' ? tr('没有符合条件的待办。') : tr('还没有待办。')}</p>{#if canCreate && !search && filter === 'all'}<button class="btn primary" onclick={create}>{tr('新建待办')}</button>{/if}</div>{/each}
 {/if}
 </div>
</section>

<section class="pane" aria-label={mode === 'create' ? tr('新建待办') : mode === 'edit' ? tr('编辑待办') : tr('待办详情')} tabindex="-1" bind:this={panel}>
 {#if isOpen}
   <div class="bar">
    <button class="icon-btn" aria-label={tr('返回列表')} title={tr('关闭')} onclick={close} disabled={busy}><X size={20} /></button>
    {#if !mode}
     <button class="icon-btn" aria-label={tr('上一项待办')} title={tr('上一项')} disabled={selectedIndex <= 0} onclick={() => navigate(todoPath(route.forumId,visible[selectedIndex-1].id))}><ChevronUp size={20} /></button>
     <button class="icon-btn" aria-label={tr('下一项待办')} title={tr('下一项')} disabled={selectedIndex < 0 || selectedIndex >= visible.length-1} onclick={() => navigate(todoPath(route.forumId,visible[selectedIndex+1].id))}><ChevronDown size={20} /></button>
    {:else}<strong>{mode === 'create' ? tr('新建待办') : tr('编辑待办')}</strong>{/if}
    <span class="spacer"></span>
    {#if mode}
     <div class="modes"><Tabs label={tr('编辑方式')} value={editorMode} onchange={setEditorMode} items={[{value:'rich',label:tr('所见即所得')},{value:'markdown',label:'Markdown'}]} /></div>
     <button type="submit" class="btn primary small" form="todo-editor" disabled={busy}>{busy ? tr('保存中…') : mode === 'edit' ? tr('保存修改') : tr('派发任务')}</button>
    {:else if task}<button class="icon-btn" aria-label={tr('复制任务链接')} title={tr('复制链接')} onclick={share}><Share size={19} /></button>{#if detail.can_moderate && !['done','cancelled'].includes(task.status)}<button class="icon-btn" aria-label={tr('编辑待办')} title={tr('编辑 / 改派')} onclick={edit}><SquarePen size={19} /></button>{/if}{#if detail.can_moderate}<Select icon={Ellipsis} label={tr('待办更多操作')} action options={[...(!['done','cancelled'].includes(task.status) ? [{value:'cancel',label:tr('取消任务')}] : []),{value:'delete',label:tr('删除任务')}]} disabled={busy} onchange={(value) => value === 'delete' ? deleteConfirm = true : act('cancel')} />{/if}{/if}
   </div>
   <div class="detail-scroll"><div class="detail-content">
   {#if mode === 'create' || mode === 'edit'}
    <form id="todo-editor" onsubmit={save}>
     <p class="dateline">{#if mode === 'edit'}{tr('正在编辑 · 修改草稿自动保存在本机')}{:else}<span>{tr('发布到')}</span><Select small label={tr('版块')} bind:value={formForum} options={forums.items.filter((f) => moderatesForum(f.id)).map((f) => ({value:String(f.id),label:f.name}))} /><span>{tr('· 草稿自动保存在本机')}</span>{/if}</p>
     <textarea class="title-input" aria-label={tr('标题')} bind:this={titleInput} placeholder={tr('标题')} rows="1" required maxlength="200" bind:value={form.title} onkeydown={(event) => { if (event.key === 'Enter' && !event.isComposing && !event.ctrlKey && !event.metaKey) { event.preventDefault(); if (editorMode === 'rich') richEditor?.focus(); else bodyInput?.focus() } }}></textarea>
     <div class="tagline" aria-label={tr('分类和优先级')}>
      {#each categoryNames as name}<span class="chip">#{tagName(name)}<button type="button" aria-label={tr('去掉分类标签 {0}', tagName(name))} onclick={() => form.tags = form.tags.filter((n) => n !== name)}><X size={12} /></button></span>{/each}
      <Select small action label={tr('选择分类标签')} placeholder={tr('+ 分类标签')} options={tagOptions} disabled={categoryNames.length >= 4 || !tagOptions.length} onchange={(name) => form.tags = [...form.tags,name]} />
      <Select small label={tr('优先级')} value={priority} placeholder={tr('优先级')} options={priorityOptions} onchange={(name) => form.tags = replaceTodoPriority(form.tags,tags.items,tags.groups,name)} />
     </div>
     <div class="body-editor">{#if editorMode === 'rich'}{#await import('./RichEditor.svelte') then { default: RichEditor }}<RichEditor bind:this={richEditor} bind:value={form.body} placeholder={tr('输入待办内容…')} />{/await}{:else}<textarea bind:this={bodyInput} class="input markdown-input" aria-label={tr('待办描述')} rows="10" maxlength="30000" bind:value={form.body}></textarea>{/if}</div>
     <div class="assignee-picker"><span class="field-label">{tr('负责人')}</span><MultiUserPicker label={tr('负责人')} bind:value={form.assignees} /></div>
     <label>{tr('截止时间')}<input class="input" type="datetime-local" bind:value={form.due_at} /></label>

     <label>{tr('关联帖子编号（选填）')}<input class="input" type="number" min="1" bind:value={form.post_id} /></label>
     {#if actionError}<p class="error" role="alert">{actionError}</p>{/if}
     <div class="draft-note">{tr('草稿自动保存 · Ctrl / ⌘ + Enter 提交')}</div>{#if mode === 'edit'}<button type="button" class="btn" disabled={busy} onclick={() => mode = ''}>{tr('返回详情')}</button>{/if}
    </form>
   {:else if detailLoading}<p role="status">{tr('正在加载详情…')}</p>
   {:else if detailError}<p class="error" role="alert">{detailError}</p><button class="btn" onclick={() => loadDetail(route.todoId, session.user?.id)}>{tr('重试')}</button>
   {:else if task}
    <h2 class="task-title">{task.title}</h2>
    <div class="issue-byline"><Avatar user={{id:task.creator_id,username:task.creator_username,display_name:task.creator_name || task.creator_username,avatar_url:task.creator_avatar_url}} size={36} /><div class="issue-author"><a href={`/u/${task.creator_username}`} onclick={link}>{task.creator_name || task.creator_username}</a><time datetime={task.created_at}>{tr('发布于')} {fullTime(task.created_at)}</time></div></div>
    <div class="issue-meta">
     {#if detail.can_moderate}{#key `${task.version}:${statusMenuKey}`}<Select small value={task.status} options={Object.entries(todoLabels).map(([value,label]) => ({value,label}))} label={tr('更新待办状态')} onchange={(value) => requestStatus(value)} />{/key}{:else}<span class="issue-status">{todoLabels[task.status]}</span>{/if}
     <span class="issue-assignees" aria-label={tr('负责人')}>{#each todoAssignees(task) as member (member.id)}<a class="issue-assignee" href={`/u/${member.username}`} onclick={link} title={`@${member.username} · ${member.accepted ? tr('已接收') : tr('待接收')}`}><Avatar user={member} size={22} />{member.display_name || member.username}</a>{/each}</span>
     <time class:overdue={overdue(task)} datetime={task.due_at || undefined}>{task.due_at ? tr('截止 {0}', fullTime(task.due_at)) : tr('未设截止时间')}</time>
     <a href={`/f/${task.forum_id}`} onclick={link}>{task.forum_name}</a>
     {#if task.post_id}<a href={`/f/${task.forum_id}/p/${task.post_id}`} onclick={link}>{tr('关联帖子 #')}{task.post_id} ↗</a>{/if}
    </div>
    {#if task.tags?.length}<div class="tagline detail-tags" aria-label={tr('标签')}>{#each task.tags as name}<span class="chip">#{tagName(name)}</span>{/each}</div>{/if}
    <div class="issue-description prose" aria-label={tr('待办描述')}><Markdown source={mergeTodoDescription(task.body,task.requirements,tr('验收要求')) || tr('暂无描述')} /></div>

    <div class="activity-tabs"><Tabs label={tr('待办动态')} bind:value={activityTab} items={[{value:'replies',label:tr('回复|noun'),count:replies.length},{value:'records',label:tr('处理记录'),count:records.length}]} /></div>
    <ol class="history" class:reply-list={activityTab === 'replies'}>
     {#each activityItems as a (a.id)}
      <li class="event" class:reply-event={activityTab === 'replies'}>
       <Avatar user={a.action === 'opinion_migrated' ? {id:0,username:'system',display_name:tr('系统迁移')} : {id:a.actor_id || 0,username:a.actor_username || a.actor,display_name:a.actor,avatar_url:a.actor_avatar_url}} size={activityTab === 'replies' ? 40 : 28} />
       <div class="event-text"><div class="event-head">{#if a.action === 'opinion_migrated'}<strong>{tr('系统迁移')}</strong>{:else}<a href={`/u/${a.actor_username}`} onclick={link}>{a.actor}</a>{/if}{#if activityTab === 'records'}<span> · {todoActionLabel(a.action)}</span>{/if}<time datetime={a.created_at}>{date(a.created_at)}</time></div>
        {#if a.body}<div class="prose"><Markdown source={todoActivityText(a)} /></div>{/if}
       </div>
      </li>
     {:else}<li class="no-events">{activityTab === 'replies' ? tr('暂无回复，欢迎补充进展或处理意见。') : tr('暂无处理记录。')}</li>{/each}
    </ol>
    {#if activityTab === 'replies' && (myTask || detail.can_moderate)}
     <form class="todo-reply" aria-label={tr('回复待办')} onsubmit={(event) => { event.preventDefault(); act('comment') }}>
      <div class="reply-heading"><Avatar user={session.user} size={32} /><strong>{tr('回复')}</strong><div class="modes"><Tabs label={tr('回复编辑方式')} bind:value={replyPreview} items={[{value:false,label:tr('编写')},{value:true,label:tr('预览')}]} /></div></div>
      {#if replyPreview}<div class="prose reply-preview"><Markdown source={note || tr('暂无内容')} /></div>{:else}<textarea class="input" aria-label={tr('回复内容')} rows="4" maxlength="20000" disabled={busy} placeholder={tr('写下你的回复，支持 Markdown')} bind:value={note} onkeydown={(event) => { if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {event.preventDefault(); if (note.trim()) act('comment')} }}></textarea>{/if}
      {#if actionError}<p class="error" role="alert">{actionError}</p>{/if}
    <div class="reply-status" role="status">{#if task.status === 'review'}{tr('已提交验收，截止提醒已暂停。')}{:else if ['done','cancelled','rejected'].includes(task.status)}{tr('{0}，截止提醒已停止。',todoLabels[task.status])}{:else if task.agent_id}{task.agent_available ? tr('Agent 已接管提醒。') : tr('Agent 提醒已暂停，站内提醒仍会送达。')}{#if myTask && task.chat_id}<a href={`/agents/${task.agent_id}/c/${task.chat_id}`} onclick={link}>{tr('打开任务对话 ↗')}</a>{/if}{:else}{myTask ? tr('你的 Agent 尚未接管，站内提醒仍会送达。') : tr('各负责人会收到站内提醒，并由各自的 Agent 接管。')}{/if}</div>
      <div class="reply-send"><span>{tr('Ctrl / ⌘ + Enter 发送')}</span><div class="reply-buttons">{#if myTask && ['pending','active'].includes(task.status) && !todoAssignees(task).find((u) => u.id === session.user.id)?.accepted}<button type="button" class="btn primary" disabled={busy} onclick={() => act('accept')}>{tr('接收任务')}</button>{#if task.status === 'pending'}<button type="button" class="btn" disabled={busy} onclick={() => act('reject')}>{tr('拒绝任务')}</button>{/if}{/if}
     {#if detail.can_moderate && task.status === 'review'}<button type="button" class="btn primary" disabled={busy} onclick={() => act('approve')}>{tr('验收通过')}</button><button type="button" class="btn" disabled={busy} onclick={() => act('return')}>{tr('退回补充')}</button>{/if}<button class="btn primary" disabled={busy || !note.trim()}><Send size={15} />{busy ? tr('发送中…') : tr('回复')}</button></div></div>
     </form>
    {/if}
   {/if}
   </div></div>
 {:else}
  <div class="guide"><ClipboardList size={32} /><h2>{route.forumId ? forum?.name || tr('版块待办') : tr('我的待办')}</h2><p>{tr('从左侧选择一项待办，查看详情和处理进度。')}</p>{#if canCreate}<button class="btn primary" onclick={create}><SquarePen size={15} />{tr('新建待办')}</button>{/if}</div>
 {/if}
</section>
{#if showSettings}
 <Dialog bind:open={showSettings} title={tr('接单设置')}><form onsubmit={saveSettings}><label class="check"><input type="checkbox" bind:checked={settings.auto_accept} />{tr('让我的 Agent 自动接收新任务')}</label><label>{tr('接单 Agent')}<select class="input" bind:value={settings.agent_id} required={settings.auto_accept}><option value={null}>{tr('选择 Agent')}</option>{#each agents as a}<option value={a.id}>{a.name}</option>{/each}</select></label>
  <p class="hint">{tr('自动接收并安排提醒，发布内容仍需确认。默认在截止前 24 小时、截止时及逾期后每天提醒，逾期最多 3 次。')}</p>{#if !agents.length}{' '}<a href="/agents/new" onclick={link}>{tr('先创建一个 Agent ↗')}</a>{/if}<div class="actions"><button class="btn primary" disabled={busy}>{tr('保存')}</button><button class="btn" type="button" disabled={busy} onclick={() => showSettings = false}>{tr('关闭')}</button></div></form>
 </Dialog>
{/if}

<Dialog bind:open={closingDraft} title={tr('保存这篇草稿吗？')}>
 <p>{tr('保存后可以下次继续写；放弃草稿会清除已填写的待办内容。')}</p>
 <div class="actions"><button class="btn" onclick={() => closingDraft = false}>{tr('继续编辑')}</button><button class="btn danger" onclick={() => { try { localStorage.removeItem(draftKey) } catch {}; closingDraft = false; finishClose(); toast(tr('草稿已丢弃')) }}>{tr('放弃草稿')}</button><button class="btn primary" onclick={() => { try { localStorage.setItem(draftKey,JSON.stringify({form,forumId:formForum,version:savedVersion})) } catch {}; closingDraft = false; finishClose() }}>{tr('保存草稿')}</button></div>
</Dialog>

<Dialog bind:open={statusConfirm} title={tr('确认修改待办状态')} onclosed={() => statusMenuKey++}>
 <p>{tr('将「{0}」从「{1}」改为「{2}」。提醒安排会随状态调整，并通知相关用户。',task?.title,todoLabels[task?.status],todoLabels[statusChoice])}</p>
 <label>{tr('处理说明')}{statusAction === 'return' ? tr('（必填）') : tr('（选填）')}<textarea class="input" rows="3" maxlength="4000" bind:value={statusReason}></textarea></label>
 {#if statusError}<p class="error" role="alert">{statusError}</p>{/if}
 <div class="actions"><button class="btn" disabled={busy} onclick={() => { statusConfirm = false; statusMenuKey++ }}>{tr('取消')}</button><button class="btn primary" disabled={busy} onclick={confirmStatus}>{busy ? tr('更新中…') : tr('确认修改')}</button></div>
</Dialog>

<style>
 .column, .pane { display:flex; flex-direction:column; min-width:0; min-height:0; }
 .column { border-right:1px solid var(--border); background:var(--bg); }
 .pane { background:var(--bg); outline:none; }
 .list-header, .bar { display:flex; align-items:center; flex:none; gap:4px; height:56px; padding:0 12px; }
 .drawer { display:none; margin-left:-6px; }
 .search { display:flex; align-items:center; flex:1; min-width:0; gap:8px; padding:0 10px; height:32px; border-radius:999px; background:var(--tint); color:var(--muted); }
 .search input { width:100%; min-width:0; border:0; background:none; outline:0; color:var(--text); font:inherit; font-size:13px; }
 .heading { padding:4px 24px 12px; } h1 { margin:0; font-size:20px; line-height:1.5; } .heading p { margin:3px 0 0; color:var(--muted); font-size:12px; }
 .task-list { flex:1; min-height:0; overflow:auto; }
 .task-row { display:flex; align-items:center; gap:12px; padding:10px 24px 11px; border-bottom:1px solid var(--row-border); text-decoration:none; color:var(--text); }
 .task-row:hover { background:var(--subtle); text-decoration:none; } .task-row.current { background:var(--selected); }
 .row-text { flex:1; min-width:0; }
 .row-meta { display:flex; align-items:center; gap:8px; color:var(--muted); font-size:var(--font-size-caption,11px); line-height:18px; } .assignee { flex:1; min-width:0; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; font-size:var(--font-size-label,12px); } .row-meta time { flex:none; font-size:var(--font-size-caption,11px); }
 .task-row h2 { font-size:var(--font-size-body,14px); line-height:20px; margin:1px 0 0; font-weight:400; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; } .task-row.open-task h2 { font-weight:600; }
 .preview { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; font-size:var(--font-size-secondary,12px); line-height:18px; margin:2px 0 0; color:var(--muted); }
 .spacer { flex:1; } .bar strong { font-size:13px; font-weight:500; } .btn { display:inline-flex; align-items:center; justify-content:center; gap:6px; }
 .bar .modes { min-width:0; } .modes { min-width:0; }
 .detail-scroll { flex:1; min-height:0; overflow:auto; } .detail-content { max-width:740px; padding:4px 40px 48px; margin:0 auto; }
 .task-title { margin:0 0 18px; font-size:28px; font-weight:800; letter-spacing:-.015em; line-height:1.25; overflow-wrap:anywhere; }
 .overdue { color:var(--danger); }
 .prose { overflow-wrap:anywhere; font-size:14px; line-height:1.8; } .prose :global(.markdown) { color:var(--text-body); font-size:var(--font-size-body,16px); line-height:1.7; } .history .prose :global(.markdown) { font-size:var(--font-size-secondary,13px); }
 .reply-status { margin-top:12px; color:var(--muted); font-size:12px; line-height:1.8; }
 .reply-status a { margin-left:8px; }
 .reply-buttons { display:flex; flex-wrap:wrap; justify-content:flex-end; gap:8px; }
 label { display:grid; gap:8px; font-size:13px; margin-bottom:20px; } .input { width:100%; } textarea { resize:vertical; }
 .title-input { min-height:1.25em; display:block; width:100%; padding:0; border:0; outline:none; resize:none; background:none; color:var(--text); font:inherit; margin-bottom:14px; overflow:hidden; font-size:26px; font-weight:800; letter-spacing:-.015em; line-height:1.25; }
 .dateline { display:flex; align-items:center; flex-wrap:wrap; gap:6px; margin-bottom:8px; color:var(--muted); font-size:var(--font-size-caption,11px); letter-spacing:.04em; line-height:1.2; }

 .issue-assignees { flex-wrap:wrap; } .issue-assignees .issue-assignee { display:inline-flex; align-items:center; gap:6px; }
 .tagline { display:flex; flex-wrap:wrap; align-items:center; gap:6px; margin:-8px 0 16px; }
 .chip { display:inline-flex; align-items:center; gap:2px; padding:1px 4px 1px 8px; border-radius:999px; background:var(--tint); color:var(--muted); font-size:var(--font-size-secondary,12px); }
 .chip button { display:inline-flex; padding:2px; border:0; border-radius:50%; background:none; color:inherit; cursor:pointer; }
 .chip button:hover { background:var(--selected); color:var(--text); }
 .detail-tags { margin:0 0 16px; }
 .field-label { display:block; color:var(--muted); font-size:12px; margin-bottom:8px; } .assignee-picker,.body-editor { margin-bottom:20px; } .body-editor { min-height:200px; } .markdown-input { font-family:monospace; } #todo-editor .body-editor .markdown-input { display:block; padding:0; border:0; outline:none; background:none; color:var(--text-body); font-size:var(--font-size-body,16px); line-height:1.8; min-height:260px; }
 .actions { display:flex; flex-wrap:wrap; gap:8px; margin:20px 0; } .error { color:var(--danger); font-size:13px; }

 .issue-byline { display:flex; align-items:center; gap:10px; margin:12px 0 18px; }
 .issue-author { display:flex; align-items:baseline; flex-wrap:wrap; gap:6px 12px; min-width:0; } .issue-author a { font-size:var(--font-size-body,15px); font-weight:700; color:var(--accent); text-decoration:none; } .issue-author time { color:var(--muted); font-size:var(--font-size-secondary,13px); }
 .issue-meta { display:flex; align-items:center; flex-wrap:wrap; gap:10px 16px; margin-bottom:26px; font-size:var(--font-size-secondary,12px); color:var(--muted); }
 .issue-meta > span { display:inline-flex; align-items:center; gap:6px; } .issue-meta :global(.todo-picture) { transform:scale(.6); margin:-8px; margin-right:0; } .issue-meta :global(.status-dot) { display:none; }
 .issue-status { background:var(--tint); border-radius:5px; padding:3px 8px; } .issue-meta a { color:var(--muted); text-decoration:none; } .issue-meta a:hover { color:var(--accent); }
 .issue-description { margin:0 0 28px; }

 .activity-tabs { margin:30px 0 22px; }

 .history { list-style:none; padding:0; }
 .history .event { position:relative; display:flex; align-items:flex-start; gap:12px; padding-bottom:24px; font-size:13px; }
 .history .event::before { content:''; position:absolute; left:14px; top:34px; bottom:4px; border-left:1px dashed var(--border); } .history .event:last-child::before { display:none; }
 .event-text { flex:1; min-width:0; line-height:1.7; } .history time { display:block; margin-top:4px; color:var(--muted); font-size:12px; } .history strong { font-weight:500; } .history .prose { font-size:13px; margin-top:8px; } .no-events { color:var(--muted); font-size:13px; padding:20px 0; }

 .guide { max-width:420px; margin:18vh auto 0; padding:24px; text-align:center; color:var(--muted); } .guide h2 { font-size:21px; color:var(--text); margin-top:16px; } .guide p { line-height:1.8; font-size:13px; } .guide .btn { margin-top:12px; }
 .draft-note { color:var(--muted); font-size:12px; margin:24px 0; }
 .empty { gap:12px; } .check { display:flex; align-items:center; } .hint { color:var(--muted); font-size:12px; line-height:1.8; }
 @media(max-width:1199px) { .drawer { display:inline-flex; } }
 @media(max-width:767px) { .bar > strong { display:none; } .detail-content { padding:4px 18px 32px; } .issue-author { display:grid; gap:4px; } .task-title { font-size:24px; } .task-row { padding:10px 24px 11px; } .bar .modes { min-width:0; } .bar { gap:2px; } }
 .event-head { display:flex; flex-wrap:wrap; align-items:center; gap:6px; color:var(--muted); font-size:13px; }
 .event-head a { color:var(--text); font-weight:600; }
 .event-head time { margin-left:auto; }
 .reply-event { padding:20px 0; border-bottom:1px solid var(--border); }
 .reply-list { margin-top:0; }
 .history.reply-list .event::before { display:none; }
 .history.reply-list .prose { font-size:var(--font-size-body,14px); }
 .todo-reply { margin-top:24px; padding:16px; border:1px solid var(--border); border-radius:10px; }
 .reply-heading { display:flex; align-items:center; gap:10px; margin-bottom:12px; }
 .reply-heading .modes { min-width:0; }
 .todo-reply textarea { resize:vertical; min-height:110px; }
 .reply-preview { min-height:110px; padding:12px 0; }
 .reply-send { flex-wrap:wrap; display:flex; align-items:center; justify-content:space-between; gap:12px; margin-top:12px; }
 .reply-send span { color:var(--muted); font-size:12px; }
</style>

<Dialog bind:open={deleteConfirm} title={tr('删除待办')}>
 <p>{tr('确认删除「{0}」？待办、回复、处理记录和提醒会一并删除，此操作无法恢复。',task?.title || '')}</p>
 <div class="actions"><button class="btn" disabled={busy} onclick={() => deleteConfirm = false}>{tr('保留待办')}</button><button class="btn danger" disabled={busy} onclick={deleteTask}>{busy ? tr('删除中…') : tr('确认删除')}</button></div>
</Dialog>
