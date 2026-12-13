# 首页冷加载分阶段与源码热点

**简体中文** · [English](../en/performance/2026-11-04-browser-breakdown.md)

2026-11-04，从服务器使用无头 Chromium、1920×1080，访问 `https://fansbbs.cocotask.com/`。开启 DevTools timeline trace 与 1ms V8 CPU 采样；只采集，不修改应用代码或设置。sourcemap 在本机单独构建用于映射，未上传公网。

## 这次录制的时间线

带 profiling 的本轮 LCP 为 **2361ms**。录制有额外开销，不能把它与之前未录制的 1.37–1.82 秒直接作性能回归比较，也不能认为所有用户都需要这个时间。

- 主入口 JS：约 227ms 开始，406ms 下载结束；共享 core 约 228–402ms。
- 站点配置 API：约 505–613ms。
- 板块 API：约 774–834ms；标签约 849–910ms。
- 主列表 API：约 1095–1195ms。
- 热门列表、站点统计和日历约 1111–1210ms，彼此重叠。
- 最终 LCP 候选为 **热门帖子标题文字**（ForumView 的 `span.title`），约 2361ms。不是帖子图片，也不是 logo。

由此可见，主 JS 在约 406ms 已下载完成，但主列表请求到约 1095ms 才开始，响应约 1195ms 已返回，最终主内容到约 2361ms 才完成显示。请求的发起时机和响应之后的前端工作都需要优化。

## 非重叠主线程分类

对 renderer main thread 的完整 trace 区间求并集；JS 内发生的同步布局归入布局，不再重复计到 JS。窗口为 NavigationStart 至最终 LCP。数值是墙钟时间，不是所有线程 CPU 用时之和。

| 分类 | 本轮耗时 | 说明 |
|---|---:|---|
| JS 执行及相关回调 | 826ms | 应用初始化、响应式更新、DOM 构建等 |
| 布局 Layout | 320ms | 包含 JS 几何读取触发的同步布局 |
| 样式计算 | 112ms | UpdateLayoutTree |
| 绘制相关 | 78ms | Paint/PrePaint 等；不含合成线程全部工作 |
| GC | 47ms | 主线程垃圾回收 |
| HTML 解析 | 31ms | ParseHTML |
| 其他主线程工作 | 646ms | 浏览器文档/上下文初始化、调度、未细分原生工作、录制开销等，不能统称为渲染 |
| 主线程空闲/等待 | 301ms | 不等同于纯网络耗时；网络与 CPU 可重叠 |
| 合计 | 2361ms | 四舍五入有约 1ms 误差 |

CDP `Performance.getMetrics` 的累计统计亦显示 ScriptDuration 约 861ms、LayoutDuration 321ms、RecalcStyleDuration 112ms。此累计统计覆盖整个录制窗口，包含 LCP 之后，不能再直接与上表相加。

## 已映射的源码热点

V8 采样的源码 self time 只是抽样归因；某些同步原生调用也会归到调用它的 JS，不能把它当作单独可直接节省的时间。

### 1. 帖子列表更新前的滚动锚定

`web/src/components/PostColumn.svelte:70` 的 `$effect.pre`，热点映射到第 73 行 `untrack` 回调，抽样 self time 约 176ms。整个文件约 215ms。

其中读取 `scroller.scrollTop`、`getBoundingClientRect()`、`offsetTop` 等属性，用于让插入新帖时阅读位置保持稳定。回调在初始列表与数据更新时也会运行；对仍有待处理 DOM/样式的页面，几何读取会迫使浏览器立刻布局。

对应长任务约从 838ms 开始、持续 466ms，内部有 **161ms Layout**。Trace 确认该 Layout 嵌套于 Svelte 的 JS 回调；结合 CPU 源码映射，该滚动锚定回调是优先验证对象。

**建议验证**：首次挂载或列表未滚动时避免几何读取；只在用户确实滚动过且同一列表插入/重排时记录锚点；将必要的测量与 DOM 更新分阶段。必须继续验证“浏览旧内容时加入新帖子不跳动”的行为，不能直接删除功能。

### 2. 活动日历初始化

`web/src/components/Calendar.svelte:16` 的 `latest(node)` 抽样 self time 约 102ms。

```js
node.scrollLeft = node.scrollWidth
```

`use:latest` 在组件挂载时执行。这一读取需要完整几何信息；相邻长任务内出现约 **82ms Layout**。日历有一年约 365 个 SVG 日期方格，当前页面整个布局对象约 1100 个。

