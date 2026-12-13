<script>
  import { tr } from '../lib/i18n.svelte.js'
  import X from '@lucide/svelte/icons/x'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import PlugZap from '@lucide/svelte/icons/plug-zap'
  import Sparkles from '@lucide/svelte/icons/sparkles'
  import AgentAvatar from './AgentAvatar.svelte'
  import AvatarPicker from './AvatarPicker.svelte'
  import { api, uploadImage } from '../lib/api.js'
  import { agents, agentsChanged, loadSiteModels, servicePresets } from '../lib/agents.svelte.js'
  import { link, navigate } from '../lib/router.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { untrack } from 'svelte'
  import { isAdmin, moderatesAny } from '../lib/session.svelte.js'
  import { forums } from '../lib/feed.svelte.js'

  // Making an agent, or changing one of the visitor's. It is made again
  // for another, so the one it starts with is the one it edits. siteAgent
  // makes one of the site's own, which administrators look after.
  let { agentId = null, siteAgent = false } = $props()
  const editing = untrack(() => agentId)
  let isSite = $state(untrack(() => siteAgent && !agentId))

  const example = $derived(tr('你是 FansBBS 论坛的答疑助手。\n- 回答前先用工具搜索论坛里已有的讨论，引用时附上帖子链接；\n- 给出命令时说明每一步的作用，提醒有风险的操作；\n- 不确定的地方直说不确定，不要编造。'))

  const temperatures = $derived([
    { value: null, label: tr('默认') },
    { value: 0.3, label: tr('严谨') },
    { value: 0.7, label: tr('平衡') },
    { value: 1.1, label: tr('发散') },
  ])

  let form = $state({
    name: '',
    avatar_emoji: '',
    avatar_color: 'green',
    avatar_url: '',
    description: '',
    system_prompt: '',
    starters: [],
    source: 'site',
    model_id: null,
    custom_base_url: '',
    custom_model: '',
    custom_key: '',
    custom_key_hint: '',
    temperature: null,
    read: true,
    write: false,
    edit: false,
    moderate: false,
    messages: false,
    admin: false,
    web: true,
    visibility: 'private',
    public_daily_limit: 20,
    forum_ids: [],
  })
  let loaded = $state(!editing)
  let loadError = $state(null)
  let saving = $state(false)
  let errorText = $state('')
  let testing = $state(false)
  let tested = $state(null)
  let site = $state(agents.site)

  loadSiteModels().then((s) => {
    site = s
    if (!editing && s?.items?.length && form.model_id === null) form.model_id = s.items[0].id
    if (!editing && !s?.items?.length) form.source = 'own'
  })

  if (editing) {
    api('GET', `/api/v1/agents/${editing}`)
      .then((a) => {
        if (!a.settings) throw Object.assign(new Error(tr('只能编辑自己的 Agent')), { status: 403 })
        const set = a.settings
        isSite = a.site
        Object.assign(form, {
          name: a.name,
          avatar_emoji: a.avatar_emoji,
          avatar_color: a.avatar_color,
          avatar_url: a.avatar_url ?? '',
          description: a.description,
          system_prompt: set.system_prompt,
          starters: [...(a.starters ?? [])],
          source: set.model_id ? 'site' : 'own',
          model_id: set.model_id ?? null,
          custom_base_url: set.custom_base_url ?? '',
          custom_model: set.custom_model ?? '',
          custom_key_hint: set.custom_key_hint ?? '',
          temperature: set.temperature ?? null,
          read: set.tools.includes('read'),
          write: set.tools.includes('write'),
          edit: set.tools.includes('edit'),
          moderate: set.tools.includes('moderate'),
          messages: set.tools.includes('messages'),
          admin: set.tools.includes('admin'),
          web: set.tools.includes('web'),
          visibility: a.visibility,
          public_daily_limit: set.public_daily_limit,
          forum_ids: [...(set.forum_ids ?? [])],
        })
        loaded = true
      })
      .catch((err) => (loadError = err))
  }

  const preview = $derived({ avatar_emoji: form.avatar_emoji, avatar_color: form.avatar_color, avatar_url: form.avatar_url })

  // An image is uploaded when picked, and kept for the agent when it is saved.
  let picker = $state()
  let uploading = $state(false)
  let avatarOpen = $state(false)
  async function chooseAvatar(file) {
    uploading = true
    try {
      form.avatar_url = (await uploadImage(file)).path
    } finally { uploading = false }
  }
  async function pickImage(event) {
    const file = event.currentTarget.files[0]
    event.currentTarget.value = ''
    if (!file) return
    uploading = true
    errorText = ''
    try {
      form.avatar_url = (await uploadImage(file)).path
    } catch (err) {
      errorText = err.message
    } finally {
      uploading = false
    }
  }
  const siteModels = $derived(site?.items ?? [])

  function body() {
    const tools = ['read', 'write', 'edit', 'moderate', 'messages', 'admin', 'web'].filter((k) => form[k])
    const b = {
      name: form.name.trim(),
      avatar_emoji: form.avatar_emoji,
      avatar_color: form.avatar_color,
      avatar_url: form.avatar_url,
      description: form.description.trim(),
      system_prompt: form.system_prompt.trim(),
      starters: form.starters.map((s) => s.trim()).filter(Boolean),
      tools,
      visibility: form.visibility,
      public_daily_limit: Number(form.public_daily_limit) || 0,
    }
    if (form.temperature !== null) b.temperature = form.temperature
    if (isSite) {
      b.site = true
      b.forum_ids = form.forum_ids
      b.tools = tools.filter((t) => t !== 'admin')
      b.model_id = form.model_id
      return b
    }
    if (form.source === 'site') b.model_id = form.model_id
    else {
      b.custom_base_url = form.custom_base_url.trim()
      b.custom_model = form.custom_model.trim()
      if (form.custom_key.trim()) b.custom_key = form.custom_key.trim()
    }
    return b
  }

  async function save(event) {
    event.preventDefault()
    if (uploading || saving) return
    errorText = ''
    if (!form.name.trim()) {
      errorText = tr('请给 Agent 起个名字')
      return
    }
    if ((form.source === 'site' || isSite) && !form.model_id) {
      errorText = tr('请选择一个模型')
      return
    }
    if (!isSite && form.source === 'own' && (!form.custom_base_url.trim() || !form.custom_model.trim())) {
      errorText = tr('请填写接口地址和模型名')
      return
    }
    saving = true
    try {
      const a = agentId ? await api('PUT', `/api/v1/agents/${agentId}`, { body: body() }) : await api('POST', '/api/v1/agents', { body: body() })
      agentsChanged()
      toast(agentId ? tr('已保存') : tr('「{0}」创建好了，和它打个招呼吧', a.name))
      navigate(`/agents/${a.id}`)
    } catch (err) {
      errorText = err.message
    } finally {
      saving = false
    }
  }

  async function test() {
    testing = true
    tested = null
    try {
      tested = await api('POST', `/api/v1/agents/${agentId}/test`)
    } catch (err) {
      tested = { ok: false, message: err.message }
    } finally {
      testing = false
    }
  }

  // The forums a site agent may be given: those at the top, with those
  // under each, which it moderates with them.
  const forumChoices = $derived(forums.items.filter((f) => !f.parent_id).map((f) => ({ ...f, children: forums.items.filter((c) => c.parent_id === f.id) })))
  function toggleForum(id, on) {
    form.forum_ids = on ? [...form.forum_ids, id] : form.forum_ids.filter((x) => x !== id)
  }

  function preset(p) {
    form.custom_base_url = p.url
    if (!form.custom_model) form.custom_model = p.model
  }
