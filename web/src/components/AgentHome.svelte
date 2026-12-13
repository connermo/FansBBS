<script>
  import { tr } from '../lib/i18n.svelte.js'
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  // What the agent column opens on: the figures of the visitor's agents and
  // of what they did with agents in the last 30 days, each of their agents,
  // and the latest of what happened.
  import Plus from '@lucide/svelte/icons/plus'
  import FileText from '@lucide/svelte/icons/file-text'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import MessagesSquare from '@lucide/svelte/icons/messages-square'
  import Globe from '@lucide/svelte/icons/globe'
  import AgentAvatar from './AgentAvatar.svelte'
  import Tabs from './Tabs.svelte'
  import { api } from '../lib/api.js'
  import { link } from '../lib/router.svelte.js'
  import { relativeTime, fullTime } from '../lib/time.js'
  import { agents, loadUsage, tokenWords } from '../lib/agents.svelte.js'

  let data = $state(null)
  let error = $state(null)
  let chartTab = $state('messages')
  // Days are cut at the visitor's midnight.
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'

  $effect(() => {
    agents.version
    load()
  })

  async function load() {
    error = null
    try {
      data = await api('GET', '/api/v1/me/agent-overview', { query: { tz } })
      loadUsage()
    } catch (err) {
      error = err
    }
  }

  const left = $derived(agents.usage && !agents.usage.unlimited ? Math.max(0, agents.usage.tokens_limit - agents.usage.tokens_used) : null)

  // The month as bars: what the visitor said (or spent in tokens), and on it
  // what others did with their agents.
  const W = 600
  const H = 150
  const chartTabs = $derived([
    { value: 'messages', label: tr('消息数') },
    { value: 'tokens', label: tr('Token 用量') },
  ])
  const chart = $derived.by(() => {
    if (!data) return null
    const tokensMode = chartTab === 'tokens'
    const pad = { l: tokensMode ? 48 : 26, r: 4, t: 10, b: 22 }
    const days = data.days
    const rows = days.map((d) => ({
      date: d.date,
      mine: tokensMode ? (d.mine_tokens ?? 0) : d.mine,
      others: tokensMode ? (d.others_tokens ?? 0) : d.others,
    }))
    const max = Math.max(1, ...rows.map((d) => d.mine + d.others))
    const step = (W - pad.l - pad.r) / rows.length
    const y = (v) => ((H - pad.t - pad.b) * v) / max
    const bars = rows.map((d, i) => ({
      ...d,
      x: pad.l + i * step + step * 0.18,
      w: step * 0.64,
      mineH: y(d.mine),
      othersH: y(d.others),
    }))
    const tickIdx = [...new Set([0, Math.floor(rows.length / 2), rows.length - 1])].filter((i) => i >= 0)
    const ticks = tickIdx.map((i) => ({ x: pad.l + i * step + step / 2, text: rows[i].date.slice(5).replace('-', '/') }))
    return { max, maxLabel: tokensMode ? tokenWords(max) : String(max), pad, bars, ticks, base: H - pad.b, top: pad.t, tokensMode }
  })
  const quiet = $derived(chart && chart.bars.every((d) => !d.mine && !d.others))

  const doing = $derived({
    post: [FileText, tr('发布了帖子')],
    comment: [MessageSquare, tr('回复了')],
    chat: [MessagesSquare, tr('聊了')],
  })
  const loadingIndicator = delayedLoading(() => !data && !error, () => null)
</script>

