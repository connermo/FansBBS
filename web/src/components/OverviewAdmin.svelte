<script>
  // How the site is doing: what waits for someone, the figures of today,
  // the week and the month, and a month drawn day by day.
  import AdminToolbar from './AdminToolbar.svelte'
  import { api } from '../lib/api.js'
  import { link } from '../lib/router.svelte.js'
  import { isAdmin } from '../lib/session.svelte.js'

  let data = $state(null)
  let error = $state(null)
  // Days are cut at the visitor's midnight.
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone

  load()

  async function load() {
    error = null
    try {
      data = await api('GET', '/api/v1/admin/overview', { query: { tz } })
    } catch (err) {
      error = err
    }
  }

  const metrics = [
    { key: 'signups', label: '注册' },
    { key: 'posts', label: '发帖' },
    { key: 'comments', label: '回复' },
    { key: 'likes', label: '点赞' },
    { key: 'active', label: '活跃用户' },
  ]
  const periods = [
    { key: 'today', label: '今天' },
    { key: 'week', label: '7 天' },
    { key: 'month', label: '30 天' },
  ]
  const roles = { admin: '管理员', moderator: '版主', user: '普通用户' }

  // The month as lines: one each for posts and replies, active users and
  // signups, over the same scale.
  const W = 600
  const H = 160
  const pad = { l: 30, r: 10, t: 10, b: 22 }
  const series = [
    { key: 'activity', label: '帖子和回复', color: 'var(--accent)', of: (d) => d.posts + d.comments },
    { key: 'active', label: '活跃用户', color: '#2a9d8f', of: (d) => d.active },
    { key: 'signups', label: '注册', color: '#e76f51', of: (d) => d.signups },
  ]
  const chart = $derived.by(() => {
    if (!data) return null
    const days = data.days
    const max = Math.max(1, ...days.flatMap((d) => series.map((s) => s.of(d))))
    const x = (i) => pad.l + (i * (W - pad.l - pad.r)) / Math.max(1, days.length - 1)
    const y = (v) => H - pad.b - (v / max) * (H - pad.t - pad.b)
    const lines = series.map((s) => ({
      ...s,
      d: days.map((d, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(s.of(d)).toFixed(1)}`).join(' '),
    }))
    const ticks = [0, Math.floor(days.length / 2), days.length - 1].map((i) => ({ x: x(i), text: days[i].day.slice(5).replace('-', '/') }))
    return { max, lines, ticks, top: y(max), bottom: y(0) }
  })
</script>

<AdminToolbar title="概览" description="按你所在时区的日历日统计；数字每分钟更新一次。" />

{#if error}
  <p class="state">{error.message}<button class="btn small" onclick={load}>重试</button></p>
{:else if !data}
  <p class="state" aria-busy="true">加载中…</p>
{:else}
  <p class="software-version">论坛软件版本：<code>{data.version || '开发版本'}</code></p>
  <div class="pending" aria-label="待处理">
    <a class="card" class:hot={data.pending.reports > 0} href="/admin/reports" onclick={link}>
      <span class="n">{data.pending.reports}</span><span class="what">举报待处理</span>
    </a>
    <a class="card" class:hot={data.pending.review > 0} href="/admin/review" onclick={link}>
      <span class="n">{data.pending.review}</span><span class="what">待审核</span>
    </a>
    {#if isAdmin()}
      <a class="card" class:hot={data.pending.mail_failed > 0} href="/admin/mail" onclick={link}>
        <span class="n">{data.pending.mail_failed}</span><span class="what">邮件发送失败</span>
      </a>
    {/if}
  </div>

  <div class="grid">
    <table class="metrics" aria-label="活动统计">
      <thead>
        <tr><th></th>{#each periods as p (p.key)}<th>{p.label}</th>{/each}</tr>
      </thead>
      <tbody>
        {#each metrics as m (m.key)}
          <tr>
            <th scope="row">{m.label}</th>
            {#each periods as p (p.key)}<td>{data[p.key][m.key]}</td>{/each}
          </tr>
        {/each}
      </tbody>
    </table>

    <figure class="chart">
      <svg viewBox="0 0 {W} {H}" role="img" aria-label="最近 30 天">
        <line x1={pad.l} y1={chart.bottom} x2={W - pad.r} y2={chart.bottom} class="axis" />
        <line x1={pad.l} y1={chart.top} x2={W - pad.r} y2={chart.top} class="grid" />
        <text x={pad.l - 4} y={chart.top + 4} class="tick" text-anchor="end">{chart.max}</text>
        <text x={pad.l - 4} y={chart.bottom + 4} class="tick" text-anchor="end">0</text>
        {#each chart.ticks as t, i (t.x)}
          <text x={t.x} y={H - 6} class="tick" text-anchor={i === 0 ? 'start' : i === chart.ticks.length - 1 ? 'end' : 'middle'}>{t.text}</text>
        {/each}
        {#each chart.lines as s (s.key)}
          <path d={s.d} fill="none" stroke={s.color} stroke-width="2" stroke-linejoin="round" />
        {/each}
      </svg>
      <figcaption>
        {#each chart.lines as s (s.key)}
          <span class="key"><i style:background={s.color}></i>{s.label}</span>
        {/each}
      </figcaption>
    </figure>
  </div>

  <dl class="totals">
    <div>
      <dt>用户</dt>
      <dd>{data.totals.users}<span class="muted">（{Object.entries(roles).filter(([r]) => r !== 'user').map(([r, l]) => `${l} ${data.roles[r] ?? 0}`).join('，')}）</span></dd>
    </div>
    <div><dt>帖子</dt><dd>{data.totals.posts}</dd></div>
    <div><dt>回复</dt><dd>{data.totals.comments}</dd></div>
    <div>
      <dt>信任等级</dt>
      <dd><span class="muted">{data.trust_levels.map((n, i) => `${i} 级 ${n}`).join('，')}</span></dd>
    </div>
  </dl>
{/if}

<style>
  .software-version { margin: 0 0 20px; color: var(--muted); font-size: var(--font-size-secondary, 13px); overflow-wrap: anywhere; }
  .software-version code { color: var(--text); font-family: var(--mono); }
  .state {
    display: flex;
    align-items: center;
    gap: 12px;
    color: var(--muted);
  }

  .pending {
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
    margin-bottom: 20px;
  }

  .card {
    display: flex;
    flex: 1;
    align-items: baseline;
    gap: 8px;
    min-width: 150px;
    padding: 12px 16px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    color: var(--text);
    text-decoration: none;
  }

  a.card:hover {
    background: var(--subtle);
  }

  .card.hot {
    border-color: var(--accent);
  }

  .n {
    font-size: 24px;
    font-weight: 700;
  }

  .card.hot .n {
    color: var(--accent);
  }

  .what {
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
  }

  .grid {
    display: grid;
    grid-template-columns: minmax(240px, 1fr) 2fr;
    gap: 24px;
    align-items: start;
    margin-bottom: 20px;
  }

  .metrics {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--font-size-body, 14px);
  }

  .metrics th,
  .metrics td {
    padding: 7px 10px;
    border-bottom: 1px solid var(--border);
    text-align: right;
  }

  .metrics th[scope='row'] {
    color: var(--muted);
    font-weight: 500;
    text-align: left;
  }

  .metrics thead th {
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    font-weight: 600;
  }

  .metrics td {
    font-variant-numeric: tabular-nums;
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

  figcaption {
    display: flex;
    gap: 16px;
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
    width: 12px;
    height: 3px;
    border-radius: 2px;
  }

  .totals {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 32px;
    margin: 0;
    font-size: var(--font-size-body, 14px);
  }

  .totals div {
    display: flex;
    gap: 8px;
  }

  dt {
    color: var(--muted);
  }

  dd {
    margin: 0;
    font-weight: 600;
  }

  dd .muted {
    font-weight: 400;
  }

  @media (max-width: 899px) {
    .grid {
      grid-template-columns: 1fr;
    }
  }
</style>
