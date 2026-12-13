import { tr } from './i18n.svelte.js'
// How accounts stand, read off a user as the API gives it.
export const roles = { get user() { return tr('普通用户') }, get moderator() { return tr('版主') }, get admin() { return tr('管理员') } }

export const muted = (user) => !!user.muted_until && new Date(user.muted_until) > new Date()

export const suspended = (user) => !!user.suspended_at && (!user.suspended_until || new Date(user.suspended_until) > new Date())
