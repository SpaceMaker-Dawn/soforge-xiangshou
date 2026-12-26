---
name: release-packaging
description: >-
  守伴 guard-care 本仓发布包台账（非范式本体）：domain=guardcare，分轨单位＝交付端、轨名自由，
  现为 8 轨／12 档——server／worker／bootstrap（go）、customer／caregiver／ops（安卓 collect）、
  adminweb／website（静态 archive），产物落 dist/<track>/，collect 轨永不重打包，配置与凭据不入发布面。
  出包、加档位、换容器、或核对发布面证据时使用；命名骨架与闭合表看用户级同名 skill 的 pack.cjs。
---

# 本仓发布包口径（release-packaging）

本件是本仓的发布面台账：只记**本仓的档位与实测读数**。命名骨架、闭合表（`engine×os→arch`、
`engine/os/flavor→ext`）、`RUN.txt`/`SHA256SUMS.txt`、"配置不进包" 这些范式本体在打包脚本与用户级
skill 里，不在这里复刻——两边写就一定漂移。§1—§3 的档位表取自 `init.cjs` 按 descriptor 的生成读数，
§4／§5 是本仓手工补的实测与偏离面。

## 1. 一条命令

```bash
node scripts/release-pack.cjs            # 全部轨出包（改名 + 形制核验 + 记账）
node scripts/release-pack.cjs --names    # 只看派生名，不编译不搬文件
node scripts/release-pack.cjs server     # 按轨出包（collect 轨永不重打包）
node scripts/release-pack.cjs --no-build # 只校验上游产物在位，缺档记 MISSING 并非零退出
node scripts/release-pack.cjs --out build/rpack-probe   # 取证跑，不动交付面 dist/
```

配置 descriptor：`config/packaging.yml`（复用既有 `config/`，不新增第二处配置目录）。
全仓一枚 `domain = guardcare`；`versionInPackage = false`。

**现盘状态**：`scripts/release-pack.cjs` 与根 `package.json` 的 `dist:*` 入口**尚未落码**（AGENTS.md §2
授权门禁，2026-12-26 用户定「先只落文档面」）。上面五条命令当前不可直接执行；本件 §2／§4 的读数是
用**用户级 `pack.cjs` 直跑本仓 descriptor** 取到的（等价于落码后的仓内脚本，同一份实现）。落码授权后
跑 `node <skill>/scripts/init.cjs --repo . --apply` 落参考实现并登记 `dist:<track>` 入口。

## 2. 在册档位（`--names` 实测 8 轨／12 档，非绿 0）

产物名按 `<track>_<domain>_<os>_<arch>_<flavor>[_v<version>].<ext>` 推导；「本轮读数」列出自
`pack.cjs --out build/rpack-probe` 的实产（`sha1:` 是包/产物指纹前缀，`←` 后是上游体积）。

| 轨／档位 | 产物名 | 上游落点 `from` | 本轮读数 |
| --- | --- | --- | --- |
| `server/linux/amd64/setup` | `dist/server/server_guardcare_linux_amd64_setup.zip` | Go `./cmd/api` 交叉编译（包内 `server_guardcare`） | OK 30.71 MiB ← 本体 63.27 MiB · sha1 `095f6a5c2c97` |
| `server/linux/arm64/setup` | `dist/server/server_guardcare_linux_arm64_setup.zip` | 同上 | OK 28.17 MiB ← 58.87 MiB · `a3f183c81afc` |
| `server/windows/amd64/setup` | `dist/server/server_guardcare_windows_amd64_setup.zip` | 同上（包内 `.exe`） | OK 31.03 MiB ← 63.74 MiB · `11235885907e` |
| `server/windows/arm64/setup` | `dist/server/server_guardcare_windows_arm64_setup.zip` | 同上 | OK 28.17 MiB ← 58.65 MiB · `32ccf0e9faba` |
| `worker/linux/amd64/setup` | `dist/worker/worker_guardcare_linux_amd64_setup.zip` | Go `./cmd/worker` | OK 25.33 MiB ← 52.68 MiB · `6a72137f4e54` |
| `worker/linux/arm64/setup` | `dist/worker/worker_guardcare_linux_arm64_setup.zip` | Go `./cmd/worker` | OK 23.21 MiB ← 49.00 MiB · `ad3a2025c49f` |
| `bootstrap/linux/amd64/setup` | `dist/bootstrap/bootstrap_guardcare_linux_amd64_setup.zip` | Go `./cmd/bootstrap` | OK 26.15 MiB ← 54.36 MiB · `7b640e82d82e` |
| `customer/android/universal/debug` | `dist/customer/customer_guardcare_android_universal_debug.apk` | `apps/customer-android/app/build/outputs/apk/debug/app-debug.apk` | OK 10.98 MiB · sha256 `ffd782809e27` · 逐字节同源 11 513 878 B · zip 条目 126 |
| `caregiver/android/universal/debug` | `dist/caregiver/caregiver_guardcare_android_universal_debug.apk` | `apps/caregiver-android/app/build/outputs/apk/debug/app-debug.apk` | OK 11.00 MiB · `bdae230406e4` · 同源 11 539 155 B · 条目 126 |
| `ops/android/universal/debug` | `dist/ops/ops_guardcare_android_universal_debug.apk` | `apps/ops-android/app/build/outputs/apk/debug/app-debug.apk` | OK 10.85 MiB · `a60465556e52` · 同源 11 376 541 B · 条目 127 |
| `adminweb/web/universal/web` | `dist/adminweb/adminweb_guardcare_web_universal_web.zip` | `apps/admin-web/dist/**/*`（vite `outDir: "dist"`） | OK 184.4 KiB ← 静态树 3 件 / 637.8 KiB · `13b243d7476c` |
| `website/web/universal/web` | `dist/website/website_guardcare_web_universal_web.zip` | `apps/website/dist/**/*` | OK 89.4 KiB ← 静态树 8 件 / 259.9 KiB · `5905f0b41e21` |

