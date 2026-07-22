<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="flex flex-wrap items-center gap-3">
          <div class="min-w-56 flex-1 lg:max-w-xs">
            <SearchInput
              v-model="filters.gameName"
              :placeholder="t('admin.gameRunReports.gamePlaceholder')"
              @search="handleSearch"
            />
          </div>
          <Select
            v-model="filters.stopType"
            :options="stopTypeOptions"
            class="w-44"
            @change="handleFilter"
          />
          <label class="flex items-center gap-2 text-xs text-gray-500 dark:text-dark-300">
            <span>{{ t('admin.gameRunReports.from') }}</span>
            <input
              v-model="filters.from"
              type="datetime-local"
              class="input w-48 text-sm"
              @change="handleFilter"
            />
          </label>
          <label class="flex items-center gap-2 text-xs text-gray-500 dark:text-dark-300">
            <span>{{ t('admin.gameRunReports.to') }}</span>
            <input
              v-model="filters.to"
              type="datetime-local"
              class="input w-48 text-sm"
              @change="handleFilter"
            />
          </label>
          <button
            type="button"
            class="btn btn-secondary ml-auto"
            :title="t('admin.gameRunReports.refresh')"
            :disabled="loading"
            @click="loadReports()"
          >
            <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
          </button>
        </div>
      </template>

      <template #table>
        <DataTable
          :columns="columns"
          :data="reports"
          :loading="loading"
          row-key="id"
          fixed-layout
          table-min-width="1040px"
          default-sort-key="reported_at"
          default-sort-order="desc"
          sort-storage-key="admin-game-run-reports"
        >
          <template #empty>
            <div class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">
              {{ t('admin.gameRunReports.empty') }}
            </div>
          </template>
          <template #cell-reported_at="{ value }">
            {{ formatDateTime(value) }}
          </template>
          <template #cell-received_at="{ value }">
            {{ formatDateTime(value) }}
          </template>
          <template #cell-stop_type="{ value }">
            <span
              class="badge"
              :class="value === 'abnormal' ? 'badge-danger' : 'badge-info'"
            >
              {{ stopTypeLabel(value) }}
            </span>
          </template>
          <template #cell-stop_reason="{ value }">
            <span class="block max-w-xs truncate" :title="value || '-'">
              {{ value || '-' }}
            </span>
          </template>
          <template #cell-turnover="{ value }">
            {{ formatAmount(value) }}
          </template>
          <template #cell-balance="{ value }">
            {{ value === null ? '-' : formatAmount(value) }}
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
import gameRunReportsAPI, { type GameRunReport } from '@/api/admin/gameRunReports'
import { formatDateTime } from '@/utils/format'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const appStore = useAppStore()
const reports = ref<GameRunReport[]>([])
const loading = ref(false)
const pagination = reactive({
  page: 1,
  pageSize: getPersistedPageSize(),
  total: 0
})
const filters = reactive({
  gameName: '',
  stopType: '',
  from: '',
  to: ''
})
let controller: AbortController | null = null
let refreshTimer: number | undefined

const stopTypeOptions = computed(() => [
  { value: '', label: t('admin.gameRunReports.allStopTypes') },
  { value: 'manual', label: t('admin.gameRunReports.manual') },
  { value: 'abnormal', label: t('admin.gameRunReports.abnormal') }
])

const columns = computed<Column[]>(() => [
  { key: 'reported_at', label: t('admin.gameRunReports.reportedAt'), sortable: true, width: '170px' },
  { key: 'game_name', label: t('admin.gameRunReports.gameName'), sortable: true, width: '150px' },
  { key: 'stop_type', label: t('admin.gameRunReports.stopType'), sortable: true, width: '120px' },
  { key: 'stop_reason', label: t('admin.gameRunReports.stopReason'), width: '240px' },
  { key: 'turnover', label: t('admin.gameRunReports.turnover'), sortable: true, width: '110px' },
  { key: 'balance', label: t('admin.gameRunReports.balance'), sortable: true, width: '110px' },
  { key: 'rounds', label: t('admin.gameRunReports.rounds'), sortable: true, width: '80px' },
  { key: 'received_at', label: t('admin.gameRunReports.receivedAt'), sortable: true, width: '170px' }
])

function toISOStringOrUndefined(value: string) {
  if (!value) return undefined
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? undefined : parsed.toISOString()
}

function stopTypeLabel(value: GameRunReport['stop_type']) {
  return value === 'abnormal'
    ? t('admin.gameRunReports.abnormal')
    : t('admin.gameRunReports.manual')
}

function formatAmount(value: number) {
  return Number(value || 0).toFixed(2)
}

async function loadReports(silent = false) {
  controller?.abort()
  const current = new AbortController()
  controller = current
  if (!silent) loading.value = true
  try {
    const result = await gameRunReportsAPI.list(
      pagination.page,
      pagination.pageSize,
      {
        game_name: filters.gameName.trim() || undefined,
        stop_type: (filters.stopType || undefined) as 'manual' | 'abnormal' | undefined,
        from: toISOStringOrUndefined(filters.from),
        to: toISOStringOrUndefined(filters.to)
      },
      { signal: current.signal }
    )
    if (current.signal.aborted || controller !== current) return
    reports.value = result.items
    pagination.total = result.total
  } catch (error: any) {
    if (current.signal.aborted || error?.code === 'ERR_CANCELED') return
    appStore.showError(error?.message || t('admin.gameRunReports.loadFailed'))
  } finally {
    if (controller === current) {
      controller = null
      if (!silent) loading.value = false
    }
  }
}

function handleSearch() {
  pagination.page = 1
  void loadReports()
}

function handleFilter() {
  pagination.page = 1
  void loadReports()
}

function handlePageChange(page: number) {
  pagination.page = page
  void loadReports()
}

function handlePageSizeChange(pageSize: number) {
  pagination.pageSize = pageSize
  pagination.page = 1
  void loadReports()
}

onMounted(() => {
  void loadReports()
  refreshTimer = window.setInterval(() => void loadReports(true), 15_000)
})

onUnmounted(() => {
  controller?.abort()
  if (refreshTimer) window.clearInterval(refreshTimer)
})
</script>
