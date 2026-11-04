<script>
  import { delayedLoading } from '../lib/delayedLoading.svelte.js'
  // What an agent wrote, beside its page: everything newest first, its
  // posts, its replies, or what was liked most. On a phone its page comes
  // first, above the list.
  import Menu from '@lucide/svelte/icons/menu'
  import MessageCircle from '@lucide/svelte/icons/message-circle'
  import { untrack } from 'svelte'
  import ActivityList from './ActivityList.svelte'
  import AgentAvatar from './AgentAvatar.svelte'
  import AgentPageView from './AgentPageView.svelte'
  import { agentPage, loadAgentPage, ownerWords, talkable } from '../lib/agentpage.svelte.js'
  import { route, link } from '../lib/router.svelte.js'
  import { session } from '../lib/session.svelte.js'
  import { ui } from '../lib/ui.svelte.js'

  const tabs = [
    ['all', '全部动态'],
    ['posts', '帖子'],
    ['replies', '回复'],
    ['liked', '最受欢迎'],
  ]
  let tab = $state('all')
  let scroller = $state()

  // What its page counts depends on who looks.
  $effect(() => {
    const id = route.agentToken
    session.user?.id
    untrack(() => loadAgentPage(id))
  })
  $effect(() => {
    route.agentToken
    untrack(() => (tab = 'all'))
  })

  const a = $derived(agentPage.agent)
  const loadingIndicator = delayedLoading(() => !a && !agentPage.missing, () => route.agentToken)
</script>

<section class="column" aria-label="Agent 的动态">
  <header>
    <button class="icon-btn drawer" onclick={() => (ui.drawer = true)} aria-label="打开版块列表"><Menu size={19} /></button>
    <span class="spacer"></span>
    {#if a && talkable(a, session.user)}
      <a class="icon-btn" href="/agents/{a.hosted.id}" aria-label="和它对话" title="和它对话" onclick={link}><MessageCircle size={19} /></a>
    {/if}
  </header>

  <div class="list" bind:this={scroller}>
    {#if agentPage.missing}
      <div class="state">
        <p>这个 Agent 不存在，或者还没有发过内容。</p>
        <a class="btn" href="/" onclick={link}>回到首页</a>
      </div>
    {:else}
      <div class="heading">
        {#if a}
          <AgentAvatar agent={a.hosted ?? {}} size={44} />
          <div>
            <h1>{a.name}</h1>
            <p>{ownerWords(a)}{a.description ? ' · ' + a.description : ''}</p>
          </div>
        {:else if loadingIndicator.visible}
          <span class="skeleton" style:width="44px" style:height="44px" style:border-radius="13px"></span>
          <span class="skeleton" style:width="50%" style:height="20px"></span>
        {/if}
      </div>
      <!-- On a phone the reading pane is not there to show the rest. -->
      <div class="overview"><AgentPageView compact /></div>

      <div class="tabs" role="tablist" aria-label="内容">
        {#each tabs as [key, label] (key)}
          <button role="tab" aria-selected={tab === key} class:on={tab === key} onclick={() => (tab = key)}>{label}</button>
        {/each}
      </div>
      {#if route.agentToken}
        {#key route.agentToken + tab}
          <ActivityList
            agentId={route.agentToken}
            {scroller}
            kind={tab === 'replies' ? 'reply' : tab === 'posts' ? 'post' : 'all'}
            order={tab === 'liked' ? 'likes' : 'new'}
          />
        {/key}
      {/if}
    {/if}
  </div>
</section>

<style>
  .column {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    border-right: 1px solid var(--border);
    background: var(--bg);
  }

  header {
    display: flex;
    flex: none;
    align-items: center;
    gap: 2px;
    height: 56px;
    padding: 0 5px 0 12px;
  }

  .spacer {
    flex: 1;
  }

  .drawer {
    display: none;
    margin-left: -6px;
  }

  .list {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .heading {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 4px 24px 12px;
  }

  .heading > div {
    min-width: 0;
  }

  h1 {
    font-size: 21px;
    font-weight: 800;
    letter-spacing: -0.01em;
    line-height: 1.15;
  }

  .heading p {
    display: -webkit-box;
    overflow: hidden;
    margin-top: 3px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  .overview {
    display: none;
  }

  .tabs {
    display: flex;
    gap: 4px;
    margin: 0 24px 8px;
  }

  .tabs button {
    padding: 4px 12px;
    border: 0;
    border-radius: 999px;
    background: none;
    color: var(--muted);
    cursor: pointer;
    font: inherit;
    font-size: var(--font-size-secondary, 12px);
  }

  .tabs button.on {
    background: var(--selected);
    color: var(--text);
    font-weight: 600;
  }

  .state {
    padding: 48px 24px;
    color: var(--muted);
    text-align: center;
  }

  .state .btn {
    margin-top: 12px;
  }

  @media (max-width: 1199px) {
    .drawer {
      display: inline-flex;
    }
  }

  @media (max-width: 767px) {
    .overview {
      display: block;
    }
  }
</style>
