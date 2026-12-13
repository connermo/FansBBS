<script>
  import { tr } from '../lib/i18n.svelte.js'
  import X from '@lucide/svelte/icons/x'
  import { untrack } from 'svelte'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import UserPicker from './UserPicker.svelte'
  import { errorText } from './ConversationPane.svelte'
  import { api } from '../lib/api.js'
  import { navigate } from '../lib/router.svelte.js'
  import { messaging, toast, messagesChanged } from '../lib/ui.svelte.js'
  import { randomId } from '../lib/browser.js'

  // Starts a private conversation with users and groups.
  let form = $state(blank())
  let groups = $state([])

  function blank(to = []) {
    return { to: to.map((username) => ({ username, display_name: '' })), groupIds: [], title: '', body: '', key: randomId(), busy: false, error: '' }
  }

  $effect(() => {
    if (!messaging.open) return
    untrack(() => {
      form = blank(messaging.to)
      api('GET', '/api/v1/groups')
        .then((page) => (groups = page.items))
        .catch(() => {
          // Users can still be written to.
        })
    })
  })

  async function send(event) {
    event.preventDefault()
    if (form.busy) return
    form.busy = true
    form.error = ''
    try {
      const conv = await api('POST', '/api/v1/messages', {
        body: { title: form.title.trim(), body: form.body, usernames: form.to.map((u) => u.username), group_ids: form.groupIds },
        idempotencyKey: form.key,
      })
      messaging.open = false
      toast(tr('私信已发送'))
      messagesChanged()
      navigate(`/messages/${conv.id}`)
    } catch (err) {
      form.error = errorText(err)
    } finally {
      form.busy = false
    }
  }

  const ready = $derived(form.title.trim() && form.body.trim() && (form.to.length || form.groupIds.length))
</script>

<Dialog bind:open={messaging.open} title={tr('写私信')} wide>
  <form onsubmit={send}>
    <div class="field">
      <span>{tr('发给')}</span>
      {#if form.to.length}
        <div class="chips">
          {#each form.to as user, i (user.username)}
            <span class="chip">{user.display_name || '@' + user.username}<button type="button" aria-label="{tr('移除')} {user.username}" onclick={() => form.to.splice(i, 1)}
                ><X size={12} /></button
              ></span>
          {/each}
        </div>
      {/if}
      <UserPicker label={tr('收件人')} exclude={form.to.map((u) => u.username)} onpick={(user) => form.to.push(user)} />
    </div>
    {#if groups.length}
      <div class="field">
        <span>{tr('也可以发给群组（群组里的成员都能看到和回复）')}</span>
        <div class="chips">
          {#each form.groupIds as id, i (id)}
            <span class="chip">{groups.find((g) => g.id === id)?.name}<button type="button" aria-label={tr('移除群组')} onclick={() => form.groupIds.splice(i, 1)}
                ><X size={12} /></button
              ></span>
          {/each}
          <Select
            small
            action
            label={tr('发给群组')}
            placeholder={tr('+ 群组')}
            options={groups.filter((g) => !form.groupIds.includes(g.id)).map((g) => ({ value: g.id, label: g.name }))}
            onchange={(id) => form.groupIds.push(id)}
          />
        </div>
      </div>
    {/if}
    <label class="field">
      <span>{tr('标题')}</span>
      <input class="input" bind:value={form.title} maxlength="200" required />
    </label>
    <label class="field">
      <span>{tr('内容（支持 Markdown）')}</span>
      <textarea class="input" rows="6" bind:value={form.body} maxlength="20000" required></textarea>
    </label>
    {#if form.error}
      <p class="error-text" role="alert">{form.error}</p>
    {/if}
    <div class="actions">
      <button type="button" class="btn" onclick={() => (messaging.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={form.busy || !ready}>{form.busy ? tr('发送中…') : tr('发送')}</button>
    </div>
  </form>
</Dialog>

<style>
  textarea {
    resize: vertical;
  }

  .chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    padding: 1px 4px 1px 10px;
    border-radius: 999px;
    background: var(--tint);
    font-size: var(--font-size-secondary, 12px);
  }

  .chip button {
    display: inline-flex;
    padding: 2px;
    border: 0;
    background: none;
    color: var(--muted);
    cursor: pointer;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }
</style>
