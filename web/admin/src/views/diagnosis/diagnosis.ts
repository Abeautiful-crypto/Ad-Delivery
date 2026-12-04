export const ELIMINATION_REASONS = [
  'targeting_mismatch',
  'outside_schedule',
  'account_inactive',
  'insufficient_balance',
  'below_floor',
  'no_valid_creative',
  'size_mismatch',
  'daily_cap_reached',
  'media_blacklisted',
  'contract_exhausted',
] as const

export type EliminationReason = (typeof ELIMINATION_REASONS)[number]

export interface CandidateTrace {
  unitId: number
  ecpm: string
  winner: boolean
  eliminateReason: EliminationReason | null
}

export function isReasonInEnum(reason: string | null): boolean {
  if (reason === null) return true
  return (ELIMINATION_REASONS as readonly string[]).includes(reason)
}

// 校验诊断轨迹：赢家无淘汰原因，落选者必有枚举内原因（AC-14）。
export function isTraceValid(trace: CandidateTrace[]): boolean {
  return trace.every((c) => {
    if (c.winner) return c.eliminateReason === null && c.ecpm !== ''
    return c.eliminateReason !== null && isReasonInEnum(c.eliminateReason)
  })
}

// 按淘汰原因分组统计，供诊断页聚合条形图。
export function groupByReason(trace: CandidateTrace[]): Record<string, number> {
  const out: Record<string, number> = {}
  for (const c of trace) {
    if (c.winner || c.eliminateReason === null) continue
    out[c.eliminateReason] = (out[c.eliminateReason] ?? 0) + 1
  }
  return out
}

// 渲染每个候选（含落选者，绝不隐藏）：unitId、eCPM、原因。
export function formatTrace(trace: CandidateTrace[]): string[] {
  return trace.map((c) => {
    const reason = c.winner ? 'WINNER' : c.eliminateReason
    return `unit#${c.unitId} ecpm=${c.ecpm} ${reason}`
  })
}
