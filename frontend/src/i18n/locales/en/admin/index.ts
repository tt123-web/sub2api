import overview from './overview'
import channels from './channels'
import accounts from './accounts'
import resources from './resources'
import ops from './ops'
import settings from './settings'
import audit from './audit'
import promptAudit from './promptAudit'
import pandaLicenses from './pandaLicenses'

const mainAccounts = {
  mainAccounts: {
    title: 'Panda Main Accounts',
    description: 'View Panda Relay master accounts and complete 40-character Tokens',
    search: 'Search tenant, account, CUID, platform, or Token',
    name: 'Master account',
    platform: 'Platform',
    cuid: 'CUID',
    amount: 'Panda amount',
    status: 'Status',
    token: 'Panda Token (plain)',
    configured: 'Configured',
    unconfigured: 'Not configured',
    expired: 'Expired',
    unnamed: 'Unnamed',
    copyToken: 'Copy Token',
    copied: 'Copied',
    loadFailed: 'Failed to load Panda master accounts',
    clearLogs: 'Clear Relay logs',
    confirmClearLogs: 'Clear all Panda Relay logs? This cannot be undone.',
    logsCleared: 'Cleared {count} Panda Relay logs',
    clearLogsFailed: 'Failed to clear Panda Relay logs'
  }
}
import gameRunReports from './gameRunReports'
import appCallStats from './appCallStats'

export default {
  ...overview,
  ...channels,
  ...accounts,
  ...resources,
  ...ops,
  ...settings,
  ...audit,
  ...promptAudit,
  ...pandaLicenses,
  ...mainAccounts,
  ...gameRunReports,
  ...appCallStats,
}
