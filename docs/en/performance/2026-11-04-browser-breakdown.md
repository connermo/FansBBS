# Cold homepage trace and source hotspots

[简体中文](../../performance/2026-11-04-browser-breakdown.md) · **English** · [Documentation](../README.md) · [Project home](../../../README.en.md)

On November 4, 2026, headless Chromium at 1920×1080 on the server recorded `https://fansbbs.cocotask.com/` with DevTools timeline tracing and 1 ms V8 samples. Application settings stayed unchanged. Source maps were built separately and kept local. Profiling adds overhead, so comparing the traced LCP of 2,361 ms directly to earlier untraced loads of 1.37–1.82 seconds would be misleading.

## Timeline

| Event | Time after navigation |
| --- | ---: |
| Main JS | 227–406 ms |
| Shared core | 228–402 ms |
| Site configuration | 505–613 ms |
| Forums | 774–834 ms |
| Tags | 849–910 ms |
| Main list | 1,095–1,195 ms |
| Trending, statistics and calendar (overlap) | 1,111–1,210 ms |
| Final LCP, trending title text in ForumView `span.title` | 2,361 ms |

Both the gap before requesting the list and the time between its response and painting content deserve investigation.

## Non-overlapping main-thread wall time

The trace uses the union of renderer main-thread intervals from NavigationStart to final LCP. Synchronous layout inside JS counts only as layout.

| Category | Time | Notes |
| --- | ---: | --- |
| JS and callbacks | 826 ms | Startup, reactive updates and DOM creation |
| Layout | 320 ms | Includes forced geometry |
| Style | 112 ms | UpdateLayoutTree |
| Paint | 78 ms | Paint/PrePaint, partial compositor coverage |
| GC | 47 ms | Main-thread collection |
| HTML | 31 ms | ParseHTML |
| Other work | 646 ms | Context setup, scheduling, native work and recording |
| Idle/waiting | 301 ms | Network and CPU can overlap |
| Total | 2,361 ms | About 1 ms rounding uncertainty |

CDP Performance.getMetrics reported cumulative ScriptDuration 861 ms, LayoutDuration 321 ms and RecalcStyleDuration 112 ms. These include time after LCP and must remain separate.

## Source hotspots and experiments

V8 self time may include native work attributed to the caller. Test one change at a time and preserve reading position.

1. The pre-update effect at `web/src/components/PostColumn.svelte:70` mapped about 176 ms to the line 73 untrack callback and 215 ms to the whole file. Reads of scrollTop, getBoundingClientRect and offsetTop can force layout. A 466 ms task starting at 838 ms nested 161 ms of layout inside a Svelte callback. Skip measurements on initial or unscrolled lists. Measure and update separately after a real scroll or reorder.
2. `web/src/components/Calendar.svelte:16` attributed 102 ms to the mount action below. A nearby task included 82 ms of layout across roughly 365 date rectangles and 1,100 layout objects. Reserve space and avoid measuring during mount. Keep real content in the LCP measurement.
3. Shared runtime initialization and reactive DOM branches also cost time. About 100 ms mapped to a shared utility including initialization. Reprofile after the two layout changes before considering embedded data or SSR.

```js
node.scrollLeft = node.scrollWidth
```

## Captures

Temporary files under `/tmp/fansbbs-profile/` included `home-trace.json` for DevTools, `home.cpuprofile`, `trace-timing.json`, `performance-metrics.json`, `trace-breakdown.txt`, `trace-breakdown.json`, `mapped-cpu.txt` and private `maps/`.

## Fixes and retest

PostColumn now records the list key and position on actual scroll events. Calendar positions recent dates with native RTL overflow while keeping the SVG LTR. Chromium showed November 4 in a 280 px container with 480 px content. A remaining initial `scrollTo(0, 0)` accounted for about 282 ms in a later sample. Restore position only for nonzero targets or previously scrolled lists.

| Cumulative step | Traced LCP | JS | Layout |
| --- | ---: | ---: | ---: |
| Original | 2,361 ms | 826 ms | 320 ms |
| Skip initial anchor | 2,320 ms | 828 ms | 454 ms |
| Remove calendar width read | 2,392 ms | 861 ms | 536 ms |
| Skip initial empty scroll | 1,467 ms | 549 ms | 233 ms |

Work may move into later calls. The first two adjustments alone showed no clear improvement. The final traced reduction of about 38% represents one trace per stage and includes scheduling and recording noise.

| Untraced run | Cold LCP | Warm LCP |
| --- | ---: | ---: |
| 1 | 1,648 ms | 920 ms |
| 2 | 1,624 ms | 1,108 ms |
| 3 | 1,800 ms | 796 ms |

Medians were 1,648 ms cold and 920 ms warm with 18 requests and no JS exceptions. The 100 ms goal remained unmet. Tests covered empty initial scrolling, unscrolled measurements, retained anchors after insertions, forum switching and calendar dates. Writing assistant timeouts and theme test compatibility were rechecked successfully.

Only Chromium/Blink was measured. Firefox and Safari remain untested. Embedded data and SSR still require permission, invalidation and hydration design. Results were stored under `layout-step1/`, `layout-step2/` and `layout-final/` in the capture directory. The temporary read-only HTTP entry was removed. The official endpoint remained HTTPS.
