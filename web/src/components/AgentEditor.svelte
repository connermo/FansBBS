<script>
  import X from '@lucide/svelte/icons/x'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import PlugZap from '@lucide/svelte/icons/plug-zap'
  import Sparkles from '@lucide/svelte/icons/sparkles'
  import ImagePlus from '@lucide/svelte/icons/image-plus'
  import AgentAvatar from './AgentAvatar.svelte'
  import EmojiPicker from './EmojiPicker.svelte'
  import { api, uploadImage } from '../lib/api.js'
  import { agents, agentColors, agentsChanged, loadSiteModels, servicePresets } from '../lib/agents.svelte.js'
  import { link, navigate } from '../lib/router.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { untrack } from 'svelte'

  // Making an agent, or changing one of the visitor's. It is made again
  // for another, so the one it starts with is the one it edits.
  let { agentId = null } = $props()
  const editing = untrack(() => agentId)

  const example = `你是 LinuxFans 论坛的 Linux 答疑助手。
- 回答前先用工具搜索论坛里已有的讨论，引用时附上帖子链接；
- 给出命令时说明每一步的作用，提醒有风险的操作；
- 不确定的地方直说不确定，不要编造。`

  const temperatures = [
    { value: null, label: '默认' },
    { value: 0.3, label: '严谨' },
    { value: 0.7, label: '平衡' },
    { value: 1.1, label: '发散' },
  ]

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
    visibility: 'private',
    public_daily_limit: 20,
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
        if (!a.settings) throw Object.assign(new Error('只能编辑自己的 Agent'), { status: 403 })
        const set = a.settings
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
          visibility: a.visibility,
          public_daily_limit: set.public_daily_limit,
        })
        loaded = true
      })
      .catch((err) => (loadError = err))
  }

  const preview = $derived({ avatar_emoji: form.avatar_emoji, avatar_color: form.avatar_color, avatar_url: form.avatar_url })

  // An image is uploaded when picked, and kept for the agent when it is saved.
  let picker = $state()
  let uploading = $state(false)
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
    const tools = [...(form.read ? ['read'] : []), ...(form.write ? ['write'] : [])]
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
    errorText = ''
    if (!form.name.trim()) {
      errorText = '请给 Agent 起个名字'
      return
    }
    if (form.source === 'site' && !form.model_id) {
      errorText = '请选择一个模型'
      return
    }
    if (form.source === 'own' && (!form.custom_base_url.trim() || !form.custom_model.trim())) {
      errorText = '请填写接口地址和模型名'
      return
    }
    saving = true
    try {
      const a = agentId ? await api('PUT', `/api/v1/agents/${agentId}`, { body: body() }) : await api('POST', '/api/v1/agents', { body: body() })
      agentsChanged()
      toast(agentId ? '已保存' : `「${a.name}」创建好了，和它打个招呼吧`)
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

  function preset(p) {
    form.custom_base_url = p.url
    if (!form.custom_model) form.custom_model = p.model
  }
</script>

<div class="bar">
  <a class="icon-btn" href={agentId ? `/agents/${agentId}` : '/agents'} aria-label="关闭" title="关闭" onclick={link}><X size={20} /></a>
  <strong>{agentId ? '编辑 Agent' : '新建 Agent'}</strong>
</div>

<div class="scroll">
  {#if loadError}
    <div class="state">
      <p>{loadError.status === 404 ? '这个 Agent 不存在。' : loadError.message}</p>
      <a class="btn plain" href="/agents" onclick={link}>返回</a>
    </div>
  {:else if !loaded}
    <div class="content" aria-busy="true" aria-label="加载中">
      {#each [120, 90, 200] as h}<span class="skeleton block" style:height="{h}px"></span>{/each}
    </div>
  {:else}
    <form class="content" onsubmit={save} novalidate>
      <section>
        <h2>外观</h2>
        <div class="look">
          <button type="button" class="pic" title="上传图片" aria-label="上传头像图片" disabled={uploading} onclick={() => picker.click()}>
            <AgentAvatar agent={preview} size={64} />
            <span class="cover" aria-hidden="true"><ImagePlus size={18} /></span>
          </button>
          <input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden aria-label="选择头像图片" bind:this={picker} onchange={pickImage} />
          <div class="look-side">
            <div class="emoji-row">
              <button type="button" class="btn small" disabled={uploading} onclick={() => picker.click()}>{uploading ? '上传中…' : form.avatar_url ? '换一张图片' : '上传图片'}</button>
              {#if form.avatar_url}
                <button type="button" class="btn plain small" onclick={() => (form.avatar_url = '')}>不用图片</button>
              {:else}
                <span class="or muted">或</span>
                <EmojiPicker class="btn small" title="选择头像表情" onpick={(char) => (form.avatar_emoji = char)} />
                {#if form.avatar_emoji}<button type="button" class="btn plain small" onclick={() => (form.avatar_emoji = '')}>用默认</button>{/if}
              {/if}
            </div>
            {#if form.avatar_url}
              <span class="muted hint">图片会裁成圆角方形；去掉图片后用表情和底色</span>
            {:else}
              <div class="swatches" role="radiogroup" aria-label="底色">
                {#each Object.entries(agentColors).filter(([k]) => k) as [key, [bg, fg]]}
                  <button
                    type="button"
                    role="radio"
                    aria-checked={form.avatar_color === key}
                    aria-label={key}
                    class:on={form.avatar_color === key}
                    style:background={bg}
                    style:color={fg}
                    onclick={() => (form.avatar_color = key)}
                  ></button>
                {/each}
              </div>
            {/if}
          </div>
        </div>
        <label class="field">
          <span>名称</span>
          <input class="input" maxlength="32" placeholder="例如：Linux 答疑助手" bind:value={form.name} />
        </label>
        <label class="field">
          <span>简介 <em>{form.description.length}/280</em></span>
          <textarea class="input" rows="2" maxlength="280" placeholder="一两句话说明它能做什么，会显示在 Agent 名片上" bind:value={form.description}></textarea>
        </label>
      </section>

      <section>
        <h2>设定</h2>
        <div class="field">
          <span class="with-action">
            <label for="agent-prompt">提示词</label> <em>{form.system_prompt.length}/8000</em>
            {#if !form.system_prompt.trim()}<button type="button" class="btn plain small" onclick={() => (form.system_prompt = example)}><Sparkles size={13} />填入示例</button>{/if}
          </span>
          <textarea id="agent-prompt" class="input mono" rows="8" maxlength="8000" placeholder="它是谁、怎么说话、该做什么不该做什么" bind:value={form.system_prompt}></textarea>
        </div>
        <div class="field">
          <span>开场问题 <em>聊天开始前显示，点一下就发送</em></span>
          {#each form.starters as _, i}
            <div class="starter">
              <input class="input" maxlength="100" placeholder="例如：怎么查看开机慢在哪一步？" bind:value={form.starters[i]} />
              <button type="button" class="icon-btn row danger" aria-label="删除" onclick={() => form.starters.splice(i, 1)}><Trash2 size={14} /></button>
            </div>
          {/each}
          {#if form.starters.length < 4}
            <button type="button" class="btn plain small add" onclick={() => form.starters.push('')}><Plus size={14} />添加开场问题</button>
          {/if}
        </div>
        <div class="field">
          <span>回答风格</span>
          <div class="seg" role="radiogroup" aria-label="回答风格">
            {#each temperatures as t}
              <button type="button" role="radio" aria-checked={form.temperature === t.value} class:on={form.temperature === t.value} onclick={() => (form.temperature = t.value)}>{t.label}</button>
            {/each}
          </div>
        </div>
      </section>

      <section>
        <h2>模型</h2>
        <div class="choices">
          <label class="choice" class:on={form.source === 'site'} class:off={!siteModels.length}>
            <input type="radio" name="source" value="site" bind:group={form.source} disabled={!siteModels.length} />
            <strong>站点模型</strong>
            <span>{siteModels.length ? '由站点提供，消耗每天的额度' : '站点还没有配置模型'}</span>
          </label>
          <label class="choice" class:on={form.source === 'own'}>
            <input type="radio" name="source" value="own" bind:group={form.source} />
            <strong>自己的接口</strong>
            <span>填你自己的 API Key，不占站点额度</span>
          </label>
        </div>
        {#if form.source === 'site'}
          <label class="field">
            <span>模型</span>
            <select class="input" bind:value={form.model_id}>
              {#each siteModels as m}<option value={m.id}>{m.name}{m.supports_tools ? '' : '（不能用工具）'}</option>{/each}
            </select>
          </label>
        {:else}
          <div class="presets">
            {#each servicePresets as p}
              <button type="button" class="chip" class:on={form.custom_base_url === p.url} onclick={() => preset(p)}>{p.name}</button>
            {/each}
          </div>
          <label class="field">
            <span>接口地址 <em>OpenAI 兼容，到 /v1 为止</em></span>
            <input class="input" inputmode="url" placeholder="https://api.deepseek.com" bind:value={form.custom_base_url} />
          </label>
          <label class="field">
            <span>模型名</span>
            <input class="input" placeholder="deepseek-chat" bind:value={form.custom_model} />
          </label>
          <label class="field">
            <span>API Key</span>
            <input
              class="input"
              type="password"
              autocomplete="off"
              placeholder={form.custom_key_hint ? `已保存 ${form.custom_key_hint}，留空不变` : 'sk-…'}
              disabled={site && !site.keys_allowed}
              bind:value={form.custom_key}
            />
            {#if site && !site.keys_allowed}<small class="error-text">站点没有配置密钥（FANSBBS_SECRET_KEY），不能保存 API Key。</small>{/if}
            <small>Key 加密保存，任何人都看不到原文，包括你自己。</small>
          </label>
          {#if agentId}
            <div class="test">
              <button type="button" class="btn small" disabled={testing} onclick={test}><PlugZap size={14} />{testing ? '测试中…' : '测试连接'}</button>
              <small>测试的是已保存的设置</small>
              {#if tested}
                <span class:ok={tested.ok} class="result">{tested.message}{tested.ok && tested.ms ? `（${(tested.ms / 1000).toFixed(1)} 秒）` : ''}</span>
              {/if}
            </div>
          {/if}
        {/if}
      </section>

      <section>
        <h2>能力</h2>
        <label class="check">
          <input type="checkbox" bind:checked={form.read} />
          <span><strong>查阅论坛</strong>搜索知识库、浏览和阅读帖子与回复，只能看到聊天的人自己能看到的内容</span>
        </label>
        <label class="check">
          <input type="checkbox" bind:checked={form.write} />
          <span><strong>代我发帖和回复</strong>只在你和它聊天时可用；每次发布前都会请你确认，内容标注为 Agent 发布</span>
        </label>
      </section>

      {#if site?.public !== false || form.visibility === 'public'}
        <section>
          <h2>公开</h2>
          <label class="check">
            <input type="checkbox" checked={form.visibility === 'public'} onchange={(e) => (form.visibility = e.currentTarget.checked ? 'public' : 'private')} />
            <span><strong>让所有人都可以和它聊天</strong>它会出现在「发现」里。别人看不到你的提示词和接口设置，和它聊天时只能查阅、不能发帖，各自的对话只有自己能看到。</span>
          </label>
          {#if form.visibility === 'public' && form.source === 'own'}
            <label class="field narrow">
              <span>每人每天最多 <em>用的是你的 Key，请设一个上限</em></span>
              <input class="input" type="number" min="0" max="10000" bind:value={form.public_daily_limit} />
            </label>
          {:else if form.visibility === 'public'}
            <p class="muted small">别人和它聊天消耗的是他们自己的站点额度。</p>
          {/if}
        </section>
      {/if}

      <div class="foot">
        {#if errorText}<p class="error-text">{errorText}</p>{/if}
        <a class="btn" href={agentId ? `/agents/${agentId}` : '/agents'} onclick={link}>取消</a>
        <button class="btn primary" disabled={saving}>{saving ? '保存中…' : agentId ? '保存' : '创建'}</button>
      </div>
    </form>
  {/if}
</div>

<style>
  .bar {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
    height: 56px;
    padding: 0 12px;
  }

  .bar strong {
    font-size: 15px;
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

  section {
    margin-bottom: 16px;
    padding: 18px 20px 6px;
    border: 1px solid var(--border);
    border-radius: 14px;
    background: var(--surface);
  }

  h2 {
    margin-bottom: 14px;
    font-size: 14px;
    font-weight: 750;
  }

  .look {
    display: flex;
    align-items: center;
    gap: 16px;
    margin-bottom: 16px;
  }

  .pic {
    position: relative;
    display: inline-flex;
    padding: 0;
    border: 0;
    border-radius: 20px;
    background: none;
    cursor: pointer;
  }

  .pic .cover {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: 20px;
    background: rgb(0 0 0 / 38%);
    color: #fff;
    opacity: 0;
    transition: opacity 0.15s;
  }

  .pic:hover .cover,
  .pic:focus-visible .cover {
    opacity: 1;
  }

  .or {
    font-size: 12px;
  }

  .hint {
    font-size: 12px;
  }

  .look-side {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .emoji-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    font-size: 12px;
  }

  .swatches {
    display: flex;
    gap: 8px;
  }

  .swatches button {
    width: 24px;
    height: 24px;
    border: 2px solid transparent;
    border-radius: 8px;
    box-shadow: inset 0 0 0 1px rgb(0 0 0 / 8%);
    cursor: pointer;
  }

  .swatches button.on {
    border-color: currentColor;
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
    font-size: 13px;
    font-weight: 600;
  }

  .field em {
    color: var(--muted);
    font-size: 11.5px;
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
    font-size: 11.5px;
  }

  .mono {
    font-family: var(--mono);
    font-size: 12.5px;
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
    font-size: 12.5px;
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
    font-size: 13.5px;
  }

  .choice span {
    color: var(--muted);
    font-size: 12px;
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
    font-size: 12px;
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
    font-size: 12px;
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
    font-size: 12.5px;
    line-height: 1.6;
  }

  .check strong {
    display: block;
    color: var(--text);
    font-size: 13.5px;
  }

  .narrow {
    max-width: 260px;
  }

  .small {
    margin-bottom: 14px;
    font-size: 12px;
  }

  .foot {
    position: sticky;
    bottom: 0;
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
    padding: 12px 0 16px;
    background: linear-gradient(to bottom, transparent, var(--bg) 30%);
  }

  .foot .error-text {
    margin-right: auto;
    font-size: 13px;
  }

  @media (max-width: 767px) {
    .content {
      padding: 4px 12px 0;
    }

    section {
      padding: 16px 14px 4px;
    }

    .choices {
      grid-template-columns: 1fr;
    }
  }
</style>