</script>

<div class="bar">
  <a class="icon-btn" href={agentId ? `/agents/${agentId}` : '/agents'} aria-label={tr('关闭')} title={tr('关闭')} onclick={link}><X size={20} /></a>
  <strong>{agentId ? (isSite ? tr('编辑站点 Agent') : tr('编辑 Agent')) : isSite ? tr('新建站点 Agent') : tr('新建 Agent')}</strong>
</div>

<div class="scroll">
  {#if loadError}
    <div class="state">
      <p>{loadError.status === 404 ? tr('这个 Agent 不存在。') : loadError.message}</p>
      <a class="btn plain" href="/agents" onclick={link}>{tr('返回')}</a>
    </div>
  {:else if !loaded}
    <div class="content" aria-busy="true" aria-label={tr('加载中')}>
      {#each [120, 90, 200] as h}<span class="skeleton block" style:height="{h}px"></span>{/each}
    </div>
  {:else}
    <form class="content" id="agent-form" onsubmit={save} novalidate>
      {#if isSite}
        <p class="site-note">{tr('站点 Agent 属于站点自己，不属于任何个人：以「站务」账号的名义发帖和处理帖子，所有管理员都能修改它、和它对话、确认它要做的事，它的定时任务也由管理员们共同查看。只能用站点模型，用量不计入任何人的额度。')}</p>
      {/if}
      <section>
        <h2>{tr('外观')}</h2>
        <div class="look">
          <button type="button" class="avatar-picker" aria-label={tr('更换 Agent 头像')} title={tr('选择头像')} disabled={uploading || saving} onclick={() => (avatarOpen = true)}><AgentAvatar agent={preview} size={64} /></button>
          <div>
            <div class="buttons">
              <button type="button" class="btn small" disabled={uploading || saving} onclick={() => (avatarOpen = true)}>{tr('选择头像')}</button>
              <button type="button" class="btn small" disabled={uploading} onclick={() => picker.click()}>{uploading ? tr('处理中…') : tr('上传头像')}</button>
              {#if form.avatar_url}
                <button type="button" class="btn plain small" disabled={uploading} onclick={() => (form.avatar_url = '')}>{tr('恢复默认')}</button>
              {/if}
            </div>
            <p class="muted">{tr('PNG、JPEG、GIF 或 WebP，不超过 5 MB，建议用方形图片。')}</p>
          </div>
          <input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden aria-label={tr('选择头像图片')} bind:this={picker} onchange={pickImage} />
        </div>
        <label class="field">
          <span>{tr('名称')}</span>
          <input class="input" maxlength="32" placeholder={tr('例如：Linux 答疑助手')} bind:value={form.name} />
        </label>
        <label class="field">
          <span>{tr('简介')} <em>{form.description.length}/280</em></span>
          <textarea class="input" rows="2" maxlength="280" placeholder={tr('一两句话说明它能做什么，会显示在 Agent 名片上')} bind:value={form.description}></textarea>
        </label>
      </section>

      <section>
        <h2>{tr('设定')}</h2>
        <div class="field">
          <span class="with-action">
            <label for="agent-prompt">{tr('提示词')}</label> <em>{form.system_prompt.length}/8000</em>
            {#if !form.system_prompt.trim()}<button type="button" class="btn plain small" onclick={() => (form.system_prompt = example)}><Sparkles size={13} />{tr('填入示例')}</button>{/if}
          </span>
          <textarea id="agent-prompt" class="input mono" rows="8" maxlength="8000" placeholder={tr('它是谁、怎么说话、该做什么不该做什么')} bind:value={form.system_prompt}></textarea>
        </div>
        <div class="field">
          <span>{tr('开场问题')} <em>{tr('聊天开始前显示，点一下就发送')}</em></span>
          {#each form.starters as _, i}
            <div class="starter">
              <input class="input" maxlength="100" placeholder={tr('例如：怎么查看开机慢在哪一步？')} bind:value={form.starters[i]} />
              <button type="button" class="icon-btn row danger" aria-label={tr('删除')} onclick={() => form.starters.splice(i, 1)}><Trash2 size={14} /></button>
            </div>
          {/each}
          {#if form.starters.length < 4}
            <button type="button" class="btn plain small add" onclick={() => form.starters.push('')}><Plus size={14} />{tr('添加开场问题')}</button>
          {/if}
        </div>
        <div class="field">
          <span>{tr('回答风格')}</span>
          <div class="seg" role="radiogroup" aria-label={tr('回答风格')}>
            {#each temperatures as t}
              <button type="button" role="radio" aria-checked={form.temperature === t.value} class:on={form.temperature === t.value} onclick={() => (form.temperature = t.value)}>{t.label}</button>
            {/each}
          </div>
        </div>
      </section>

      <section>
        <h2>{tr('模型')}</h2>
        {#if isSite}
          <label class="field">
            <span>{tr('模型')}</span>
            <select class="input" bind:value={form.model_id}>
              {#each siteModels as m}<option value={m.id}>{m.name}{m.supports_tools ? '' : tr('（不能用工具）')}</option>{/each}
            </select>
            {#if !siteModels.length}<small class="error-text">{tr('站点还没有配置模型，先在后台「托管 Agent」页添加一个。')}</small>{/if}
          </label>
        {:else}
        <div class="choices">
          <label class="choice" class:on={form.source === 'site'} class:off={!siteModels.length}>
            <input type="radio" name="source" value="site" bind:group={form.source} disabled={!siteModels.length} />
            <strong>{tr('站点模型')}</strong>
            <span>{siteModels.length ? tr('由站点提供，消耗每天的额度') : tr('站点还没有配置模型')}</span>
          </label>
          <label class="choice" class:on={form.source === 'own'}>
            <input type="radio" name="source" value="own" bind:group={form.source} />
            <strong>{tr('自己的接口')}</strong>
            <span>{tr('填你自己的 API Key，不占站点额度')}</span>
          </label>
        </div>
        {#if form.source === 'site'}
          <label class="field">
            <span>{tr('模型')}</span>
            <select class="input" bind:value={form.model_id}>
              {#each siteModels as m}<option value={m.id}>{m.name}{m.supports_tools ? '' : tr('（不能用工具）')}</option>{/each}
            </select>
          </label>
        {:else}
          <div class="presets">
            {#each servicePresets as p}
              <button type="button" class="chip" class:on={form.custom_base_url === p.url} onclick={() => preset(p)}>{p.name}</button>
            {/each}
          </div>
          <label class="field">
            <span>{tr('接口地址')} <em>{tr('OpenAI 兼容，到 /v1 为止')}</em></span>
            <input class="input" inputmode="url" placeholder="https://api.deepseek.com" bind:value={form.custom_base_url} />
          </label>
          <label class="field">
            <span>{tr('模型名')}</span>
            <input class="input" placeholder="deepseek-chat" bind:value={form.custom_model} />
          </label>
          <label class="field">
            <span>API Key</span>
            <input
              class="input"
              type="password"
              autocomplete="off"
              placeholder={form.custom_key_hint ? tr('已保存 {0}，留空不变', form.custom_key_hint) : 'sk-…'}
              disabled={site && !site.keys_allowed}
              bind:value={form.custom_key}
            />
            {#if site && !site.keys_allowed}<small class="error-text">{tr('站点没有配置密钥（FANSBBS_SECRET_KEY），不能保存 API Key。')}</small>{/if}
            <small>{tr('Key 加密保存，任何人都看不到原文，包括你自己。')}</small>
          </label>
          {#if agentId}
            <div class="test">
              <button type="button" class="btn small" disabled={testing} onclick={test}><PlugZap size={14} />{testing ? tr('测试中…') : tr('测试连接')}</button>
              <small>{tr('测试的是已保存的设置')}</small>
              {#if tested}
                <span class:ok={tested.ok} class="result">{tested.message}{tested.ok && tested.ms ? tr('（{0} 秒）', (tested.ms / 1000).toFixed(1)) : ''}</span>
              {/if}
            </div>
          {/if}
        {/if}
        {/if}
      </section>

      {#if isSite}
        <section>
          <h2>{tr('分管版块')}</h2>
          <p class="hint">{tr('它在这些版块（连同其下的子版块）里有版主权限：开启「版务」后可以置顶、加精、移动、锁定、隐藏帖子。别的版块里它和普通会员一样。')}</p>
          <div class="forum-picks">
            {#each forumChoices as f (f.id)}
              <label class="check">
                <input type="checkbox" checked={form.forum_ids.includes(f.id)} onchange={(e) => toggleForum(f.id, e.currentTarget.checked)} />
                <span><strong>{f.name}</strong>{#if f.children.length}<small class="muted">{tr('含')} {f.children.map((c) => c.name).join(tr('、|list'))}</small>{/if}</span>
              </label>
            {/each}
          </div>
        </section>
      {/if}

      <section>
        <h2>{tr('能力')}</h2>
        <label class="check">
          <input type="checkbox" bind:checked={form.read} />
          <span><strong>{tr('查阅论坛')}</strong>{tr('搜索知识库、浏览和阅读帖子与回复，只能看到聊天的人自己能看到的内容')}</span>
        </label>
        {#if site?.web !== false || form.web}
          <label class="check">
            <input type="checkbox" bind:checked={form.web} />
            <span>
              <strong>{tr('联网')}</strong>{site?.web_search === false ? tr('阅读对话里给它的网页') : tr('搜索网上的新闻和资料，打开网页阅读')}{tr('；回答时注明来源，每一步查了什么都会显示在对话里')}{#if site?.web === false}{tr('（本站目前关闭了联网）')}{/if}
            </span>
          </label>
        {/if}
        {#if isSite}
          <p class="hint">{tr('下面这些以「站务」的名义去做，只在管理员和它聊天、或它跑定时任务时可用；除了读私信，每次动手前都会请管理员确认。')}</p>
        {:else}
          <p class="hint">{tr('下面这些以你的名义去做，只在你自己和它聊天时可用，用的是你自己的权限；除了读私信，每次动手前都会请你确认。')}</p>
        {/if}
        <label class="check">
          <input type="checkbox" bind:checked={form.write} />
          <span><strong>{isSite ? tr('发帖和回复') : tr('代我发帖和回复')}</strong>{isSite ? tr('也可以关注帖子') : tr('也可以替你关注帖子、回复或处理分配给你的待办')}{tr('；内容标注为 Agent 发布')}</span>
        </label>
        <label class="check">
          <input type="checkbox" bind:checked={form.edit} />
          <span><strong>{isSite ? tr('修改和删除站务发的内容') : tr('修改和删除我发的内容')}</strong>{tr('帖子的标题、正文、标签，以及回复')}</span>
        </label>
        {#if isSite || moderatesAny() || form.moderate}
          <label class="check">
            <input type="checkbox" bind:checked={form.moderate} />
            <span><strong>{tr('版务')}</strong>{isSite ? tr('在分管的版块里置顶、加精、移动、关闭、锁定、隐藏帖子，修改或删除别人的帖子和回复') : tr('在你管理的版块里置顶、加精、移动、关闭、锁定、隐藏帖子，修改或删除别人的帖子和回复')}</span>
          </label>
        {/if}
        <label class="check">
          <input type="checkbox" bind:checked={form.messages} />
          <span><strong>{tr('私信')}</strong>{isSite ? tr('读站务收到的私信，以站务的名义回复或发起私信') : tr('读你的私信，替你回复或发起私信')}{tr('；私信内容会出现在')}{isSite ? '' : tr('你和')}{tr('它的对话里')}</span>
        </label>
        {#if !isSite && (isAdmin() || form.admin)}
          <label class="check">
            <input type="checkbox" bind:checked={form.admin} />
            <span><strong>{tr('管理版块')}</strong>{tr('新建版块和版块组，修改版块的名称、简介、分组、图标和排序')}</span>
          </label>
        {/if}
      </section>

      {#if site?.public !== false || form.visibility === 'public'}
        <section>
          <h2>{tr('公开')}</h2>
          <label class="check">
            <input type="checkbox" checked={form.visibility === 'public'} onchange={(e) => (form.visibility = e.currentTarget.checked ? 'public' : 'private')} />
            <span><strong>{tr('让所有人都可以和它聊天')}</strong>{tr('它会出现在「发现」里。别人看不到提示词和接口设置，和它聊天时只能查阅、不能发帖，各自的对话只有自己能看到。')}</span>
          </label>
          {#if form.visibility === 'public' && form.source === 'own' && !isSite}
            <label class="field narrow">
              <span>{tr('每人每天最多')} <em>{tr('用的是你的 Key，请设一个上限')}</em></span>
              <input class="input" type="number" min="0" max="10000" bind:value={form.public_daily_limit} />
            </label>
          {:else if form.visibility === 'public'}
            <p class="muted small">{tr('别人和它聊天消耗的是他们自己的站点额度。')}</p>
          {/if}
        </section>
      {/if}

    </form>
  {/if}
</div>

<!-- The buttons stay under the form, which scrolls above them. -->
{#if loaded && !loadError}
  <div class="foot">
    <div class="foot-inner">
      {#if errorText}<p class="error-text" role="alert">{errorText}</p>{/if}
      <a class="btn" href={agentId ? `/agents/${agentId}` : '/agents'} onclick={link}>{tr('取消')}</a>
      <button class="btn primary" form="agent-form" disabled={saving || uploading}>{saving ? tr('保存中…') : agentId ? tr('保存') : tr('创建')}</button>
    </div>
  </div>
{/if}

<style>
  .avatar-picker { display: inline-flex; flex: none; padding: 0; border: 0; border-radius: 50%; background: none; cursor: pointer; }
  .avatar-picker:hover { outline: 3px solid var(--border-hover); outline-offset: 3px; }

  .bar {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    height: 56px;
    padding: 0 12px;
  }

  .bar strong {
    font-size: var(--font-size-body, 15px);
  }

  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .content {
    max-width: 640px;
    margin: 0 auto;
    padding: 4px 40px 0;
  }

  .skeleton.block {
    display: block;
    margin-bottom: 16px;
    border-radius: 12px;
  }

  .site-note {
    margin-bottom: 16px;
    padding: 12px 16px;
    border-radius: 12px;
    background: var(--accent-soft);
    font-size: var(--font-size-secondary, 13px);
    line-height: 1.6;
  }

  .forum-picks {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
    gap: 0 12px;
  }

  .forum-picks small {
    display: block;
    font-size: var(--font-size-secondary, 12px);
  }

  section {
    margin-bottom: 16px;
    padding: 18px 20px 6px;
    border: 1px solid var(--border);
    border-radius: 14px;
    background: var(--surface);
  }

  h2 {
    margin-bottom: 14px;
    font-size: var(--font-size-body, 14px);
    font-weight: 750;
  }

  .look {
    display: flex;
    align-items: center;
    gap: 16px;
    margin-bottom: 20px;
  }

  .look p {
    margin-top: 6px;
    font-size: var(--font-size-secondary, 12px);
  }

  .buttons {
    display: flex;
    gap: 8px;
  }

  .field {
    display: block;
    margin-bottom: 14px;
  }

  .field > span {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin-bottom: 5px;
    font-size: var(--font-size-secondary, 13px);
    font-weight: 600;
  }

  .field em {
    color: var(--muted);
    font-size: var(--font-size-caption, 11.5px);
    font-style: normal;
    font-weight: 400;
  }

  .with-action .btn {
    margin-left: auto;
  }

  .field small {
    display: block;
    margin-top: 4px;
    color: var(--muted);
    font-size: var(--font-size-caption, 11.5px);
  }

  .mono {
    font-family: var(--mono);
    font-size: var(--font-size-secondary, 12.5px);
  }

  .starter {
    display: flex;
    gap: 4px;
    margin-bottom: 6px;
  }

  .add {
    margin-top: 2px;
  }

  .seg {
    display: inline-flex;
    padding: 3px;
    border-radius: 9px;
    background: var(--tint);
  }

  .seg button {
    padding: 4px 14px;
    border: 0;
    border-radius: 7px;
    background: none;
    color: var(--muted);
    font: inherit;
    font-size: var(--font-size-secondary, 12.5px);
    cursor: pointer;
  }

  .seg button.on {
    background: var(--surface);
    box-shadow: 0 1px 3px rgb(0 0 0 / 12%);
    color: var(--text);
    font-weight: 600;
  }

  .choices {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
    margin-bottom: 14px;
  }

  .choice {
    /* The radio inside stays in the card, so that focusing it does not
       scroll the form to wherever it would otherwise be. */
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: 12px;
    cursor: pointer;
  }

  .choice input {
    position: absolute;
    top: 0;
    left: 0;
    margin: 0;
    opacity: 0;
    pointer-events: none;
  }

  .choice.on {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-soft);
  }

  .choice.off {
    opacity: 0.55;
    cursor: default;
  }

  .choice:focus-within {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }

  .choice strong {
    font-size: var(--font-size-secondary, 13.5px);
  }

  .choice span {
    color: var(--muted);
    font-size: var(--font-size-secondary, 12px);
  }

  .presets {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 12px;
  }

  .chip {
    padding: 3px 11px;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: var(--font-size-secondary, 12px);
    cursor: pointer;
  }

  .chip.on {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--accent);
  }

  .test {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-bottom: 14px;
    font-size: var(--font-size-secondary, 12px);
  }

  .test small {
    color: var(--muted);
  }

  .result {
    color: var(--danger);
  }

  .result.ok {
    color: var(--accent);
  }

  .check {
    display: flex;
    gap: 10px;
    margin-bottom: 14px;
    cursor: pointer;
  }

  .check input {
    flex: none;
    margin-top: 3px;
    accent-color: var(--accent);
  }

  .check span {
    color: var(--muted);
    font-size: var(--font-size-secondary, 12.5px);
    line-height: 1.6;
  }

  .check strong {
    display: block;
    color: var(--text);
    font-size: var(--font-size-secondary, 13.5px);
  }

  .hint {
    margin: 20px 0 12px;
    padding-top: 14px;
    border-top: 1px solid var(--border);
    color: var(--muted);
    font-size: var(--font-size-secondary, 12.5px);
  }

  .narrow {
    max-width: 260px;
  }

  .small {
    margin-bottom: 14px;
    font-size: var(--font-size-secondary, 12px);
  }

  .content {
    padding-bottom: 8px;
  }

  .foot {
    flex: none;
    border-top: 1px solid var(--border);
    background: var(--bg);
  }

  .foot-inner {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
    max-width: 640px;
    margin: 0 auto;
    padding: 10px 40px;
  }

  .foot .error-text {
    margin-right: auto;
    font-size: var(--font-size-secondary, 13px);
  }

  @media (max-width: 767px) {
    .content {
      padding: 4px 12px 8px;
    }

    .foot-inner {
      padding: 10px 12px;
    }

    section {
      padding: 16px 14px 4px;
    }

    .choices {
      grid-template-columns: 1fr;
    }
  }
</style>

<AvatarPicker bind:open={avatarOpen} onchoose={chooseAvatar} onupload={() => picker.click()} />
