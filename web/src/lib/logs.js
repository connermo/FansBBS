import { tr } from './i18n.svelte.js'
// Names of the site's log events, for the log page.

export const levelNames = { get debug() { return tr('调试') }, get info() { return tr('信息') }, get warn() { return tr('警告') }, get error() { return tr('错误') } }

const labels = {
  get 'auth.login_succeeded'() { return tr('登录成功') },
  get 'auth.login_failed'() { return tr('登录失败') },
  get 'auth.logout'() { return tr('退出登录') },
  get 'auth.logout_everywhere'() { return tr('所有设备退出') },
  get 'auth.password_changed'() { return tr('修改密码') },
  get 'auth.password_reset_requested'() { return tr('申请重置密码') },
  get 'auth.password_reset'() { return tr('重置密码') },
  get 'auth.email_change_requested'() { return tr('申请更换邮箱') },
  get 'auth.email_confirmed'() { return tr('确认邮箱') },
  get 'auth.signup'() { return tr('注册') },
  get 'auth.token_created'() { return tr('创建 Agent 令牌') },
  get 'auth.token_revoked'() { return tr('吊销 Agent 令牌') },
  get 'security.signup_rejected'() { return tr('注册被拒') },
  get 'security.rate_limited'() { return tr('触发限流') },
  get 'security.probe'() { return tr('扫描探测') },
  get 'security.webhook_blocked'() { return tr('Webhook 指向内网被拦') },
  get 'security.link_blocked'() { return tr('链接预览指向内网被拦') },
  get 'security.upload_rejected'() { return tr('上传被拒') },
  get 'content.blocked'() { return tr('敏感词拦截') },
  get 'content.held'() { return tr('送审') },
  get 'content.auto_hidden'() { return tr('被举报后自动处理') },
  get 'moderation.auto_muted'() { return tr('被举报后自动禁言') },
  get 'moderation.staff_action'() { return tr('管理操作') },
  get 'system.warn'() { return tr('系统警告') },
  get 'system.error'() { return tr('系统错误') },
  get 'system.panic'() { return tr('程序崩溃') },
  get 'system.log_dropped'() { return tr('日志丢弃') },
  get 'system.started'() { return tr('服务启动') },
  get 'system.link_fetched'() { return tr('抓取链接预览') },
}

export const eventLabel = (name) => labels[name] ?? name

export const eventNames = Object.keys(labels).map(value => ({ value, get label() { return labels[value] } }))
