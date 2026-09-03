import { apiClient } from '../client'

export interface PandaMasterAccount {
  tenant_id: string
  platform: string
  name: string
  cuid: string
  token: string
  configured: boolean
  expired: boolean
  amount: unknown
  balance?: unknown
  last_update: number
}

export interface PandaMasterAccountResponse {
  items: PandaMasterAccount[]
}

export async function list(): Promise<PandaMasterAccountResponse> {
  const { data } = await apiClient.get<PandaMasterAccountResponse>('/admin/main-accounts')
  return data
}

export default { list }
