// How accounts stand, read off a user as the API gives it.
export const roles = { user: '普通用户', moderator: '版主', admin: '管理员' }

export const muted = (user) => !!user.muted_until && new Date(user.muted_until) > new Date()

export const suspended = (user) => !!user.suspended_at && (!user.suspended_until || new Date(user.suspended_until) > new Date())
