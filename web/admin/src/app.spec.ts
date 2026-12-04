import { describe, expect, it } from 'vitest'
import { routes } from './router'

describe('admin app routes', () => {
  it('declares roles on every route', () => {
    expect(routes.every((r) => Array.isArray(r.meta.roles) && r.meta.roles.length > 0)).toBe(true)
  })

  it('has no contract creation entry', () => {
    expect(routes.some((r) => r.name === 'contract-create')).toBe(false)
  })
})
