import { describe, expect, it } from 'vitest'
import {
  TOUCH_SIZES,
  TOUCH_TYPES,
  canRender,
  renderPayload,
  trackUrls,
  type TouchAd,
} from './touch'

function ad(touch: TouchAd['touch']): TouchAd {
  return {
    requestId: 'rid-1',
    touch,
    objectKey: 'creatives/a.png',
    landingUrl: 'https://example.com/landing',
    fallback: false,
  }
}

describe('consumer touchpoints', () => {
  it('renders all four touchpoint types', () => {
    for (const touch of TOUCH_TYPES) {
      const payload = renderPayload(ad(touch), touch)
      expect(payload.fallback).toBe(false)
      expect(payload.objectKey).toBe('creatives/a.png')
      expect(TOUCH_SIZES[touch].width).toBeGreaterThan(0)
    }
    expect(TOUCH_TYPES).toHaveLength(4)
  })

  it('sends impression and click tracking separately', () => {
    const urls = trackUrls(ad('feed'))
    expect(urls.impression).toContain('event_type=IMPRESSION')
    expect(urls.click).toContain('event_type=CLICK')
    expect(urls.impression).toContain('request_id=rid-1')
    expect(urls.impression).not.toBe(urls.click)
  })

  it('falls back to public-service ad when nothing to deliver', () => {
    const payload = renderPayload(null, 'banner')
    expect(payload.fallback).toBe(true)
    expect(payload.objectKey).toContain('psa')
    expect(canRender(payload)).toBe(true)
  })

  it('does not render ads without creative object', () => {
    const broken: TouchAd = { ...ad('splash'), objectKey: null }
    expect(canRender(broken)).toBe(false)
  })
})
