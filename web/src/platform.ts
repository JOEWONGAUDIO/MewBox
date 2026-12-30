import { t } from './i18n'
import { target } from './target'
import { version } from '../package.json'

export const appName = 'MewBox'
export const appVersion = 'v' + version
const synology = target === 'synology'
export const isNative = target !== 'docker'
export const edition = synology ? 'DSM' : isNative ? 'fnOS' : 'Docker'

export const platform = isNative
  ? {
      preferences: `mewbox.${target}.preferences`,
      get login() {
        return synology
          ? t('首次登录请使用在 DSM 套件安装向导中设置的管理密码。')
          : t('首次登录请使用在飞牛安装向导中设置的管理密码。')
      },
      initialFile: '',
      get openPanel() {
        return synology
          ? t('请在 DSM 套件中心打开 MewBox，或访问 http://NAS地址:9090/。')
          : t('请从飞牛桌面打开 MewBox 管理面板。')
      },
      get autoStart() {
        return synology
          ? t('请在 DSM 套件中心保持 MewBox 运行。NAS 开机或套件重启时，MewBox 会按此设置启动代理。')
          : t('NAS 开机后需由飞牛系统先启动应用。应用重启时也会使用此设置。')
      },
      get address() {
        return synology
          ? t('DSM 套件的代理端口固定为 7890。保存仅更新面板显示的 NAS 地址，留空时使用当前访问主机。')
          : t('保存仅更新面板显示的 NAS 地址，留空时使用当前访问主机。如需更改端口，请前往飞牛应用设置。')
      },
      access: (port: number) => t('代理端口为 {port}/TCP。请确认设备可通过局域网访问此端口。', { port }),
      get cores() {
        return synology
          ? t('两个内核随套件安装。请在 DSM 套件中心更新 MewBox 以升级内核。')
          : t('两个内核随应用安装。更新 MewBox 可同时更新内核版本。')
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
