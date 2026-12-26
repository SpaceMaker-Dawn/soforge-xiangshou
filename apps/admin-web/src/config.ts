export interface AppConfig {
  appName: string;
  apiBaseUrl: string;
  defaultCountyId: string;
  env: string;
  /** 无操作多少秒进入「守夜屏保」，0 表示关闭 */
  idleScreensaverSeconds: number;
  /** 无操作多少秒自动退出登录（应大于等于屏保秒数） */
  idleLogoutSeconds: number;
}

function readConfig(): AppConfig {
  if (typeof __APP_CONFIG__ !== "undefined") {
    return __APP_CONFIG__;
  }
  return {
    appName: "守伴运营后台",
    apiBaseUrl: "http://localhost:8080/api/v1",
    defaultCountyId: "",
    env: "dev",
    idleScreensaverSeconds: 180,
    idleLogoutSeconds: 900,
  };
}

export const APP_CONFIG: AppConfig = readConfig();
export const IS_DEV = APP_CONFIG.env === "dev" || APP_CONFIG.env === "development";
