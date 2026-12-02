# 懒猫 Watchtower

运行在懒猫微服里的**应用自动更新器**：像 Watchtower 一样盯镜像，但升级动作不碰 Docker socket，而是走平台官方的 **LPK 覆盖安装**。

```
监控镜像 → 读取已安装 LPK → 改写镜像引用 → 重新打包 → 一次性 token 提供文件 → InstallLPK 覆盖安装
```

- 后端：Go 1.27，`CGO_ENABLED=0` 静态二进制，只使用官方 [`gitee.com/linakesi/lzc-sdk/lang/go`](https://gitee.com/linakesi/lzc-sdk)。
- 前端：Solid 2.0 + TypeScript + Vite，构建后 `go:embed` 进二进制，由同一个 8080 端口提供。
- 存储：`modernc.org/sqlite`（纯 Go，无 CGO）。
- 默认只检测（dry-run），安装必须由管理员逐次批准。

## 界面

| 概览 | 应用 |
| --- | --- |
| ![概览](screenshots/overview.png) | ![应用](screenshots/apps.png) |

| 应用详情（镜像追踪） | 更新详情（Diff 与时间线） |
| --- | --- |
| ![应用详情](screenshots/app-detail.png) | ![更新详情](screenshots/update-detail.png) |

| 历史 | 设置 |
| --- | --- |
| ![历史](screenshots/history.png) | ![设置](screenshots/settings.png) |

| 环境自检 | 移动端（390×844） |
| --- | --- |
| ![环境自检](screenshots/setup.png) | ![移动端](screenshots/mobile.png) |

> 截图来自内置演示模式（合成数据），不含真实应用信息。

## 功能

| 能力 | 说明 |
| --- | --- |
| 应用清单 | `QueryApplication` + `/lpks/<appid>.lpk`，识别 V1/V2 zip/tar |
| 支持性判定 | 无本地 LPK、内嵌镜像、模板化镜像、多实例、更新器自身 |
| 追踪选择 | 逐应用开关，新应用默认不追踪；只有开启的应用参与定时检查 |
| 上游镜像覆盖 | 商店缓存镜像（`registry.lazycat.cloud`）可指定官方上游，检测走镜像、写回 LPK |
| 镜像追踪 | 逐服务策略：`channel` / `digest` / `semver` / `regex` / `pinned`；`17-alpine`、`latest-pg17` 这类浮动 tag 自动落成具体 tag |
| 镜像源映射 | `docker.io → docker.1ms.run`、`ghcr.io → ghcr.nju.edu.cn`，只改写 registry，保留仓库路径 |
| 候选与 diff | 旧引用 → 新引用、digest、major 跳变、风险级别 |
| 更新内容 | 从 GitHub Releases 读取候选版本的发布说明；仓库默认取 `package.yml` 的 `homepage`，可逐应用手动指定；匿名 60 次/小时，配置 Token 后 5000 次/小时 |
| LPK 重打包 | 保留容器格式、注释、引号、条目顺序与权限；版本来源只认完整版本 tag（如 `1.5.2`），运行环境镜像不会改写应用版本 |
| 安装 | 一次性 token + 15 分钟 TTL 的包下载地址，`InstallLPK{wait_unit_done:false}`，轮询 `QueryPendingTask` |
| 校验 | 安装后 `QueryApplication` + 重读 `/lpks/<pkgid>.lpk` 校验镜像引用 |
| 回滚 | 安装前保留旧包，手动触发「回滚」，不自动回滚 |
| 审计 / 历史 | SQLite，记录操作者、动作、目标、结果 |
| 通知 | `user.notify` 为可选权限（预留） |

## 目录

```
.
├── package.yml            # LPK V2 元数据、权限、admin_only
├── lzc-manifest.yml       # upstream + backend_launch_command
├── lzc-build.yml          # buildscript / contentdir / compose_override
├── build.sh               # 构建前端 + 双架构 Go 二进制 → content/
├── run.sh                 # 架构选择与启动
├── icon.png
├── src/                   # Solid 2.0 SPA（页面、路由、API 客户端）
└── backend/
    ├── cmd/updater/       # main
    └── internal/
        ├── config/        # flag/env、路径
        ├── platform/      # 官方 lzc-sdk 网关 + mock provider
        ├── inventory/     # 应用与 LPK 扫描、支持性判定
        ├── registry/      # OCI v2 客户端、tag 策略、镜像源
        ├── lpk/           # 格式识别、YAML 定点改写、重打包、校验
        ├── engine/        # 调度、候选、构建、安装、校验、回滚
        ├── store/         # SQLite schema 与 CRUD
        ├── httpapi/       # REST、SSE、鉴权、一次性包下载
        ├── pkgserve/      # 一次性 token 文件服务
        └── web/           # go:embed 前端产物
```

## 构建

前置：Go 1.27+、bun 1.2+、`lzc-cli` 2.0+（仅打包 LPK 时需要）。

```bash
sh build.sh
```

产物：

- `content/updater-linux-amd64`、`content/updater-linux-arm64`
- `content/run.sh`

`build.sh` 会先 `bun run build`，把 `dist/client` 复制进 `backend/internal/web/dist`，再嵌入二进制；如果仍是占位 `index.html` 会拒绝打包。

打包并安装（需要有 `lzc-cli` 2.0+ 与已登录的微服客户端）：

```bash
lzc-cli project lint
lzc-cli project release -o watchtower-0.3.4.lpk
lzc-cli app install watchtower-0.3.3.lpk
```

> lzc-cli 2.0.9 没有 `project build`，发布包使用 `project release`。安装前如提示公钥未受信，按 CLI 输出的 `https://dev.<box>/auth?key=...` 用微服管理员账号授权一次。

## 运行

### 演示模式（无需懒猫环境）

```bash
./content/updater-linux-amd64 -demo \
  -data /tmp/watchtower \
  -lpks /tmp/watchtower/lpks \
  -addr 127.0.0.1:8080
```

打开 <http://127.0.0.1:8080>。演示模式会生成 8 个合成应用（含模板化、内嵌镜像、多实例、自身等不支持样例）、候选更新与历史，并用 mock provider 模拟安装进度；`dry_run` 默认开启，可在「设置」里关闭后完整走一遍批准 → 构建 → 安装 → 校验。

### 真实环境

平台通过 `lzc-manifest.yml` 的 `application.background_task: true` 与 `backend_launch_command: /lzcapp/pkg/content/run.sh` 启动，环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `UPDATER_ADDR` | `0.0.0.0:8080` | 监听地址 |
| `UPDATER_STATE_DIR` | `/lzcapp/var` | SQLite、构建产物、保留包 |
| `UPDATER_LPK_DIR` | `/lpks` | 已安装 LPK 只读目录 |
| `UPDATER_PKGM_RUN` | `/pkgm-run` | 平台 run 目录兜底 |
| `UPDATER_DRY_RUN` | 开启 | 设为 `0` 才允许安装 |
| `UPDATER_ADMIN_UID` | 空 | 后台安装使用的管理员 UID |
| `UPDATER_GITHUB_API` | `https://api.github.com` | Release 说明使用的 GitHub API 地址（镜像/测试可覆盖） |

网关连接失败会明确报错（socket/证书不可用），不会静默重试。

查看运行状态与日志：

```bash
lzc-cli app status cloud.lazycat.app.watchtower
lzc-docker ps | grep watchtower
lzc-docker logs --tail 100 cloudlazycatappwatchtower-app-1
```

> lzc-cli 2.0.9 的 `app log` 是未实现的占位命令（固定返回 `not yet realized`），请使用 `lzc-docker logs`。

## 为商店缓存镜像指定上游

商店应用常见形态是 `registry.lazycat.cloud/<owner>/<repo>:<hash>`，它的 tag 是缓存摘要，无法直接判断上游版本。在「应用 → 应用详情 → 镜像追踪」中为该镜像填写官方上游即可：

1. 输入 `docker.io/linuxserver/transmission`（或 `ghcr.io/owner/repo`），点「保存源」。
2. 保存后应用自动变为「支持」并加入追踪；检测源保存官方地址 `docker.io/linuxserver/transmission`，运行时按镜像源映射，写回镜像默认也是镜像站地址。
3. 输入里带 tag 时以该 tag 为准，例如 `docker.io/library/postgres:16-alpine` 会保存为上游 `16-alpine`；不带 tag 时才回落到应用版本。
4. 上游 tag 保存在 `checkTag`，LPK 里的 `currentTag` 不会被改写；只有真正安装更新时才改写入引用。
5. 若不想经过镜像站，可在同一输入框填写带 tag 的写入地址，或直接改「策略」。
6. 「版本来源」单选决定应用版本取哪个镜像的 Docker tag（只会自动选 `x.y.z` 这类完整版本 tag；`latest`、`16-alpine` 等浮动 tag 不会成为版本来源）。

API 等价操作：

```bash
curl -X PUT https://<box>/api/apps/<pkgId>/images/<id> \
  -H 'X-HC-User-ID: <uid>' -H 'X-HC-User-Role: ADMIN' -H 'X-Updater-Request: 1' \
  -H 'Content-Type: application/json' \
  -d '{"upstreamRef":"docker.io/linuxserver/transmission"}'

curl -X PATCH https://<box>/api/apps/<pkgId>/tracking \
  -H 'X-Updater-Request: 1' -H 'Content-Type: application/json' \
  -d '{"enabled":true}'
```

上游设置会以 `source_override` 落库，后续 LPK 重新扫描不会覆盖；`registry.lazycat.cloud` 且未配置上游的镜像保持 `no_upstream`，不会误报更新。

### 镜像标签如何识别

| Tag 形态 | 默认策略 | 行为 |
| --- | --- | --- |
| `1.2.3`、`v1.2.3`、`4.1.4-r0` | `semver` | 同 major 内取最大，prefix/suffix 必须一致 |
| `1.2`、`16.6` 等 | `semver` | 按数字元组比较，同 major 内取最大 |
| `16`、`16-alpine`、`latest`、`stable`、`latest-pg17` | `channel` | 跟随浮动别名；更新时解析成同 digest 的最新具体 tag 写回（如 `latest-pg17` → `0.27.1-pg17`），保证 tag 变化 |
| `RELEASE.2026-11-12T00-00-00Z` | `dated` | 时间戳发行版（MinIO 风格，如 LobeHub 的 `pgsty/mc`）；同前缀、同后缀里按时间取最新 |
| `240915`、`81f735…`、`pg16` | `pinned` | 视为固定快照；可在镜像表里手动改成 `channel`、`digest` 或 `semver` |
| 手动选择 | `digest` | 固定 tag、按 digest 检测，写回 `tag@sha256:…`；懒猫微服对同 tag 不重新拉取，优先用 `channel` |

显式填写上游 tag 后，策略会按该 tag 重新判定；之后仍可在「更新策略」里覆盖。

> **懒猫微服只在镜像 tag 变化时重新拉取。** `channel` 策略因此不会把浮动别名原样写回：它会解析别名的 digest，找到指向同一 manifest 的最新具体 tag（例如 `latest-pg17` → `0.27.1-pg17`、`16-alpine` → `16.16-alpine`），用新 tag 触发平台拉取。

## 更新内容（GitHub Releases）

候选更新详情页会展示目标版本的 GitHub Release 说明，来源按以下顺序确定：

1. **手动指定**（优先）：应用详情 → 「更新内容来源」填写 `owner/repo`、`https://github.com/owner/repo` 或 `git@github.com:owner/repo.git`，保存后立即生效；留空保存则清除。
2. **package.yml homepage**：读取该应用本地 LPK 的 `package.yml`，`homepage` 指向 GitHub 时自动解析仓库；`https://github.com/a/b/releases/...`、`.git` 后缀和 `#readme` 都会正确截断。
3. 两者都没有时给出提示，不发起网络请求。

行为与限额：

- 版本匹配先按 `tag_name`（忽略 `v` 前缀和 `+build` 后缀）找精确 Release；找不到则展示最新非预发布 Release，并在页面上说明。
- 每个仓库缓存 10 分钟，并用 `ETag` 条件请求复用未变化的列表；`304` 不计入 GitHub 限额。
- 匿名额度为每个出口 IP 60 次/小时。触发 `403/429` 后记录 `X-RateLimit-Reset`，在恢复前不再发请求，页面显示恢复时间；已有缓存时继续展示并标注「缓存内容」。
- 在「设置 → GitHub API Token」填写 Token（加密存档，只发给 `UPDATER_GITHUB_API`）后额度提升到 5000 次/小时；修改或清除 Token 会立即清空缓存并解除等待。
- Release 正文以纯文本渲染（不使用 `innerHTML`），长文在卡片内滚动。

API 等价操作：

```bash
curl -X PUT https://<box>/api/apps/<pkgId>/release-source \
  -H 'X-Updater-Request: 1' -H 'Content-Type: application/json' \
  -d '{"repo":"immich-app/immich"}'

curl 'https://<box>/api/apps/<pkgId>/release-notes?version=1.120.0'
```

## 验证状态

### 0.3.10 卸载应用清理（2026-12-02）

- 修复：卸载后的应用仍留在「应用」列表。`Refresh` 现在按平台 `QueryApplication` 的结果清理记录：状态为 `NotInstalled` 或已不在返回列表中的应用，连同其镜像行与未结束的候选更新一并删除；已完成/失败的历史保留作审计。
- 根因：`Refresh` 只对新扫到的应用 `Upsert`，从不删除已经消失的记录，卸载后的应用就一直留在 SQLite 里。
- 测试：后端 `go test ./...` 全通过（新增 `TestRefreshPrunesUninstalledApps`）；前端 `oxlint` / `tsc --noEmit` / 20 tests 通过；浏览器级 BDD E2E `bun run e2e` **24/24 通过**。
- 真实微服 `jarrylab`：0.3.9 → 0.3.10 覆盖安装成功，容器 `Up (healthy)`、`version=202612021151`。部署前 `/api/apps` 为 64 个，其中 7 个经 `lzc-cli app status` 确认为 `NotInstalled`（bili-sync、grafana、docker-proxy、nexttraceweb、searxng、sctgdesk-server、airtrail）；部署后启动日志 `initial inventory ok apps=58`，这 7 个全部消失，剩余 58 个逐个核对均为 `Installed`。

### 0.3.5 展示 GitHub 更新内容（2026-12-01）

- 新增「更新内容」卡片：从 GitHub Releases 读取候选版本说明，显示仓库、Tag、发布时间、正文与「在 GitHub 查看」链接。
- 仓库来源：`package.yml` 的 `homepage` 自动解析（`owner/repo`、`https://github.com/...`、`git@github.com:...`），或应用详情手动指定并持久化；重新扫描不会覆盖手动值。
- GitHub 限流：每仓库 10 分钟缓存 + `ETag` 条件请求；`403/429` 记录 `X-RateLimit-Reset` 并在恢复前停止请求；有缓存时继续展示并标注「缓存内容」。
- 设置页可填写 GitHub Token（AES-GCM 加密落库，只发给配置的 GitHub API 地址），额度从 60 次/小时提升到 5000 次/小时；保存/清除 Token 会清空缓存并解除等待。
- 测试：后端 `go test ./...` 全通过（新增 release 客户端、限流、304、Token、homepage 解析、手动覆盖用例）；前端 `oxlint` / `tsc --noEmit` / 20 tests 通过；新增浏览器级 BDD E2E（`bun run e2e`）**24/24 通过**，覆盖 Release 正文、私有仓库提示、Token 生效、手动仓库、移动端布局与限流恢复提示。
- 真实微服 `jarrylab`：0.3.4 → 0.3.5 覆盖安装成功，容器 `Up (healthy)`；22/64 个应用的 homepage 解析出 GitHub 仓库，`almarelay` 回落展示最新 `v1.5.0`、`iyuu-rust` 精确匹配 `v0.4.8`；同一仓库二次请求命中缓存、不额外消耗限额；手动指定 `henrygd/beszel` 生效并可清空。
- 截图：`screenshots/update-detail.png`、`app-detail.png`、`settings.png`、`mobile.png` 已用 0.3.5 演示模式重新生成。

### 0.3.4 浮动别名落成具体 tag（2026-11-30）

- 新增 `channel` 策略：`latest-pg17`、`16-alpine` 等别名解析到同 digest 的最新具体 tag（实测 `latest-pg17` → `0.27.1-pg17`、`16-alpine` → `16.16-alpine`）。
- 上游 tag 与 LPK 当前 tag 拆开：`checkTag` 保存要跟随的别名，`currentTag` 始终是 LPK 里的引用；更新安装后仍继续跟随原别名。
- 引擎按已安装引用的 digest 判断：内容一致时 `UP_TO_DATE`，别名移动时生成 tag 真正变化的候选；无具体 tag 时不再生成同 tag 的无效候选。
- 迁移：旧的 `source_override` 行回填 `check_tag`，并把 `digest`/`pinned` 的浮动 tag 一次性切成 `channel`。
- 测试：真实镜像站 `TestLiveChannelAliases` 通过；演示模式 `latest-pg17 → 0.27.1-pg17` 生成候选并重打包；后端 `go test ./...`、前端 16 tests 通过。
- 真实微服 `jarrylab`：`lobehub` 的 postgres 识别为 `channel` / `latest-pg17`，与已安装的 `0.27.1-pg17` 同 digest，检查返回 `UP_TO_DATE`；`airtrail` 的 db 别名 `16-alpine` 生成候选 `registry.lazycat.cloud/...:dea288… → docker.1ms.run/library/postgres:16.16-alpine`，tag 真正变化。

### 0.3.3 非主镜像与浮动 tag（2026-11-30）

- 显式上游 tag 原样生效：`docker.io/library/postgres:16-alpine` 保存后 `currentTag=16-alpine`、`policy=digest`，不再被应用版本覆盖。
- 浮动 tag 按 digest 跟随：镜像站实测 `postgres:16-alpine` 解析为 `sha256:f2f987…`；把基线改旧后检查能生成候选，写回引用为 `docker.1ms.run/library/postgres:16-alpine@sha256:f2f987…`。
- 运行环境镜像不再冒充版本来源：只有完整版本 tag 才能作为版本来源；侧车 tag 变化不会改写应用版本。
- 首次 digest 基线不再覆盖写入地址（此前会把已配置的镜像站/上游引用退回商店缓存地址）。
- 测试：`go test ./...` 全通过；`WATCHTOWER_LIVE_REGISTRY=1 go test ./internal/registry -run TestLivePostgres16Alpine` 实测通过；前端 lint / typecheck / 16 tests 通过。

### 0.3.2 应用列表分栏（2026-11-30）

- 「应用 → 全部」只列出受支持的应用；不支持的 LPK 仅保留在「不支持」栏，不再淹没主列表。
- 真实微服 `jarrylab` 覆盖升级 0.3.1 → 0.3.2：64 个应用中 17 个支持、47 个不支持；容器 `Up (healthy)`，启动日志 `initial inventory ok apps=64`。
- 应用列表截图更新为 0.3.2 演示模式。

### 0.3.1 稳定性修复（2026-11-30）

- 修复懒猫 SDK CJS 嵌套导出导致的平台检测异常：设置页 / 自检不再刷 `[lzc-client] call failed` 警告（实测页面加载 4 秒内 0 条警告）。
- 修复按钮文案压缩、Switch 滑块越界与输入框 / 搜索栏对齐；表格标题改为可点击链接。
- 设置页配置状态同步为缺失字段补空值保护。
- 真实微服 `jarrylab` 覆盖升级 0.3.0 → 0.3.1，容器 `running (healthy)`；浏览器级 e2e **34/34 通过**（桌面 1440×900 + 移动 390×844），0 未捕获异常、0 失败请求。

### 0.3.0 新前端（真实微服浏览器级 e2e，2026-11-30）

- 部署：默认盒子 `jarrylab`（`lzc-cli 2.0.9`，lzcos ≥ 1.5.0，64 个已装应用）；0.2.0 → 0.3.0 覆盖安装成功，容器 `running (healthy)`。
- 在**真实运行的容器**上用 Chromium 做浏览器级 e2e（1440×900 桌面 + 390×844 移动）：**34/34 通过**，0 未捕获脚本异常、0 失败请求（平台应用图标经未登录直连返回 401，属测试旁路预期，不计入）。
- 覆盖：概览统计与 SSE、应用清单/搜索/「追踪中」筛选、应用详情镜像表与更新记录、历史筛选与更新详情（Diff / SHA256 / 时间线）、设置页三大板块与浅色/深色切换、环境自检与客户端能力矩阵、审计流水、移动端底部导航、「更多」抽屉与无横向溢出。
- 鉴权旁路：测试经 SSH 隧道直连容器 8080，由 CDP 注入平台本应注入的 `X-HC-User-ID` / `X-HC-User-Role`；未经过微服登录页，也未验证真实懒猫客户端 WebShell 注入的 SDK 能力。

### 0.2.0 及更早

在一台真实懒猫微服（`lzc-cli 2.0.9`，lzcos ≥ 1.5.0）上完成过以下验证：

- `project lint` 与 `lpk lint` 无警告；打包结果为 tar / LPK v2 / `images: none`，`app install` 成功，容器 `running (healthy)`。
- 启动日志：`platform gateway ok`、`lpks visible path=/lpks`、`initial inventory ok apps=63`。
- 清单：63 个已装应用中 14 个支持、24 个 `no_upstream`、10 个多实例、11 个无本地 LPK、3 个内嵌镜像、1 个自身，0 个解析失败（含带 Go template 的真实 manifest）。
- 为 `registry.lazycat.cloud/...` 镜像指定官方上游后应用自动变为支持，检查结果 `UP_TO_DATE`；同版本缓存摘要不会被误报为更新。
- 只检查已追踪的应用：开启 2 个后 `POST /api/check` 返回 `{"checked":2}`。
- 版本跟随 Docker tag：候选 `1.4.0 → 1.5.2`，dry-run 重打包后 `package.yml` 与 `manifest.yml` 版本均为 `1.5.2`。
- LPK 覆盖安装后 `/lzcapp/var` 中的候选与审计保留。
- 0.2.0 修复候选清空后的整页崩溃：空列表 API 返回 `[]`，前端对 `null` 兜底；实测 0 候选时概览正常。
- 全程 `dry_run=true`，未执行真实应用升级。

## HTTP API

除 `/pkg/{token}/{name}.lpk` 外全部要求管理员身份（`X-HC-User-ID` + `X-HC-User-Role: ADMIN`）；写请求还要求 `X-Updater-Request: 1` 且同源。演示模式跳过鉴权。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/healthz` | 版本、DB、网关、provider、dry-run |
| GET | `/api/me` | uid、role、安装权限 |
| GET | `/api/apps` | 应用 + 支持性 + 候选 |
| POST | `/api/apps/refresh` | 重新扫描 |
| GET | `/api/apps/{pkgId}` | 应用、镜像、更新 |
| PATCH | `/api/apps/{pkgId}/tracking` | 启用/关闭追踪 |
| PUT | `/api/apps/{pkgId}/images/{id}` | 策略、上游源 `upstreamRef`、拉取源、版本来源 `versionSource` |
| POST | `/api/apps/{pkgId}/check` | 立即检查 |
| GET | `/api/apps/{pkgId}/release-notes?version=` | 候选版本的 GitHub Release 说明、限流状态 |
| PUT | `/api/apps/{pkgId}/release-source` | 手动指定 GitHub 仓库（`repo`，空值清除） |
| POST | `/api/check` | 全部检查 |
| GET | `/api/updates?state=` | 候选列表 |
| GET | `/api/updates/{id}/diff` | 变更、风险、任务 |
| POST | `/api/updates/{id}/approve|apply|cancel|retry|rollback` | 动作 |
| GET | `/api/updates/{id}/lpk` | 下载已构建包 |
| GET | `/api/tasks/{id}` | 平台任务快照 |
| GET | `/api/events` | SSE |
| GET | `/api/history` / `/api/audit` | 历史与审计 |
| GET/PUT | `/api/settings` | dry-run、版本策略、管理员、镜像源、GitHub Token（只回传是否已配置） |
| POST | `/api/setup/verify` | 网关、`/lpks`、管理员自检 |
| GET | `/pkg/{token}/{name}.lpk` | 平台下载用，一次性 token |

## LPK 重打包

- 按**内容**识别格式（zip / tar × 有无 `package.yml`），保持输入容器格式。
- 只改写 `application.image`、`services.<name>.image`、`compose.override.yml` 的 `services.*.image`，以及 V2 `package.yml` 顶层 `version`。
- 改写基于 `yaml.v3` 的节点行列号，在原始文本上定点替换标量，保留注释、引号与缩进；模板 `{{ ... }}` 与 `embed:` 直接判定不可编辑。
- 拒绝 `..`、绝对路径、重复条目；限制 2 GiB / 单 manifest 4 MiB / 10000 条目。
- tar 归一化 uid/gid、uname/gname、mtime，保证可复现；zip 保持条目顺序。
- 构建后重新解析产物并校验：包 id、版本、镜像引用仍存在、条目数不变。

## 安全

- 管理接口：平台 Header + 管理员角色；无 Header 403。
- 写请求：`Origin` / `Sec-Fetch-Site` + 自定义头，无 CORS。
- 包下载：32 字节随机 token，只存内存，TTL 15 分钟，最多 5 次，精确路径。
- 凭据按 host 隔离，不跨 host 复用；日志不记录 token / 密码。
- `/lpks`、`/pkgm-run` 只读挂载；安装必须管理员确认。
- 默认排除自身 `cloud.lazycat.app.watchtower`。

## 尚未验证（Phase 0）

以下取决于目标 lzcos 版本与平台行为，代码中已留出开关，但未在真实微服上验证：

1. 同包同版本覆盖安装：0.3.3 实测同版本重装成功（容器重建、二进制时间戳更新）；`+upd.N` 是否被接受仍未验证。
2. 平台是否接受剥离签名的重打包包。
3. 后台定时调用 `InstallLPK` 时，保存的管理员 UID 是否具备安装权限。
4. `compose_override` 挂载 `/lzcsys/...` 的兼容性；官方明确提示该路径布局可能变化，商店审核可能要求说明。
5. 已确认 tag 不变时平台不会重新拉取；`channel` 策略用具体 tag 变化来触发。具体 lzcos 版本的拉取时机仍需现场观察。

## 规范校准

- 目标：lzcos `1.5.0`、lzc-cli `2.0.0`（`package.yml` 声明的最低版本）。
- `package.yml` 的 `admin_only` / `min_os_version` / `locales` / `permissions`（含 `compose.override`），`lzc-manifest.yml` 的 `application.upstreams[].backend_launch_command` / `environment`，`lzc-build.yml` 的 `buildscript` / `contentdir` / `pkgout` / `icon` / `compose_override` 均已按官方文档核对。
- 打包使用 LPK V2 命名 `lzc-manifest.yml`（V1 为 `manifest.yml`）。

## 测试

```bash
make test    # go test ./... + bun run test
make lint    # oxlint + tsc --noEmit
make build   # 前端 + 双架构二进制
bun run e2e  # 浏览器级 BDD E2E：内置假 GitHub + 演示服务 + 无头 Chromium
```

`bun run e2e` 需要先执行 `make build`（使用 `content/updater-linux-amd64`），默认 Chromium 在 `/usr/bin/chromium`，可用 `CHROME=` 覆盖；截图输出到 `e2e/artifacts/`。

演示模式也可以在 `make demo` 后打开 <http://127.0.0.1:8080>。

## License

本项目以 **GNU Affero General Public License v3.0（GNU AGPLv3）** 发布。许可证全文见 [LICENSE](LICENSE)，SPDX 标识：`AGPL-3.0-only`。

- 修改、分发或通过网络向他人提供本项目（含修改版），都必须遵守 GNU AGPLv3，包括按第 13 条向使用者提供完整源代码。
- 版权声明、许可证文本与免责声明必须保留，衍生作品必须继续以 GNU AGPLv3 授权。

### 作者明确声明：禁止二次发布

**不允许任何人进行二次发布。** 未经版权持有人书面许可，不得重新打包、改名、镜像、Fork 后发布，或通过任何渠道再分发本项目及其修改版。

**不允许任何人将本项目（含任何修改版）发布到武汉懒猫微服科技有限公司及其任何关联公司的平台、应用商店、Docker 镜像（包括 `registry.lazycat.cloud`）或其他任何分发渠道。**

上述限制是本项目授权的组成部分，仅允许在遵守 GNU AGPLv3 与本声明的前提下自行构建、安装和使用。如需分发、上架或商业使用，请先取得版权持有人的书面授权；不同意本声明者请勿使用、复制或分发本项目。
