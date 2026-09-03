<template>
  <AppLayout>
    <TablePageLayout>
      <template #actions>
        <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <div class="card border-l-4 border-l-primary-500 bg-primary-50/70 p-4 dark:bg-primary-900/20">
            <p class="text-xs font-medium uppercase tracking-wide text-gray-500 dark:text-dark-300">{{ t('admin.appCallStats.totalCalls') }}</p>
            <p class="mt-2 text-3xl font-bold text-primary-700 dark:text-primary-300">{{ formatNumber(callCountSummary?.total_calls ?? 0) }}</p>
            <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">{{ filters.userID.trim() || t('admin.appCallStats.allUsers') }}</p>
          </div>
          <div class="card p-4 transition-shadow hover:shadow-md">
            <p class="text-xs font-medium text-gray-500 dark:text-dark-300">{{ t('admin.appCallStats.inject') }}</p>
            <p class="mt-2 text-3xl font-bold text-gray-900 dark:text-white">{{ formatNumber(callCountSummary?.by_action.inject ?? 0) }}</p>
          </div>
          <div class="card p-4 transition-shadow hover:shadow-md">
            <p class="text-xs font-medium text-gray-500 dark:text-dark-300">{{ t('admin.appCallStats.injectOff') }}</p>
            <p class="mt-2 text-3xl font-bold text-gray-900 dark:text-white">{{ formatNumber(callCountSummary?.by_action.inject_off ?? 0) }}</p>
          </div>
          <div class="card p-4 transition-shadow hover:shadow-md">
            <p class="text-xs font-medium text-gray-500 dark:text-dark-300">{{ t('admin.appCallStats.peek') }}</p>
            <p class="mt-2 text-3xl font-bold text-gray-900 dark:text-white">{{ formatNumber(callCountSummary?.by_action.peek ?? 0) }}</p>
          </div>
        </div>

      </template>

      <template #filters>
        <div class="card flex flex-wrap items-end gap-3 border border-gray-200/80 p-4 shadow-sm dark:border-dark-700">
          <label class="block min-w-36">
            <span class="mb-1 block text-xs text-gray-500 dark:text-dark-300">
              {{ t('admin.appCallStats.date') }}
            </span>
            <input v-model="filters.date" type="date" class="input w-40 text-sm" @change="handleFilter" />
          </label>

          <label class="block min-w-36">
            <span class="mb-1 block text-xs text-gray-500 dark:text-dark-300">
              {{ t('admin.appCallStats.userID') }}
            </span>
            <input v-model="filters.userID" type="text" :placeholder="t('admin.appCallStats.optional')" class="input w-44 text-sm" @keydown.enter="handleFilter" />
          </label>

          <label class="block min-w-36">
            <span class="mb-1 block text-xs text-gray-500 dark:text-dark-300">
              {{ t('admin.appCallStats.room') }}
            </span>
            <input v-model="filters.room" type="text" class="input w-44 text-sm" @keydown.enter="handleFilter" />
          </label>

          <Select v-model="filters.action" :options="actionOptions" class="w-44" @change="handleFilter" />

          <button type="button" class="btn btn-secondary" :disabled="loading" @click="handleFilter">
            {{ t('admin.appCallStats.search') }}
          </button>
          <button type="button" class="btn btn-secondary" :disabled="loading" @click="refreshStats">
            {{ t('admin.appCallStats.refresh') }}
          </button>
        </div>
      </template>

      <template #table>
        <DataTable
          :columns="columns"
          :data="logs"
          :loading="loading"
          row-key="id"
          fixed-layout
          table-min-width="720px"
          default-sort-key="created_at"
          default-sort-order="desc"
          sort-storage-key="admin-app-call-stats"
        >
          <template #empty>
            <div class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">
              {{ t('admin.appCallStats.empty') }}
            </div>
          </template>
          <template #cell-created_at="{ value }">{{ formatDateTime(value) }}</template>
          <template #cell-action="{ value }">
            <span class="badge badge-info">{{ actionLabel(value) }}</span>
          </template>
          <template #cell-day_profit="{ value }">
            <span v-if="value !== undefined && value !== null" :class="profitClass(value)">
              {{ formatSignedNumber(value) }}
            </span>
            <span v-else class="text-gray-400">-</span>
          </template>
        </DataTable>
      </template>

      <template #pagination>
        <Pagination
          v-if="pagination.total > 0"
          :page="pagination.page"
          :total="pagination.total"
          :page-size="pagination.pageSize"
          @update:page="handlePageChange"
          @update:pageSize="handlePageSizeChange"
        />
      </template>
    </TablePageLayout>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { formatDateTime } from '@/utils/format'
import appCallStatsAPI, {
  type AppCallAction,
  type AppCallCountSummary,
  type AppCallLog
} from '@/api/admin/appCallStats'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'

