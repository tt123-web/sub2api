import overview from './overview'
import channels from './channels'
import accounts from './accounts'
import resources from './resources'
import ops from './ops'
import settings from './settings'
import audit from './audit'
import promptAudit from './promptAudit'
import pandaLicenses from './pandaLicenses'
import gameRunReports from './gameRunReports'
import appCallStats from './appCallStats'

const mainAccounts = {
  mainAccounts: {
    title: 'Panda 主账号',
    description: '查看 Panda Relay 主账号及完整 40 位 Token',
    search: '搜索租户、账号、CUID、平台或 Token',
    name: '主账号',
    platform: '平台',
    cuid: 'CUID',
    token: 'Panda Token（明文）',
    amount: 'Panda 金额',
    status: '状态',
    configured: '已配置',
    unconfigured: '未配置',
    expired: '已过期',
    unnamed: '未命名',
    copyToken: '复制 Token',
    copied: '已复制',
    loadFailed: 'Panda 主账号加载失败',
    clearLogs: '清理 Relay 日志',
    confirmClearLogs: '确定清理全部 Panda Relay 日志吗？此操作不可撤销。',
    logsCleared: '已清理 {count} 条 Panda Relay 日志',
    clearLogsFailed: 'Panda Relay 日志清理失败'
  }
}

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
  ...appCallStats
}
