export interface AppConfig {
  appName: string;
  apiBaseUrl: string;
  defaultCountyId: string;
  env: string;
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
  };
}

export const APP_CONFIG: AppConfig = readConfig();
export const IS_DEV = APP_CONFIG.env === "dev" || APP_CONFIG.env === "development";