闭合表外的组合由脚本直接拒（不是这里能改的）；加档位先确认上游工具链**真能产出**该容器，再确认包内架构
证据与档位名一致（安卓非 universal 档要真有 `lib/<abi>/`）。三款安卓 App 各成一轨（`customer`／
`caregiver`／`ops`）是因为**一轨一档只对应一枚上游产物**，不靠 flavor 拆 App。

`apps/miniapp` 不在发布面：微信侧由开发者工具上传体验版/提审，本地无容器产物可 collect，故 descriptor 不登记。

## 3. 版本源

`versionInPackage: false` → 产物名不带 `_v<version>`，同档覆盖发布。这是现盘的诚实选择，因为版本源未闭合
（2026-12-26 现读）：

| 面 | 版本落在哪 | 是否同源 |
| --- | --- | --- |
| 后端 Go | 无版本常量（`grep -rn "Version *=" internal cmd --include=*.go` 无命中），`Dockerfile` 无 `-ldflags` | 无源可同 |
| 安卓三端 | 各 App `app/build.gradle.kts:24` 硬编码 `versionName = "1.0.0"`（三处各写一次） | 不同源 |
| Web 两端 | 各自 `package.json` `0.1.0`，根 `package.json` 亦 `0.1.0` | 与后端/安卓不同源 |

要开这枚开关，先做同源：后端接 `-ldflags -X` 注入（范式已支持每轨 `ldflags`，脚本会按字节搜二进制里的
版本串来复核「注入真落地」）、安卓把 `versionName` 收进 `config/config.yaml` 的 `android` 段
（与 `android.versions` 同样的「先改 yaml 再派生」纪律），否则「包名说 1.0.1、health 回 1.0.0」就是发布面上的假陈述。
三枚安卓档带 `meta`，脚本按 `output-metadata.json` 复核——本轮实测读数：`variantName=debug`、
`versionName=1.0.0`、`applicationId` 分别为 `com.guardcare.customer`／`caregiver`／`ops`，均登记进产物 notes。
web 两档无 `meta`，版本与变体不可交叉核对——出包 notes 里没有「已核对」这类表述，不得自行补上。

## 4. 本机不可证与未执行臂

- **本机不可证**：`ipa`／`hap`／`app`／`aab`／`dmg`／`deb`／`rpm`／`msi` 这类容器 Windows 盒子产不出也验不全
  （脚本记在 `NO_LOCAL_PROOF`，读数标 synthetic）。本仓 descriptor 现盘没有登记这些档：安卓只收 debug apk，
  release 未接签名工具链、`bundle`(aab) 未产。
- **未执行**（截至 2026-12-26 本轮）：
  - 交付面 `dist/` 未产——本轮全部产物落 `build/rpack-probe/`（`--out` 取证跑），仓库根当时不存在 `dist/`。
  - 未做安卓真机安装、iOS/鸿蒙侧任何验证、以及 `apps/*-android` 与 `apps/{admin-web,website}` 的**上游重新构建**：
    collect／archive 轨只证明「上游在位产物被按范式改名／压层」，不证明上游本身是最新提交构建出来的。
  - `scripts/release-pack.cjs`、根 `package.json` 的 `dist:*` 入口未落码 → CI 里的 `packaging` Job 尚不可跑。
- **本轮已实测**（判据见 §7）：12 档全绿、非绿 0；`SHA256SUMS.txt` 8 份逐份 `sha256sum -c` 全 OK；
  go 包经独立解压器（bsdtar）读出两件且二进制位 `-rwxr-xr-x`；collect 三档 sha256 与上游同值且 mtime 保留
  （`2026-12-26 10:46:36`）；archive 两档包内条目数＝来源文件数 + 1、条目路径按来源树相对、无 `config/` 面、
  抽 `index.html` 比对 sha256 与源文件同值（`ef68f6ec0229…`）。
- **可复现性局限**：Go 构建带 `buildvcs` 戳，同源码同档位两次产出的二进制 sha256 不保证相等——别把
  「sha256 相同」当发布纪律，它只用于证明 collect 轨"只改名没重压"。

## 5. 偏离范式的既有实现

