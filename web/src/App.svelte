<script>
  import AuthDialog from './components/AuthDialog.svelte'
  import Composer from './components/Composer.svelte'
  import ForumColumn from './components/ForumColumn.svelte'
  import PostColumn from './components/PostColumn.svelte'
  import PostPane from './components/PostPane.svelte'
  import ForumAdmin from './components/ForumAdmin.svelte'
  import TokensPage from './components/TokensPage.svelte'
  import { loadForums } from './lib/feed.svelte.js'
  import { route, link } from './lib/router.svelte.js'
  import { restoreSession } from './lib/session.svelte.js'
  import { ui } from './lib/ui.svelte.js'

  restoreSession()
  loadForums()
</script>

<!-- Three columns, each scrolling on its own: forums, posts, one post. On a
     narrow screen only the deepest column the URL names is shown. -->
<div class="app" class:reading={route.postId !== null}>
  <ForumColumn />
  {#if route.page === 'forum'}
    <PostColumn />
    <PostPane />
  {:else if route.page === 'tokens'}
    <TokensPage />
  {:else if route.page === 'admin'}
    <ForumAdmin />
  {:else}
    <div class="state missing">
      <p>页面不存在。</p>
      <a class="btn" href="/" onclick={link}>回到首页</a>
    </div>
  {/if}
</div>

<AuthDialog />
<Composer />

{#if ui.toast}
  <div class="toast" role="status">{ui.toast}</div>
{/if}

<style>
  .app {
    display: grid;
    grid-template-columns: 220px 350px minmax(0, 1fr);
    height: 100dvh;
  }

  .app > :global(*) {
    grid-row: 1;
  }

  .missing {
    grid-column: span 2;
    align-self: center;
  }

  .toast {
    position: fixed;
    z-index: 40;
    bottom: 28px;
    left: 50%;
    padding: 8px 16px;
    transform: translateX(-50%);
    border-radius: var(--radius);
    background: #26292d;
    color: #fff;
    box-shadow: 0 6px 20px rgb(0 0 0 / 25%);
  }

  @media (max-width: 1199px) {
    .app {
      grid-template-columns: 350px minmax(0, 1fr);
    }
  }

  @media (max-width: 767px) {
    .app {
      grid-template-columns: minmax(0, 1fr);
    }

    .app.reading > :global(.column),
    .app:not(.reading) > :global(.pane) {
      display: none;
    }

    .missing {
      grid-column: auto;
    }
  }
</style>
