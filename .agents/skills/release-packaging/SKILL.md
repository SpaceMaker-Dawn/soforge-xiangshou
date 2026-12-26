---
name: release-packaging
description: >-
  守伴 guard-care 本仓发布包口径（项目内台账，非范式本体）：domain=guardcare，
  分轨单位＝apps/ 的端（server／customer／caregiver／ops／adminweb／website），产物落 dist/<track>/，
  collect 轨永不重打包，配置与凭据不入发布面。出包、加档位、换容器或核对发布面证据时使用；
  命名骨架与闭合表看用户级同名 skill 的 pack.cjs。
---

# 本仓发布包口径（release-packaging）

本件是本仓的发布面台账：只记**本仓的档位与实测读数**。命名骨架、闭合表（`os→arch`、`track/os/flavor→ext`）、
`RUN.txt`/`SHA256SUMS.txt`、"配置不进包" 这些范式本体在打包脚本与用户级 skill 里，不在这里复刻。

> **本件当前为手工撰写**：descriptor 里五档（三款安卓 + 两个 web 静态包）在现盘 skill 的闭合表外，
> `pack.cjs --names` 整面拒跑，`init.cjs` 因此不生成工程技能件。等 §5 的待拓展闸落地后，
> 跑 `node <skill>/scripts/init.cjs --repo . --apply --refresh-project-skill` 按 descriptor 读数重生本件，
> **并逐条重跑 §7 把读数填回**（重生会冲掉手工面）。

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

**现盘状态**：`scripts/release-pack.cjs` 与根 `package.json` 的 `dist:*` 入口**尚未落码**（AGENTS.md §2 授权门禁，
2026-12-26 用户定「先只落文档面」）。上面四条命令当前不可执行，落码授权后由
`node <skill>/scripts/init.cjs --repo . --apply` 落参考实现再登记。

## 2. 在册档位

产物名取自 `pack.cjs --names` 的派生形制（`<track>_<domain>_<os>_<arch>_<flavor>[_v<version>].<ext>`）；
标注「拒」的是**目标形制**，现盘推不出（§5）。

| 轨／档位 | 产物名 | 上游落点 `from` | 现盘可推名？ |
| --- | --- | --- | --- |
| `server`/linux/amd64/setup | `dist/server/server_guardcare_linux_amd64_setup.zip`（包内 `server_guardcare`） | Go `./cmd/api` 交叉编译 | 是 |
| `server`/linux/arm64/setup | `…_linux_arm64_setup.zip` | 同上 | 是 |
| `server`/windows/amd64/setup | `…_windows_amd64_setup.zip`（包内 `server_guardcare.exe`） | 同上 | 是 |
| `server`/windows/arm64/setup | `…_windows_arm64_setup.zip` | 同上 | 是 |
| `customer`/android/universal/debug | `dist/customer/customer_guardcare_android_universal_debug.apk` | `apps/customer-android/app/build/outputs/apk/debug/app-debug.apk` | **拒** |
| `caregiver`/android/universal/debug | `dist/caregiver/caregiver_guardcare_android_universal_debug.apk` | `apps/caregiver-android/.../apk/debug/app-debug.apk` | **拒** |
| `ops`/android/universal/debug | `dist/ops/ops_guardcare_android_universal_debug.apk` | `apps/ops-android/.../apk/debug/app-debug.apk` | **拒** |
| `adminweb`/web/all/web | `dist/adminweb/adminweb_guardcare_web_universal_web.zip`（形制待定，见 §5） | `apps/admin-web/dist/**/*`（vite `outDir: "dist"`） | **拒** |
| `website`/web/all/web | `dist/website/website_guardcare_web_universal_web.zip`（同上待定） | `apps/website/dist/**/*` | **拒** |

`apps/miniapp` 不在发布面：微信侧由开发者工具上传体验版/提审，本地无容器产物可 collect，故 descriptor 不登记。

## 3. 版本源

`versionInPackage: false` → 产物名不带 `_v<version>`，同档覆盖发布。这是现盘的诚实选择，因为版本源未闭合：

| 面 | 版本落在哪 | 是否同源 |
| --- | --- | --- |
| 后端 Go | 无版本常量（`grep -rn "Version *=" internal cmd --include=*.go` 无命中），`Dockerfile` 无 `-ldflags` | 无源可同 |
| 安卓三端 | 各 App `app/build.gradle.kts:24` 硬编码 `versionName = "1.0.0"`（三处各写一次） | 不同源 |
| Web 两端 | 各自 `package.json` `0.1.0`，根 `package.json` 亦 `0.1.0` | 与后端/安卓不同源 |

要开这枚开关，先做同源：后端接 `-ldflags -X` 注入、安卓把 `versionName` 收进 `config/config.yaml` 的 `android` 段
（与 `android.versions` 同样的「先改 yaml 再派生」纪律），否则「包名说 1.0.1、health 回 1.0.0」就是发布面上的假陈述。
带 `meta` 的三枚安卓档由脚本按 `output-metadata.json` 复核（现盘实测 `variantName=debug`、`versionName=1.0.0`）；
web 档无 `meta`，版本与变体都不可交叉核对——出包时会在 notes 留「未交叉核对」，不得写成核过。

## 4. 本机不可证与未执行臂

- **本机不可证**：`ipa`／`hap`／`app`／`aab`／`dmg`／`deb`／`rpm`／`msi` 这类容器 Windows 盒子产不出也验不全；
  本仓 descriptor 现盘没有登记这些档（安卓只收 debug apk，release 未接签名工具链、`bundle` 未产）。
