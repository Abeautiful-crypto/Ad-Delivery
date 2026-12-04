export interface TimelineEntry {
  from: string
  to: string
  operator: string
  reason: string
  at: string
}

export function hasRequiredFields(entry: TimelineEntry): boolean {
  return Boolean(entry.from && entry.to && entry.operator && entry.at && typeof entry.reason === 'string')
}

export function findRejectReason(entries: TimelineEntry[]): string | undefined {
  return entries.find((e) => e.to === 'REJECTED')?.reason
}

export function auditRounds(entries: TimelineEntry[]): number {
  return entries.filter((e) => e.to === 'PENDING_MACHINE').length
}

export function formatTimeline(entries: TimelineEntry[]): string[] {
  return entries.map((e) => `${e.at} ${e.from}→${e.to} by ${e.operator}: ${e.reason}`)
}
