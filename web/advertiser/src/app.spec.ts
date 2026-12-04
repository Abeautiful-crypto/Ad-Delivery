import { describe, expect, it } from 'vitest'
import { routes } from './router'

describe('advertiser app routes', () => {
  it('declares roles on every route', () => {
    expect(routes.every((r) => Array.isArray(r.meta.roles) && r.meta.roles.length > 0)).toBe(true)
  })

  it('has no contract confirmation entry', () => {
    expect(routes.some((r) => r.name === 'contract-confirm')).toBe(false)
  })
})
