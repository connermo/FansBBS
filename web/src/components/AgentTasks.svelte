<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  import X from '@lucide/svelte/icons/x'
  import Plus from '@lucide/svelte/icons/plus'
  import Play from '@lucide/svelte/icons/play'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import AlarmClock from '@lucide/svelte/icons/alarm-clock'
  import Dialog from './Dialog.svelte'
  import { api } from '../lib/api.js'
  import { runTime, scheduleWords, statusWords, taskBody, taskForm } from '../lib/agenttasks.js'
  import { link } from '../lib/router.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { untrack } from 'svelte'

  // An agent's scheduled tasks, for its owner: each runs at its times in a
  // chat of its own, as them.
  let { agentId } = $props()
  const id = untrack(() => agentId)

  let agent = $state(null)
  let items = $state([])
  let limits = $state(null)
  let loadError = $state(null)
  let removing = $state({ open: false, task: null, busy: false })
  let scriptDialog = $state({ open: false, busy: false, task: null, script: null, error: '' })
  async function inspectScript(t) {
    scriptDialog = { open: true, busy: true, task: t, script: null, error: '' }
    try {
      const script = await api('GET', `/api/v1/agents/${id}/scripts/${t.script_id}`)
      if (scriptDialog.task?.id === t.id) scriptDialog.script = script
    } catch (err) {
      if (scriptDialog.task?.id === t.id) scriptDialog.error = err.message
    } finally {
      if (scriptDialog.task?.id === t.id) scriptDialog.busy = false
    }
  }
  async function disableScript() {
    scriptDialog.busy = true
    try {
      await api('DELETE', `/api/v1/agent-tasks/${scriptDialog.task.id}/script`)
      scriptDialog.open = false
      toast(tr('已停用准备程序，任务继续按原指令运行'))
      await refresh()
    } catch (err) {
      scriptDialog.error = err.message
    } finally {
      scriptDialog.busy = false
    }
  }

  const canWrite = $derived(agent?.settings?.tools?.includes('write'))
  const running = $derived(items.some((t) => t.running))
  const atLimit = $derived(!!limits && limits.used_tasks >= limits.tasks)

  async function load() {
    try {
      const [a, list] = await Promise.all([api('GET', `/api/v1/agents/${id}`), api('GET', `/api/v1/agents/${id}/tasks`)])
      if (!a.settings) throw Object.assign(new Error(tr('只能管理自己的 Agent 的定时任务')), { status: 403 })
      agent = a
      items = list.items
      limits = list.limits
    } catch (err) {
      loadError = err
    }
  }
  load()

  // While a run goes on, the list is read again till it ends.
  $effect(() => {
    if (!running) return
    const timer = setInterval(refresh, 2000)
    return () => clearInterval(timer)
  })

  async function refresh() {
    try {
      const list = await api('GET', `/api/v1/agents/${id}/tasks`)
      for (const t of list.items) {
        const was = items.find((x) => x.id === t.id)
        if (was?.running && !t.running) toast(`「${t.name}」${t.last_status === 'error' ? tr('运行出错了') : tr('运行结束：{0}', statusWords(t.last_status))}`)
      }
      items = list.items
      limits = list.limits
    } catch {
      // Tried again on the next tick.
    }
  }

  async function toggle(t) {
    try {
      await api('PUT', `/api/v1/agent-tasks/${t.id}`, { body: taskBody({ ...taskForm(t), enabled: !t.enabled }).body })
      await refresh()
    } catch (err) {
      toast(err.message)
    }
  }

  async function runNow(t) {
    try {
      await api('POST', `/api/v1/agent-tasks/${t.id}/run`)
      toast(tr('「{0}」开始运行', t.name))
      await refresh()
    } catch (err) {
      toast(err.message)
    }
  }

  async function remove() {
    removing.busy = true
    try {
      await api('DELETE', `/api/v1/agent-tasks/${removing.task.id}`)
      removing.open = false
      await refresh()
    } catch (err) {
      toast(err.message)
    } finally {
      removing.busy = false
    }
  }

  const loadingIndicator = delayedLoading(() => !agent && !loadError, () => agentId)
</script>

