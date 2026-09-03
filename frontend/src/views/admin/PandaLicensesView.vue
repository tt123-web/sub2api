<template>
  <AppLayout>
    <TablePageLayout>
      <template #actions>
        <div class="flex flex-wrap items-center gap-2">
          <div class="inline-flex w-fit rounded-md border border-gray-200 bg-white p-1 dark:border-dark-700 dark:bg-dark-800" role="tablist">
          <button
            v-for="tab in tabs"
            :key="tab.value"
            type="button"
            role="tab"
            :aria-selected="activeTab === tab.value"
            :class="[
              'rounded px-4 py-2 text-sm font-medium transition-colors',
              activeTab === tab.value
                ? 'bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300'
                : 'text-gray-500 hover:text-gray-800 dark:text-dark-300 dark:hover:text-gray-100'
            ]"
            @click="switchTab(tab.value)"
          >
            {{ tab.label }}
          </button>
          </div>
          <button
            v-if="activeTab === 'logs'"
            type="button"
            class="btn btn-danger"
            :title="t('admin.pandaLicenses.clearLogs')"
            :disabled="logsLoading || clearingLogs"
            @click="clearLogs"
          >
            <Icon name="trash" size="md" />
            <span class="hidden sm:inline">{{ t('admin.pandaLicenses.clearLogs') }}</span>
          </button>
        </div>
      </template>

      <template #filters>
        <div v-if="activeTab === 'licenses'" class="flex flex-wrap items-center gap-3">
          <div class="min-w-64 flex-1 lg:max-w-sm">
            <SearchInput
              v-model="search"
              :placeholder="t('admin.pandaLicenses.search')"
              @search="handleSearch"
            />
          </div>
          <Select
            v-model="filters.clientType"
            :options="clientTypeOptions"
            class="w-40"
            @change="handleFilter"
          />
          <Select
            v-model="filters.authorization"
            :options="authorizationOptions"
            class="w-40"
            @change="handleFilter"
          />
          <Select
            v-model="filters.state"
            :options="stateOptions"
            class="w-36"
            @change="handleFilter"
          />
          <Select
            v-model="filters.presence"
            :options="presenceOptions"
            class="w-36"
            @change="handleFilter"
          />
          <button
            type="button"
            class="btn btn-secondary ml-auto"
            :title="t('common.refresh')"
            :disabled="loading"
            @click="loadLicenses()"
          >
            <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
          </button>
        </div>

        <div v-else class="flex flex-wrap items-center gap-3">
          <div class="min-w-64 flex-1 lg:max-w-sm">
            <SearchInput
              v-model="logSearch"
              :placeholder="t('admin.pandaLicenses.logSearch')"
              @search="handleLogSearch"
            />
          </div>
          <input
            v-model="logFilters.tenantId"
            class="input w-48 font-mono text-sm"
            :placeholder="t('admin.pandaLicenses.logTenant')"
            @keyup.enter="handleLogFilter"
            @change="handleLogFilter"
          />
          <Select
            v-model="logFilters.level"
            :options="logLevelOptions"
            class="w-36"
            @change="handleLogFilter"
          />
          <label class="flex items-center gap-2 text-xs text-gray-500 dark:text-dark-300">
            <span>{{ t('admin.pandaLicenses.logFrom') }}</span>
            <input
              v-model="logFilters.from"
              type="datetime-local"
              class="input w-48 text-sm"
              @change="handleLogFilter"
            />
          </label>
          <label class="flex items-center gap-2 text-xs text-gray-500 dark:text-dark-300">
            <span>{{ t('admin.pandaLicenses.logTo') }}</span>
            <input
              v-model="logFilters.to"
              type="datetime-local"
              class="input w-48 text-sm"
              @change="handleLogFilter"
            />
          </label>
          <button
            type="button"
            class="btn btn-secondary ml-auto"
            :title="t('common.refresh')"
            :disabled="logsLoading"
            @click="loadLogs()"
          >
            <Icon name="refresh" size="md" :class="logsLoading ? 'animate-spin' : ''" />
          </button>
        </div>
      </template>

      <template #table>
        <DataTable
          v-if="activeTab === 'licenses'"
          :columns="columns"
          :data="licenses"
          :loading="loading"
          :server-side-sort="true"
          default-sort-key="created_at"
          default-sort-order="desc"
          @sort="handleSort"
        >
          <template #cell-license_id="{ value }">
            <code class="font-mono text-sm font-semibold text-gray-900 dark:text-gray-100">
              {{ value }}
            </code>
          </template>

          <template #cell-client_type="{ row }">
            <span :class="['badge', clientTypeMeta(row.client_type).badgeClass]">
              {{ clientTypeLabel(row.client_type) }}
            </span>
          </template>

          <template #cell-tenant_id="{ value }">
            <span class="font-mono text-xs text-gray-600 dark:text-gray-300">{{ value }}</span>
          </template>

          <template #cell-device_suffix="{ value }">
            <span class="font-mono text-xs text-gray-600 dark:text-gray-300">...{{ value }}</span>
          </template>

          <template #cell-note="{ row }">
            <button
              type="button"
              class="group flex min-w-36 max-w-56 items-center gap-2 text-left"
              :title="t('admin.pandaLicenses.editNote')"
              @click="openNote(row)"
            >
              <span :class="['min-w-0 flex-1 truncate text-sm', row.note ? 'text-gray-700 dark:text-gray-200' : 'text-gray-400']">
                {{ row.note || t('admin.pandaLicenses.noNote') }}
              </span>
              <Icon name="edit" size="sm" class="shrink-0 text-gray-400 opacity-50 transition-opacity group-hover:opacity-100" />
            </button>
          </template>

          <template #cell-authorization="{ row }">
            <span :class="['badge', row.verified ? 'badge-success' : 'badge-warning']">
              {{ row.verified ? t('admin.pandaLicenses.verified') : t('admin.pandaLicenses.trial') }}
            </span>
          </template>

          <template #cell-usage="{ row }">
            <span v-if="row.verified" class="text-sm text-gray-600 dark:text-gray-300">
              {{ t('admin.pandaLicenses.unlimited') }}
            </span>
            <div v-else class="min-w-28">
              <div class="mb-1 text-xs text-gray-600 dark:text-gray-300">
                {{
                  t('admin.pandaLicenses.secondsUsage', {
                    used: Math.min(row.trial_seconds_per_day, Math.floor(row.used_seconds)),
                    total: row.trial_seconds_per_day
                  })
                }}
              </div>
              <div class="h-1.5 overflow-hidden rounded bg-gray-200 dark:bg-dark-700">
                <div
                  class="h-full bg-amber-500"
                  :style="{ width: `${usagePercent(row)}%` }"
                ></div>
              </div>
            </div>
          </template>

          <template #cell-presence="{ row }">
            <span :class="['badge', row.online ? 'badge-success' : 'badge-gray']">
              {{ row.online ? t('admin.pandaLicenses.online') : t('admin.pandaLicenses.offline') }}
            </span>
          </template>

          <template #cell-state="{ row }">
            <span :class="['badge', row.disabled ? 'badge-danger' : 'badge-success']">
              {{ row.disabled ? t('admin.pandaLicenses.disabled') : t('admin.pandaLicenses.enabled') }}
            </span>
          </template>

          <template #cell-last_seen_at="{ value }">
            <span class="whitespace-nowrap text-xs text-gray-500 dark:text-dark-400">
              {{ value ? formatDateTime(value) : t('admin.pandaLicenses.neverSeen') }}
            </span>
          </template>

          <template #cell-created_at="{ value }">
            <span class="whitespace-nowrap text-xs text-gray-500 dark:text-dark-400">
              {{ formatDateTime(value) }}
            </span>
          </template>

          <template #cell-actions="{ row }">
            <div class="flex min-w-44 items-center justify-end gap-1">
              <button
                type="button"
                class="action-icon"
                :title="row.verified ? t('admin.pandaLicenses.unapprove') : t('admin.pandaLicenses.approve')"
                @click="openAction(row.verified ? 'unapprove' : 'approve', row)"
              >
                <Icon :name="row.verified ? 'xCircle' : 'checkCircle'" size="sm" />
              </button>
              <button
                type="button"
                class="action-icon"
                :title="row.disabled ? t('admin.pandaLicenses.enable') : t('admin.pandaLicenses.disable')"
                @click="openAction(row.disabled ? 'enable' : 'disable', row)"
              >
                <Icon :name="row.disabled ? 'play' : 'ban'" size="sm" />
              </button>
              <button
                type="button"
                class="action-icon"
                :title="t('admin.pandaLicenses.resetUsage')"
                @click="openAction('resetUsage', row)"
              >
                <Icon name="refresh" size="sm" />
              </button>
              <button
                type="button"
                class="action-icon"
                :title="t('admin.pandaLicenses.reissue')"
                @click="openAction('reissue', row)"
              >
                <Icon name="key" size="sm" />
              </button>
              <button
                type="button"
                class="action-icon"
                :title="t('admin.pandaLicenses.audits')"
                @click="openAudits(row)"
              >
                <Icon name="clock" size="sm" />
              </button>
              <button
                type="button"
                class="action-icon text-red-600 hover:text-red-700"
                :title="t('admin.pandaLicenses.delete')"
                @click="openAction('delete', row)"
              >
                <Icon name="trash" size="sm" />
              </button>
            </div>
          </template>
        </DataTable>

        <DataTable
          v-else
          :columns="logColumns"
          :data="logs"
          :loading="logsLoading"
          :fixed-layout="true"
          table-min-width="1280px"
          :server-side-sort="true"
          default-sort-key="reported_at"
          default-sort-order="desc"
          @sort="handleLogSort"
        >
          <template #cell-reported_at="{ value }">
            <span class="whitespace-nowrap text-xs text-gray-500 dark:text-dark-300">
              {{ formatDateTime(value) }}
            </span>
          </template>
          <template #cell-level="{ value }">
            <span :class="['badge', logLevelClass(value)]">
              {{ logLevelLabel(value) }}
            </span>
          </template>
          <template #cell-tenant_id="{ row }">
            <div class="min-w-40">
              <div class="font-mono text-xs text-gray-700 dark:text-gray-200">
                {{ row.tenant_id || '-' }}
              </div>
              <div v-if="row.license_id" class="mt-1 font-mono text-xs text-gray-400">
                {{ row.license_id }}
              </div>
            </div>
          </template>
          <template #cell-account_suffix="{ value }">
            <span class="whitespace-nowrap font-mono text-xs">
              {{ value ? `...${value}` : '-' }}
            </span>
          </template>
          <template #cell-event="{ value }">
            <span class="whitespace-nowrap text-sm">{{ logEventLabel(value) }}</span>
          </template>
          <template #cell-operation="{ value }">
            <span class="whitespace-nowrap text-xs text-gray-500 dark:text-dark-300">
              {{ value ? logOperationLabel(value) : '-' }}
            </span>
          </template>
          <template #cell-code="{ value }">
            <code class="whitespace-nowrap font-mono text-xs">{{ value || '-' }}</code>
          </template>
          <template #cell-message="{ row }">
            <div class="min-w-72 max-w-2xl whitespace-normal break-words text-sm">
              {{ row.message }}
              <details v-if="hasLogContext(row.context)" class="mt-2 text-xs text-gray-500 dark:text-dark-300">
                <summary class="cursor-pointer select-none">{{ t('admin.pandaLicenses.logContext') }}</summary>
                <pre class="mt-2 max-h-40 overflow-auto whitespace-pre-wrap break-all rounded bg-gray-50 p-2 font-mono text-xs dark:bg-dark-900">{{ formatLogContext(row.context) }}</pre>
              </details>
            </div>
          </template>
        </DataTable>
      </template>

      <template #pagination>
        <Pagination
          v-if="activeTab === 'licenses' && pagination.total > 0"
          :page="pagination.page"
          :page-size="pagination.pageSize"
          :total="pagination.total"
          @update:page="handlePageChange"
          @update:pageSize="handlePageSizeChange"
        />
        <Pagination
          v-else-if="activeTab === 'logs' && logPagination.total > 0"
          :page="logPagination.page"
          :page-size="logPagination.pageSize"
          :total="logPagination.total"
          @update:page="handleLogPageChange"
          @update:pageSize="handleLogPageSizeChange"
        />
      </template>
    </TablePageLayout>

    <ConfirmDialog
      :show="Boolean(pendingAction)"
      :title="pendingActionTitle"
      :message="pendingActionMessage"
      :confirm-text="pendingActionTitle"
      :danger="pendingAction?.name === 'disable' || pendingAction?.name === 'reissue' || pendingAction?.name === 'delete'"
      @confirm="confirmAction"
      @cancel="pendingAction = null"
    />

    <BaseDialog
      :show="showNoteDialog"
      :title="t('admin.pandaLicenses.noteTitle', { id: noteLicense?.license_id || '' })"
      width="normal"
      @close="closeNote"
    >
      <div>
        <label class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-200">
          {{ t('admin.pandaLicenses.note') }}
        </label>
        <input
          v-model="noteValue"
          maxlength="200"
          class="input w-full"
          :placeholder="t('admin.pandaLicenses.notePlaceholder')"
          @keyup.enter="saveNote"
        />
      </div>
      <template #footer>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-secondary" :disabled="noteSaving" @click="closeNote">
            {{ t('common.cancel') }}
          </button>
          <button type="button" class="btn btn-primary" :disabled="noteSaving" @click="saveNote">
            {{ t('common.save') }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <BaseDialog
      :show="showReissuedKey"
      :title="t('admin.pandaLicenses.reissuedTitle')"
      width="normal"
      :close-on-escape="false"
      @close="closeReissuedKey"
    >
      <div class="space-y-4">
        <p class="text-sm text-amber-700 dark:text-amber-300">
          {{ t('admin.pandaLicenses.reissuedWarning') }}
        </p>
        <div class="flex items-center gap-2">
          <input
            :value="reissuedKey"
            class="input min-w-0 flex-1 font-mono text-xs"
            readonly
            @focus="($event.target as HTMLInputElement).select()"
          />
          <button
            type="button"
            class="btn btn-secondary"
            :title="t('admin.pandaLicenses.copyKey')"
            @click="copyReissuedKey"
          >
            <Icon :name="keyCopied ? 'check' : 'copy'" size="md" />
          </button>
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end">
          <button type="button" class="btn btn-primary" @click="closeReissuedKey">
            {{ t('admin.pandaLicenses.close') }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <BaseDialog
      :show="showAudits"
      :title="t('admin.pandaLicenses.auditTitle', { id: auditLicense?.license_id || '' })"
      width="wide"
      @close="closeAudits"
    >
      <div class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead class="border-b border-gray-200 text-xs text-gray-500 dark:border-dark-700 dark:text-dark-400">
            <tr>
              <th class="px-3 py-2">{{ t('admin.pandaLicenses.auditTime') }}</th>
              <th class="px-3 py-2">{{ t('admin.pandaLicenses.auditAction') }}</th>
              <th class="px-3 py-2">{{ t('admin.pandaLicenses.auditActor') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-if="auditsLoading">
              <td colspan="3" class="px-3 py-8 text-center text-gray-500">
                {{ t('common.loading') }}
              </td>
            </tr>
            <tr v-else-if="audits.length === 0">
              <td colspan="3" class="px-3 py-8 text-center text-gray-500">
                {{ t('admin.pandaLicenses.noAudits') }}
              </td>
            </tr>
            <tr v-for="entry in audits" v-else :key="entry.id">
              <td class="whitespace-nowrap px-3 py-3">{{ formatDateTime(entry.created_at) }}</td>
              <td class="px-3 py-3">{{ auditActionLabel(entry.action) }}</td>
              <td class="px-3 py-3">
                {{ entry.actor_user_id || t('admin.pandaLicenses.systemActor') }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <template #footer>
        <div class="flex justify-end">
          <button type="button" class="btn btn-secondary" @click="closeAudits">
            {{ t('admin.pandaLicenses.close') }}
          </button>
        </div>
      </template>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useClipboard } from '@/composables/useClipboard'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import pandaLicensesAPI, {
  type PandaLicense,
  type PandaLicenseAudit,
  type PandaRelayLog
} from '@/api/admin/pandaLicenses'
import { formatDateTime } from '@/utils/format'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Select from '@/components/common/Select.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'

type ActionName = 'approve' | 'unapprove' | 'disable' | 'enable' | 'resetUsage' | 'reissue' | 'delete'
type PendingAction = { name: ActionName; license: PandaLicense }
type ActiveTab = 'licenses' | 'logs'
type LogLevel = PandaRelayLog['level']

type ClientTypeMeta = {
  labelKey: string
  badgeClass: string
}

// Keep client-type presentation in one extensible dictionary. Adding a new
// authorization platform only requires adding its value and translation key.
const CLIENT_TYPE_DICTIONARY: Record<string, ClientTypeMeta> = {
  panda_relay: {
    labelKey: 'admin.pandaLicenses.clientTypes.pandaRelay',
    badgeClass: 'badge-gray'
  },
  blackjack_desktop: {
    labelKey: 'admin.pandaLicenses.clientTypes.blackjackDesktop',
    badgeClass: 'badge-info'
  },
  new_app: {
    labelKey: 'admin.pandaLicenses.clientTypes.newApp',
    badgeClass: 'badge-info'
  }
}

const { t, te } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

const licenses = ref<PandaLicense[]>([])
const loading = ref(false)
const activeTab = ref<ActiveTab>('licenses')
const search = ref('')
const filters = reactive({ clientType: '', authorization: '', state: '', presence: '' })
const pagination = reactive({ page: 1, pageSize: getPersistedPageSize(), total: 0 })
const sort = reactive({ by: 'created_at', order: 'desc' as 'asc' | 'desc' })
const pendingAction = ref<PendingAction | null>(null)
const reissuedKey = ref('')
const showReissuedKey = ref(false)
const keyCopied = ref(false)
const showAudits = ref(false)
const auditLicense = ref<PandaLicense | null>(null)
const audits = ref<PandaLicenseAudit[]>([])
const auditsLoading = ref(false)
const showNoteDialog = ref(false)
const noteLicense = ref<PandaLicense | null>(null)
const noteValue = ref('')
const noteSaving = ref(false)
const logs = ref<PandaRelayLog[]>([])
const logsLoading = ref(false)
const clearingLogs = ref(false)
const logSearch = ref('')
const logFilters = reactive({ tenantId: '', level: '', from: '', to: '' })
const logPagination = reactive({ page: 1, pageSize: getPersistedPageSize(), total: 0 })
const logSort = reactive({ by: 'reported_at', order: 'desc' as 'asc' | 'desc' })
let controller: AbortController | null = null
let logController: AbortController | null = null
let refreshTimer: number | undefined

const tabs = computed(() => [
  { value: 'licenses' as const, label: t('admin.pandaLicenses.licenseTab') },
  { value: 'logs' as const, label: t('admin.pandaLicenses.logTab') }
])
const logLevelOptions = computed(() => [
  { value: '', label: t('admin.pandaLicenses.allLogLevels') },
  { value: 'info', label: t('admin.pandaLicenses.logLevels.info') },
  { value: 'warning', label: t('admin.pandaLicenses.logLevels.warning') },
  { value: 'error', label: t('admin.pandaLicenses.logLevels.error') },
  { value: 'critical', label: t('admin.pandaLicenses.logLevels.critical') },
  { value: 'debug', label: t('admin.pandaLicenses.logLevels.debug') }
])
const clientTypeOptions = computed(() => [
  { value: '', label: t('admin.pandaLicenses.allClientTypes') },
  ...Object.entries(CLIENT_TYPE_DICTIONARY).map(([value, meta]) => ({
    value,
    label: t(meta.labelKey)
  }))
])
const authorizationOptions = computed(() => [
  { value: '', label: t('admin.pandaLicenses.allAuthorization') },
  { value: 'verified', label: t('admin.pandaLicenses.verified') },
  { value: 'trial', label: t('admin.pandaLicenses.trial') }
])
const stateOptions = computed(() => [
  { value: '', label: t('admin.pandaLicenses.allStates') },
  { value: 'enabled', label: t('admin.pandaLicenses.enabled') },
  { value: 'disabled', label: t('admin.pandaLicenses.disabled') }
])
const presenceOptions = computed(() => [
  { value: '', label: t('admin.pandaLicenses.allPresence') },
  { value: 'online', label: t('admin.pandaLicenses.online') },
  { value: 'offline', label: t('admin.pandaLicenses.offline') }
])

const columns = computed<Column[]>(() => [
  { key: 'license_id', label: t('admin.pandaLicenses.licenseId'), sortable: true },
  { key: 'client_type', label: t('admin.pandaLicenses.clientType') },
  { key: 'tenant_id', label: t('admin.pandaLicenses.tenant'), sortable: true },
  { key: 'device_suffix', label: t('admin.pandaLicenses.device') },
  { key: 'note', label: t('admin.pandaLicenses.note') },
  { key: 'authorization', label: t('admin.pandaLicenses.authorization'), sortable: true },
  { key: 'usage', label: t('admin.pandaLicenses.usage'), sortable: true },
  { key: 'presence', label: t('admin.pandaLicenses.presence'), sortable: true },
  { key: 'state', label: t('admin.pandaLicenses.state'), sortable: true },
  { key: 'last_seen_at', label: t('admin.pandaLicenses.lastSeen'), sortable: true },
  { key: 'created_at', label: t('admin.pandaLicenses.createdAt'), sortable: true },
  { key: 'actions', label: t('admin.pandaLicenses.actions') }
])

const logColumns = computed<Column[]>(() => [
  { key: 'reported_at', label: t('admin.pandaLicenses.logTime'), sortable: true, width: '170px' },
  { key: 'level', label: t('admin.pandaLicenses.logLevel'), sortable: true, width: '90px' },
  { key: 'tenant_id', label: t('admin.pandaLicenses.tenant'), sortable: true, width: '190px' },
  { key: 'account_suffix', label: t('admin.pandaLicenses.logAccount'), width: '100px' },
  { key: 'event', label: t('admin.pandaLicenses.logEvent'), sortable: true, width: '150px' },
  { key: 'operation', label: t('admin.pandaLicenses.logOperation'), width: '120px' },
  { key: 'code', label: t('admin.pandaLicenses.logCode'), width: '100px' },
  { key: 'message', label: t('admin.pandaLicenses.logMessage'), width: '360px' }
])

const actionTranslation = (prefix: 'confirm' | 'title', name: ActionName) => {
  const titleKeys: Record<ActionName, string> = {
    approve: 'approve',
    unapprove: 'unapprove',
    disable: 'disable',
    enable: 'enable',
    resetUsage: 'resetUsage',
    reissue: 'reissue',
    delete: 'delete'
  }
  const key = prefix === 'confirm'
    ? `admin.pandaLicenses.confirm${titleKeys[name][0].toUpperCase()}${titleKeys[name].slice(1)}`
    : `admin.pandaLicenses.${titleKeys[name]}`
  return t(key)
}

const pendingActionTitle = computed(() =>
  pendingAction.value ? actionTranslation('title', pendingAction.value.name) : ''
)
const pendingActionMessage = computed(() =>
  pendingAction.value ? actionTranslation('confirm', pendingAction.value.name) : ''
)

function normalizedClientType(value: unknown) {
  return String(value || '').trim().toLowerCase()
}

function clientTypeMeta(value: unknown): ClientTypeMeta {
  const clientType = normalizedClientType(value)
  return CLIENT_TYPE_DICTIONARY[clientType] || {
    labelKey: 'admin.pandaLicenses.clientTypes.unknown',
    badgeClass: 'badge-warning'
  }
}

function clientTypeLabel(value: unknown) {
  const clientType = normalizedClientType(value)
  const meta = clientTypeMeta(clientType)
  return meta === CLIENT_TYPE_DICTIONARY[clientType]
    ? t(meta.labelKey)
    : t(meta.labelKey, { type: clientType || '-' })
}

function usagePercent(row: PandaLicense) {
  if (row.trial_seconds_per_day <= 0) return 0
  return Math.min(100, Math.max(0, (row.used_seconds / row.trial_seconds_per_day) * 100))
}

async function loadLicenses(silent = false) {
  controller?.abort()
  const current = new AbortController()
  controller = current
  if (!silent) loading.value = true
  try {
    const result = await pandaLicensesAPI.list(
      pagination.page,
      pagination.pageSize,
      {
        search: search.value || undefined,
        client_type: filters.clientType || undefined,
        authorization: filters.authorization || undefined,
        state: filters.state || undefined,
        presence: filters.presence || undefined,
        sort_by: sort.by,
        sort_order: sort.order
      },
      { signal: current.signal }
    )
    if (current.signal.aborted || controller !== current) return
    licenses.value = result.items
    pagination.total = result.total
  } catch (error: any) {
    if (current.signal.aborted || error?.code === 'ERR_CANCELED') return
    appStore.showError(error?.message || t('admin.pandaLicenses.actionFailed'))
  } finally {
    if (controller === current) {
      controller = null
      if (!silent) loading.value = false
    }
  }
}

function handleSearch() {
  pagination.page = 1
  void loadLicenses()
}

function handleFilter() {
  pagination.page = 1
  void loadLicenses()
}

function handlePageChange(page: number) {
  pagination.page = page
  void loadLicenses()
}

function handlePageSizeChange(pageSize: number) {
  pagination.pageSize = pageSize
  pagination.page = 1
  void loadLicenses()
}

function handleSort(key: string, order: 'asc' | 'desc') {
  const aliases: Record<string, string> = {
    authorization: 'verified',
    usage: 'used_seconds',
    presence: 'last_seen_at',
    state: 'disabled'
  }
  sort.by = aliases[key] || key
  sort.order = order
  pagination.page = 1
  void loadLicenses()
}

function switchTab(tab: ActiveTab) {
  if (activeTab.value === tab) return
  activeTab.value = tab
  if (tab === 'logs') {
    controller?.abort()
    void loadLogs()
  } else {
    logController?.abort()
    void loadLicenses()
  }
}

function logTimeParam(value: string) {
  if (!value) return undefined
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? undefined : parsed.toISOString()
}

async function loadLogs(silent = false) {
  logController?.abort()
  const current = new AbortController()
  logController = current
  if (!silent) logsLoading.value = true
  try {
    const result = await pandaLicensesAPI.logs(
      logPagination.page,
      logPagination.pageSize,
      {
        search: logSearch.value || undefined,
        tenant_id: logFilters.tenantId || undefined,
        level: logFilters.level || undefined,
        from: logTimeParam(logFilters.from),
        to: logTimeParam(logFilters.to),
        sort_by: logSort.by,
        sort_order: logSort.order
      },
      { signal: current.signal }
    )
    if (current.signal.aborted || logController !== current) return
    logs.value = result.items
    logPagination.total = result.total
  } catch (error: any) {
    if (current.signal.aborted || error?.code === 'ERR_CANCELED') return
    appStore.showError(error?.message || t('admin.pandaLicenses.logLoadFailed'))
  } finally {
    if (logController === current) {
      logController = null
      if (!silent) logsLoading.value = false
    }
  }
}

async function clearLogs() {
  if (clearingLogs.value || !window.confirm(t('admin.pandaLicenses.confirmClearLogs'))) return
  clearingLogs.value = true
  try {
    const result = await pandaLicensesAPI.clearLogs()
    appStore.showSuccess(t('admin.pandaLicenses.logsCleared', { count: result.deleted }))
    logPagination.page = 1
    await loadLogs()
  } catch (error: any) {
    appStore.showError(error?.message || t('admin.pandaLicenses.clearLogsFailed'))
  } finally {
    clearingLogs.value = false
  }
}

function handleLogSearch() {
  logPagination.page = 1
  void loadLogs()
}

function handleLogFilter() {
  logPagination.page = 1
  void loadLogs()
}

function handleLogPageChange(page: number) {
  logPagination.page = page
  void loadLogs()
}

function handleLogPageSizeChange(pageSize: number) {
  logPagination.pageSize = pageSize
  logPagination.page = 1
  void loadLogs()
}

function handleLogSort(key: string, order: 'asc' | 'desc') {
  logSort.by = key
  logSort.order = order
  logPagination.page = 1
  void loadLogs()
}

function logLevelLabel(level: LogLevel) {
  return t(`admin.pandaLicenses.logLevels.${level}`)
}

function logLevelClass(level: LogLevel) {
  return {
    debug: 'badge-gray',
    info: 'badge-info',
    warning: 'badge-warning',
    error: 'badge-danger',
    critical: 'badge-danger'
  }[level] || 'badge-gray'
}

function logEventLabel(event: string) {
  const key = `admin.pandaLicenses.logEvents.${event}`
  return te(key) ? t(key) : event
}

function logOperationLabel(operation: string) {
  const key = `admin.pandaLicenses.logOperations.${operation}`
  return te(key) ? t(key) : operation
}

function hasLogContext(context: Record<string, unknown>) {
  return Boolean(context && Object.keys(context).length)
}

function formatLogContext(context: Record<string, unknown>) {
  return JSON.stringify(context, null, 2)
}

function openNote(license: PandaLicense) {
  noteLicense.value = license
  noteValue.value = license.note || ''
  showNoteDialog.value = true
}

function closeNote() {
  if (noteSaving.value) return
  showNoteDialog.value = false
  noteLicense.value = null
  noteValue.value = ''
}

async function saveNote() {
  const license = noteLicense.value
  if (!license || noteSaving.value) return
  noteSaving.value = true
  try {
    const updated = await pandaLicensesAPI.updateNote(license.license_id, noteValue.value)
    const index = licenses.value.findIndex((item) => item.license_id === updated.license_id)
    if (index >= 0) licenses.value[index] = updated
    appStore.showSuccess(t('admin.pandaLicenses.noteSaved'))
    noteSaving.value = false
    closeNote()
  } catch (error: any) {
    noteSaving.value = false
    appStore.showError(error?.message || t('admin.pandaLicenses.actionFailed'))
  }
}

function openAction(name: ActionName, license: PandaLicense) {
  pendingAction.value = { name, license }
}

async function confirmAction() {
  const action = pendingAction.value
  if (!action) return
  pendingAction.value = null
  try {
    if (action.name === 'reissue') {
      const issue = await pandaLicensesAPI.reissue(action.license.license_id)
      reissuedKey.value = issue.license_key
      showReissuedKey.value = true
      keyCopied.value = false
    } else {
      if (action.name === 'delete') {
        await pandaLicensesAPI.remove(action.license.license_id)
      } else {
        await pandaLicensesAPI[action.name](action.license.license_id)
      }
    }
    appStore.showSuccess(t('admin.pandaLicenses.actionSucceeded'))
    await loadLicenses(true)
  } catch (error: any) {
    appStore.showError(error?.message || t('admin.pandaLicenses.actionFailed'))
  }
}

async function copyReissuedKey() {
  if (!reissuedKey.value) return
  const copied = await copyToClipboard(reissuedKey.value, t('admin.pandaLicenses.copied'))
  if (copied) keyCopied.value = true
}

function closeReissuedKey() {
  showReissuedKey.value = false
  reissuedKey.value = ''
  keyCopied.value = false
}

async function openAudits(license: PandaLicense) {
  auditLicense.value = license
  audits.value = []
  showAudits.value = true
  auditsLoading.value = true
  try {
    const result = await pandaLicensesAPI.audits(license.license_id)
    audits.value = result.items
  } catch (error: any) {
    appStore.showError(error?.message || t('admin.pandaLicenses.actionFailed'))
  } finally {
    auditsLoading.value = false
  }
}

function closeAudits() {
  showAudits.value = false
  auditLicense.value = null
  audits.value = []
}

function auditActionLabel(action: string) {
  const key = `admin.pandaLicenses.actionNames.${action}`
  return te(key) ? t(key) : action
}

onMounted(() => {
  void loadLicenses()
  refreshTimer = window.setInterval(() => {
    if (activeTab.value === 'logs') {
      void loadLogs(true)
    } else if (!showAudits.value && !showReissuedKey.value && !pendingAction.value) {
      void loadLicenses(true)
    }
  }, 10_000)
})

onUnmounted(() => {
  controller?.abort()
  logController?.abort()
  if (refreshTimer) window.clearInterval(refreshTimer)
})
</script>

<style scoped>
.action-icon {
  @apply inline-flex h-8 w-8 items-center justify-center rounded-md text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-800 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:text-dark-300 dark:hover:bg-dark-700 dark:hover:text-gray-100;
}
</style>
