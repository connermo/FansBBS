# Forum performance techniques, November 4, 2026

[简体中文](../../performance/bbs-acceleration-reference.md) · **English** · [Documentation](../README.md) · [Project home](../../../README.en.md)

This comparison used project documentation and source code. It involved no load testing of third-party sites. The goal was to identify experiments for first paint and largest contentful paint (LCP).

| Project | Mechanism | Application to FansBBS |
| --- | --- | --- |
| [Discuz! X](https://gitee.com/Discuz/DiscuzX/blob/master/upload/source/module/forum/forum_index.php) | PHP templates and conditional guest homepage caching with `get_index_page_guest_cache()` and `cacheindexlife` | Serve renderable public HTML with a short cache lifetime |
| [Discourse](https://github.com/discourse/discourse/blob/main/app/views/layouts/application.html.erb) | `data-preloaded` JSON, preload/modulepreload and permission-dependent admin assets | Send initial site, forum and list state with HTML |
| Flarum | [Initial resources](https://docs.flarum.org/extend/routes/#content) and [dynamic imports](https://docs.flarum.org/extend/code-splitting/) | Combine startup data while deferring route-specific code |
| [NodeBB](https://docs.nodebb.org/configuring/scaling/) | Reverse proxy for assets, Redis pub/sub and coordinated background work | Separate static and dynamic traffic and coordinate replicas |

## Suggested experiment order

1. Embed read-only JSON for configuration, public forums, tags and the first list. A bootstrap API can reduce requests but retains the HTML → JS → API wait.
2. Render initial HTML on the server for actual visitors. Hydrate in place without clearing visible content, then retain SPA navigation.
3. Cache only anonymous public results with a short TTL. Invalidate on private mode, permission changes or deletion. Keep admin data and user-specific flags out of shared caches.
4. Minimize synchronous startup work. Keep the initial list and reading controls available. Load agents, messages and the editor on demand. Bundle shared runtime code to limit round trips.
5. Prioritize first-screen images and reserve space for deferred content. Measure LCP through the final content, including the activity calendar when visible.

Hashed assets, long-lived caching, gzip, Cloudflare static hits, anonymous API caches, Redis state, client list and post caches and lazy routes were already present. Initial HTML still relied on post-startup data requests.

## Interpreting 100 ms

[Earlier measurements](2026-11-04.md) found public HTML TTFB near 78 ms and a reused API connection near 33 ms. A 100 ms server target cannot guarantee that LCP over the public network. DNS, TLS, routing, content and client performance all matter. Measure cold and warm caches, API time, FCP and LCP separately.
