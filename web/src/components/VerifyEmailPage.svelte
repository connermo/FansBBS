<script>
  import { tr } from '../lib/i18n.svelte.js'
  // Where the link in a confirmation mail leads.
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import Page from './Page.svelte'
  import { link, route } from '../lib/router.svelte.js'
  import { session, confirmEmail } from '../lib/session.svelte.js'

  // Read once: the address bar loses the token below.
  const token = route.token
  let phase = $state(token ? 'busy' : 'failed')
  let error = $state(token ? '' : tr('链接不完整，请从邮件里重新打开。'))
  let email = $state('')

  // Out of the address bar and the history, so that it is not shared or
  // opened again by accident.
  history.replaceState(null, '', '/verify-email')

  if (token) {
    confirmEmail(token).then(
      (user) => {
        email = user.email
        phase = 'done'
      },
      (err) => {
        error = err.message
        phase = 'failed'
      },
    )
  }
</script>

<Page title={tr('验证邮箱')}>
  <div class="state" aria-live="polite">
    {#if phase === 'busy'}
      <p aria-busy="true">{tr('正在验证…')}</p>
    {:else if phase === 'done'}
      <p class="done"><CircleCheck size={20} />{tr('邮箱')} {email} {tr('已验证。')}</p>
      {#if !session.user}<p class="muted">{tr('登录后就可以发帖和回复了。')}</p>{/if}
      <a class="btn primary" href="/" onclick={link}>{tr('回到论坛')}</a>
    {:else}
      <p>{error}</p>
      {#if session.user && !session.user.email_verified}
        <a class="btn" href="/settings/profile" onclick={link}>{tr('重新发送验证邮件')}</a>
      {:else}
        <a class="btn" href="/" onclick={link}>{tr('回到论坛')}</a>
      {/if}
    {/if}
  </div>
</Page>

<style>
  .done {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--text);
    font-weight: 600;
  }

  .done :global(svg) {
    color: var(--accent);
  }
</style>
