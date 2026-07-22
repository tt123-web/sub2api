import overview from './overview'
import channels from './channels'
import accounts from './accounts'
import resources from './resources'
import ops from './ops'
import settings from './settings'
import pandaLicenses from './pandaLicenses'
import gameRunReports from './gameRunReports'

export default {
  ...overview,
  ...channels,
  ...accounts,
  ...pandaLicenses,
  ...gameRunReports,
  ...resources,
  ...ops,
  ...settings,
}
