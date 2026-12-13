<script>
  import { language, tr } from '../lib/i18n.svelte.js'
  // A year of days as weeks of squares, darker for more written that day:
  // a user's, a forum's or the site's.
  import { calendarWeeks, level } from '../lib/calendar.js'

  // days are the days of the year with something written, as the calendar
  // endpoints answer.
  let { days } = $props()

  const calendar = $derived(calendarWeeks(days))
  const months = $derived(new Intl.DateTimeFormat(language.locale, { month: 'short' }))
  const gutter = $derived(language.locale === 'en' ? 26 : 20)
  const cell = 11
  const gap = 3
  const weekdays = $derived([tr('一'), '', tr('三'), '', tr('五'), '', ''])

  // Start at the latest dates with native RTL overflow positioning. The SVG
  // remains LTR, so its dates and labels keep their normal orientation.
  // The day under the pointer, told above its square.
  let tip = $state(null)
  const weekdayNames = $derived([tr('日'), tr('一'), tr('二'), tr('三'), tr('四'), tr('五'), tr('六')])

  function point(event) {
    const square = event.target.closest?.('rect')
    if (!square) return (tip = null)
    const box = square.getBoundingClientRect()
    const frame = square.closest('section').getBoundingClientRect()
    const { date, count } = square.dataset
    const [y, m, d] = date.split('-').map(Number)
    tip = {
      // Kept clear of the edges, so it never pokes out of the page.
      x: Math.min(Math.max(box.left + box.width / 2 - frame.left, 64), frame.width - 64),
      y: box.top - frame.top,
      date: language.locale === 'en' ? new Date(y, m - 1, d).toLocaleDateString(language.locale, { weekday: 'short', month: 'short', day: 'numeric', year: 'numeric' }) : tr('{0}年{1}月{2}日 周{3}', y, m, d, weekdayNames[new Date(y, m - 1, d).getDay()]),
      text: Number(count) ? tr('{0} 篇帖子和回复', Number(count)) : tr('没有发言'),
    }
  }
</script>

<section aria-labelledby="calendar-heading">
  <h2 id="calendar-heading">{tr('过去一年')} <span class="muted">{tr('{0} 篇帖子和回复', calendar.total)}</span></h2>
  <!-- The counts are also in the image's label; the tip is for the pointer. -->
  <!-- svelte-ignore a11y_no_static_element_interactions, a11y_mouse_events_have_key_events -->
  <div class="calendar" onmouseover={point} onmouseleave={() => (tip = null)} onscroll={() => (tip = null)}>
    <svg viewBox="0 0 {gutter + calendar.weeks.length * (cell + gap)} {16 + 7 * (cell + gap)}" role="img" aria-label={tr('过去一年每天发帖和回复的数量')}>
      {#each calendar.months as m (m.week)}
        <text x={gutter + m.week * (cell + gap)} y="10" class="label">{months.format(new Date(2000, m.month - 1, 1))}</text>
      {/each}
      {#each weekdays as name, d (d)}
        {#if name}<text x="0" y={16 + d * (cell + gap) + cell - 2} class="label">{name}</text>{/if}
      {/each}
      {#each calendar.weeks as week, w (w)}
        {#each week as day, d (d)}
          {#if day}
            <rect x={gutter + w * (cell + gap)} y={16 + d * (cell + gap)} width={cell} height={cell} rx="2" class="l{level(day.count, calendar.max)}"
              data-date={day.date}
              data-count={day.count}
            />
          {/if}
        {/each}
      {/each}
    </svg>
  </div>
  {#if tip}
    <div class="tip" style:left="{tip.x}px" style:top="{tip.y}px" role="tooltip"><strong>{tip.text}</strong>{tip.date}</div>
  {/if}
</section>

<style>
  section {
    position: relative;
    margin-top: 24px;
  }

  h2 {
    margin-bottom: 8px;
    font-size: var(--font-size-secondary, 13px);
    font-weight: 700;
  }

  h2 .muted {
    margin-left: 6px;
    font-size: var(--font-size-secondary, 12px);
    font-weight: 400;
  }

  .calendar {
    direction: rtl;
    overflow-x: auto;
  }

  svg {
    direction: ltr;
    display: block;
    width: 100%;
    max-width: 760px;
    min-width: 480px;
  }

  .label {
    fill: var(--muted);
    font-size: 9px;
  }

  rect {
    fill: var(--calendar-empty);
  }

  rect.l1 {
    fill: var(--calendar-1);
  }

  rect.l2 {
    fill: var(--calendar-2);
  }

  rect.l3 {
    fill: var(--calendar-3);
  }

  rect.l4 {
    fill: var(--calendar-4);
  }

  rect:hover {
    stroke: var(--text);
    stroke-width: 1;
  }

  .tip {
    position: absolute;
    z-index: 5;
    display: flex;
    flex-direction: column;
    padding: 4px 8px;
    border-radius: 6px;
    background: #24292f;
    color: #fff;
    font-size: var(--font-size-caption, 11px);
    line-height: 1.4;
    white-space: nowrap;
    pointer-events: none;
    transform: translate(-50%, calc(-100% - 6px));
  }

  .tip strong {
    font-weight: 600;
  }
</style>
