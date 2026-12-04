import { describe, expect, it } from 'vitest'
import { auditRounds, findRejectReason, formatTimeline, hasRequiredFields, type TimelineEntry } from './timeline'

const entries: TimelineEntry[] = [
  { from: 'PENDING_MACHINE', to: 'PENDING_MANUAL', operator: 'machine', reason: '命中绝对化用语', at: '2026-12-03T10:00:00Z' },
  { from: 'PENDING_MANUAL', to: 'REJECTED', operator: 'auditor-1', reason: '素材不符合规范', at: '2026-12-03T10:05:00Z' },
  { from: 'REJECTED', to: 'PENDING_MACHINE', operator: 'advertiser-1', reason: '驳回后修改重提', at: '2026-12-03T11:00:00Z' },
  { from: 'PENDING_MACHINE', to: 'LIVE', operator: 'machine', reason: '机审通过', at: '2026-12-03T11:02:00Z' },
]

describe('audit timeline', () => {
  it('keeps from/to/operator/reason/time on every entry', () => {
    expect(entries.every(hasRequiredFields)).toBe(true)
  })

  it('shows reject reason', () => {
    expect(findRejectReason(entries)).toBe('素材不符合规范')
  })

  it('shows a new round after resubmission', () => {
    expect(auditRounds(entries)).toBe(1)
    expect(formatTimeline(entries)[2]).toContain('REJECTED→PENDING_MACHINE')
  })
})
