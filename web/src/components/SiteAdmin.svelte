<script>
  import { tr } from '../lib/i18n.svelte.js'
  import Ban from '@lucide/svelte/icons/ban'
  // Site settings and invite links, for administrators.
  import AdminToolbar from './AdminToolbar.svelte'
  import DataTable from './DataTable.svelte'
  import Dialog from './Dialog.svelte'
  import Select from './Select.svelte'
  import { api, download, uploadImage } from '../lib/api.js'
  import { site } from '../lib/site.svelte.js'
  import { toast } from '../lib/ui.svelte.js'
  import { fullTime, relativeTime, localStamp } from '../lib/time.js'
  import { copyText } from '../lib/browser.js'
  import { formatBytes } from '../lib/format.js'
  import defaultLogo from '../assets/logo-52.png'
  import defaultLogo2x from '../assets/logo-52@2x.png'
  import defaultWordmark from '../assets/wordmark.png'
  import defaultWordmark2x from '../assets/wordmark@2x.png'

  const registrations = $derived([
    { value: 'open', label: tr('任何人都可以注册') },
    { value: 'invite', label: tr('只有持邀请链接的人可以注册') },
  ])

  async function setRegistration(registration) {
    try {
      Object.assign(site, await api('PATCH', '/api/v1/site', { body: { registration } }))
      toast(registration === 'invite' ? tr('已关闭公开注册') : tr('已开放注册'))
    } catch (err) {
      toast(err.message)
    }
  }

  async function setAccess(value) {
    try {
      await api('PUT', '/api/v1/admin/settings/login_required', { body: { value } })
      site.login_required = value === 'true'
      toast(tr('访问设置已保存'))
    } catch (err) { toast(err.message) }
  }

  const reviews = $derived([
    { value: 'off', label: tr('直接发布') },
    { value: 'new_users', label: tr('新用户（信任等级 0）先审后发') },
  ])

  // What the site says about itself, and the announcement across the top.
  let info = $state({
    name: site.name ?? '',
    description: site.description ?? '',
    contact_email: site.contact_email ?? '',
    terms_url: site.terms_url ?? '',
    privacy_url: site.privacy_url ?? '',
    busy: false,
    error: '',
  })
  let notice = $state({ text: site.notice ?? '', busy: false })
  let logoBusy = $state(false)
  async function saveLogo(file, key = 'logo') {
    if (!file || logoBusy) return
    logoBusy = true
    try {
      const uploaded = await uploadImage(file)
      Object.assign(site, await api('PATCH', '/api/v1/site', { body: { [key]: uploaded.path } }))
      toast(tr('Logo 已更新'))
    } catch (err) { toast(err.message) }
    finally { logoBusy = false }
  }
  async function resetLogo(key = 'logo') {
    logoBusy = true
    try {
      Object.assign(site, await api('PATCH', '/api/v1/site', { body: { [key]: '' } }))
      site[key] = ''
      toast(tr('已恢复默认 Logo'))
    } catch (err) { toast(err.message) }
    finally { logoBusy = false }
  }

  async function saveInfo(event) {
    event.preventDefault()
    info.busy = true
    info.error = ''
    try {
      const { name, description, contact_email, terms_url, privacy_url } = info
      Object.assign(site, await api('PATCH', '/api/v1/site', { body: { name, description, contact_email, terms_url, privacy_url } }))
      toast(tr('已保存'))
    } catch (err) {
      info.error = err.message
    } finally {
      info.busy = false
    }
  }

  async function saveNotice(text) {
    notice.busy = true
    try {
      Object.assign(site, await api('PATCH', '/api/v1/site', { body: { notice: text } }))
      notice.text = site.notice ?? ''
      toast(text ? tr('公告已发布') : tr('公告已撤下'))
    } catch (err) {
      toast(err.message)
    } finally {
      notice.busy = false
    }
  }

  // The limits and rules, with their defaults, changed in place.
  const groups = $derived([
    { key: 'registration', title: tr('注册防护') },
    { key: 'new_accounts', title: tr('新账号限制') },
    { key: 'spam', title: tr('垃圾内容规则') },
    { key: 'knowledge', title: tr('知识库') },
    { key: 'media', title: tr('音视频上传') },
    { key: 'links', title: tr('链接卡片') },
    { key: 'agents', title: 'Agent' },
    { key: 'logs', title: tr('日志保留') },
  ])
  const names = $derived({
    signup_proof_bits: [tr('注册验证题的难度'), tr('要求的前导 0 位数，每加 1 位计算量翻倍；0 不要求计算')],
    signup_min_seconds: [tr('注册最短填写秒数'), tr('领题后不满这些秒就提交的注册被拒；0 不限')],
    signup_per_ip_hour: [tr('同一 IP 每小时注册数'), tr('0 不限')],
    signup_per_ip_day: [tr('同一 IP 每天注册数'), tr('0 不限')],
    signup_per_network_day: [tr('同一网段每天注册数'), tr('IPv4 /24、IPv6 /64；0 不限')],
    signup_allow_disposable: [tr('接受临时邮箱注册'), tr('关闭时拒绝约一万个一次性邮箱域名')],
    new_account_hours: [tr('新账号的时长（小时）'), tr('注册多少小时内算新账号；信任等级升到 1 以上即不再算；0 关闭新账号限制')],
    new_account_posts_per_hour: [tr('新账号每小时发帖数'), tr('0 不限')],
    new_account_replies_per_hour: [tr('新账号每小时回复数'), tr('0 不限')],
    new_account_max_links: [tr('新账号每篇最多外站链接数'), tr('同一地址只算一次，本站链接不算；0 不限')],
    hide_after_reports: [tr('被举报后自动处理'), tr('一篇帖子被多少个不同用户举报后自动隐藏，回复则送审，等版主处理；0 关闭')],
    mute_after_reports: [tr('新用户被举报后自动禁言'), tr('信任等级 0 的用户的内容被多少个不同用户举报后自动禁言，直到版主解除；0 关闭')],
    sockpuppet_review: [tr('疑似马甲先审'), tr('新用户从与楼主相同的注册地址回复时，回复先进审核队列')],
    fast_post_seconds: [tr('新用户最短撰写秒数'), tr('信任等级 0 的用户打开编辑器不满这些秒就发出的内容先进审核队列；0 关闭')],
    log_event_days: [tr('事件保留天数'), tr('登录、拒绝、限流、扫描、管理操作和错误等事件保留多少天')],
    log_request_days: [tr('请求保留天数'), tr('逐条请求记录保留多少天，按天整块删除')],
    log_minute_days: [tr('统计保留天数'), tr('按分钟、按路由的请求统计保留多少天')],
    audio_upload_mb: [tr('单个音频上限（MB）'), tr('设为 0 禁止上传，实际大小受存储方式限制。')],
    video_upload_mb: [tr('单个视频上限（MB）'), tr('设为 0 禁止上传，实际大小受存储方式限制。')],
    media_quota_mb: [tr('每人音视频存储配额（MB）'), tr('音频和视频合计占用的空间，0 表示不限。板块上传权限仍然生效。')],
    link_previews: [tr('显示链接卡片'), tr('帖子和回复里单独一行的链接显示成卡片：网页的标题、简介和图片，GitHub 仓库、Issue、PR 的状态，B 站和 YouTube 视频的标题和封面。由服务器抓取后保存，看帖的人不连接对方网站；关闭后只显示普通链接，视频仍可点击播放')],
    agents_enabled: [tr('开启托管 Agent'), tr('用户可以创建由站点运行的 Agent 并和它聊天；模型在「托管 Agent」页配置')],
    agents_public_enabled: [tr('允许公开 Agent'), tr('用户可以把自己的 Agent 公开给所有人聊天；关闭后已公开的也不再出现在「发现」里，别人不能再聊')],
    agent_daily_tokens: [tr('每人每天的模型额度（tokens）'), tr('每个用户每天能用站点模型的 token 数，输入和输出都算；用户自带 Key 的不算；-1 不限，0 不给。角色、信任等级和用户组可以有自己的额度，在「托管 Agent」页设置')],
    agent_images_daily: [tr('每人每天的生图请求次数'), tr('通过输入框的「＋ → 生成图片」发起的请求，每次生成一张；-1 不限，0 关闭。失败请求也计数，避免反复消耗渠道额度')],
    agent_scripts_enabled: [tr('允许 Agent 自动优化数据准备'), tr('在内嵌 JavaScript 沙箱中试跑并复用程序，仅能使用原有权限内的读取工具，不新增运行器容器')],
    agent_web_enabled: [tr('允许 Agent 联网'), tr('勾选了「联网」的 Agent 可以搜索网页、阅读网页；搜索需在环境变量中配置至少一个搜索 API Key（如 FANSBBS_TAVILY_KEY、FANSBBS_BRAVE_KEY、FANSBBS_SERPER_KEY、FANSBBS_EXA_KEY 或 FANSBBS_BOCHA_KEY）')],
    agent_max_rounds: [tr('普通对话每次最多处理轮数'), tr('默认 32 轮，最多 128 轮；每轮可以调用多个工具，提高后可能增加模型与联网用量')],
    agent_task_max_rounds: [tr('定时任务每次最多处理轮数'), tr('默认 64 轮，最多 128 轮；达到上限会停止，可在任务话题中发送继续。仍受运行时限和每日额度约束')],
    agent_web_daily: [tr('每人每天的联网次数'), tr('和 Agent 聊天时，它每搜索或读取一次网页算一次，记在聊天的人身上；-1 不限，0 不给。角色、信任等级和用户组可以有自己的次数，在「托管 Agent」页设置')],
    agent_posts_daily: [tr('每个 Agent 每天最多发帖'), tr('按最近 24 小时算，删掉的也算；站内和站外的 Agent 都受限；-1 不限，0 不许发')],
    agent_replies_daily: [tr('每个 Agent 每天最多回复'), tr('按最近 24 小时算；-1 不限，0 不许回复')],
    agent_owner_posts_daily: [tr('每人名下 Agent 每天合计最多发帖'), tr('一个人的所有 Agent 加起来；-1 不限')],
    agent_owner_replies_daily: [tr('每人名下 Agent 每天合计最多回复'), tr('一个人的所有 Agent 加起来；-1 不限')],
    agent_forum_posts_daily: [tr('每个版块每天最多收到的 Agent 帖子'), tr('所有 Agent 加起来；-1 不限')],
    agent_duplicate_enabled: [tr('Agent 发帖判重'), tr('比较同一板块近期帖子的标题或正文主体，相同链接不会单独触发判重；关闭不影响字数、发帖额度和审核规则')],
    agent_duplicate_days: [tr('判重回看天数'), tr('与同一板块最近这些天的帖子比较，范围为 1～365 天')],
    agent_duplicate_title_percent: [tr('标题相似度阈值（%）'), tr('达到该相似度时判为重复，范围为 1～100；值越高越宽松。日报、周报的同一期仍不能重复发布')],
    agent_duplicate_body_percent: [tr('正文主体相似度阈值（%）'), tr('忽略链接地址比较正文，向量服务可用时还会检查语义相似度；范围为 1～100，值越高越宽松。不同期报告可复用模板，但需有新内容')],
    agent_tasks_per_user: [tr('每人最多几个定时任务'), tr('一个人所有 Agent 的定时任务加起来')],
    agent_task_runs_daily: [tr('每人定时任务每天最多运行几次'), tr('开着的任务每天运行次数之和，比如每 6 小时一次算 4 次；保存任务时检查')],
    kb_min_runes: [tr('入知识库的最少字数'), tr('正文加上满 200 字的回复不到这些字的帖子不进知识库，Agent 检索不到，站内搜索仍能找到；加精的帖子不受限。改动后所有帖子重新判断；0 全部入库')],
  })
  const hidden = ['registration', 'review']
  let settings = $state({ items: [], loading: true, error: null })
  let filter = $state('')
  const shown = $derived(
    settings.items.filter((i) => i.group !== 'site' && !hidden.includes(i.key) && (!filter.trim() || (names[i.key]?.[0] ?? i.key).includes(filter.trim()) || i.key.includes(filter.trim()))),
  )

  async function loadSettings() {
    settings.loading = true
    try {
      settings.items = (await api('GET', '/api/v1/admin/settings')).items
      settings.error = null
    } catch (err) {
      settings.error = err
    } finally {
      settings.loading = false
    }
  }
  loadSettings()

  async function saveSetting(item, value) {
    try {
      const saved = await api('PUT', `/api/v1/admin/settings/${item.key}`, { body: { value } })
      Object.assign(item, saved)
      if (item.group === 'media') Object.assign(site, await api('GET', '/api/v1/site'))
      toast(value === null ? tr('已恢复默认') : tr('已保存'))
    } catch (err) {
      toast(err.message)
      settings.items = [...settings.items] // put the field back to what the server has
    }
  }
  const onOff = $derived([
    { value: 'true', label: tr('开') },
    { value: 'false', label: tr('关') },
  ])

  async function setReview(review) {
    try {
      Object.assign(site, await api('PATCH', '/api/v1/site', { body: { review } }))
      toast(review === 'new_users' ? tr('新用户的帖子和回复将先经审核') : tr('已改为直接发布'))
    } catch (err) {
      toast(err.message)
    }
  }

  let invites = $state({ items: [], loading: false, error: null })
  const inviteColumns = $derived([
    { key: 'code', label: tr('邀请码'), width: '110px' },
    { key: 'note', label: tr('备注') },
    { key: 'uses', label: tr('已用'), width: '72px' },
    { key: 'expires', label: tr('到期'), width: '100px' },
    { key: 'creator', label: tr('创建'), width: '150px' },
    { key: 'state', label: tr('状态'), width: '72px' },
  ])
  const backupColumns = $derived([
    { key: 'time', label: tr('时间'), width: '160px' },
    { key: 'by', label: tr('操作人') },
    { key: 'rows', label: tr('行数'), width: '100px', align: 'right' },
    { key: 'size', label: tr('大小'), width: '100px', align: 'right' },
  ])
  let form = $state({ open: false, note: '', maxUses: 1, days: 7, busy: false, error: '' })
  // The link of the invite just made, shown once.
  let made = $state(null)

  load()

  async function load() {
    invites.loading = true
    invites.error = null
    try {
      invites.items = (await api('GET', '/api/v1/invites')).items
    } catch (err) {
      invites.error = err
    } finally {
      invites.loading = false
    }
  }

  async function create(event) {
    event.preventDefault()
    if (form.busy) return
    form.busy = true
    form.error = ''
    try {
      const invite = await api('POST', '/api/v1/invites', {
        body: { note: form.note.trim(), max_uses: Number(form.maxUses), expires_in_days: Number(form.days) },
      })
      invites.items.unshift(invite)
      made = invite
      form = { open: false, note: '', maxUses: 1, days: 7, busy: false, error: '' }
    } catch (err) {
      form.error = err.message
    } finally {
      form.busy = false
    }
  }

  async function copy(text) {
    try {
      await copyText(text)
      toast(tr('邀请链接已复制'))
    } catch {
      toast(tr('复制失败，请手动选择链接复制'))
    }
  }

  async function revoke(invite) {
    try {
      await api('DELETE', `/api/v1/invites/${invite.id}`)
      invite.revoked_at = new Date().toISOString()
      toast(tr('邀请已撤销'))
    } catch (err) {
      toast(err.message)
    }
  }

  const status = (invite) => {
    if (invite.revoked_at) return tr('已撤销')
    if (invite.expires_at && new Date(invite.expires_at) < new Date()) return tr('已过期')
    if (invite.max_uses > 0 && invite.uses >= invite.max_uses) return tr('已用完')
    return ''
  }

  // Backups are taken by downloading them; the list is the record.
  let backups = $state({ items: [], loading: true })
  let backingUp = $state(false)

  async function loadBackups() {
    try {
      backups.items = (await api('GET', '/api/v1/admin/backups')).items
    } catch (err) {
      toast(err.message)
    } finally {
      backups.loading = false
    }
  }
  loadBackups()

  async function backup() {
    backingUp = true
    try {
      const stamp = localStamp()
      await download('/api/v1/admin/backup', `fansbbs-backup-${stamp}.zip`)
      toast(tr('备份已下载'))
      loadBackups()
    } catch (err) {
      toast(err.message)
    } finally {
      backingUp = false
    }
  }

