import { describe, expect, it, vi } from 'vitest'
import { readFileSync } from 'node:fs'
import { createGuard, type AuthStore, type User } from './guard'

const advertiser: User = { role: 'ADVERTISER', permissions: ['campaign:create'] }

function store(overrides: Partial<AuthStore> = {}): AuthStore {
  return {
    token: 'jwt-token',
    user: null,
    fetchMe: vi.fn(async () => advertiser),
    ...overrides,
  }
}

describe('router guard', () => {
  it('redirects unauthenticated users to login with redirect query', async () => {
    const guard = createGuard(store({ token: null }))
    const result = await guard({ path: '/campaigns', meta: { roles: ['ADVERTISER'] } })
    expect(result).toEqual({ name: 'login', query: { redirect: '/campaigns' } })
  })

  it('loads role from /auth/me rather than localStorage', async () => {
    const fetchMe = vi.fn(async () => advertiser)
    const auth = store({ fetchMe })
    const guard = createGuard(auth)
    const result = await guard({ path: '/campaigns', meta: { roles: ['ADVERTISER'] } })
    expect(result).toBe(true)
    expect(fetchMe).toHaveBeenCalledTimes(1)
    expect(auth.user?.role).toBe('ADVERTISER')

    const source = readFileSync(new URL('./guard.ts', import.meta.url), 'utf8')
    expect(source).not.toMatch(/localStorage\.(getItem|setItem)/)
  })

  it('returns forbidden when role does not match', async () => {
    const auth = store({ user: { role: 'MEDIA', permissions: [] } })
    const guard = createGuard(auth)
    const result = await guard({ path: '/campaigns', meta: { roles: ['ADVERTISER'] } })
    expect(result).toEqual({ name: 'forbidden' })
  })

  it('returns forbidden when a required permission is missing', async () => {
    const auth = store({ user: { role: 'ADVERTISER', permissions: [] } })
    const guard = createGuard(auth)
    const result = await guard({
      path: '/campaigns/new',
      meta: { roles: ['ADVERTISER'], permissions: ['campaign:create'] },
    })
    expect(result).toEqual({ name: 'forbidden' })
  })
})
