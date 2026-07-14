import { apiClient } from '../client'
import type { BasePaginationResponse } from '@/types'

export interface PandaLicense {
  license_id: string
  tenant_id: string
  verified: boolean
  disabled: boolean
  remaining_seconds: number | null
  delay_seconds: number
  usage_date: string
  used_seconds: number
  trial_seconds_per_day: number
  key_version: number
  device_suffix: string
  online: boolean
  created_at: string
  verified_at: string | null
  key_rotated_at: string
  last_seen_at: string | null
  updated_at: string
}

export interface PandaLicenseAudit {
  id: number
  license_id: string
  actor_user_id: number | null
  action: string
  details: Record<string, unknown>
  created_at: string
}

export interface PandaLicenseIssue {
  status: PandaLicense
  license_key: string
}

export interface PandaLicenseFilters {
  search?: string
  authorization?: string
  state?: string
  presence?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

export async function list(
  page = 1,
  pageSize = 20,
  filters: PandaLicenseFilters = {},
  options?: { signal?: AbortSignal }
): Promise<BasePaginationResponse<PandaLicense>> {
  const { data } = await apiClient.get<BasePaginationResponse<PandaLicense>>('/admin/panda-licenses', {
    params: { page, page_size: pageSize, ...filters },
    signal: options?.signal
  })
  return data
}

async function action(id: string, name: string): Promise<PandaLicense> {
  const { data } = await apiClient.post<PandaLicense>(
    `/admin/panda-licenses/${encodeURIComponent(id)}/${name}`
  )
  return data
}

export const approve = (id: string) => action(id, 'approve')
export const unapprove = (id: string) => action(id, 'unapprove')
export const disable = (id: string) => action(id, 'disable')
export const enable = (id: string) => action(id, 'enable')
export const resetUsage = (id: string) => action(id, 'reset-usage')

export async function reissue(id: string): Promise<PandaLicenseIssue> {
  const { data } = await apiClient.post<PandaLicenseIssue>(
    `/admin/panda-licenses/${encodeURIComponent(id)}/reissue`
  )
  return data
}

export async function audits(
  id: string,
  page = 1,
  pageSize = 20
): Promise<BasePaginationResponse<PandaLicenseAudit>> {
  const { data } = await apiClient.get<BasePaginationResponse<PandaLicenseAudit>>(
    `/admin/panda-licenses/${encodeURIComponent(id)}/audits`,
    { params: { page, page_size: pageSize } }
  )
  return data
}

export default {
  list,
  approve,
  unapprove,
  disable,
  enable,
  resetUsage,
  reissue,
  audits
}