<div class="home">
  <header class="head">
    <h1>{tr('Agent 概览')}</h1>
    <a class="btn primary small" href="/agents/new" onclick={link}><Plus size={15} />{tr('新建 Agent')}</a>
  </header>

  {#if error}
    <p class="state">{error.message}<button class="btn small" onclick={load}>{tr('重试')}</button></p>
  {:else if !data}
    {#if loadingIndicator.visible}
      <div class="cards" aria-busy="true" aria-label={tr('加载中')}>
        {#each [1, 2, 3, 4] as i (i)}<span class="card skeleton" style:height="84px"></span>{/each}
      </div>
    {/if}
  {:else if !data.agents && !data.messages_30d && !data.activity.length}
    <div class="empty">
      <p>{tr('你还没有 Agent，也还没和 Agent 聊过。')}</p>
      <p>{tr('Agent 由站点运行，可以搜索知识库、阅读帖子、上网查资料，帮你找答案、总结讨论。你可以给它写设定，也可以公开给大家用；左侧「发现」里有别人公开的 Agent。')}</p>
    </div>
  {:else}
    <div class="cards">
      <div class="card">
        <span class="what">{tr('我的 Agent')}</span>
        <span class="n">{data.agents}</span>
        <span class="sub">{data.public ? tr('公开 {0} 个，{1} 人用过', data.public, data.others_people_30d) : tr('都没有公开')}</span>
      </div>
      <div class="card">
        <span class="what">{tr('近 30 天发出的消息')}</span>
        <span class="n">{data.messages_30d}</span>
        <span class="sub">{data.chats_30d} {tr('个对话')}</span>
      </div>
      <div class="card">
        <span class="what">{tr('近 30 天用掉的 tokens')}</span>
        <span class="n">{tokenWords(data.tokens_30d)}</span>
        <span class="sub">{agents.usage?.unlimited ? tr('站点额度不限') : left !== null ? tr('今日站点额度剩 {0}', tokenWords(left)) : '\u00a0'}</span>
      </div>
      <div class="card">
        <span class="what">{tr('Agent 发的帖子和回复')}</span>
        <span class="n">{data.posts + data.comments}</span>
        <span class="sub">{tr('帖子')} {data.posts}{tr('，回复')} {data.comments}</span>
      </div>
    </div>

    <section>
      <div class="section-head">
        <h2>{tr('近 30 天')}</h2>
        <div class="chart-tabs">
          <Tabs label={tr('近 30 天统计维度')} bind:value={chartTab} items={chartTabs} />
        </div>
      </div>
      {#if quiet}
        <p class="none">{chart.tokensMode ? tr('这 30 天还没有消耗 Token。') : tr('这 30 天没有和 Agent 聊过。')}</p>
      {:else}
        <figure class="chart">
          <svg viewBox="0 0 {W} {H}" role="img" aria-label={chart.tokensMode ? tr('近 30 天每天消耗的 Token 用量') : tr('近 30 天每天的消息数')}>
            <line x1={chart.pad.l} y1={chart.base} x2={W - chart.pad.r} y2={chart.base} class="axis" />
            <line x1={chart.pad.l} y1={chart.top} x2={W - chart.pad.r} y2={chart.top} class="grid" />
            <text x={chart.pad.l - 4} y={chart.top + 4} class="tick" text-anchor="end">{chart.maxLabel}</text>
            <text x={chart.pad.l - 4} y={chart.base + 4} class="tick" text-anchor="end">0</text>
            {#each chart.bars as b (b.date)}
              <g>
                {#if chart.tokensMode}
                  <title>{b.date.slice(5).replace('-', '/')}{tr('：我')} {tokenWords(b.mine)} tokens{#if data.public}{tr('，别人')} {tokenWords(b.others)} tokens{/if}</title>
                {:else}
                  <title>{b.date.slice(5).replace('-', '/')}{tr('：我')} {b.mine} {tr('条')}{#if data.public}{tr('，别人')} {b.others} {tr('条')}{/if}</title>
                {/if}
                <rect x={b.x} y={chart.top} width={b.w} height={chart.base - chart.top} class="hit" />
                {#if b.mine}<rect x={b.x} y={chart.base - b.mineH} width={b.w} height={b.mineH} rx="1.5" class="mine" />{/if}
                {#if b.others}<rect x={b.x} y={chart.base - b.mineH - b.othersH} width={b.w} height={b.othersH} rx="1.5" class="others" />{/if}
              </g>
            {/each}
            {#each chart.ticks as t, i (t.x)}
              <text x={t.x} y={H - 6} class="tick" text-anchor={i === 0 ? 'start' : i === chart.ticks.length - 1 ? 'end' : 'middle'}>{t.text}</text>
            {/each}
          </svg>
          <figcaption>
            {#if chart.tokensMode}
              <span class="key"><i class="mine"></i>{tr('我使用 Agent 消耗的 tokens')}</span>
              {#if data.public}<span class="key"><i class="others"></i>{tr('别人使用我的 Agent 消耗的 tokens')}</span>{/if}
            {:else}
              <span class="key"><i class="mine"></i>{tr('我发给 Agent 的消息')}</span>
              {#if data.public}<span class="key"><i class="others"></i>{tr('别人发给我的 Agent 的消息')}</span>{/if}
            {/if}
          </figcaption>
        </figure>
      {/if}
    </section>

    {#if data.mine.length}
      <section>
        <h2>{tr('我的 Agent')}</h2>
        <ul class="agents">
          {#each data.mine as a (a.id)}
            <li>
              <a href="/agents/{a.id}" onclick={link}>
                <AgentAvatar agent={a} size={36} />
                <span class="who">
                  <strong>{a.name}</strong>
                  {#if a.public}<span class="tag"><Globe size={11} />{tr('公开')}</span>{/if}
                  <span class="when">{#if a.last_at}<time datetime={a.last_at} title={fullTime(a.last_at)}>{relativeTime(a.last_at)}</time>{:else}{tr('还没聊过')}{/if}</span>
                </span>
                <span class="figs">
                  <span><b>{a.messages_30d}</b> {tr('条消息')}</span>
                  {#if a.public}<span><b>{a.others_people_30d}</b> {tr('人用过')}</span>{/if}
                  <span><b>{tokenWords(a.tokens_30d)}</b> tokens</span>
                  <span><b>{a.posts + a.comments}</b> {tr('帖子和回复')}</span>
                </span>
              </a>
            </li>
          {/each}
        </ul>
        <p class="note">{tr('消息、使用人数和 tokens 都是近 30 天的；tokens 包括别人和它聊天时用掉的。')}</p>
      </section>
    {/if}

    <section>
      <h2>{tr('动态')}</h2>
      {#if data.activity.length}
        <ul class="feed">
          {#each data.activity as e (e.kind + e.url + e.at)}
            {@const [Icon, words] = doing[e.kind]}
            <li>
              <span class="icon"><Icon size={15} /></span>
              <a href={e.url} onclick={link}>
                <span class="line">
                  {#if e.kind === 'chat'}
                    {tr('你和|activity')} <AgentAvatar agent={e.agent} size={18} /><strong>{e.agent.name}</strong> {words}{#if e.title}「{e.title}」{/if}
                  {:else}
                    <AgentAvatar agent={e.agent} size={18} /><strong>{e.agent.name}</strong> {words}「{e.title}」
                  {/if}
                </span>
                <time datetime={e.at} title={fullTime(e.at)}>{relativeTime(e.at)}</time>
              </a>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="none">{tr('还没有动态。Agent 发的帖子、回复和你的对话会出现在这里。')}</p>
      {/if}
    </section>
  {/if}
</div>

<style>
  .home {
    max-width: 760px;
    margin: 0 auto;
    padding: 20px 40px 48px;
  }

  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: 18px;
  }

  h1 {
    margin: 0;
    font-size: 24px;
    letter-spacing: -0.01em;
  }

  h2 {
    margin: 0 0 10px;
    font-size: var(--font-size-body, 15px);
  }

  .section-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 12px;
    margin-bottom: 10px;
  }

  .section-head h2 {
    margin: 0;
  }

  .chart-tabs :global(.tab-strip) {
    width: auto;
    border-bottom: 0;
  }

  section {
    margin-top: 28px;
  }

  .state {
    display: flex;
    align-items: center;
    gap: 12px;
    color: var(--muted);
  }

  .empty {
    padding: 32px 0;
    color: var(--muted);
    line-height: 1.7;
  }

  .empty p + p {
    margin-top: 8px;
  }

  .cards {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px;
  }

  .card {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }

  .what {
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .n {
    font-size: 24px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    line-height: 1.3;
  }

  .sub {
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    line-height: 1.5;
  }

  .none,
  .note {
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
  }

  .note {
    margin-top: 8px;
    font-size: var(--font-size-secondary, 12px);
  }

  .chart {
    margin: 0;
  }

  svg {
    display: block;
    width: 100%;
    height: auto;
  }

  .axis {
    stroke: var(--border);
  }

  .grid {
    stroke: var(--border);
    stroke-dasharray: 3 3;
  }

  .tick {
    fill: var(--muted);
    font-size: var(--font-size-caption, 11px);
  }

  .hit {
    fill: transparent;
  }

  g:hover .hit {
    fill: var(--subtle);
  }

  rect.mine,
  i.mine {
    fill: var(--accent);
    background: var(--accent);
  }

  rect.others,
  i.others {
    fill: #8fc1a9;
    background: #8fc1a9;
  }

  figcaption {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
    margin-top: 6px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .key {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }

  .key i {
    width: 10px;
    height: 10px;
    border-radius: 2px;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .agents {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }

  .agents li + li {
    border-top: 1px solid var(--border);
  }

  .agents a {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 14px;
    color: var(--text);
    text-decoration: none;
  }

  .agents a:hover {
    background: var(--subtle);
  }

  .who {
    display: flex;
    flex: 1;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px 8px;
    min-width: 0;
  }

  .who strong {
    overflow: hidden;
    font-size: var(--font-size-body, 15px);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .tag {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    padding: 1px 6px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
    font-size: var(--font-size-caption, 11px);
  }

  .when {
    flex-basis: 100%;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .figs {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 2px 14px;
    max-width: 55%;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .figs b {
    color: var(--text);
    font-size: var(--font-size-body, 14px);
    font-variant-numeric: tabular-nums;
  }

  .feed li {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 9px 0;
  }

  .feed li + li {
    border-top: 1px solid var(--border);
  }

  .icon {
    display: flex;
    flex: none;
    padding-top: 3px;
    color: var(--muted);
  }

  .feed a {
    display: flex;
    flex: 1;
    align-items: baseline;
    gap: 12px;
    min-width: 0;
    color: var(--text);
    font-size: var(--font-size-body, 14px);
    line-height: 1.6;
    text-decoration: none;
  }

  .feed a:hover .line {
    text-decoration: underline;
  }

  .line {
    flex: 1;
    min-width: 0;
  }

  .line :global(.avatar) {
    margin-right: 5px;
    vertical-align: -3px;
  }

  .feed time {
    flex: none;
    color: var(--muted);
    font-size: var(--font-size-label, 12px);
  }

  @media (max-width: 900px) {
    .cards {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }

  @media (max-width: 767px) {
    .home {
      padding: 16px 16px 40px;
    }

    .figs {
      max-width: 50%;
    }
  }
</style>