- **未执行**（截至 2026-12-26 本轮）：`scripts/release-pack.cjs` 未落盘 → `--names`／出包／`SHA256SUMS.txt` 校验
  全部未执行；本轮的派生名读数是用**用户级 `pack.cjs` 直接跑仓内 descriptor** 取到的，不是仓内脚本实测。
  已实测的只有：descriptor 的三条拒证（§5）、Go `cmd/api` 的 CGO-free 预检（`go list -deps` 无输出）、
  三枚 APK 在盘且各含 4 套 `lib/<abi>/`、`git check-ignore` 判 `dist/`、`**/build/` 已覆盖产物与暂存面。
- **可复现性局限**：Go 构建带 `buildvcs` 戳，同源码同档位两次产出的二进制 sha256 不保证相等——
  别把「sha256 相同」当发布纪律，只用于证明 collect 轨"只改名没重压"。

## 5. 偏离范式的既有实现 / 待拓展闸

不是本仓偏离，是范式缺承载位。三条拒证（2026-12-26 用用户级 `pack.cjs` 现盘跑出，原文照抄）：

| 探针 | 实测读数 | 要补的闸 |
| --- | --- | --- |
| 轨名 `customer` + `os: android` | `PACKAGING_FAIL: 轨 customer 不承载 android 档（范式表里的轨/系统组合见 SKILL.md）` | `OS_ARCH` 键集只有 `server/*`、`client/*`、`desktop/*`（`pack.cjs:246-256`）→ 需为按端分轨补键，并把 `EXT` 的 `<track>/<os>/<flavor>` 键一并铺开 |
| 三款安卓同放一枚 `client` 轨 | `PACKAGING_FAIL: 轨 client 档位重复：android/universal/debug` | 一轨一档只能对应一枚上游产物；档位项字段闭集只有 `os/arch/flavor/from/meta`，无产品轴 |
| `os: web`（轨名换 `adminweb` 或 `client` 皆同） | `PACKAGING_FAIL: 轨 adminweb 档位 os 不在范式表内："web"` | `OSES` 闭集无 `web`；静态产物需要「架构无关」轴——`arch: all` 现归一成 `universal`，而 `desktop/linux` 只认 `amd64/arm64`：`…不认 arch=universal（由 all 归一），允许：amd64／arm64` |

拓展落点在用户级 skill（`pack.cjs` 的 `OSES`/`OS_ARCH`/`ARCH_ALIAS`/`EXT` 四张表 + `SKILL.md` 闭合表 + 反向臂），
**不在仓内派生脚本里私改**——那会造成第二套命名推导。拓展前的纪律：
`--names` 只有 `server` 轨可用；五档在册但不可产，验收件一律写未执行。

另有一处工程侧风险要随拓展一起处理：Vite 的 `outDir: "dist"` 在 App 目录内，web 档的 `from` glob 若匹到
`dist/` 目录本身，改名产物会与上游静态目录同盘（自产自销风险）。拓展时要么把上游落点收成
`apps/<app>/dist/**/*` 并确认排除面，要么在 Web 侧改用与 `dist/` 不同的构建输出目录（须同步 `docs/` 与 CI）。

## 6. 上游落点纪律

- 中间态与发布面分家：Gradle／Vite 产物留在各自构建目录，`dist/<track>/` 里只允许出现按范式改名的产物。
- collect 轨**永不重打包** APK/AAB（重压会废掉 v2/v3 签名）；改名与校验都在容器之外做。
- descriptor 只落 `config/packaging.yml` 并入库跟踪；发布面（`dist/`）不放 descriptor、不放 `config/`、不放凭据。
  凭据自查只覆盖未压缩字节与 store 条目，deflate 体内扫不到，不等于「包内无凭据」。
- 加档位的前置顺序：确认上游工具链**真能产出**该容器 → 确认包内架构证据与档位名一致（安卓非 universal 档要真有
  `lib/<abi>/`）→ 再写 descriptor；不预埋 CI 里会静默 MISSING 的档。

## 7. 证据配方（收口前逐条复算）

```bash
node scripts/release-pack.cjs --names                     # 与实产文件逐字同名
node scripts/release-pack.cjs server                      # go 轨出包
node scripts/release-pack.cjs customer caregiver ops      # collect 轨：改名 + 核验 + 记账
sha256sum -c dist/<track>/SHA256SUMS.txt                  # 清单校验
sha256sum apps/ops-android/app/build/outputs/apk/debug/app-debug.apk \
          dist/ops/ops_guardcare_android_universal_debug.apk   # 两行同值＝只改名没重压（mtime 亦须保留）
unzip -l dist/customer/customer_guardcare_android_universal_debug.apk | grep -c 'lib/'  # ABI 轴落包内证据
go list -deps -f '{{if .CgoFiles}}{{.ImportPath}}{{end}}' ./cmd/api    # 期望无输出（CGO_ENABLED=0 可交叉编译）
git check-ignore -v config/packaging.yml                  # 期望空：descriptor 必须入库跟踪
```

范式本体的对抗套件（绝对路径不写进跟踪件，`<skill>` 换本机那一处，Qoder 缺省 `~/.qoder/skills/release-packaging`）：

```bash
node <skill>/scripts/arms/arms-pack.cjs --repo .   # 反向臂每条都要红，红不到＝闸门是假的
node <skill>/scripts/arms/arms-init.cjs            # 落地检查臂（配置目录复用／descriptor 形制／技能件落地）
node <skill>/scripts/init.cjs --repo . --apply     # 落 descriptor／脚本／入口登记／重生本件
```

拓展落地后须为新增的两条承载位各配反向臂（表外 os 仍要红、web 档容器仍由表推导），并把本件 §2 的
「现盘可推名？」列全部转成实测「是」。
