<template>
  <AppLayout>
    <TablePageLayout>
      <template #actions>
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="btn btn-danger"
            :title="t('admin.mainAccounts.clearLogs')"
            :disabled="loading || clearingLogs"
            @click="clearLogs"
          >
            <Icon name="trash" size="md" />
            <span class="hidden sm:inline">{{ t('admin.mainAccounts.clearLogs') }}</span>
          </button>
          <button type="button" class="btn btn-secondary" :title="t('common.refresh')" :disabled="loading || clearingLogs" @click="load">
            <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
          </button>
        </div>
      </template>
      <template #filters>
        <div class="flex flex-wrap items-center gap-3">
          <div class="min-w-64 flex-1 lg:max-w-sm">
            <SearchInput v-model="search" :placeholder="t('admin.mainAccounts.search')" @search="handleSearch" />
          </div>
        </div>
      </template>
      <template #table>
        <DataTable :columns="columns" :data="visibleAccounts" :loading="loading" :fixed-layout="true" table-min-width="1100px">
          <template #cell-name="{ row }">
            <div class="min-w-40">
              <div class="font-medium text-gray-900 dark:text-gray-100">{{ row.name || t('admin.mainAccounts.unnamed') }}</div>
              <div class="font-mono text-xs text-gray-500 dark:text-dark-400">{{ row.tenant_id }}</div>
            </div>
          </template>
          <template #cell-platform="{ row }"><span class="text-sm text-gray-700 dark:text-gray-300">{{ row.platform }}</span></template>
          <template #cell-cuid="{ row }"><code class="font-mono text-xs text-gray-700 dark:text-gray-300">{{ row.cuid || '-' }}</code></template>
          <template #cell-token="{ row }">
            <div class="flex min-w-96 items-center gap-2">
              <code class="min-w-0 flex-1 break-all font-mono text-xs text-gray-900 dark:text-gray-100">{{ row.token || '-' }}</code>
              <button v-if="row.token" type="button" class="btn btn-secondary shrink-0 px-2 py-1" :title="t('admin.mainAccounts.copyToken')" @click="copyToken(row.token)">
                <Icon name="copy" size="xs" />
              </button>
            </div>
          </template>
          <template #cell-amount="{ row }"><code class="font-mono text-sm font-semibold text-gray-900 dark:text-gray-100">{{ formatAmount(accountAmount(row)) }}</code></template>
          <template #cell-status="{ row }">
            <span :class="['badge', row.expired ? 'badge-warning' : row.configured ? 'badge-success' : 'badge-secondary']">
              {{ row.expired ? t('admin.mainAccounts.expired') : row.configured ? t('admin.mainAccounts.configured') : t('admin.mainAccounts.unconfigured') }}
            </span>
          </template>
        </DataTable>
      </template>
      <template #pagination>
        <Pagination v-if="pagination.total > 0" :page="pagination.page" :page-size="pagination.pageSize" :total="pagination.total" @update:page="pagination.page = $event" @update:pageSize="pagination.pageSize = $event" />
      </template>
    </TablePageLayout>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type { PandaMasterAccount } from '@/api/admin/mainAccounts'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const appStore = useAppStore()
const loading = ref(false)
const clearingLogs = ref(false)
const search = ref('')
const accounts = ref<PandaMasterAccount[]>([])
const pagination = reactive({ page: 1, pageSize: 20, total: 0 })
const columns = computed<Column[]>(() => [
  { key: 'name', label: t('admin.mainAccounts.name'), sortable: true },
  { key: 'platform', label: t('admin.mainAccounts.platform') },
  { key: 'cuid', label: t('admin.mainAccounts.cuid') },
  { key: 'token', label: t('admin.mainAccounts.token') },
  { key: 'amount', label: t('admin.mainAccounts.amount') },
  { key: 'status', label: t('admin.mainAccounts.status') }
])
const filteredAccounts = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return accounts.value
  return accounts.value.filter((account) => `${account.name} ${account.tenant_id} ${account.cuid} ${account.platform} ${account.token}`.toLowerCase().includes(query))
})
const visibleAccounts = computed(() => {
  const start = (pagination.page - 1) * pagination.pageSize
  return filteredAccounts.value.slice(start, start + pagination.pageSize)
})
function formatAmount(value: unknown) {
  if (value == null || value === '') return '-'
  if (typeof value === 'number') return value.toLocaleString()
  return String(value)
}
function accountAmount(account: PandaMasterAccount) {
  if (account.amount != null && account.amount !== '') return account.amount
  if (account.balance == null || account.balance === '') return null
  if (typeof account.balance !== 'object') return account.balance
  const balance = account.balance as Record<string, unknown>
  for (const key of ['amount', 'balance', 'money', 'availableBalance', 'available_balance', 'cash']) {
    if (balance[key] != null && balance[key] !== '') return balance[key]
  }
  return null
}
async function load() {
  loading.value = true
  try {
    const result = await adminAPI.mainAccounts.list()
    accounts.value = result.items || []
    pagination.total = filteredAccounts.value.length
    pagination.page = 1
  } catch (error: any) {
    appStore.showError(error?.message || t('admin.mainAccounts.loadFailed'))
  } finally {
    loading.value = false
  }
}
function handleSearch() {
  pagination.page = 1
  pagination.total = filteredAccounts.value.length
}

async function clearLogs() {
  if (clearingLogs.value || !window.confirm(t('admin.mainAccounts.confirmClearLogs'))) return
  clearingLogs.value = true
  try {
    const result = await adminAPI.pandaLicenses.clearLogs()
    appStore.showSuccess(t('admin.mainAccounts.logsCleared', { count: result.deleted }))
  } catch (error: any) {
    appStore.showError(error?.message || t('admin.mainAccounts.clearLogsFailed'))
  } finally {
    clearingLogs.value = false
  }
}
async function copyToken(token: string) {
  try {
    await navigator.clipboard.writeText(token)
    appStore.showSuccess(t('admin.mainAccounts.copied'))
  } catch {
    appStore.showError(t('common.copyFailed'))
  }
}
onMounted(() => void load())
</script>