</script>

<AdminToolbar title={tr('基本信息')} description={tr('站名用于页面标题和邮件；联系邮箱、服务条款和隐私政策的链接显示在注册框里。')} />
<form class="info" onsubmit={saveInfo}>
  <label class="field"><span>{tr('站名')}</span><input class="input" bind:value={info.name} maxlength="200" required /></label>
  <label class="field"><span>{tr('一句话简介')}</span><input class="input" bind:value={info.description} maxlength="200" placeholder={tr('例如：Linux 爱好者的技术社区')} /></label>
  <label class="field"><span>{tr('联系邮箱')}</span><input class="input" type="email" bind:value={info.contact_email} maxlength="200" /></label>
  <label class="field"><span>{tr('服务条款链接')}</span><input class="input" type="url" bind:value={info.terms_url} maxlength="200" placeholder="https://…" /></label>
  <label class="field"><span>{tr('隐私政策链接')}</span><input class="input" type="url" bind:value={info.privacy_url} maxlength="200" placeholder="https://…" /></label>
  {#if info.error}<p class="error-text" role="alert">{info.error}</p>{/if}
  <div class="actions"><button class="btn primary" disabled={info.busy}>{info.busy ? tr('保存中…') : tr('保存')}</button></div>
</form>

<section>
  <AdminToolbar title={tr('论坛 Logo')} description={tr('横版标志用于展开的侧栏和登录页，方形图标用于收起的侧栏。支持 PNG、JPEG、GIF、WebP，每张最大 5 MB，推荐透明背景 PNG。')} />
  {#each [{ key: 'wordmark', title: tr('横版标志'), hint: tr('建议比例约 3:1，推荐 600×200 像素。'), fallback: defaultWordmark }, { key: 'logo', title: tr('方形图标'), hint: tr('建议比例 1:1，推荐 256×256 像素。'), fallback: defaultLogo }] as item}
    <p><strong>{item.title}</strong> <span class="logo-caption">{item.hint}</span></p>
    <div class="logo-settings">
      <img class="logo-preview" class:wide-logo={item.key === 'wordmark'} src={site[item.key] || item.fallback} srcset={!site[item.key] ? (item.key === 'wordmark' ? `${defaultWordmark} 1x, ${defaultWordmark2x} 2x` : `${defaultLogo} 1x, ${defaultLogo2x} 2x`) : undefined} alt="{tr('当前')}{item.title}" />
      <span class="logo-caption">{tr('当前')}{item.title}{site[item.key] ? '' : tr('（默认）')}</span>
      <label class="btn logo-upload" class:busy={logoBusy}>{logoBusy ? tr('处理中…') : tr('上传') + item.title}<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" disabled={logoBusy} onchange={(event) => { const file = event.currentTarget.files?.[0]; event.currentTarget.value = ''; saveLogo(file, item.key) }} /></label>
      {#if site[item.key]}<button type="button" class="btn" disabled={logoBusy} onclick={() => resetLogo(item.key)}>{tr('恢复默认')}</button>{/if}
    </div>
  {/each}
</section>

<section>
  <AdminToolbar title={tr('公告')} description={tr('发布后显示在每个页面顶部，访客可以关掉，改动后会再次出现；清空即撤下。')} />
  <textarea class="input notice" rows="3" bind:value={notice.text} maxlength="2000" aria-label={tr('公告内容')} placeholder={tr('例如：本周六凌晨 2 点到 4 点停机维护。')}></textarea>
  <div class="actions">
    {#if site.notice}<button class="btn" disabled={notice.busy} onclick={() => saveNotice('')}>{tr('撤下')}</button>{/if}
    <button class="btn primary" disabled={notice.busy || !notice.text.trim() || notice.text.trim() === (site.notice ?? '')} onclick={() => saveNotice(notice.text.trim())}>
      {site.notice ? tr('更新公告') : tr('发布公告')}
    </button>
  </div>
</section>

<section>
<AdminToolbar title={tr('站点设置')} description={tr('改动立即生效。')} />
<div class="settings">
  <div class="setting">
    <div class="text">
      <h3>{tr('访问权限')}</h3>
      <p class="muted">{tr('内部论坛要求登录才能查看内容。可配合邀请注册限制新账号。')}</p>
    </div>
    <Select label={tr('访问权限')} value={site.login_required ? 'true' : 'false'} options={[{ value: 'false', label: tr('所有人可访问') }, { value: 'true', label: tr('登录后访问') }]} onchange={setAccess} />
  </div>
  <div class="setting">
    <div class="text">
      <h3>{tr('注册方式')}</h3>
      <p class="muted">{tr('关闭公开注册后，注册框只对持有邀请链接的人开放；已有账号不受影响。')}</p>
    </div>
    <Select label={tr('注册方式')} value={site.registration} options={registrations} onchange={setRegistration} />
  </div>
  <div class="setting">
    <div class="text">
      <h3>{tr('发帖审核')}</h3>
      <p class="muted">{tr('新注册的用户信任等级为 0：注册满一天、有内容公开后升到 1，之后不再需要审核。版主和管理员发的内容不审核。待审内容在「审核」页处理。')}</p>
    </div>
    <Select label={tr('发帖审核')} value={site.review ?? 'off'} options={reviews} onchange={setReview} />
  </div>
</div>
</section>

<section>
  <AdminToolbar title={tr('防护与限额')} description={tr('默认值来自环境变量；这里改过的优先，恢复默认后又按环境变量。改动几秒内在所有实例生效，并记入操作日志。')} bind:search={filter} searchLabel={tr('筛选设置')} />
  {#if settings.error}
    <p class="state">{settings.error.message}<button class="btn small" onclick={loadSettings}>{tr('重试')}</button></p>
  {:else if settings.loading}
    <p class="state" aria-busy="true">{tr('加载中…')}</p>
  {:else}
    {#each groups as group (group.key)}
      {@const items = shown.filter((i) => i.group === group.key)}
      {#if items.length}
        <h3 class="group">{group.title}</h3>
        <table class="limits" aria-label={group.title}>
          <tbody>
            {#each items as item (item.key)}
              {@const [name, help] = names[item.key] ?? [item.key, '']}
              <tr class:changed={item.changed}>
                <th scope="row">
                  <span class="name">{name}</span>
                  {#if help}<span class="help muted">{help}</span>{/if}
                </th>
                <td class="value">
                  {#if item.kind === 'bool'}
                    <Select label={name} value={item.value} options={onOff} onchange={(v) => saveSetting(item, v)} />
                  {:else}
                    <input
                      class="input num"
                      type="number"
                      min={item.min}
                      max={item.max}
                      value={item.value}
                      aria-label={name}
                      onchange={(event) => saveSetting(item, event.currentTarget.value)}
                    />
                  {/if}
                </td>
                <td class="default muted">
                  {#if item.changed}
                    {tr('默认')} {item.kind === 'bool' ? (item.default === 'true' ? tr('开') : tr('关')) : item.default}
                    <button class="btn plain small" onclick={() => saveSetting(item, null)}>{tr('恢复默认')}</button>
                  {:else}
                    {tr('默认')}
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    {/each}
    {#if !shown.length}<p class="state">{tr('没有匹配的设置。')}</p>{/if}
  {/if}
</section>

<section>
  <AdminToolbar title={tr('邀请链接')} description={tr('关闭公开注册时，只有持邀请链接的人能注册。链接只在创建时显示一次。')} create={tr('新建邀请')} oncreate={() => (form.open = true)} />
  {#if made}
    <div class="made" role="status">
      <p>{tr('邀请链接只显示这一次，请现在复制：')}</p>
      <div class="link">
        <input class="input" readonly value={made.link} aria-label={tr('邀请链接')} onfocus={(event) => event.currentTarget.select()} />
        <button class="btn small" onclick={() => copy(made.link)}>{tr('复制')}</button>
        <button class="btn plain small" onclick={() => (made = null)}>{tr('关闭')}</button>
      </div>
    </div>
  {/if}
  <DataTable
    label={tr('邀请链接')}
    columns={inviteColumns}
    rows={invites.items}
    loading={invites.loading}
    error={invites.error}
    onretry={load}
    empty={tr('还没有邀请链接。')}
    rowClass={(invite) => (status(invite) ? 'inactive' : '')}
  >
    {#snippet cell(invite, key)}
      {#if key === 'code'}
        <code>{invite.prefix}…</code>
      {:else if key === 'note'}
        {invite.note || '—'}
      {:else if key === 'uses'}
        {invite.uses}{invite.max_uses > 0 ? ` / ${invite.max_uses}` : ''}
      {:else if key === 'expires'}
        {invite.expires_at ? fullTime(invite.expires_at).slice(0, 10) : tr('长期有效')}
      {:else if key === 'creator'}
        @{invite.creator} · {relativeTime(invite.created_at)}
      {:else if key === 'state'}
        {#if status(invite)}<span class="tag">{status(invite)}</span>{:else}{tr('有效')}{/if}
      {/if}
    {/snippet}
    {#snippet actions(invite)}
      {#if !status(invite)}<button class="icon-btn row danger" aria-label={tr('撤销')} title={tr('撤销')} onclick={() => revoke(invite)}><Ban size={16} /></button>{/if}
    {/snippet}
  </DataTable>
</section>

<section>
  <AdminToolbar
    title={tr('备份')}
    description={tr('下载整个站点的数据库（帖子、回复、私信、用户、知识库索引，以及存在数据库里的图片和附件）。文件里有密码和令牌的哈希，请妥善保存；恢复时在新数据库上运行 fansbbs restore 文件名。存在对象存储里的文件不在其中。')}
    create={backingUp ? tr('备份中…') : tr('备份并下载')}
    oncreate={backup}
    busy={backingUp}
  />
  <DataTable label={tr('备份记录')} columns={backupColumns} rows={backups.items} loading={backups.loading} empty={tr('还没有备份过。')}>
    {#snippet cell(b, key)}
      {#if key === 'time'}
        {fullTime(b.created_at).slice(0, 16)}
      {:else if key === 'by'}
        {b.by.display_name}
      {:else if key === 'rows'}
        {b.rows}
      {:else if key === 'size'}
        {formatBytes(b.bytes)}
      {/if}
    {/snippet}
  </DataTable>
</section>

<Dialog bind:open={form.open} title={tr('新建邀请')}>
  <form onsubmit={create}>
    <label class="field">
      <span>{tr('备注（给谁的，只有管理员看得到）')}</span>
      <input class="input" bind:value={form.note} maxlength="200" />
    </label>
    <label class="field">
      <span>{tr('可注册的账号数（0 表示不限）')}</span>
      <input class="input" type="number" min="0" max="10000" bind:value={form.maxUses} required />
    </label>
    <label class="field">
      <span>{tr('有效天数（0 表示长期有效）')}</span>
      <input class="input" type="number" min="0" max="365" bind:value={form.days} required />
    </label>
    {#if form.error}
      <p class="error-text" role="alert">{form.error}</p>
    {/if}
    <div class="actions">
      <button class="btn" type="button" onclick={() => (form.open = false)}>{tr('取消')}</button>
      <button class="btn primary" disabled={form.busy}>{form.busy ? tr('请稍候…') : tr('创建')}</button>
    </div>
  </form>
</Dialog>

<style>
  .logo-settings { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
  .logo-preview { width: 52px; height: 52px; object-fit: contain; border-radius: 8px; background: var(--tint); }
  .logo-preview.wide-logo { width: 106px; height: 56px; }
  .logo-caption { color: var(--muted); font-size: var(--font-size-label, 12px); }
  .logo-upload { cursor: pointer; }
  .logo-upload.busy { opacity: .6; cursor: wait; }
  .logo-upload input { position: absolute; width: 1px; height: 1px; opacity: 0; }
  .settings {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }

  .setting {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 24px;
    padding: 14px 16px;
  }

  .setting + .setting {
    border-top: 1px solid var(--border);
  }

  .setting h3 {
    font-size: var(--font-size-secondary, 13px);
  }

  .setting p {
    max-width: 560px;
    margin-top: 2px;
    font-size: var(--font-size-secondary, 12px);
  }

  .setting :global(.select) {
    flex: none;
    width: 280px;
  }

  section {
    margin-top: 32px;
  }

  .info {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px 20px;
    max-width: 760px;
  }

  .info .error-text,
  .info .actions {
    grid-column: 1 / -1;
  }

  .info .actions {
    margin-top: 0;
  }

  .notice {
    width: 100%;
    max-width: 760px;
    resize: vertical;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 10px;
  }

  .info .actions,
  section .actions {
    justify-content: flex-start;
  }

  .state {
    display: flex;
    align-items: center;
    gap: 12px;
    color: var(--muted);
  }

  .group {
    margin: 18px 0 6px;
    font-size: var(--font-size-label, 13px);
  }

  .limits {
    width: 100%;
    border-collapse: collapse;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    font-size: var(--font-size-secondary, 13px);
  }

  .limits th,
  .limits td {
    padding: 8px 12px;
    border-top: 1px solid var(--border);
    vertical-align: middle;
  }

  .limits tr:first-child th,
  .limits tr:first-child td {
    border-top: 0;
  }

  .limits th {
    font-weight: 500;
    text-align: left;
  }

  .limits .name {
    display: block;
  }

  .limits .help {
    display: block;
    margin-top: 1px;
    font-size: var(--font-size-secondary, 11px);
  }

  .limits .value {
    width: 150px;
  }

  .limits :global(.select) {
    width: 120px;
  }

  .num {
    width: 120px;
    height: 32px;
    padding: 0 8px;
    font-size: var(--font-size-secondary, 13px);
  }

  .limits .default {
    width: 180px;
    font-size: var(--font-size-secondary, 12px);
    white-space: nowrap;
  }

  .limits tr.changed .default {
    color: var(--text);
  }

  @media (max-width: 767px) {
    .limits, .limits tbody { display: block; }
    .limits tr {
      display: grid;
      grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
      align-items: center;
    }
    .limits tr + tr { border-top: 1px solid var(--border); }
    .limits th {
      grid-column: 1 / -1;
      overflow-wrap: anywhere;
      border: none;
    }
    .limits .value, .limits .default {
      border: none;
      width: auto;
      white-space: normal;
      overflow-wrap: anywhere;
    }
    .limits .num, .limits :global(.select) { max-width: 100%; }
    .limits .default .btn { white-space: normal; height: auto; }
    .info {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  .made {
    margin-bottom: 12px;
    padding: 12px 14px;
    border-radius: var(--radius);
    background: var(--accent-soft);
  }

  .link {
    display: flex;
    gap: 8px;
    margin-top: 8px;
  }

  .link .input {
    flex: 1;
  }

  code {
    font-family: var(--mono);
    font-size: var(--font-size-secondary, 12px);
  }

  .tag {
    padding: 0 6px;
    border-radius: 4px;
    background: var(--tint);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 20px;
  }

  @media (max-width: 767px) {
    .setting {
      flex-direction: column;
      align-items: stretch;
    }

    .setting :global(.select) {
      width: auto;
    }
  }
</style>
