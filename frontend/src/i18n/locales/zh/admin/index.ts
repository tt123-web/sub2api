import overview from './overview'
import channels from './channels'
import accounts from './accounts'
import resources from './resources'
import ops from './ops'
import settings from './settings'
import pandaLicenses from './pandaLicenses'

export default {
  ...overview,
  ...channels,
  ...accounts,
  ...pandaLicenses,
  ...resources,
  ...ops,
  ...settings,
}