const { t } = useI18n()
const appStore = useAppStore()
const loading = ref(false)
const logs = ref<AppCallLog[]>([])
const callCountSummary = ref<AppCallCountSummary | null>(null)
let controller: AbortController | null = null

const pagination = reactive({
  page: 1,
  pageSize: getPersistedPageSize(),
  total: 0
})

const filters = reactive({
  date: todayString(),
  userID: '',
  room: '',
  action: '' as '' | AppCallAction
})

const actionOptions = computed(() => [
  { value: '', label: t('admin.appCallStats.allActions') },
  { value: 'inject', label: t('admin.appCallStats.inject') },
  { value: 'inject_off', label: t('admin.appCallStats.injectOff') },
  { value: 'peek', label: t('admin.appCallStats.peek') }
])

const columns = computed<Column[]>(() => [
  { key: 'created_at', label: t('admin.appCallStats.createdAt'), sortable: true, width: '180px' },
  { key: 'user_id', label: t('admin.appCallStats.userID'), width: '140px' },
  { key: 'room', label: t('admin.appCallStats.room'), width: '140px' },
  { key: 'action', label: t('admin.appCallStats.action'), width: '140px' },
  { key: 'day_profit', label: t('admin.appCallStats.profitLoss'), width: '140px', sortable: true }
])

function todayString() {
  const now = new Date()
  const month = String(now.getMonth() + 1).padStart(2, '0')
  const day = String(now.getDate()).padStart(2, '0')
  return `${now.getFullYear()}-${month}-${day}`
}

function formatNumber(value: number) {
  return Number(value || 0).toLocaleString()
}

function formatSignedNumber(value: number) {
  return `${Number(value || 0) > 0 ? '+' : ''}${formatNumber(value)}`
}

function profitClass(value: number) {
  if (value < 0) return 'font-medium text-red-500'
  if (value > 0) return 'font-medium text-green-500'
  return 'font-medium text-gray-500 dark:text-dark-300'
}

function actionLabel(value: AppCallAction) {
  if (value === 'inject') return t('admin.appCallStats.inject')
  if (value === 'inject_off') return t('admin.appCallStats.injectOff')
  return t('admin.appCallStats.peek')
}

function currentFilters() {
  return {
    date: filters.date || undefined,
    user_id: filters.userID.trim() || undefined,
    room: filters.room.trim() || undefined,
    action: (filters.action || undefined) as AppCallAction | undefined
  }
}

async function loadLogs() {
  controller?.abort()
  const current = new AbortController()
  controller = current
  const selectedDate = filters.date
  loading.value = true
  try {
    const result = await appCallStatsAPI.listLogs(
      pagination.page,
      pagination.pageSize,
      currentFilters(),
      { signal: current.signal }
    )
    if (current.signal.aborted || controller !== current) return
    const rows = result.items.map((row) => ({ ...row, day_profit: undefined as number | undefined }))
    logs.value = rows
    pagination.total = result.total
    // Show the call log immediately; profit data is enriched in the background.
    loading.value = false

    const userIDs = [...new Set(rows.map((row) => row.user_id).filter(Boolean))]
    const profits = await Promise.allSettled(
      userIDs.map((userID) => appCallStatsAPI.userProfit(userID, selectedDate, { signal: current.signal }))
    )
    if (current.signal.aborted || controller !== current) return
    const profitByUser = new Map<string, number>()
    profits.forEach((item, index) => {
      if (item.status === 'fulfilled') profitByUser.set(userIDs[index], item.value.day_profit)
    })
    logs.value = rows.map((row) => ({ ...row, day_profit: profitByUser.get(row.user_id) }))
  } catch (error: any) {
    if (current.signal.aborted || error?.code === 'ERR_CANCELED') return
    appStore.showError(error?.message || t('admin.appCallStats.loadFailed'))
  } finally {
    if (controller === current) {
      controller = null
      loading.value = false
    }
  }
}

async function loadCallCount() {
  const result = await appCallStatsAPI.callCount(filters.userID.trim() || undefined, filters.date)
  callCountSummary.value = result
}

async function refreshStats() {
  const results = await Promise.allSettled([loadCallCount()])
  results.forEach((result) => {
    if (result.status === 'rejected') {
      appStore.showError((result.reason as Error)?.message || t('admin.appCallStats.loadFailed'))
    }
  })
}

function handleFilter() {
  pagination.page = 1
  void loadLogs()
  void refreshStats()
}

function handlePageChange(page: number) {
  pagination.page = page
  void loadLogs()
}

function handlePageSizeChange(pageSize: number) {
  pagination.pageSize = pageSize
  pagination.page = 1
  void loadLogs()
}

onMounted(() => {
  void loadLogs()
  void refreshStats()
})

onUnmounted(() => {
  controller?.abort()
})
</script>