**建议验证**：首次插入完整日历后再调整可视位置，避免在 DOM 还在挂载时读写几何；若放到非首屏区域，应维持合理占位，避免布局偏移。不能仅通过把真实内容推迟到录制之后来美化 LCP。

### 3. 公共运行时与动态元素初始化

Svelte runtime、响应式属性与 DOM 分支也有明显抽样开销。单个共享工具模块约 100ms 的映射包含模块初始化，不能据此归因于某个业务组件。应先修复上面两处已关联布局的热点，再复测剩余占比。

## 下一步实验顺序

1. 仅调整帖子列表锚定的执行条件，保持其他逻辑不动，做冷/热多轮对比。
2. 单独调整日历挂载后的几何测量，再测 Layout 和最长任务。
3. 两项实验验证后，再决定首屏数据内嵌/SSR 的投入。此时已有证据表明仅合并请求或更换数据库不能消除同步布局。

当前没有承诺 100ms LCP。API 本身约几十毫秒，主要内容显示仍受脚本与布局等多阶段工作影响。

## 原始文件

服务器 `/tmp/fansbbs-profile/`：

- `home-trace.json`：可导入 Chrome DevTools Performance。
- `home.cpuprofile`：可导入 JavaScript CPU profiler。
- `trace-timing.json`：导航与 Resource Timing。
- `performance-metrics.json`：CDP 累计指标。
- `trace-breakdown.txt` / `trace-breakdown.json`：区间分类和时间线。
- `mapped-cpu.txt`：sourcemap 映射的采样热点。
- `maps/`：仅本地使用的 sourcemap。

## 已实施修复与逐步复测

本轮已上线三项关联修复：

1. `PostColumn.svelte` 用实际滚动事件记录位置与列表 key；用户未滚动时，更新前锚定直接返回，不读取几何属性。
2. `Calendar.svelte` 去掉 `use:latest` 中的宽度读取，通过原生 RTL 溢出定位显示最近日期，SVG 自身保持 LTR。真实 Chromium 验证：280px 容器、480px 内容中，2026-11-04 的日期方格可见，日期方向不变。
3. 逐步复测后又发现列表初始化的 `scrollTo(0, 0)` 仍触发布局，CPU 采样约 282ms 落在此回调。现在仅在目标位置非零或之前确实滚动过时恢复滚动，跳过初始空操作。

单独实施前两项时，LCP 未明显改善，布局工作可能转移到后续调用；因此没有把原先 161ms 和 82ms 简单相加，当作必然能节省的时间。

同样开启 trace 的单轮阶段对照：

| 阶段 | LCP | JS（非重叠分类） | Layout |
|---|---:|---:|---:|
| 原始录制 | 2361ms | 826ms | 320ms |
| 只跳过初始锚定 | 2320ms | 828ms | 454ms |
| 再移除日历宽度读取 | 2392ms | 861ms | 536ms |
| 再跳过初始空滚动（最终） | **1467ms** | **549ms** | **233ms** |

最终录制中的 LCP 下降约 38%，但每阶段只有一次 trace，含录制开销和调度噪声，不能作为所有用户的固定收益。

最终不启用 trace 的三轮冷/热加载，仍通过公网域名、独立浏览器页面：

| 轮次 | 冷加载 LCP | 热加载 LCP |
|---|---:|---:|
| 1 | 1648ms | 920ms |
| 2 | 1624ms | 1108ms |
| 3 | 1800ms | 796ms |

冷加载中位数 1648ms、热加载中位数 920ms。页面无 JS 异常，首页总请求仍为 18 个。100ms LCP 未达到，且不能将原始单次未录制基线和现在的多次样本直接宣称为稳定提速。

回归验证覆盖：初次列表不执行空滚动、不测量未滚动的锚点；在已滚动列表顶部插入帖子后视口锚点保持；切换板块仍恢复顶部。活动图的日期计算测试通过。全量前端测试中出现的写作助手超时与主题脚本的测试环境问题，经过单独复核和兼容保护后，相关测试均通过。

本轮继续使用 Chromium/Blink，没有在 Firefox 或 Safari 做性能对照。首屏数据内嵌与 SSR 尚未实施，需单独设计和验证权限、缓存失效与客户端接管。当前结果表明局部布局修复有效，但没有消除后续首屏数据加载与常规渲染的全部开销。

原始结果位于 `/tmp/fansbbs-profile/layout-step1/`、`layout-step2/`、`layout-final/`。临时 HTTP IP 只读入口应用户取消已移除，正式入口仍为 HTTPS 域名。
