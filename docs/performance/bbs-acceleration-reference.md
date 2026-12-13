# 主流 BBS 加速方案对照（2026-11-04）

**简体中文** · [English](../en/performance/bbs-acceleration-reference.md)

目的：为 fansbbs 首页首屏优化选取可验证的技术，避免把服务器响应速度和浏览器 LCP 混为一谈。研究以项目官方文档及源码为依据，没有对其他人的论坛进行压测。

| 项目 | 核实的机制 | 对 fansbbs 的借鉴价值 |
|---|---|---|
| Discuz! X | PHP 模板生成页面；游客首页条件命中时调用 `get_index_page_guest_cache()`，按 `cacheindexlife` 检查文件缓存有效期 | 对匿名公开首页提供可直接显示的 HTML；短期缓存公开页面，减少重复渲染与查询 |
| Discourse | HTML 带 `data-preloaded` JSON；脚本、样式使用 preload/modulepreload；管理用资源按权限加载 | 站点配置、板块、初始列表随 HTML 送达，避免主 JS 启动后再发一串首屏数据请求 |
| Flarum | 官方文档明确允许将马上要渲染的资源加入初始 JS payload，避免额外 API；支持按需 `import()` | 合并首屏数据，路由级延迟加载；避免拆出大量首屏必需小文件 |
| NodeBB | 静态资源交给反向代理；多进程通过 Redis pub/sub 协调；后台任务防止多实例重复运行 | 静态文件/CDN 与动态接口分工；多实例后台工作的协调。当前源站无算力压力，横向扩容不是首屏首选措施 |

## 最适合当前项目的顺序

1. **首屏数据随 HTML 下发**。可内嵌只读 JSON，至少包含站点配置、公开板块、标签、初始帖子列表；前端读取后直接初始化 store。若先采用 bootstrap API，则可把多个网络请求合并为一个，但仍存在 HTML → JS → API 的等待；它不等价于服务端首屏 HTML。
2. **首屏 HTML 服务端渲染**。要大幅压低 LCP，需要让浏览器收到 HTML 就能画出板块和帖子，而不等待 Svelte 完成全部初始化。后续保留 SPA 切换体验。不是给爬虫单独输出内容，而应让真实访客也受益；需要设计同构渲染/接管，避免内容先出现后被清空重画。
3. **匿名公开数据短 TTL 缓存与事件失效**。只缓存匿名用户能看的数据；站点私有模式、板块可见性变化与帖子删除都必须使缓存失效。不能用游客缓存装入管理员数据，不能把含用户标记的 API 通用缓存到 Cloudflare。
4. **减少首屏同步工作**。保留必要的骨架、列表和阅读入口；Agent、私信、编辑器在进入或使用时加载。公共运行时应合并，不能以减少主文件大小为目标造成更多网络往返。
5. **图片与非首屏模块分优先级**。首屏关键图尽早取，非首屏图延迟；活动日历等可以延后，但必须用最终内容 LCP 验证，不能仅通过推迟大内容来美化测量值。

当前已具备的部分：静态资源哈希与长期缓存、gzip、Cloudflare 静态命中、匿名 API 应用缓存、Redis 共享状态、列表/帖子客户端缓存、路由级懒加载。最明显的缺口是初始 HTML 仍为空壳，首屏数据依赖启动后的请求。

## 100ms 目标的边界

之前观测到公网 HTML TTFB 约 78ms，单条 API 在连接复用时约 33ms。100ms 可以作为 API 或服务器处理耗时目标，但不能据此承诺公网完整首屏 LCP 100ms；DNS/TLS、客户端性能、CDN 路由、内容体积都影响结果。页面缓存、SSR 和首屏预加载能够减少等待，但需要重新测量，并分别报告冷缓存、热缓存、API、FCP、LCP。

## 一手来源

- [Discuz! X 官方仓库：forum_index.php](https://gitee.com/Discuz/DiscuzX/blob/master/upload/source/module/forum/forum_index.php)：已读取 raw 源码，确认游客判断、模板调用和首页文件缓存处理。
- [Discourse application.html.erb](https://github.com/discourse/discourse/blob/main/app/views/layouts/application.html.erb)：`data-preloaded`、modulepreload、按权限加载资源。
- [Flarum Routes and Content](https://docs.flarum.org/extend/routes/#content)：初始 HTML payload 中预加载页面资源，避免额外 API。
- [Flarum Code Splitting](https://docs.flarum.org/extend/code-splitting/)：非立即使用模块按需加载。
- [NodeBB Scaling](https://docs.nodebb.org/configuring/scaling/)：静态资源、多进程、Redis 与后台任务协调。
