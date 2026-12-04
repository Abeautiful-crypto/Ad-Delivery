export interface User {
  role: string
  permissions: string[]
}

export interface AuthStore {
  token: string | null
  user: User | null
  fetchMe: () => Promise<User | null>
}

export interface RouteMeta {
  roles?: string[]
  permissions?: string[]
}

export interface AppRoute {
  name: string
  path: string
  meta: RouteMeta
}

export type GuardResult =
  | true
  | { name: 'login'; query: { redirect: string } }
  | { name: 'forbidden' }

// 角色来源只能是服务端 /auth/me；禁止从 localStorage 读取。
export function createGuard(auth: AuthStore) {
  return async function guard(to: { path: string; meta: RouteMeta }): Promise<GuardResult> {
    if (!auth.token) {
      return { name: 'login', query: { redirect: to.path } }
    }
    if (!auth.user) {
      auth.user = await auth.fetchMe()
    }
    if (!auth.user) {
      return { name: 'login', query: { redirect: to.path } }
    }
    if (to.meta.roles && !to.meta.roles.includes(auth.user.role)) {
      return { name: 'forbidden' }
    }
    if (to.meta.permissions && !to.meta.permissions.every((p) => auth.user!.permissions.includes(p))) {
      return { name: 'forbidden' }
    }
    return true
  }
}
