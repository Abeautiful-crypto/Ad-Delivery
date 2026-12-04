import { describe, expect, it } from 'vitest'
import { formatTrace, groupByReason, isReasonInEnum, isTraceValid, type CandidateTrace } from './diagnosis'

const trace: CandidateTrace[] = [
  { unitId: 3, ecpm: '40.0000', winner: true, eliminateReason: null },
  { unitId: 1, ecpm: '12.0000', winner: false, eliminateReason: 'below_floor' },
  { unitId: 2, ecpm: '', winner: false, eliminateReason: 'targeting_mismatch' },
  { unitId: 4, ecpm: '', winner: false, eliminateReason: 'insufficient_balance' },
]

describe('diagnosis page', () => {
  it('shows eCPM and elimination reason for every candidate', () => {
    expect(isTraceValid(trace)).toBe(true)
    const lines = formatTrace(trace)
    expect(lines).toHaveLength(4)
    expect(lines[0]).toContain('ecpm=40.0000')
    expect(lines[1]).toContain('below_floor')
  })

  it('groups eliminated candidates by reason', () => {
    const grouped = groupByReason(trace)
    expect(grouped['below_floor']).toBe(1)
    expect(grouped['targeting_mismatch']).toBe(1)
    expect(grouped['insufficient_balance']).toBe(1)
    expect(Object.keys(grouped)).not.toContain('WINNER')
  })

  it('never hides eliminated candidates', () => {
    const lines = formatTrace(trace)
    for (const c of trace) {
      expect(lines.some((l) => l.startsWith(`unit#${c.unitId}`))).toBe(true)
    }
  })

  it('rejects reasons outside the fixed enum', () => {
    expect(isReasonInEnum('below_floor')).toBe(true)
    expect(isReasonInEnum(null)).toBe(true)
    expect(isReasonInEnum('some free text')).toBe(false)
    const bad: CandidateTrace[] = [
      { unitId: 1, ecpm: '1.0000', winner: false, eliminateReason: 'just because' as never },
    ]
    expect(isTraceValid(bad)).toBe(false)
  })
})
