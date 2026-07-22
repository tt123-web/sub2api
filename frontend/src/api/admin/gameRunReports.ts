import { apiClient } from '../client'
import type { BasePaginationResponse } from '@/types'

export type GameRunStopType = 'manual' | 'abnormal'

export interface GameRunReport {
  id: number
  report_id: string
  game_name: string
  stop_type: GameRunStopType
  stop_reason: string
  turnover: number
  balance: number | null
  rounds: number
  reported_at: string
  received_at: string
}

export interface GameRunReportFilters {
  game_name?: string
  stop_type?: GameRunStopType
  from?: string
  to?: string
}

export async function list(
  page = 1,
  pageSize = 20,
  filters: GameRunReportFilters = {},
  options?: { signal?: AbortSignal }
): Promise<BasePaginationResponse<GameRunReport>> {
  const { data } = await apiClient.get<BasePaginationResponse<GameRunReport>>(
    '/admin/game-run-reports',
    {
      params: { page, page_size: pageSize, ...filters },
      signal: options?.signal
    }
  )
  return data
}

export default { list }
