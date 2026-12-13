<script>
  import { tr } from '../lib/i18n.svelte.js'
  // Sets who may do what in a forum: a preset for the usual cases, then
  // each action with who may do it, what does not add up, and what it all
  // gives one person.
  import Check from '@lucide/svelte/icons/check'
  import X from '@lucide/svelte/icons/x'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import UserPicker from './UserPicker.svelte'
  import { api } from '../lib/api.js'
  import { actions, blank, detect, explain, groupOf, normalized, preset, presets, problems, subjectLabel, sorted } from '../lib/permissions.js'

  // groups are all groups, { id, name }; onsaved runs once saved.
  let { open = $bindable(false), forum, groups = [], onsaved } = $props()

  let perms = $state(blank())
  // A preset chosen that the permissions do not show yet: private before a
  // group is picked, or custom.
  let chosen = $state(null)
  let checked = $state(null)
  let busy = $state(false)
  let error = $state('')
  let opened = null

  $effect(() => {
    if (!open || !forum || opened === forum) return
    opened = forum
    perms = normalized(forum.permissions)
    chosen = null
    checked = null
    error = ''
  })
  $effect(() => {
    if (!open) opened = null
  })

  const found = $derived(detect(perms))
  const showing = $derived(chosen ?? found.key)
  const issues = $derived(problems(perms, groups))
  const results = $derived(checked ? explain(perms, checked.who, groups) : [])
  const groupSubjects = $derived(groups.map((g) => `group:${g.id}`))

  function choose(key) {
    if (key === 'custom') {
      chosen = 'custom'
      return
    }
    if (key === 'private') {
      const mine = sorted(perms.view.filter((s) => groupOf(s) !== null))
      perms = preset('private', { groups: mine })
      chosen = mine.length ? null : 'private'
      return
    }
    perms = preset(key, { level: found.level ?? 2 })
    chosen = null
  }

  // Only viewing can be given to visitors not signed in.
  function addable(key) {
    const all = [...(key === 'view' ? ['everyone'] : []), 'users', 'trust:1', 'trust:2', 'trust:3', 'trust:4', ...groupSubjects]
    return all.filter((s) => !perms[key].includes(s)).map((s) => ({ value: s, label: subjectLabel(s, groups) }))
  }

  function add(key, subject) {
    perms[key] = sorted([...perms[key], subject])
    chosen = null
  }

  function remove(key, subject) {
    perms[key] = perms[key].filter((s) => s !== subject)
    chosen = null
  }

  function addPrivate(subject) {
    perms = preset('private', { groups: sorted([...perms.view.filter((s) => groupOf(s) !== null), subject]) })
    chosen = null
  }

  async function check(user) {
    try {
      const got = await api('GET', `/api/v1/forums/${forum.id}/access/${encodeURIComponent(user.username)}`)
      let parentHidden = false
      if (forum.parent_id) {
        parentHidden = !(await api('GET', `/api/v1/forums/${forum.parent_id}/access/${encodeURIComponent(user.username)}`)).viewer.view
      }
      checked = { user, who: { role: got.role, trust_level: got.trust_level, group_ids: got.group_ids, moderator: got.viewer.moderator, parentHidden } }
    } catch (err) {
      checked = null
      error = err.status === 404 ? tr('没有用户「{0}」', user.username) : err.message
    }
  }

  async function save() {
    busy = true
    error = ''
    try {
      await api('PUT', `/api/v1/forums/${forum.id}/access`, { body: { permissions: normalized(perms) } })
      open = false
      onsaved?.()
    } catch (err) {
      error = err.message
    } finally {
      busy = false
    }
  }
</script>

