# @guard-care/website（官网 / H5）

npm workspaces 成员；构建期从仓库根 `config/config.yaml` 的 `web.website` 段读取站点配置注入 `__SITE_CONFIG__`（`config.local.yaml` 深度合并，dev 下 `apiBaseUrl` 走同源 `/api` 代理到 `:8080`）。

- 开发：`npm run dev:website`（:5175，与 `config.web.website.baseUrl` 一致；被占用可 `npm run dev -w @guard-care/website -- --port 5176`）
- 构建：`npm run build:website`；类型检查：根 `npm run typecheck`

当前为 Vite 脚手架占位（官网/H5 业务页面与 `soforge-design` 接入待后续迭代，见 `docs/README.md` 未实施清单）；依赖与版本统一由仓库根管理，本目录不建独立 `node_modules`/锁文件/tsconfig 基线。