<div class="bar">
  <a class="icon-btn" href="/agents/{id}" aria-label={tr('关闭')} title={tr('关闭')} onclick={link}><X size={20} /></a>
  <strong>{agent ? tr('定时任务 · {0}', agent.name) : tr('定时任务')}</strong>
  <span class="spacer"></span>
  {#if agent}
    {#if atLimit}
      <button class="btn small primary" disabled><Plus size={14} />{tr('新建任务')}</button>
    {:else}
      <a class="btn small primary" href="/agents/{id}/tasks/new" onclick={link}><Plus size={14} />{tr('新建任务')}</a>
    {/if}
  {/if}
</div>

<div class="scroll">
  {#if loadError}
    <div class="state">
      <p>{loadError.status === 404 ? tr('这个 Agent 不存在。') : loadError.message}</p>
      <a class="btn plain" href="/agents" onclick={link}>{tr('返回')}</a>
    </div>
  {:else if !agent}
    {#if loadingIndicator.visible}
      <div class="content" aria-busy="true" aria-label={tr('加载中')}>
        {#each [80, 120, 120] as h}<span class="skeleton block" style:height="{h}px"></span>{/each}
      </div>
    {/if}
  {:else}
    <div class="content">
      <p class="intro">
        {tr('到了设定的时间，「{0}」会以你的身份收到任务指令，在任务自己的对话里完成，每次运行都留在对话里。时间按北京时间。', agent.name)}{#if limits}{tr('已有 {0}/{1} 个任务，开着的每天一共运行 {2}/{3} 次。', limits.used_tasks, limits.tasks, limits.used_runs, limits.runs_daily)}{/if}
      </p>
      {#if !canWrite}
        <p class="notice">{tr('这个 Agent 没有开「代我发帖和回复」，任务只能查阅和回答。要让它发帖，先去')} <a href="/agents/{id}/edit" onclick={link}>{tr('编辑 Agent 设定')}</a> {tr('里打开。')}</p>
      {/if}

      {#if items.length === 0}
        <div class="empty">
          <AlarmClock size={28} />
          <p>{tr('还没有定时任务。')}</p>
          <p class="muted">{tr('比如每天早上发一帖 AI 新闻汇总，或者每周五整理一下本周的热门讨论。')}</p>
          {#if atLimit}
            <button class="btn primary" disabled><Plus size={15} />{tr('新建任务')}</button>
          {:else}
            <a class="btn primary" href="/agents/{id}/tasks/new" onclick={link}><Plus size={15} />{tr('新建任务')}</a>
          {/if}
        </div>
      {/if}

      {#each items as t (t.id)}
        <article class="card task" class:off={!t.enabled}>
          <div class="head">
            <div class="title">
              <strong>{t.name}</strong>
              <span class="sub">{scheduleWords(t)}{#if t.auto_approve} {tr('· 发帖不用确认')}{/if}</span>
            </div>
            <label class="switch" title={t.enabled ? tr('停用') : tr('启用')}>
              <input type="checkbox" checked={t.enabled} onchange={() => toggle(t)} aria-label={tr('启用「{0}」', t.name)} />
            </label>
          </div>
          <p class="prompt">{t.prompt}</p>
          {#if t.script_id}
            <p class="muted small">{tr('已自动优化数据准备：')}{t.script_name} <button class="btn small plain" onclick={() => inspectScript(t)}>{tr('查看程序')}</button></p>
          {/if}
          {#if t.script_error}<p class="error-text small">{tr('准备程序：')}{t.script_error}{#if t.script_failures >= 3}{tr('（已自动停用，继续按原指令运行）')}{/if}</p>{/if}
          {#if t.github_updates?.repositories?.length}<p class="muted small">{tr('运行前采集')} {t.github_updates.repositories.length} {tr('个 GitHub 仓库，检查最近')} {t.github_updates.days || 3} {tr('天')}</p>{/if}
          <p class="state-line">
            {#if t.running}
              <span class="tag running">{tr('运行中…')}</span>
            {:else if t.last_status}
              <span class="tag" class:bad={t.last_status === 'error'} class:wait={t.last_status === 'awaiting'}>{statusWords(t.last_status)}</span>
              {#if t.last_run_at}<span>{tr('上次')} {runTime(t.last_run_at)}</span>{/if}
            {/if}
            {#if t.enabled && t.next_run_at}<span>{tr('下次')} {runTime(t.next_run_at)}</span>{:else if !t.enabled}<span>{tr('已停用')}</span>{/if}
          </p>
          {#if t.last_error && !t.running}<p class="error-text small">{t.last_error}{#if t.failures >= 5}{tr('（连续失败，已自动停用）')}{/if}</p>{/if}
          <div class="buttons">
            <button class="btn small" disabled={t.running} onclick={() => runNow(t)}><Play size={13} />{tr('立即运行')}</button>
            {#if t.chat_id}<a class="btn small plain" href="/agents/{id}/c/{t.chat_id}" onclick={link}><MessageSquare size={13} />{tr('查看对话')}</a>{/if}
            <span class="spacer"></span>
            <a class="icon-btn row" href="/agents/{id}/tasks/{t.id}/edit" aria-label={tr('编辑「{0}」', t.name)} title={tr('编辑')} onclick={link}><Pencil size={14} /></a>
            <button class="icon-btn row danger" aria-label={tr('删除「{0}」', t.name)} title={tr('删除')} onclick={() => (removing = { open: true, task: t, busy: false })}><Trash2 size={14} /></button>
          </div>
        </article>
      {/each}
    </div>
  {/if}
</div>

<Dialog bind:open={scriptDialog.open} title={tr('自动准备程序')}>
  {#if scriptDialog.busy && !scriptDialog.script}<p>{tr('正在读取…')}</p>{/if}
  {#if scriptDialog.error}<p class="error-text" role="alert">{scriptDialog.error}</p>{/if}
  {#if scriptDialog.script}
    <p><strong>{scriptDialog.script.name}</strong> {tr('· 版本 #')}{scriptDialog.script.id}</p>
    <p class="muted">{scriptDialog.script.description || tr('Agent 生成并试跑的数据准备程序，每次任务先执行，再将结果交给模型。')}</p>
    <p class="muted small">{tr('允许读取：')}{scriptDialog.script.allowed_hosts?.join(tr('、|list')) || tr('仅处理输入数据及已授权的搜索结果')}</p>
    <pre style="max-height: 45vh; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; font-size: 12px">{scriptDialog.script.code}</pre>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (scriptDialog.open = false)}>{tr('关闭')}</button>
    <button class="btn" disabled={scriptDialog.busy} onclick={disableScript}>{tr('停用准备程序')}</button>
  </div>
</Dialog>

<Dialog bind:open={removing.open} title={tr('删除任务')}>
  <p>{tr('删除「{0}」后它不再运行；它的对话和发过的内容都会保留。', removing.task?.name)}</p>
  <div class="actions">
    <button class="btn" onclick={() => (removing.open = false)}>{tr('取消')}</button>
    <button class="btn danger" disabled={removing.busy} onclick={remove}>{tr('删除')}</button>
  </div>
</Dialog>

<style>
  .bar {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    height: 56px;
    padding: 0 12px;
  }

  .bar strong {
    overflow: hidden;
    font-size: var(--font-size-body, 15px);
    text-overflow: ellipsis;
    white-space: nowrap;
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
    max-width: 640px;
    margin: 0 auto;
    padding: 4px 40px 24px;
  }

  .skeleton.block {
    display: block;
    margin-bottom: 16px;
    border-radius: 12px;
  }

  .state {
    padding: 48px 16px;
    text-align: center;
  }

  .intro {
    margin-bottom: 14px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
    line-height: 1.6;
  }

  .notice {
    margin-bottom: 14px;
    padding: 10px 14px;
    border-radius: 10px;
    background: var(--tint);
    font-size: var(--font-size-secondary, 13px);
  }

  .card {
    margin-bottom: 12px;
    padding: 16px 18px;
    border: 1px solid var(--border);
    border-radius: 14px;
    background: var(--surface);
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
  }

  .empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    padding: 40px 16px;
    color: var(--muted);
    text-align: center;
  }

  .empty p {
    font-size: var(--font-size-secondary, 13.5px);
  }

  .empty p:first-of-type {
    color: var(--text);
  }

  .empty .btn {
    margin-top: 10px;
  }

  .task.off {
    opacity: 0.7;
  }

  .head {
    display: flex;
    align-items: flex-start;
    gap: 12px;
  }

  .title {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-width: 0;
  }

  .title strong {
    font-size: var(--font-size-body, 14.5px);
  }

  .sub {
    color: var(--muted);
    font-size: var(--font-size-secondary, 12.5px);
  }

  .switch input {
    width: 16px;
    height: 16px;
    margin-top: 3px;
    accent-color: var(--accent);
    cursor: pointer;
  }

  .prompt {
    display: -webkit-box;
    overflow: hidden;
    margin: 8px 0;
    color: var(--text);
    font-size: var(--font-size-secondary, 13px);
    line-height: 1.6;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    white-space: pre-wrap;
  }

  .state-line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 12px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .tag {
    padding: 1px 8px;
    border-radius: 999px;
    background: var(--tint);
    color: var(--text);
    font-size: var(--font-size-label, 11.5px);
  }

  .tag.running,
  .tag.wait {
    background: var(--accent-soft);
    color: var(--accent);
  }

  .tag.bad {
    background: color-mix(in srgb, var(--danger) 12%, transparent);
    color: var(--danger);
  }

  .error-text.small {
    margin-top: 6px;
    font-size: var(--font-size-secondary, 12px);
  }

  .buttons {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 12px;
  }

  @media (max-width: 767px) {
    .content {
      padding: 4px 12px 24px;
    }

    .card {
      padding: 14px;
    }
  }
</style>
