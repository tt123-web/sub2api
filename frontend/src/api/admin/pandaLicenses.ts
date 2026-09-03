import { apiClient } from '../client'
import type { BasePaginationResponse } from '@/types'

export interface PandaLicense {
  license_id: string
  tenant_id: string
  client_type: 'panda_relay' | 'blackjack_desktop'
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
  note: string
}

export interface PandaLicenseAudit {
  id: number
  license_id: string
  actor_user_id: number | null
  action: string
  details: Record<string, unknown>
  created_at: string
}

export interface PandaRelayLog {
  id: number
  event_id: string
  reported_at: string
  received_at: string
  level: 'debug' | 'info' | 'warning' | 'error' | 'critical'
  event: string
  license_id: string
  tenant_id: string
  client_type: 'panda_relay' | 'blackjack_desktop'
  account_suffix: string
  operation: string
  code: string
  message: string
  context: Record<string, unknown>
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
  client_type?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

export interface PandaRelayLogFilters {
  search?: string
  level?: string
  tenant_id?: string
  event?: string
  from?: string
  to?: string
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

export async function logs(
  page = 1,
  pageSize = 20,
  filters: PandaRelayLogFilters = {},
  options?: { signal?: AbortSignal }
): Promise<BasePaginationResponse<PandaRelayLog>> {
  const { data } = await apiClient.get<BasePaginationResponse<PandaRelayLog>>(
    '/admin/panda-licenses/logs',
    {
      params: { page, page_size: pageSize, ...filters },
      signal: options?.signal
    }
  )
  return data
}

export async function clearLogs(): Promise<{ deleted: number }> {
  const { data } = await apiClient.delete<{ deleted: number }>('/admin/panda-licenses/logs')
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

export async function remove(id: string): Promise<void> {
  await apiClient.delete(`/admin/panda-licenses/${encodeURIComponent(id)}`)
}

export async function updateNote(id: string, note: string): Promise<PandaLicense> {
  const { data } = await apiClient.put<PandaLicense>(
    `/admin/panda-licenses/${encodeURIComponent(id)}/note`,
    { note }
  )
  return data
}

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
  logs,
  clearLogs,
  approve,
  unapprove,
  disable,
  enable,
  resetUsage,
  remove,
  updateNote,
  reissue,
  audits
}
