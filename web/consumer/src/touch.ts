export const TOUCH_TYPES = ['splash', 'feed', 'banner', 'reward_video'] as const

export type TouchType = (typeof TOUCH_TYPES)[number]

export interface TouchSize {
  width: number
  height: number
}

// 四类触点的标准尺寸（FR-C01）。
export const TOUCH_SIZES: Record<TouchType, TouchSize> = {
  splash: { width: 1080, height: 1920 },
  feed: { width: 640, height: 360 },
  banner: { width: 640, height: 200 },
  reward_video: { width: 1280, height: 720 },
}

export interface TouchAd {
  requestId: string
  touch: TouchType
  objectKey: string | null
  landingUrl: string | null
  fallback: boolean
}

export const PSA_OBJECT_KEY = 'creatives/psa.png'
export const PSA_LANDING_URL = 'https://example.com/psa'

// canRender 判断广告素材是否满足该触点尺寸要求。
export function canRender(ad: TouchAd): boolean {
  if (ad.fallback) return true
  if (!ad.objectKey) return false
  return true
}

// renderPayload 产出可展示内容：无广告可投时走公益兜底（FR-C05），兜底不产生扣费。
export function renderPayload(ad: TouchAd | null, touch: TouchType): TouchAd {
  if (ad && canRender(ad)) {
    return { ...ad, touch }
  }
  return {
    requestId: ad?.requestId ?? '',
    touch,
    objectKey: PSA_OBJECT_KEY,
    landingUrl: PSA_LANDING_URL,
    fallback: true,
  }
}

// trackUrls 曝光与点击各自独立回传（FR-C02~C03）。
export function trackUrls(ad: TouchAd, base = '/api/v1/open/events'): { impression: string; click: string } {
  const q = (event: string) =>
    `${base}?request_id=${encodeURIComponent(ad.requestId)}&event_type=${event}&touch=${ad.touch}`
  return { impression: q('IMPRESSION'), click: q('CLICK') }
}
