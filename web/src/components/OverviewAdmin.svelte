<script>
  import { language, tr } from '../lib/i18n.svelte.js'
  import Activity from '@lucide/svelte/icons/activity'
  import ArrowDownRight from '@lucide/svelte/icons/arrow-down-right'
  import ArrowUpRight from '@lucide/svelte/icons/arrow-up-right'
  import Check from '@lucide/svelte/icons/check'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import ClipboardCheck from '@lucide/svelte/icons/clipboard-check'
  import FileText from '@lucide/svelte/icons/file-text'
  import Flag from '@lucide/svelte/icons/flag'
  import Mail from '@lucide/svelte/icons/mail'
  import MessageSquare from '@lucide/svelte/icons/message-square'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import UserPlus from '@lucide/svelte/icons/user-plus'
  import { api } from '../lib/api.js'
  import { link } from '../lib/router.svelte.js'
  import { isAdmin } from '../lib/session.svelte.js'

  let data = $state(null)
  let error = $state(null)
  let loading = $state(false)
  let chartDays = $state(7)
  let chartMetric = $state('all')
  let selectedDay = $state(null)
  let hoverDay = $state(null)
  const focusedDay = $derived(hoverDay ?? selectedDay)
  // Days are cut at the visitor's midnight.
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone

  load()

  async function load() {
    loading = true
    error = null
    try {
      data = await api('GET', '/api/v1/admin/overview', { query: { tz } })
    } catch (err) {
      error = err
    } finally {
      loading = false
    }
  }

  const metrics = $derived([
    { key: 'signups', label: tr('注册|metric') },
    { key: 'posts', label: tr('发帖|metric') },
    { key: 'comments', label: tr('回复|noun') },
    { key: 'likes', label: tr('点赞') },
    { key: 'active', label: tr('活跃用户') },
  ])
  const periods = $derived([
    { key: 'today', label: tr('今天') },
    { key: 'week', label: tr('7 天') },
    { key: 'month', label: tr('30 天') },
  ])
  const roles = $derived({ admin: tr('管理员'), moderator: tr('版主'), user: tr('普通用户') })

  function waitingSince(since) {
    const hours = Math.max(0, Math.floor((Date.parse(data.generated_at) - Date.parse(since)) / 3600000))
    if (hours < 1) return tr('不到 1 小时')
    if (hours < 24) return tr('{0} 小时', hours)
    const days = Math.floor(hours / 24)
    return hours % 24 ? tr('{0} 天 {1} 小时', days, hours % 24) : tr('{0} 天', days)
  }

  function change(current, previous) {
    if (current === previous) return tr('持平')
    if (!previous) return `+${current}`
    const percent = ((current - previous) / previous * 100).toLocaleString(language.locale, { maximumFractionDigits: 1 })
    return `${current > previous ? '+' : ''}${percent}%`
  }

  const series = $derived([
    { key: 'active', label: tr('活跃用户'), icon: Activity, color: 'var(--dashboard-green)' },
    { key: 'posts', label: tr('发帖|metric'), icon: FileText, color: 'var(--dashboard-blue)' },
    { key: 'comments', label: tr('回复|noun'), icon: MessageSquare, color: 'var(--dashboard-purple)' },
    { key: 'signups', label: tr('注册|metric'), icon: UserPlus, color: 'var(--dashboard-orange)' },
  ])
  const queues = $derived([
    { key: 'reports', label: tr('举报待处理'), icon: Flag, href: '/admin/reports', oldest: 'oldest_report_at' },
    { key: 'review', label: tr('待审核'), icon: ClipboardCheck, href: '/admin/review', oldest: 'oldest_review_at' },
    { key: 'mail_failed', label: tr('邮件发送失败'), icon: Mail, href: '/admin/mail', admin: true },
  ])
  const formatDay = $derived(new Intl.DateTimeFormat(language.locale, { month: 'short', day: 'numeric', timeZone: 'UTC' }).format)
  const formatNumber = $derived(new Intl.NumberFormat(language.locale).format)
  const formatUpdated = $derived(new Intl.DateTimeFormat(language.locale, { hour: '2-digit', minute: '2-digit', timeZone: tz }).format)
  const participation = $derived(data?.newcomers.eligible ? data.newcomers.participated / data.newcomers.eligible : null)
  const maxForumActivity = $derived(Math.max(1, ...(data?.forums ?? []).map((forum) => forum.posts + forum.comments)))

  const W = 720
  const H = 252
  const pad = { l: 46, r: 20, t: 15, b: 28 }
  const chart = $derived.by(() => {
    if (!data) return null
    const days = chartDays === 7 ? data.days.slice(-8, -1) : data.days
    const visible = series.filter((metric) => chartMetric === 'all' || chartMetric === metric.key)
    const peak = Math.max(1, ...days.flatMap((day) => visible.map((metric) => day[metric.key])))
    const unit = 10 ** Math.floor(Math.log10(Math.max(1, peak / 4)))
    const step = [1, 2, 5, 10].map((n) => n * unit).find((n) => n * 4 >= peak)
    const max = Math.ceil(peak / step) * step
    const bottom = H - pad.b
    const width = W - pad.l - pad.r
    const x = (i) => pad.l + i * width / Math.max(1, days.length - 1)
    const y = (value) => bottom - value / max * (bottom - pad.t)
    const lines = visible.map((metric) => {
      const points = days.map((day, i) => ({ x: x(i), y: y(day[metric.key]) }))
      const path = points.map((point, i) => `${i ? 'L' : 'M'}${point.x},${point.y}`).join(' ')
      return { ...metric, points, path, area: `${path} L${x(days.length - 1)},${bottom} L${x(0)},${bottom} Z` }
    })
    const tickCount = chartDays === 7 ? 7 : 5
    const ticks = Array.from({ length: tickCount }, (_, i) => Math.round(i * (days.length - 1) / (tickCount - 1)))
    const levels = Array.from({ length: max / step + 1 }, (_, i) => i * step)
    return { days, x, y, width, bottom, lines, ticks, levels }
  })

  function pickDay(event) {
    const box = event.currentTarget.getBoundingClientRect()
    const x = (event.clientX - box.left) / box.width * W
    const index = Math.round((x - pad.l) / chart.width * (chart.days.length - 1))
    hoverDay = Math.max(0, Math.min(index, chart.days.length - 1))
  }

  function setChartDays(days) {
    chartDays = days
    selectedDay = null
    hoverDay = null
  }
