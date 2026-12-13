<script>
  import { tr } from '../lib/i18n.svelte.js'
 import { untrack } from 'svelte'
 import X from '@lucide/svelte/icons/x'
 import Avatar from './Avatar.svelte'
 import UserPicker from './UserPicker.svelte'
 import { api } from '../lib/api.js'
 let { value = $bindable([]), label = tr('负责人'), limit = 20 } = $props()
 let error = $state('')
 // Older local drafts contain usernames only. Resolve their profile without
 // putting a removed member back when a request finishes late.
 $effect(() => {
  const missing = value.filter((u) => !u.id).map((u) => u.username)
  untrack(() => { for (const username of missing) {
   api('GET','/api/v1/users/search',{query:{q:username,limit:8}}).then((page) => {
    const user = page.items.find((u) => u.username.toLowerCase() === username.toLowerCase())
    if (user) value = value.map((u) => !u.id && u.username === username ? user : u)
   }).catch(() => {})
  } })
 })
 function add(user) {
  error = ''
  if (!user.id) { error = tr('未找到该用户，请从搜索结果中选择'); return }
  if (value.some((u) => u.username.toLowerCase() === user.username.toLowerCase())) return
  if (value.length < limit) value = [...value,user]
 }
 function remove(username) { value = value.filter((u) => u.username !== username); error = '' }
</script>

<div class="multi-picker">
 {#if value.length}<ul class="selected-users" aria-label={tr('已选{0}', label)}>
  {#each value as user (user.username)}
   <li><Avatar user={{...user,id:user.id || 0}} size={28} /><span class="names"><strong>{user.display_name || user.username}</strong><span>@{user.username}</span></span><button type="button" class="icon-btn" aria-label={tr('移除负责人 @{0}', user.username)} onclick={() => remove(user.username)}><X size={15} /></button></li>
  {/each}
 </ul>{/if}
 {#if value.length < limit}<UserPicker {label} placeholder={value.length ? tr('继续添加负责人…') : tr('输入用户名或昵称，可添加多人')} exclude={value.map((u) => u.username)} onpick={add} />{/if}
 <div class="hint">{value.length} / {limit} {tr('人 · 共同处理，任一负责人可提交成果')}</div>
 {#if error}<p class="error" role="alert">{error}</p>{/if}
</div>

<style>
 .selected-users { display:flex; flex-wrap:wrap; gap:8px; margin:0 0 10px; padding:0; list-style:none; }
 li { display:flex; align-items:center; gap:8px; min-width:0; max-width:100%; padding:6px 6px 6px 8px; border:1px solid var(--border); border-radius:var(--radius); background:var(--surface); }
 .names { display:grid; gap:2px; min-width:0; } .names strong { font-size:var(--font-size-label,12px); font-weight:500; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; } .names > span { font-size:var(--font-size-caption,11px); color:var(--muted); overflow:hidden; text-overflow:ellipsis; }
 .icon-btn { width:26px; height:26px; flex:none; }
 .hint { margin-top:8px; color:var(--muted); font-size:var(--font-size-caption,11px); line-height:1.6; }
 .error { color:var(--danger); font-size:12px; margin:8px 0 0; }
</style>