**现盘无偏离。** 前一轮（2026-12-26 早先）登记的三条「范式缺承载位」拒证已由用户级 skill 侧拓展闭合，
记录在册以免有人再照旧口径改回：

| 前轮拒证 | 拓展后的形制 |
| --- | --- |
| `轨 customer 不承载 android 档` | 承载位改按**引擎 × os** 判定，不再按轨名；`engine: collect` + `os: android` 即合法（`OS_ARCH`/`EXT` 表键为 `engine/os`、`engine/os/flavor`） |
| `os 不在范式表内："web"` | 新增第三条引擎 `archive`（静态产物树压层），`os` 轴扩到 `web`／`assets`／`docs`，`arch: all` 归一为 `universal`，容器只认 `zip` |
| `轨 client 档位重复：android/universal/debug` | 不引入「产品轴」——保持一轨一档一枚上游产物，三款 App 就是三轨；轨名自由，范式不再要求安卓轨必须叫 `client` |

拓展同时保留了 collect 的硬约束：**只改名不重封装**（重压 APK 会废掉 v2/v3 签名）；压层只对无签名票据的
静态树开放，所以安卓三轨仍是 `collect` 而非 `archive`。

一处曾登记为风险的落点已结案：Vite 的 `outDir: "dist"` 在 App 目录内（`apps/admin-web/dist`），而产物落
仓库根 `dist/adminweb/`，两棵树不重叠；本轮出包后 `find apps/admin-web/dist apps/website/dist -type f | wc -l`
仍是 `11`（= 3 + 8），改名件没有落回上游树，不构成自产自销。`from` 也不得以 `**` 收尾（会匹到目录本身）。

## 6. 上游落点纪律

- 中间态与发布面分家：Gradle／Vite 产物留在各自构建目录，`dist/<track>/` 里只允许出现按范式改名的产物。
- collect 轨**永不重打包** APK/AAB（重压会废掉 v2/v3 签名）；改名与校验都在容器之外做。archive 轨只压
  无签名票据的静态树，且逐件内容不改写（§4 的 sha256 抽样即此判据）。
- descriptor 只落 `config/packaging.yml` 并入库跟踪（实测 `git check-ignore -v config/packaging.yml` 无输出）；
  发布面（`dist/`）不放 descriptor、不放 `config/`、不放凭据。凭据自查只覆盖未压缩字节与 store 条目，
  deflate 体内扫不到，不等于「包内无凭据」。
- 加档位的前置顺序：确认上游工具链**真能产出**该容器 → 确认包内架构证据与档位名一致 → 再写 descriptor；
  不预埋 CI 里会静默 MISSING 的档。

## 7. 证据配方（收口前逐条复算）

```bash
node <skill>/scripts/pack.cjs --repo . --names                 # 8 轨／12 档，与实产文件逐字同名
node <skill>/scripts/pack.cjs --repo . --out build/rpack-probe # 取证跑，不动交付面 dist/
sha256sum -c dist/<track>/SHA256SUMS.txt                        # 每个轨目录一份清单
# go 轨：独立解压器读条目数与权限位（两件 / 0755）
/c/Windows/System32/tar.exe -tvvf build/rpack-probe/server/server_guardcare_linux_amd64_setup.zip
# collect 轨：与上游逐字节同源 + mtime 保留
sha256sum apps/ops-android/app/build/outputs/apk/debug/app-debug.apk \
          build/rpack-probe/ops/ops_guardcare_android_universal_debug.apk
# archive 轨：条目数＝来源文件数 + 1、无配置面、抽一件比哈希
/c/Windows/System32/tar.exe -tf build/rpack-probe/adminweb/adminweb_guardcare_web_universal_web.zip
/c/Windows/System32/tar.exe -tf <上面那枚 zip> | grep -E "(^|/)(config|configs)/|(^|/)\.env(\.|$)" \
  && echo "有配置面✗" || echo "无配置面✓"
go list -deps -f '{{if .CgoFiles}}{{.ImportPath}}{{end}}' ./cmd/api   # 期望无输出（CGO_ENABLED=0 可交叉编译）
git check-ignore -v config/packaging.yml                        # 期望空：descriptor 必须入库跟踪
```

范式本体的对抗套件（绝对路径不写进跟踪件，`<skill>` 换本机那一处，Qoder 缺省
`~/.qoder/skills/release-packaging`；本轮实测 `arms-pack` 51 臂／`arms-init` 50 臂全符期望）：

```bash
node <skill>/scripts/arms/arms-pack.cjs --repo .   # 反向臂每条都要红，红不到＝闸门是假的
node <skill>/scripts/arms/arms-init.cjs            # 落地检查臂（承载判定按能力→engine，不按轨名）
node <skill>/scripts/init.cjs --repo .             # dry-run 看缺什么；加 --apply 才落 descriptor／脚本／入口／本件
```

本件按 descriptor 读数重生：`node <skill>/scripts/init.cjs --repo . --apply --refresh-project-skill`
——**会连 §4／§5 的手工读数一起冲掉**，重生后须重跑一轮出包把读数填回来。