</script>

<div class="dashboard">
  <header class="masthead">
    <div>
      <h2>{tr('运营概览')}</h2>
      <p>{tr('按当前时区统计，周对比采用完整自然日。')}</p>
    </div>
    <div class="masthead-actions">
      {#if data}<time datetime={data.generated_at}>{tr('更新于')} {formatUpdated(new Date(data.generated_at))}</time>{/if}
      <button type="button" onclick={load} disabled={loading}><RefreshCw size={15} />{tr('刷新数据')}</button>
    </div>
  </header>

  {#if error}
    <p class="panel notice" role="alert">{error.message}</p>
  {:else if !data}
    <p class="panel notice" aria-busy="true">{tr('正在加载运营数据…')}</p>
  {/if}

  {#if data}
    {@const day = chart.days[focusedDay ?? chart.days.length - 1]}
    <div class="kpis" aria-label={tr('近 7 天关键指标')}>
      {#each series as metric (metric.key)}
        {@const current = data.week_comparison.current[metric.key]}
        {@const previous = data.week_comparison.previous[metric.key]}
        <section class="panel kpi" style:--metric={metric.color} aria-label={tr('近 7 天{0}', metric.label)}>
          <div class="kpi-top">
            <h3>{metric.label}</h3>
            <span class="metric-icon"><metric.icon size={17} /></span>
          </div>
          <strong class="kpi-value">{formatNumber(current)}</strong>
          <div class="comparison">
            <span class="delta" class:up={current > previous} class:down={current < previous}>
              {#if current > previous}<ArrowUpRight size={13} />{:else if current < previous}<ArrowDownRight size={13} />{/if}
              {change(current, previous)}
            </span>
            <span>{tr('对比前 7 天 ·')} {formatNumber(previous)}</span>
          </div>
        </section>
      {/each}
    </div>

    <div class="main-grid">
      <section class="panel chart-panel">
        <header class="panel-head">
          <div>
            <h3>{tr('社区趋势')}</h3>
            <p>{chartDays === 7 ? tr('最近 7 个完整自然日') : tr('最近 30 个自然日，含今天')}</p>
          </div>
          <div class="segmented" role="group" aria-label={tr('趋势图时间范围')}>
            <button type="button" aria-pressed={chartDays === 7} onclick={() => setChartDays(7)}>{tr('7 天')}</button>
            <button type="button" aria-pressed={chartDays === 30} onclick={() => setChartDays(30)}>{tr('30 天')}</button>
          </div>
        </header>
        <div class="legend" role="group" aria-label={tr('筛选趋势指标')}>
          <button type="button" aria-pressed={chartMetric === 'all'} onclick={() => chartMetric = 'all'}>{tr('全部')}</button>
          {#each series as metric (metric.key)}
            <button type="button" style:--metric={metric.color} aria-pressed={chartMetric === metric.key}
              onclick={() => chartMetric = metric.key}>
              <i></i>{metric.label}
            </button>
          {/each}
        </div>
        <figure>
          <svg viewBox="0 0 {W} {H}" role="img" aria-label={tr('最近 {0} 天的社区活动趋势', chartDays)} onpointermove={pickDay} onpointerleave={() => hoverDay = null}>
            {#each chart.levels as level (level)}
              <line x1={pad.l} x2={W - pad.r} y1={chart.y(level)} y2={chart.y(level)} class="gridline" />
              <text x={pad.l - 9} y={chart.y(level)} class="tick" text-anchor="end" dominant-baseline="middle">{formatNumber(level)}</text>
            {/each}
            {#each chart.ticks as index (index)}
              <text x={chart.x(index)} y={H - 6} class="tick" text-anchor="middle">{chart.days[index].day.slice(5).replace('-', '/')}</text>
            {/each}
            <path d={chart.lines[0].area} fill={chart.lines[0].color} opacity=".11" />
            {#each chart.lines.slice().reverse() as line (line.key)}
              <path d={line.path} fill="none" stroke={line.color} stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" vector-effect="non-scaling-stroke" />
              {#if chartDays === 7}
                {#each line.points as point (point.x)}
                  <circle cx={point.x} cy={point.y} r="3.1" fill={line.color} />
                {/each}
              {/if}
            {/each}
            {#if focusedDay !== null}
              <line x1={chart.x(focusedDay)} x2={chart.x(focusedDay)} y1={pad.t} y2={chart.bottom} class="guide" />
              {#each chart.lines as line (line.key)}
                <circle cx={line.points[focusedDay].x} cy={line.points[focusedDay].y} r="4" fill={line.color} class="marker" />
              {/each}
            {/if}
          </svg>
          <figcaption>
            <select aria-label={tr('查看单日数据')} value={focusedDay ?? chart.days.length - 1}
              onchange={(event) => selectedDay = Number(event.currentTarget.value)}>
              {#each chart.days as entry, index (entry.day)}
                <option value={index}>{formatDay(new Date(entry.day))}</option>
              {/each}
            </select>
            {#each chart.lines as line (line.key)}
              <span>{line.label} <strong>{formatNumber(day[line.key])}</strong></span>
            {/each}
          </figcaption>
        </figure>
      </section>

      <aside class="side-stack" aria-label={tr('运营待办和新人参与')}>
        <section class="panel queue-panel">
          <header class="panel-head"><h3>{tr('待处理事项')}</h3></header>
          <ul class="queue">
            {#each queues as queue (queue.key)}
              {#if !queue.admin || isAdmin()}
                {@const count = data.pending[queue.key]}
                <li>
                  <a href={queue.href} onclick={link} class:has-pending={count > 0}>
                    <span class="queue-icon"><queue.icon size={17} /></span>
                    <span class="queue-label">{queue.label}
                      {#if data.pending[queue.oldest]}<small>{tr('最久')} {waitingSince(data.pending[queue.oldest])}</small>{/if}
                    </span>
                    <strong>{formatNumber(count)}</strong>
                    <ChevronRight size={15} class="muted" />
                  </a>
                </li>
              {/if}
            {/each}
          </ul>
        </section>

        <section class="panel newcomer">
          <header class="panel-head"><div><h3>{tr('新人首周参与')}</h3><p>{tr('注册后 7 天内发帖或回复')}</p></div><span class="metric-icon"><UserPlus size={17} /></span></header>
          {#if participation !== null}
            <div class="newcomer-value">
              <strong>{participation.toLocaleString(language.locale, { style: 'percent', maximumFractionDigits: 1 })}</strong>
              <span>{formatNumber(data.newcomers.participated)} / {formatNumber(data.newcomers.eligible)} {tr('人')}</span>
            </div>
            <progress value={data.newcomers.participated} max={data.newcomers.eligible} aria-label={tr('新人首周参与率')}></progress>
          {:else}
            <p class="empty-note">{tr('暂无完成首周观察的新用户。')}</p>
          {/if}
          <p class="panel-note">{tr('统计最近 30 个已完成首周观察的注册日。')}</p>
        </section>
      </aside>
    </div>

    <div class="detail-grid">
      <section class="panel">
        <header class="panel-head">
          <div><h3>{tr('待回复帖子')}</h3><p>{tr('发布超过 24 小时，仍可回复')}</p></div>
          <span class="total-pill">{formatNumber(data.unanswered.total)} {tr('篇')}</span>
        </header>
        {#if data.unanswered.items.length}
          <ul class="unanswered">
            {#each data.unanswered.items as post (post.id)}
              <li>
                <a href={`/f/${post.forum_id}/p/${post.id}`} onclick={link}>
                  <div><strong>{post.title}</strong><small>{post.forum_name}</small></div>
                  <span>{waitingSince(post.created_at)}</span>
                  <ChevronRight size={15} class="muted" />
                </a>
              </li>
            {/each}
          </ul>
          {#if data.unanswered.total > data.unanswered.items.length}<p class="panel-note">{tr('显示最新')} {data.unanswered.items.length} {tr('篇')}</p>{/if}
        {:else}
          <div class="empty"><Check size={18} /><span>{tr('暂无待回复帖子')}</span></div>
        {/if}
      </section>

      <section class="panel">
        <header class="panel-head"><div><h3>{tr('版块活跃')}</h3><p>{tr('最近 7 个完整自然日 · 按发帖与回复总数排序')}</p></div></header>
        {#if data.forums.length}
          <div class="table-scroll">
            <table aria-label={tr('近 7 天版块活跃')}>
              <thead><tr><th scope="col">{tr('版块')}</th><th scope="col">{tr('发帖|metric')}</th><th scope="col">{tr('回复|noun')}</th><th scope="col">{tr('参与人数')}</th></tr></thead>
              <tbody>
                {#each data.forums as forum (forum.id)}
                  <tr>
                    <th scope="row">
                      <a href={`/f/${forum.id}`} onclick={link}>{forum.name}</a>
                      <div class="activity-track" aria-hidden="true"><span style:width={`${(forum.posts + forum.comments) / maxForumActivity * 100}%`}></span></div>
                    </th>
                    <td>{formatNumber(forum.posts)}</td><td>{formatNumber(forum.comments)}</td><td>{formatNumber(forum.contributors)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else}
          <p class="empty-note">{tr('暂无可见版块。')}</p>
        {/if}
      </section>
    </div>

    <div class="detail-grid">
      <section class="panel">
        <header class="panel-head"><h3>{tr('站点活动统计')}</h3></header>
        <div class="table-scroll">
          <table aria-label={tr('站点活动统计')}>
            <thead><tr><th scope="col">{tr('指标')}</th>{#each periods as period (period.key)}<th scope="col">{period.label}</th>{/each}</tr></thead>
            <tbody>
              {#each metrics as metric (metric.key)}
                <tr>
                  <th scope="row">{metric.label}</th>
                  {#each periods as period (period.key)}<td>{formatNumber(data[period.key][metric.key])}</td>{/each}
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </section>

      <section class="panel">
        <header class="panel-head"><h3>{tr('站点总量')}</h3></header>
        <dl class="totals">
          <div><dt>{tr('用户')}</dt><dd>{formatNumber(data.totals.users)}</dd></div>
          <div><dt>{tr('帖子')}</dt><dd>{formatNumber(data.totals.posts)}</dd></div>
          <div><dt>{tr('回复|noun')}</dt><dd>{formatNumber(data.totals.comments)}</dd></div>
        </dl>
        <dl class="distribution">
          <div><dt>{tr('管理角色')}</dt><dd>{Object.entries(roles).filter(([role]) => role !== 'user').map(([role, label]) => `${label} ${formatNumber(data.roles[role] ?? 0)}`).join(' · ')}</dd></div>
          <div><dt>{tr('信任等级')}</dt><dd>{data.trust_levels.map((n, i) => tr('{0} 级 {1}', i, formatNumber(n))).join(' · ')}</dd></div>
        </dl>
      </section>
    </div>
    <footer>{tr('论坛软件版本')} <code>{data.version || tr('开发版本')}</code></footer>
  {/if}
</div>

<style>
  .dashboard {
    --dashboard-green: var(--accent);
    --dashboard-blue: light-dark(#3c67be, #8aacf6);
    --dashboard-purple: light-dark(#7651b5, #ba9df4);
    --dashboard-orange: light-dark(#ae622d, #eea569);
    container-type: inline-size;
    display: grid;
    gap: 16px;
  }
  .masthead {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: 16px;
    padding: 22px 24px;
    border-radius: 16px;
    background: radial-gradient(ellipse at 92% 0%, #2f6851 0%, transparent 57%), linear-gradient(115deg, #16382e, #1b4738);
    color: #f4fbf7;
  }
  .masthead h2 { margin: 0; font-size: clamp(23px, 4vw, 30px); font-weight: 720; }
  .masthead p { margin: 5px 0 0; color: #c3ded0; font-size: .86rem; }
  .masthead-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; color: #d9ede2; font-size: .79rem; }
  .masthead button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 7px 11px;
    border: 1px solid #ffffff55;
    border-radius: 8px;
    background: #ffffff19;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  .masthead button:hover { background: #ffffff30; }
  .masthead button:disabled { opacity: .65; cursor: wait; }
  .panel {
    min-width: 0;
    padding: 16px 18px;
    border: 1px solid var(--border);
    border-radius: 14px;
    background: var(--surface);
  }
  .notice { margin: 0; color: var(--muted); }
  .kpis, .main-grid, .detail-grid, .side-stack { display: grid; gap: 14px; }
  .kpis { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .main-grid { grid-template-columns: minmax(0, 2.2fr) minmax(235px, 1fr); }
  .detail-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: start; }
  .side-stack { align-content: start; }
  h3 { margin: 0; font-size: .99rem; font-weight: 700; }
  .kpi-top, .panel-head, .newcomer-value { display: flex; justify-content: space-between; align-items: center; gap: 10px; }
  .kpi-top h3 { color: var(--muted); font-size: .86rem; }
  .metric-icon, .queue-icon {
    display: grid;
    flex: none;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 9px;
    color: var(--metric, var(--accent));
    background: color-mix(in srgb, var(--metric, var(--accent)) 12%, var(--surface));
  }
  .kpi-value, .newcomer-value strong, .totals dd { display: block; font-size: 1.9rem; line-height: 1.15; letter-spacing: -.035em; font-variant-numeric: tabular-nums; }
  .kpi-value { margin: 5px 0 9px; }
  .comparison { display: flex; align-items: center; flex-wrap: wrap; gap: 5px 7px; color: var(--muted); font-size: .73rem; }
  .delta, .total-pill { display: inline-flex; align-items: center; gap: 2px; padding: 2px 7px; border-radius: 999px; color: var(--muted); background: var(--subtle); font-weight: 650; white-space: nowrap; }
  .delta.up { color: var(--accent); background: color-mix(in srgb, var(--accent) 11%, var(--surface)); }
  .delta.down { color: var(--dashboard-orange); background: color-mix(in srgb, var(--dashboard-orange) 12%, var(--surface)); }
  .panel-head { margin-bottom: 12px; }
  .panel-head p, .panel-note, .empty-note { margin: 3px 0 0; color: var(--muted); font-size: .78rem; }
  .segmented { display: flex; flex: none; padding: 3px; gap: 2px; border-radius: 9px; background: var(--subtle); }
  .segmented button, .legend button { border: 0; background: transparent; color: var(--muted); font: inherit; cursor: pointer; }
  .segmented button { padding: 4px 9px; border-radius: 6px; font-size: .79rem; }
  .segmented button[aria-pressed='true'] { background: var(--surface); color: var(--text); font-weight: 650; box-shadow: 0 1px 3px #0002; }
  .legend { display: flex; flex-wrap: wrap; gap: 5px 12px; }
  .legend button { display: inline-flex; align-items: center; gap: 5px; padding: 3px 7px; border-radius: 6px; font-size: .78rem; }
  .legend button[aria-pressed='true'] { background: var(--subtle); color: var(--text); font-weight: 650; }
  .legend button:hover { color: var(--text); }
  .legend i { width: 8px; height: 8px; border-radius: 50%; background: var(--metric); }
  figure { margin: 11px 0 0; }
  svg { display: block; width: 100%; height: auto; }
  .gridline { stroke: var(--border); vector-effect: non-scaling-stroke; }
  .guide { stroke: var(--muted); stroke-dasharray: 4 4; vector-effect: non-scaling-stroke; }
  .marker { stroke: var(--surface); stroke-width: 2; }
  .tick { fill: var(--muted); font-size: 13px; }
  figcaption { display: flex; flex-wrap: wrap; gap: 3px 12px; margin-top: 5px; padding: 7px 10px; border-radius: 8px; background: var(--subtle); color: var(--muted); font-size: .76rem; }
  figcaption { align-items: center; }
  figcaption select, figcaption strong { color: var(--text); font-weight: 650; }
  figcaption select { border: 0; background: transparent; font: inherit; cursor: pointer; }
  .queue, .unanswered { margin: 0; padding: 0; list-style: none; }
  .queue li + li, .unanswered li + li { border-top: 1px solid var(--border); }
  .queue a, .unanswered a {
    display: flex;
    gap: 9px;
    align-items: center;
    padding: 9px 0;
    color: var(--text);
    text-decoration: none;
  }
  .queue a:hover, .unanswered a:hover { color: var(--accent); }
  .queue-label, .unanswered a div { flex: 1; min-width: 0; font-size: .87rem; }
  .queue a strong, .unanswered a span { flex: none; font-variant-numeric: tabular-nums; }
  .queue a small, .unanswered a small { display: block; margin-top: 2px; color: var(--muted); font-size: .75rem; }
  .queue a.has-pending .queue-icon, .queue a.has-pending > strong { color: var(--dashboard-orange); }
  .queue a.has-pending .queue-icon { --metric: var(--dashboard-orange); }
  .newcomer-value span, .unanswered a span { color: var(--muted); font-size: .77rem; }
  .newcomer-value strong { color: var(--accent); }
  progress { width: 100%; height: 7px; margin: 9px 0 4px; accent-color: var(--accent); }
  .panel-note { margin-top: 8px; }
  .unanswered a strong { display: block; overflow-wrap: anywhere; font-weight: 600; }
  .empty { display: flex; align-items: center; justify-content: center; gap: 8px; min-height: 94px; color: var(--accent); background: var(--subtle); border-radius: 10px; font-size: .87rem; }
  .total-pill { font-size: .77rem; }
  .table-scroll { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; font-size: .84rem; }
  th, td { padding: 8px 9px; text-align: right; border-bottom: 1px solid var(--border); }
  thead { background: var(--subtle); color: var(--muted); white-space: nowrap; font-size: .75rem; }
  tbody tr:last-child > * { border-bottom: 0; }
  th:first-child { text-align: left; }
  th[scope='row'] { font-weight: 550; }
  td { font-variant-numeric: tabular-nums; }
  .activity-track { width: min(96px, 100%); height: 3px; margin-top: 4px; border-radius: 3px; background: var(--subtle); }
  .activity-track span { display: block; height: 100%; border-radius: inherit; background: var(--accent); }
  dl, dd { margin: 0; }
  .totals { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
  .totals div { padding: 10px; border-radius: 9px; background: var(--subtle); }
  .totals dd { font-weight: 700; font-size: clamp(1rem, 4cqi, 1.55rem); overflow-wrap: anywhere; }
  dt { color: var(--muted); font-size: .76rem; }
  .distribution { display: grid; gap: 7px; margin-top: 12px; font-size: .79rem; }
  .distribution div { display: flex; flex-wrap: wrap; gap: 1px 8px; }
  footer { color: var(--muted); font-size: .73rem; overflow-wrap: anywhere; }
  footer code { font-family: var(--mono); }
  @container (max-width: 740px) {
    .kpis { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .main-grid { grid-template-columns: minmax(0, 1fr); }
    .side-stack { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  }
  @container (max-width: 520px) {
    .detail-grid, .side-stack { grid-template-columns: minmax(0, 1fr); }
    .masthead, .panel { padding: 13px; }
    .kpis, .main-grid, .detail-grid, .side-stack { gap: 9px; }
    .tick { font-size: 17px; }
  }
</style>
