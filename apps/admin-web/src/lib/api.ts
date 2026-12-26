import { ApiClient, ApiError } from "@guard-care/api-client";
import type { Envelope, TokenResult } from "@guard-care/contracts";
import { APP_CONFIG } from "../config";
import { tokenStore } from "./tokenStore";

let refreshInFlight: Promise<string | null> | null = null;

async function refreshAccessToken(): Promise<string | null> {
  const refreshToken = tokenStore.getRefreshToken();
  if (!refreshToken) return null;
  if (refreshInFlight) return refreshInFlight;
  refreshInFlight = (async () => {
    try {
      const res = await fetch(`${APP_CONFIG.apiBaseUrl.replace(/\/+$/, "")}/admin/auth/refresh`, {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ refreshToken }),
      });
      const payload = (await res.json()) as Envelope<TokenResult>;
      if (!res.ok || payload.code !== 0) {
        tokenStore.clear();
        return null;
      }
      tokenStore.setTokens({
        accessToken: payload.body.accessToken,
        refreshToken: payload.body.refreshToken,
      });
      return payload.body.accessToken;
    } catch {
      tokenStore.clear();
      return null;
    } finally {
      refreshInFlight = null;
    }
  })();
  return refreshInFlight;
}

export const api = new ApiClient({
  baseUrl: APP_CONFIG.apiBaseUrl,
  getAccessToken: () => tokenStore.getAccessToken(),
  onRefresh: refreshAccessToken,
  onUnauthorized: () => tokenStore.clear(),
});

export function errorMessage(e: unknown): string {
  if (e instanceof ApiError) return e.message;
  if (e instanceof Error) return e.message;
  return "操作失败，请稍后重试";
}

export { ApiError };
