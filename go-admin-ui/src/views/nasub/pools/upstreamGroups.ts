import type { PoolCategoryRule } from '@/api/nasub'

export function readUpstreamGroups(rule?: PoolCategoryRule): string[] {
  if (Array.isArray(rule?.upstream_groups)) return [...rule.upstream_groups]
  // A legacy string is one group name, including any commas it contains.
  return rule?.upstream_group ? [rule.upstream_group] : []
}

export function sameSelection(left: string[], right: string[]) {
  const other = new Set(right)
  return left.length === right.length && left.every(value => other.has(value))
}
