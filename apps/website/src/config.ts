export interface SiteConfig {
  siteName: string;
  apiBaseUrl: string;
  contactPhone: string;
  appDownloadUrl: string;
  env: string;
}

function readConfig(): SiteConfig {
  if (typeof __SITE_CONFIG__ !== "undefined") {
    return __SITE_CONFIG__;
  }
  return {
    siteName: "守伴 GuardCare",
    apiBaseUrl: "http://localhost:8080/api/v1",
    contactPhone: "400-000-0000",
    appDownloadUrl: "",
    env: "dev",
  };
}

export const SITE_CONFIG: SiteConfig = readConfig();
export const IS_DEV = SITE_CONFIG.env === "dev" || SITE_CONFIG.env === "development";

/** 把展示用电话（如 400-000-0000）转成 tel: 链接，只保留数字与加号。 */
export function telHref(phone: string): string {
  return `tel:${phone.replace(/[^\d+]/g, "")}`;
}
