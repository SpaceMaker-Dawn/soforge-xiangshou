import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { parse as parseYaml } from "yaml";

const appDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(appDir, "..", "..");
const configDir = path.join(repoRoot, "config");

function deepMerge(base: Record<string, unknown>, extra: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = { ...base };
  for (const [k, v] of Object.entries(extra)) {
    const prev = out[k];
    if (prev && typeof prev === "object" && !Array.isArray(prev) && v && typeof v === "object" && !Array.isArray(v)) {
      out[k] = deepMerge(prev as Record<string, unknown>, v as Record<string, unknown>);
    } else {
      out[k] = v;
    }
  }
  return out;
}

function loadProjectConfig(): Record<string, any> {
  const mainFile = path.join(configDir, "config.yaml");
  let cfg: Record<string, any> = {};
  if (fs.existsSync(mainFile)) {
    cfg = parseYaml(fs.readFileSync(mainFile, "utf8")) ?? {};
  }
  const localFile = path.join(configDir, "config.local.yaml");
  if (fs.existsSync(localFile)) {
    cfg = deepMerge(cfg, parseYaml(fs.readFileSync(localFile, "utf8")) ?? {});
  }
  return cfg;
}

export default defineConfig(({ command }) => {
  const cfg = loadProjectConfig();
  const admin = cfg.web?.admin ?? {};
  const appConfig = {
    appName: admin.appName ?? "守伴运营后台",
    // Dev uses the Vite same-origin proxy (/api -> localhost:8080) so a busy CORS origin cannot block local work.
    // Production build reads web.admin.apiBaseUrl from config/config.yaml.
    apiBaseUrl: command === "serve" ? "/api/v1" : (admin.apiBaseUrl ?? "http://localhost:8080/api/v1"),
    defaultCountyId: admin.defaultCountyId ?? "",
    env: cfg.app?.env ?? "dev",
    idleScreensaverSeconds: Number(admin.idleScreensaverSeconds ?? 180),
    idleLogoutSeconds: Number(admin.idleLogoutSeconds ?? 900),
  };
  return {
    plugins: [react()],
    // Keep Vite's cache in the root node_modules so apps/admin-web never grows its own node_modules.
    cacheDir: path.join(repoRoot, "node_modules", ".vite-admin-web"),
    server: {
      port: 5173,
      strictPort: true,
      proxy: {
        "/api": { target: "http://localhost:8080", changeOrigin: true },
      },
    },
    build: {
      outDir: "dist",
      sourcemap: false,
    },
    define: {
      __APP_CONFIG__: JSON.stringify(appConfig),
    },
  };
});
