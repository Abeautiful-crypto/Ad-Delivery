import { describe, expect, it } from 'vitest'
import { routes } from './router'

describe('media app routes', () => {
  it('declares roles on every route', () => {
    expect(routes.every((r) => Array.isArray(r.meta.roles) && r.meta.roles.length > 0)).toBe(true)
  })

  it('has no campaign entry', () => {
    expect(routes.some((r) => r.path === '/campaigns')).toBe(false)
  })
})
