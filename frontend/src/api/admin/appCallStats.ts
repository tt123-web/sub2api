import { apiClient } from '../client'
import type { BasePaginationResponse } from '@/types'

export type AppCallAction = 'inject' | 'inject_off' | 'peek'

export interface AppCallLog {
  id: number
  user_id: string
  room: string
  action: AppCallAction
  created_at: string
  day_profit?: number
}

export interface AppCallCountSummary {
  user_id: string
  date: string
  total_calls: number
  by_action: Partial<Record<AppCallAction, number>>
}

export interface UserProfit {
  user_id: string
  date: string
  game_count: number
  day_profit: number
}

export interface RoomSummaryPlayer {
  user_id: string
  day_profit: number
  game_count: number
}

export interface RoomSummary {
  room: string
  date: string
  players: RoomSummaryPlayer[]
}

export interface AppCallLogFilters {
  user_id?: string
  room?: string
  action?: AppCallAction
  date?: string
}

export async function callCount(
  userID: string | undefined,
  date: string,
  options?: { signal?: AbortSignal }
): Promise<AppCallCountSummary> {
  const { data } = await apiClient.get<AppCallCountSummary>(
    '/admin/stats/call_count',
    {
      params: { user_id: userID || undefined, date },
      signal: options?.signal
    }
  )
  return data
}

export async function userProfit(
  userID: string,
  date: string,
  options?: { signal?: AbortSignal }
): Promise<UserProfit> {
  const { data } = await apiClient.get<UserProfit>(
    '/admin/stats/user_profit',
    {
      params: { user_id: userID, date },
      signal: options?.signal
    }
  )
  return data
}

export async function roomSummary(
  room: string,
  date: string,
  options?: { signal?: AbortSignal }
): Promise<RoomSummary> {
  const { data } = await apiClient.get<RoomSummary>(
    '/admin/stats/room_summary',
    {
      params: { room, date },
      signal: options?.signal
    }
  )
  return data
}

export async function listLogs(
  page = 1,
  pageSize = 20,
  filters: AppCallLogFilters = {},
  options?: { signal?: AbortSignal }
): Promise<BasePaginationResponse<AppCallLog>> {
  const { data } = await apiClient.get<BasePaginationResponse<AppCallLog>>(
    '/admin/stats/call_logs',
    {
      params: {
        page,
        page_size: pageSize,
        ...filters
      },
      signal: options?.signal
    }
  )
  return data
}

export default { callCount, userProfit, roomSummary, listLogs }