<Dialog bind:open title={tr('「{0}」的权限', forum?.name)} wide>
  <p class="muted">
    {tr('版主和管理员不受这里的限制。未登录的访客最多只能浏览。')}{forum?.parent_id ? tr('看不到上级版块的人也看不到这个子版块。') : ''}
  </p>

  <div class="presets" role="radiogroup" aria-label={tr('预设')}>
    {#each presets as p (p.key)}
      <button type="button" role="radio" aria-checked={showing === p.key} class:on={showing === p.key} onclick={() => choose(p.key)}>
        <strong>{p.label}</strong>
        <span>{p.hint}</span>
      </button>
    {/each}
  </div>

  {#if showing === 'threshold'}
    <div class="inline">
      <span>{tr('发帖和上传需要信任等级')}</span>
      <Select
        small
        label={tr('发帖需要的信任等级')}
        value={found.level ?? 2}
        options={[1, 2, 3, 4].map((n) => ({ value: n, label: tr('{0} 级以上', n) }))}
        onchange={(level) => (perms = preset('threshold', { level }))}
      />
    </div>
  {:else if showing === 'private'}
    <div class="inline">
      {#if groups.length === 0}
        <span class="muted">{tr('还没有群组，请先在「群组」页创建。')}</span>
      {:else}
        <span>{tr('能看到和发言的群组')}</span>
        <Select
          small
          action
          label={tr('添加私有版块的群组')}
          placeholder={tr('+ 群组')}
          options={groupSubjects.filter((s) => !perms.view.includes(s)).map((s) => ({ value: s, label: subjectLabel(s, groups) }))}
          onchange={addPrivate}
        />
      {/if}
    </div>
  {/if}

  <h3>{tr('谁可以')}</h3>
  <div class="grid">
    {#each actions as a (a.key)}
      <div class="what">
        <strong>{a.label}</strong>
        <span class="muted">{a.hint}</span>
      </div>
      <div class="who" role="group" aria-label="{tr('{0}的权限', a.label)}">
        {#each perms[a.key] as s (s)}
          <span class="chip"
            >{subjectLabel(s, groups)}<button type="button" aria-label="{tr('{0}：移除 {1}', a.label, subjectLabel(s, groups))}" onclick={() => remove(a.key, s)}
              ><X size={12} /></button
            ></span
          >
        {:else}
          <span class="muted none">{tr('仅版主')}</span>
        {/each}
        <Select small action label={tr('给{0}添加', a.label)} placeholder={tr('+ 添加')} options={addable(a.key)} onchange={(s) => add(a.key, s)} />
      </div>
    {/each}
  </div>

  {#if issues.length}
    <ul class="issues" role="status">
      {#each issues as issue (issue)}<li>{issue}</li>{/each}
    </ul>
  {/if}

  <h3>{tr('按用户检查')}</h3>
  <p class="muted small">{tr('输入用户名，看他按上面的设置（包括还没保存的改动）能做什么。')}</p>
  <UserPicker label={tr('检查权限的用户')} placeholder={tr('输入用户名或昵称')} clear={false} onpick={check} />
  {#if checked}
    <ul class="results" aria-label="{checked.user.username} {tr('的权限')}">
      {#each results as r (r.key)}
        <li class:no={!r.ok}>
          {#if r.ok}<Check size={15} />{:else}<X size={15} />{/if}
          <strong>{r.label}</strong>
          <span class="muted">{r.why}</span>
        </li>
      {/each}
    </ul>
  {/if}

  {#if error}
    <p class="error-text" role="alert">{error}</p>
  {/if}
  <div class="actions">
    <button class="btn" onclick={() => (open = false)}>{tr('取消')}</button>
    <button class="btn primary" disabled={busy} onclick={save}>{busy ? tr('保存中…') : tr('保存')}</button>
  </div>
</Dialog>

<style>
  .presets {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 8px;
    margin: 14px 0 12px;
  }

  .presets button {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    color: var(--text);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }

  .presets button:hover {
    border-color: var(--border-hover);
  }

  .presets button.on {
    border-color: var(--accent);
    box-shadow: inset 0 0 0 1px var(--accent);
  }

  .presets strong {
    font-size: var(--font-size-secondary, 13px);
  }

  .presets span {
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    line-height: 1.4;
  }

  .inline {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 12px;
    font-size: var(--font-size-secondary, 13px);
  }

  h3 {
    margin: 18px 0 8px;
    font-size: var(--font-size-secondary, 13px);
    font-weight: 700;
  }

  .grid {
    display: grid;
    grid-template-columns: 150px 1fr;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  .what,
  .who {
    padding: 9px 12px;
    border-bottom: 1px solid var(--border);
  }

  .grid > :nth-last-child(-n + 2) {
    border-bottom: 0;
  }

  .what {
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: var(--font-size-secondary, 13px);
  }

  .what .muted {
    font-size: var(--font-size-caption, 11px);
  }

  .who {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }

  .none {
    font-size: var(--font-size-secondary, 12px);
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

  .issues {
    margin: 10px 0 0;
    padding: 8px 12px 8px 28px;
    border-radius: var(--radius);
    background: var(--warning-soft);
    color: var(--warning);
    font-size: var(--font-size-secondary, 12px);
  }

  .small {
    margin-bottom: 8px;
    font-size: var(--font-size-secondary, 12px);
  }

  .results {
    margin: 10px 0 0;
    padding: 0;
    list-style: none;
  }

  .results li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 0;
    color: var(--accent);
    font-size: var(--font-size-secondary, 13px);
  }

  .results li.no {
    color: var(--danger);
  }

  .results strong {
    width: 110px;
    color: var(--text);
    font-weight: 600;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  @media (max-width: 767px) {
    .presets {
      grid-template-columns: 1fr 1fr;
    }

    .grid {
      grid-template-columns: 1fr;
    }

    .what {
      padding-bottom: 0;
      border-bottom: 0;
    }

    .grid > :nth-last-child(2) {
      border-bottom: 0;
    }
  }
</style>
