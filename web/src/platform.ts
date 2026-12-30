import { t } from './i18n'
import { version } from '../package.json'

export const appName = 'MewBox'
export const appVersion = 'v' + version
export const isFnos = import.meta.env.VITE_TARGET === 'fnos'
export const edition = isFnos ? 'fnOS' : 'Docker'

// The two deployment types use different installation and port instructions.
export const platform = isFnos
  ? {
      preferences: 'mewbox.fnos.preferences',
      get login() {
        return t('首次登录请使用在飞牛安装向导中设置的管理密码。')
      },
      initialFile: '',
      get openPanel() {
        return t('请从飞牛桌面打开 MewBox 管理面板。')
      },
      get autoStart() {
        return t('NAS 开机后需由飞牛系统先启动应用。应用重启时也会使用此设置。')
      },
      get address() {
        return t('保存仅更新面板显示的 NAS 地址，留空时使用当前访问主机。如需更改端口，请前往飞牛应用设置。')
      },
      access: (port: number) => t('代理端口为 {port}/TCP。请确认设备可通过局域网访问此端口。', { port }),
      get cores() {
        return t('两个内核随应用安装。更新 MewBox 可同时更新内核版本。')
      },
    }
  : {
      preferences: 'mewbox.docker.preferences',
      login: '',
      initialFile: 'admin-password.txt',
      get openPanel() {
        return t('请在浏览器中打开 http://NAS地址:9090/，如已修改映射，请使用实际端口。')
      },
      get autoStart() {
        return t('请在 Docker 中将容器设为开机自启。容器重启时也会使用此设置。')
      },
      get address() {
        return t('地址留空时使用当前访问主机。保存仅更新面板显示，实际端口由 Docker 映射决定。')
      },
      access: (port: number) =>
        t('请确认 NAS 的 {port} 端口已映射到容器 7890/TCP。容器的 9090/TCP 用于管理面板。', { port }),
      get cores() {
        return t('两个内核均随镜像打包。可通过更新 Docker 镜像更换内核版本。')
      },
    }
