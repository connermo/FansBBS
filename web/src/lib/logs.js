// Names of the site's log events, for the log page.

export const levelNames = { debug: '调试', info: '信息', warn: '警告', error: '错误' }

const labels = {
  'auth.login_succeeded': '登录成功',
  'auth.login_failed': '登录失败',
  'auth.logout': '退出登录',
  'auth.logout_everywhere': '所有设备退出',
  'auth.password_changed': '修改密码',
  'auth.password_reset_requested': '申请重置密码',
  'auth.password_reset': '重置密码',
  'auth.email_change_requested': '申请更换邮箱',
  'auth.email_confirmed': '确认邮箱',
  'auth.signup': '注册',
  'auth.token_created': '创建 Agent 令牌',
  'auth.token_revoked': '吊销 Agent 令牌',
  'security.signup_rejected': '注册被拒',
  'security.rate_limited': '触发限流',
  'security.probe': '扫描探测',
  'security.webhook_blocked': 'Webhook 指向内网被拦',
  'security.link_blocked': '链接预览指向内网被拦',
  'security.upload_rejected': '上传被拒',
  'content.blocked': '敏感词拦截',
  'content.held': '送审',
  'content.auto_hidden': '被举报后自动处理',
  'moderation.auto_muted': '被举报后自动禁言',
  'moderation.staff_action': '管理操作',
  'system.warn': '系统警告',
  'system.error': '系统错误',
  'system.panic': '程序崩溃',
  'system.log_dropped': '日志丢弃',
  'system.started': '服务启动',
  'system.link_fetched': '抓取链接预览',
}

export const eventLabel = (name) => labels[name] ?? name

export const eventNames = Object.entries(labels).map(([value, label]) => ({ value, label }))
