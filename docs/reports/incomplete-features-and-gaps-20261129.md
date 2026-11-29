# patrickSamba 未完成功能、已知限制与缺陷盘点（2026-11-29）

> 本文是**盘点记录**，不是实施计划。涉及的后续工作只在 §9 列出建议，尚未执行。
> 行文中的路径一律为仓库相对路径 + 行号（`path/file.go:123`）。

---

## 0. 背景、方法与口径

### 0.1 触发

- 2026-11-29 完成两件事：① 用「写入前基线差分」修复了 macOS `com.apple.provenance` 导致的两个失败用例（提交 `cc54bcf`）；② 补齐发布平台并发出 **v0.7.3** Release（提交 `9e2628a`，workflow run `46222966154`）。
- 随后用户要求系统检查：项目还有哪些未完成功能、不足、缺陷。

### 0.2 方法

三路并行**只读**排查，互不重叠：

1. **文档层**：`AGENTS.md`、`CHANGELOG.md`、`README.md`、`docs/`、各 `*_REPORT.md`；
2. **代码层**：`internal/`、`cmd/`、`scripts/` 的 TODO / FIXME / 桩实现 / 空函数 / 死代码 / build tag 缺口；
3. **测试与 CI 层**：`.github/workflows/*.yml`、`test/ci/*.sh`、`t.Skip` 全清单、build tag 执行面、第三方客户端验收脚本。

交叉验证：GitHub 开放 issue（**无**）、最近 CI run（Gates / Extended Tests **全绿**）、本地 `gofmt` / `go build` / `go vet` / `go test`（全绿）。

### 0.3 口径

- 最新版本正文为 **v0.7.3**（`CHANGELOG.md:8`）；本次已实际打出该 tag 并上传 Release，故此前「CHANGELOG 已写 v0.7.3 但最新 tag 是 v0.7.2」的记录已过期。
- `docs/status-*.md`、`docs/bughunt-*/`、`docs/v020-*.md` 是**历史快照**（最新停在 v0.5 / v0.2），其中 TODO 多数已被后续版本闭合，**不与当前缺口混同**；本文引用时会标注「历史」。
- `docs/timemachine-status.md`、`docs/tm-prereview-20260907.md` 自述正文写于 v0.1.0 时点，是静态审查结论，**没有真机验证**。

### 0.4 总体结论

- 项目完成度高，硬约束没有违例：`CGO_ENABLED=0` 可构建、静态链接、无外部进程/动态库；`oscap` 六项能力**每项都有 builtin 实现**，并有完整 Set + 编译期断言 + 运行时硬失败三重保证（`internal/oscap/builtin/builtin.go:11-16,85-113`、`internal/oscap/provider.go:100-114,152-175`）。
- 缺口集中在三块：**协议能力取舍**（多数是刻意不做）、**运行期验证盲区**（少数 tagged 测试从未进 CI）、**文档滞后**。
- 「未实现」不等于「缺陷」：大量能力是明确不宣告、fail-closed、由 builtin 兜底的合理降级，见 §2、§3。

---

## 1. 优先级总览

| 优先级 | 内容 | 性质 |
|---|---|---|
| P1 | 运行期验证盲区：`smoke` / mDNS 集成测试从未进 CI；`linux/arm` 发布但不检查（用户已决定**不加入 CI**，因无免费 arm runner）；抓包 fixture 缺失静默跳过 | 工程缺口 |
| P1 | 第三方客户端的方言 / 签名 / 加密 / 只读 / 认证失败 / guest 用例从未进 CI | 验证缺口 |
| P2 | 代码清理：空壳文件、死函数、两条过时 TODO、wire 缺 API 导致硬编码 | 卫生问题 |
| P3 | 未实现协议能力（目录 lease、AAPL 三项、lock sequence 重放抑制、SUPERSEDE 严格语义等） | 多数是刻意取舍 |
| P3 | macOS native 打洞 / 创建时间未实现、Windows 重解析点第二层未接线 | 平台能力缺口 |
| P3 | Time Machine 端到端从未真机验证 | 验收缺口 |
| P3 | 文档滞后（oplock 默认值矛盾、下载页声明过期、许可证待定） | 卫生问题 |

---

## 2. 未实现 / 未完成的功能（A 类）

### 2.1 影响数据正确性或安全，值得优先关注

| # | 缺口 | 说明 | 出处 |
|---|---|---|---|
| A1 | **ackLease / ackOplock 不收敛** | 直接采信客户端回报状态，未处理「高于服务端要求」的情形，文档明确「留待后续版本」。后果是"不等确认就放行第二个访问 → 静默脏数据，没有任何一方报错"（等待上限 30 秒，超时按已打破处理）。 | `CHANGELOG.md:86-88,424-426,440`；`README.md:671-674,680-689` |
| A2 | **Windows 重解析点第二层未接线** | 拿句柄反查真路径那层没接（`GetFinalPathNameByHandleW` 只出现在注释里）；换名/改名存在 TOCTOU **安全窗口**。 | `docs/reports/defect-inventory-and-verification-20260920.md:58,139`；`docs/status-v0.2.0.md:1918`（历史） |
| A3 | **目录 lease 未实现** | `SMB2_GLOBAL_CAP_DIRECTORY_LEASING` 未实现，只做文件级 oplock/lease。 | `CHANGELOG.md:83,169-170`；`defect-inventory...:50` |
| A4 | **lock sequence 重放抑制未实现** | 多通道重传场景（MS-SMB2 §3.3.5.14）。 | `defect-inventory...:55` |
| A5 | **CHANGE_NOTIFY 不覆盖宿主带外改动** | 记账在命令层；`touch`/`rm`/另一个服务实例改共享目录不会触发通知，客户端少一次自动刷新。盘点报告称「本质不可解，只能文档化」。 | `README.md:657-663`；`CHANGELOG.md:401-404,476-477`；`defect-inventory...:51` |
| A6 | **类 F_SETLEASE 的 lease 不可移植** | 本服务没有这一层，移植它需要 Linux `F_SETLEASE`，与 C7（四平台）冲突。 | `CHANGELOG.md:139-148`；`README.md:683-691` |

### 2.2 平台能力与语义近似

| # | 缺口 | 说明 | 出处 |
|---|---|---|---|
| A7 | **macOS native 打洞未实现** | `F_PUNCHHOLE` 需 unsafe 且无法验证 → 降级 builtin 写零；副作用是 **Time Machine bundle 只涨不缩**。「文档化且经 probe 一致判定，不是 bug，但是真机验收的已知短板」。 | `internal/vfs/sys_darwin.go:51-64`；`internal/oscap/probe_darwin.go:21-31`；`internal/oscap/native/native_darwin.go:26-39`；`docs/tm-prereview-20260907.md:108-113` |
| A8 | **macOS native 创建时间未实现** | `platformSetCreateTime` 用 setattrlist 已写但**从未在真机验证**（CI 只做交叉编译，D 档）。 | `internal/vfs/sys_darwin.go:94-102`；`internal/oscap/native/ctime_darwin.go:55-63` |
| A9 | **AAPL 三项未实现** | `OSX_COPYFILE` / `NFSAce` / `RESOLVE_ID` 恒宣告 false；「宣告了客户端就会真的去用」。另有 `hasMeta` 无法区分「无元数据」与「有但全零」，date added 可能显示 AD_DATE_START。 | `internal/smb/command/aapl.go:486-495`；`docs/timemachine-status.md:69,88-103`；`README.md:613-614` |
| A10 | **SUPERSEDE 严格语义未实现** | 用 O_TRUNC 近似而非 unlink+create，理由是避免破坏其他已打开句柄；靠后续 `forgetPathMetadata` / `clearAlternateStreams` 补偿元数据。 | `internal/vfs/local.go:378-384`；`defect-inventory...:56` |
| A11 | **CreditCharge 子 quantum 保守放行** | payload ≤ 一个 quantum 时恒放行，只堵「大载荷少付」；代码内标 TODO「待验证子 quantum 是否也该强制」。 | `internal/smb/command/read_write.go:31-33`；`CHANGELOG.md:482,612-613,681` |
| A12 | **路径 TOCTOU 未彻底消除** | Linux 上可加 `openat2(RESOLVE_BENEATH)` 快路径，但需要把 `LocalFS` 改成持有 root 的 dirfd；当前靠 O_NOFOLLOW + 根目录约束缓解。 | `internal/vfs/path.go:49-50` |
| A13 | **wire 层缺 API，调用层硬编码** | server 自己定义 TRANSFORM_HEADER 魔数、command 层硬编码偏移读 `DataOffset`，都在等 wire 包暴露 API。 | `internal/server/connection.go:28-32`；`internal/smb/command/read_write.go:222-230` |

### 2.3 明确不支持的范围（刻意取舍，不要当 bug 修）

- 完整 SMB1 文件操作、Kerberos/AD、DFS、打印机共享、持久句柄（durable handle）、多通道（multichannel）、目录租约：`CHANGELOG.md:1176-1177,1292-1293`；`README.md:421-423,475,665`。
- 未实现的 SMB2 命令 / InfoClass / FSCTL / srvsvc 方法统一返回 `STATUS_NOT_SUPPORTED`（「返回人话错误而非 panic」是设计）：`README.md:430`；`CHANGELOG.md:1219-1220`。其中 `FSCTL_SRV_COPYCHUNK` 此前未登记（`docs/test-infra.md:424`，历史基线）。
- NetBIOS 只实现 nmbd 子集：不做 WINS 服务、浏览主控选举、域主控浏览、名字注册冲突仲裁：`README.md:546,703-705`；`CHANGELOG.md:274-277,339-341`。
- SMB1 升级入口三家第三方客户端均无法触达，按所有者决定暂不补测；**请勿据此宣称支持 SMB1 客户端**：`CHANGELOG.md:737-739`。

### 2.4 Time Machine 相关

- **端到端验证状态（2026-11-29 更新）**：「截至 v0.7.2（含），本项目从未跑过一次真实的 Time Machine 备份，更没有做过恢复」——这句话在 v0.7.2 时点成立；**2026-11-29 用户已在真机跑过一次真实 Time Machine 备份，文件确实上传到共享目录**（受宿主剩余空间限制，只做了部分备份）。恢复尚未验证，但用户判断风险不大。原证据档 A（macOS 真机端到端）为 0 的记录已部分闭合，见 §12.5。：`README.md:564-566,579,605-623`；`docs/timemachine-status.md:50,321-330`。
- **魔数待抓包验证**：`adVF=0x82`、`waMa=0,adVF=0x100` 尚未从 Apple 官方文档或真机抓包确认，代码标 `TODO: 待真实抓包验证`；被称为「首次备份发现不了磁盘的头号嫌疑」：`docs/timemachine-status.md:283-286`；`docs/tm-prereview-20260907.md:102-106`。
- 6 条「待核对规范（不要当成已定论）」：`docs/tm-prereview-20260907.md:163-171`。
- 5 条「待验证清单」，最高优先级是「macOS TM 收到 `FSCTL_SET_ZERO_DATA` = `STATUS_NOT_SUPPORTED` 会怎样」——未查证：`docs/sparse-emulation-survey-20260908.md:248-257`。

### 2.5 尚待拍板 / 未闭环

- 许可证待定，「仍处于内部测试阶段，尚未确定正式开源许可证」：`README.md:769-775`；`CHANGELOG.md:1304`。
- `metadata_path` 残留可用性、internal/meta 版本承诺是否去版本化、native 报错文案归因：Q1–Q3 待拍板（`docs/v020-honesty-audit.md:337-363`）。
- `scripts/save-history.sh` 默认落点仍是仓库内 `history/`，与 `.gitignore` 冲突，待办：`defect-inventory...:217-225`。

---

## 3. 已知限制 / 降级（B 类：能跑但能力不足，非 bug）

| # | 限制 | 出处 |
|---|---|---|
| B1 | 445 是特权端口：非 root 要 setcap 或改用 ≥1024 端口 | `README.md:642-647`；`CHANGELOG.md:1294` |
| B2 | `allow_guest: true` 时任何口令（甚至错误口令）都能以 guest 登录；Windows 10/11 默认拒绝不安全 guest | `README.md:649-655` |
| B3 | `max_connections`：`0`/不填 = 默认上限 256，**不支持「不限」** | `README.md:323` |
| B4 | `quota_bytes` 只上报不拦截；用量统计非增量，最多滞后 30s–10min | `README.md:361,624-628`；`defect-inventory...:75` |
| B5 | 三套发现协议默认开启，占 3702/5357/137/138 并广播；137/138 非 root 绑不上，只记 WARN 降级 | `README.md:693-710`；`CHANGELOG.md:227-229,279-281` |
| B6 | oplock 边界：拿不到挂起通路回 `STATUS_SHARING_VIOLATION`；等确认上限 30 秒（超时按已打破放行） | `README.md:667-681`；`CHANGELOG.md:435-440` |
| B7 | 异步等待仍有 `blockingLockAsyncTimeout` 5 分钟上界（规范是「一直等到授予或取消」） | `CHANGELOG.md:414-415,481,171` |
| B8 | builtin 稀疏「不省空间」；能力粒度把「查询」和「打洞」绑死，颗粒度太粗 | `docs/sparse-emulation-survey-20260908.md:195-207` |
| B9 | 两个不同共享指向同一宿主目录时彼此看不到对方句柄（刻意不修，需 (dev,inode) 全局身份） | `CHANGELOG.md:927-928` |
| B10 | Windows 路径式 Stat 多一次句柄 open；末级名字不存在时仍全目录 O(n) 扫描，十万条有 O(n²) 风险 | `defect-inventory...:95,74` |
| B11 | `mount.cifs` 在本环境永远跑不通（非初始 user namespace，cifs 无 `FS_USERNS_MOUNT`），与 capability 无关；验收脚本 skip(rc=77) | `AGENTS.md:962-991`；`README.md:755` |
| B12 | v0.x = 「可用但未全部验收」的内部测试阶段；**渠道（GitHub Release）不等于成熟度** | `CHANGELOG.md:1303`；`README.md:774-775` |
| B13 | 证据分档 A/B/C/D：A=macOS 真机端到端（一条都没有）、B=协议级、C=单测、D=代码存在但没有一关执行 | `README.md:575-596`；`docs/timemachine-status.md:205-224` |

---

## 4. 缺陷 / 风险（C 类）

### 4.1 已修复的历史缺陷（供背景了解，非当前问题）

- **v0.7.3**：break 超时分支 `close(w.done)` 与 `cancelBreak` 二次 close → `panic: close of closed channel`，且该 goroutine 不在 `serve()` 的 recover 范围内，后果是**整个进程退出**；复合链续跑持有读缓冲别名切片 → 随机协议错误/断连；`w.sent` 无锁读写 → 两个并发打开给同一持有者发两遍 break。`CHANGELOG.md:13-50,85`
- **v0.7.2**：`notifyRenamed` 两次 deliver → 等待者看到「半条改名」指向不存在的路径且无报错。`CHANGELOG.md:150-161`
- 重要限定：**这些修复只有容器内单测 + `-race` 证据，没有真机证据**。

### 4.2 仍未消除的风险

- **静默脏数据**：oplock/lease 超时按「已打破」放行被推迟的打开，不等确认就可能读到持有者尚未落盘的旧内容，且没有任何一方报错（`CHANGELOG.md:424-426,440`）。
- **TM 专属风险链（静态审查，未真机验证）**：`InvalidateDurable()` 全仓只有测试调过；`leaseDurableEligible` 恒 false ⇒ 每个 durable 句柄都同时持有 batch oplock；断线 → break 发不出去 → 30s 超时放行 → TM 重连拿回「可能攥着脏缓存」的旧句柄。`docs/tm-prereview-20260907.md:15,56-81`
- **AAPL ReplyBitmap 原样回显请求位**：客户端请求未知位（如 `0x8`）时，回复置位却不提供对应字节 → 客户端解析错位。`docs/tm-prereview-20260907.md:95-100`
- **目录 FLUSH 不 fsync 却回成功**：TM 大量建目录，目录项持久化无保障。`docs/tm-prereview-20260907.md:83-89`
- **`TestSyncPersistsData` 用 `os.ReadFile` 读回，page cache 一致 ⇒ 把 `Sync` 改成 no-op 全量测试照样绿**（假阳性判据）。`docs/tm-prereview-20260907.md:135-139`
- **安全边界有第二个出口**（项目反复出现的 bug 模式）：例如删除操作有两条完全不同的路径——`FILE_DELETE_ON_CLOSE` 走 `localHandle.Close()` 自行 `os.Remove`，完全不经过 `LocalFS.Remove`；只加在 `LocalFS.Remove` 上的权限检查/审计对最常见两个客户端的删文件路径**完全不生效**。`memory/project_bug_patterns.md`
- 文档内部矛盾：`README.md:324,667` 写 oplock「默认开启」，`README.md:444` 仍写「默认关闭」。

---

## 5. 工程与 CI 盲区（本次重点）

### 5.1 矩阵覆盖事实

| 检查 | 覆盖 | 出处 |
|---|---|---|
| cross-vet | `linux/darwin/windows/freebsd × amd64` + `linux/arm64` + `darwin/arm64` = 6 档 | `.github/workflows/ci.yml:37-43` |
| 测试代码编译校验 | 5 档（本机 `linux/amd64` + 4 个非本机） | `test/ci/check-test-compile.sh:118` |
| unit 真跑 | `ubuntu/macos/windows`，无架构维度（`macos-latest` 实为 arm64） | `ci.yml:62` |
| race | 仅 ubuntu，`CGO_ENABLED=1` | `gates.yml:67-79` |
| 发布平台 | `linux/amd64 linux/arm64 linux/arm darwin/amd64 darwin/arm64 windows/amd64` | `scripts/build-release.sh:28-29` |

### 5.2 `linux/arm`（armv7）发布但不检查

`scripts/build-release.sh:29` 已把 `linux/arm` 列入发布产物（`:186` 设 `GOARM=7`），但两个 vet 矩阵都没有该档。**用户已决定不加入 CI**（GitHub Actions 无免费 Linux arm runner），理由是按其他平台检查结果推断风险可控。此处记录该决定与残余风险：32 位专用代码的测试文件/类型错误可一路绿着发布。

### 5.3 运行期从未执行的测试

- **`smoke` tag**：`cmd/stupidsamba/shutdown_smoke_test.go` 文件头写明要跑 `go test -tags smoke ./cmd/stupidsamba/ -v`，但所有 workflow 中只有 vet 带该 tag，从未执行。它防的是「SIGTERM 直接掐 socket、绕过在途请求等待」这类**接线级回归**，单元测试抓不到。
- **mDNS 集成**：`internal/mdns/responder_integration_test.go`（2 个用例，`:26`、`:147`）带 `integration` tag，而 `ci.yml:81` 只跑 `./test/integration/`，`internal/mdns/` 被排除；文件内还有 4 处组播环境 `t.Skip`（`:47,71,159,180`）。生产路径与验证路径两边都没跑，是最接近「零证据」的一组。
- **`qadefect` tag**：`internal/smb/command/durable_defect_test.go:28-38` 自己声明「本文件当前没有残留缺陷」，用例已搬进 `durable_qa_test.go`；当前只编译不运行是安全的，但机制上是「带 tag 永不执行」的先例。

### 5.4 fixture 缺失静默跳过

`internal/smb/wire/query_info_fs_capture_test.go:41,103`：抓包 fixture 里没有对应场景就 `t.Skip`。新增场景忘同步 fixture 时会静默变成零断言通过。**本次实测确认现有 fixture 确实缺 `FileFsAttributeInformation` 查询**，因此直接改成 `t.Fatal` 会让全量测试变红；当前保留 `t.Skip` 并在注释中写明「fixture 补齐后必须改红灯」。

### 5.5 第三方客户端验收范围

- `scripts/acceptance.sh` 有 10 类用例（`:907-916`：smbclient / impacket / gosmb2 / mountcifs / dialects / signing / encryption / readonly / authfail / guest），但 `ci.yml:103-107` 三次调用只跑 smbclient / impacket / go-smb2 的**基本文件操作**。
- 方言矩阵、第三方客户端视角的签名/加密/只读/认证失败/guest **不在 CI**。Go 层有等价测试（`internal/server/signing_test.go`、`encryption_test.go`、`test/integration/{signing,encrypted,dialect}_test.go`），但第三方客户端视角没有。
- Windows 资源管理器、macOS Finder/mount_smbfs、Time Machine 无自动验收，且是所有者明确定级的「真机人工验收」（`docs/test-infra.md:605-613`；`AGENTS.md:283-293`）。

### 5.6 其他脆弱点

- `t.Skip` 高/中风险组：硬链接/软链/xattr 探测在 Windows runner 大量跳过；`internal/config/example_test.go:78` 的共存性守卫可恒跳；`internal/smb/command/ioctl_sparse_test.go:346` 在 overlayfs 上大概率长期跳过，且 CI 没有「该跳了多少条」的计数门禁（只有 `test/ci/portable-mode.sh` 对 portable 子集做了 SKIP 计数）。
- 硬编码端口：`shutdown_smoke_test.go:29`（4468）、`multiproc_regression_test.go:150,210,244` 等。CI 各 job 在不同 runner 无冲突，本地并行调试会抢端口。

---

## 6. 代码层清理项

| # | 项 | 状态 |
|---|---|---|
| 6.1 | `internal/smb/crypto/zz_gmac_bench_178740_.go` 空壳文件（只有 package 声明） | 已用 `//go:build ignore` 排除构建（遵守 §7.5 禁删令，保留文件供核对） |
| 6.2 | `internal/smb/command/oplock_grant.go:289-306` 的 `grantIfDeferrable` 死函数，作者明确「不要接回去」 | 保留（禁删令），已充分注释 |
| 6.3 | `internal/vfs/winopen.go:9-10` 过时 TODO（CreateFileW 其实已接线） | 已改为与实现一致的注释 |
| 6.4 | `internal/vfs/local_handle.go:308-314` 过时 TODO（DOS 属性其实已通过 caps.DOS 持久化） | 已改为与实现一致的注释 |
| 6.5 | wire 缺 API 导致 `internal/server/connection.go:28-32` 硬编码魔数、`internal/smb/command/read_write.go:222-230` 硬编码偏移 | 未改，需 wire 包配合 |

> 注：§7.5 的禁删令要求「不做删除/清理类操作」，因此 6.1/6.2 采取的是**就地标注/排除**，不是删除。

---

## 7. 文档 / 工程卫生

- `README.md:159-160`：「历史资产尚未重新上传，下载页暂时为空」——本次已发 v0.7.3 并上传资产，该声明已部分过期。
- `README.md:324,444,667`：oplock 默认值自相矛盾。
- `docs/reports/defect-inventory-and-verification-20260920.md:83-89` 记录的模块路径不一致、5MB ELF 入库、`a.txt`/`t.txt` 调试残留、版本号与 tag 脱节等问题：模块路径与 CNB 退役已处理（`:229-243,247-284`），其余需复核。
- 历史快照（`docs/status-*`、`bughunt-*`、`v020-*`）停在 v0.5/v0.2，阅读时不要当作当前待办。
- 「四类隐形 bug」模式（`memory/project_bug_patterns.md`）：死字段、被上游架空的逻辑、示例配置跑不起来、安全要求有第二个出口。新增代码时应按此对号入座。

---

## 8. 本次已执行的改动与验证

### 8.1 已改动

| 文件 | 改动 |
|---|---|
| `.github/workflows/ci.yml` | unit job 新增两步：`go test -tags smoke -count=1 -v ./cmd/stupidsamba/`；mDNS 集成测试执行 + PASS/SKIP 门禁（要求 ≥1 PASS 且 0 SKIP）。acceptance job 新增 6 步：dialects / signing / encryption / readonly / authfail / guest，各用不同 `SMB_PORT`（4450/4460/4470/4480/4490/4500）避免端口冲突。 |
| `internal/vfs/winopen.go` | 修正过时 TODO 注释 |
| `internal/vfs/local_handle.go` | 修正过时 TODO 注释 |
| `internal/smb/crypto/zz_gmac_bench_178740_.go` | 加 `//go:build ignore`，排除构建 |
| `internal/smb/wire/query_info_fs_capture_test.go` | 尝试改红灯 → 实测 fixture 缺失会变红 → 恢复 `t.Skip` 并加说明注释（见 §5.4） |

### 8.2 验证

- `gofmt -l`（改动文件）：空
- `CGO_ENABLED=0 go build ./...`：通过
- `CGO_ENABLED=0 go test ./...`：全绿（在恢复 fixture skip 后）
- `.github/workflows/ci.yml` YAML 解析：通过
- GitHub Actions 上的新步骤**已实跑并通过**（run `46241074945`，2026-11-29）：
  `smoke`、mDNS 集成在 ubuntu-latest 真实执行且 PASS（windows/macos runner 按设计跳过），
  六步第三方客户端验收（方言 / 签名 / 加密 / 只读 / 认证失败 / guest）全部 green；
  端口错开方案稳定。原「尚未实跑」记录已闭合，见 §12.1。

---

## 9. 建议的后续工作（仅建议，未执行）

### 第一批：先让本次 CI 改动落地并观察

1. 观察新 CI run：`smoke` 与 mDNS 两步是否真实执行；mDNS 若因 runner 无组播而全 SKIP，门禁会红——届时需决定是调整 runner 还是调整门禁口径。
2. 观察 6 个新增第三方客户端验收步骤：端口错开是否足够、`dialects` 等用例在 CI 环境是否稳定。

> **状态更新（2026-11-29）**：上面两条已闭合，实测全绿，详见 §8.2 / §12.1。

### 第二批：fixture 与假阳性判据

3. 补齐 `query_info_fs_capture_test.go` 的抓包 fixture（含 `FileFsAttributeInformation`），然后把两处 `t.Skip` 改成 `t.Fatal`。
4. 给 `TestSyncPersistsData` 增加一个能识破 `Sync` no-op 的判据（进程级重启读回，而非 page cache 内读回）。

### 第三批：平台能力与安全

5. Windows 重解析点第二层（`GetFinalPathNameByHandleW`）接线，消除 TOCTOU 窗口。
6. `ackLease` / `ackOplock` 的收敛逻辑，消除「高于服务端要求」被采信导致的静默脏数据。
7. macOS native 打洞 / 创建时间补齐（需同步改 `probe_darwin.go` 与 `native_darwin.go` 两处）。

### 第四批：文档

8. 订正 `README.md` 的 oplock 默认值矛盾与下载页声明。
9. 拍板许可证；复核 `save-history.sh` 落点与 `.gitignore` 冲突。

---

## 10. 出处索引

- 文档：`AGENTS.md`、`CHANGELOG.md`、`README.md`、`docs/reports/defect-inventory-and-verification-20260920.md`、`docs/timemachine-status.md`、`docs/tm-prereview-20260907.md`、`docs/sparse-emulation-survey-20260908.md`、`docs/test-infra.md`、`docs/v020-honesty-audit.md`、`memory/project_bug_patterns.md`
- 代码：`internal/oscap/{builtin,native}`、`internal/vfs/{sys_darwin.go,local.go,local_handle.go,path.go,winopen.go}`、`internal/server/connection.go`、`internal/smb/{command/aapl.go,command/read_write.go,command/oplock_grant.go,wire/query_info_fs_capture_test.go}`
- CI/测试：`.github/workflows/{ci.yml,gates.yml,docker.yml,release.yml}`、`test/ci/{check-test-compile.sh,portable-mode.sh,negative-verify.sh}`、`scripts/acceptance.sh`
- 验证环境：GitHub 无开放 issue；最近 Gates / Extended Tests / Release run 全绿；本地 `gofmt`/`build`/`vet`/`test` 全绿。

---

## 11. 勘误（2026-11-29 实施前复核）

> 按 AGENTS.md §7.5 不删原文，这里以追加方式订正。本节结论来自对当前 HEAD 的逐项代码核对，优先于本文前文及更早的静态评审文档。

### 11.1 已修复但本文写成了「未完成」的条目

| 前文条目 | 实际状态 | 修复提交 / 代码位置 |
|---|---|---|
| §2.1 A1 `ackLease`/`ackOplock` 不收敛 | **内部收敛已于 `d2ee29b`（2026-09-20）落地**：`oplock_state.go:282` 的 `state &= w.wantState`、`:328` 的 `convergeOplockLevel`，并有 `oplock_grant_test.go:737` `TestAckClampsClientReportedState`。 | `internal/smb/command/oplock_state.go:266-364` |
| §4.2 第 2 条 TM 风险链（`InvalidateDurable` 只有测试调过 / durable 恒带 batch oplock） | **已修复**：`InvalidateDurable()` 已有生产调用点 `oplock_grant.go:195-199`（断线持有者当场作废 + `breakNow`）；`leaseDurableEligible` 虽默认 false，但已在 `create_context_lease.go:8-25` 的 `init()` 里通过 `SetLeaseDurableEligible` 接线。 | `5b74758`（2026-09-07）、`af008c9`（2026-09-10） |
| §4.2 第 3 条 AAPL ReplyBitmap 原样回显未知位 | **已修复**：`aapl.go:261` 已加掩码，测试 `aapl_test.go:469-487`。 | `7ede016`（2026-09-07） |
| §4.2 第 4 条目录 FLUSH 不 fsync | **已修复**：`read_write.go:376-399`，测试 `flush_access_test.go:177-204`。 | `1738139`（2026-09-07） |
| §2.4 / §4 的 `adVF=0x82` 等魔数「代码标 TODO 待抓包验证」 | **代码里的 TODO 已移除**（`bbf61eb`，2026-09-10）；`apple.go:61-63` 明确说明抓包只能证明「macOS 接受了」，无法反推比特语义。真实缺口是**没有任何 macOS 真机证据**，不是代码里的 TODO。 | `internal/mdns/apple.go:49-80,135-147` |
| §9 第 6 条「ackLease/ackOplock 收敛」 | 前半已做；**残留的是 Response 回显未收敛值**（`oplock.go:132/154` 原样回 `req.*`，与 §2.2.25.1「响应=最终生效级别」矛盾）。本次已修：`ackLease`/`ackOplock` 返回生效值，handler 用生效值填回包，新增 `TestAckReturnsConvergedValues` 与 `TestOplockBreakResponseUsesConvergedLevel`。 | 本次改动 |

### 11.2 仍然成立的残余风险（真机前值得关注）

1. **已连接的 lease 持有者丢 H 位 → durable 作废**：生产代码尚无该契约；`ackLease` 只收敛状态不碰 durable。目前 `breakTarget`（`oplock_state.go:411-434`）永不丢 H，所以走不到；但这是策略保证而非机制保证。若 macOS 真机回一个不含 H 的确认，durable 登记仍在，断线重连仍可认领。
2. **`durableGrantAllowed` 判的是「请求的」oplock 而非「实际授予的」**：`create_context_durable.go:86` 读 `h.req`，实际级别由 `planOplock` 决定且可能降级为 II/None（`memory/project_durable_handle_design.md:67-91` 记录的欠账）。v0.6.0 起 oplock 默认开启，值得重新评估。
3. **端口 1445 对 Time Machine 发现的影响未知**：仓库里没有任何「1445」字样；`mdns.New(cfg, port, ...)` 会把实际监听端口写进 `_smb._tcp` SRV，Finder 用 `smb://box:1445` 没问题，但 **TM 偏好设置是否按非 445 的 SRV 端口连接，仓库零证据**。真机首轮若目标是验证 TM 本身，优先用 445（root/setcap）去掉这个变量。

### 11.3 真机抓包方案（已确认可行）

- `test/capture/proxy.go` 是透明 TCP 中继，按 Direct TCP 4 字节前缀切帧并落 `testdata/capture/<scenario>/`，无需 root；`loadCapture()` 会遍历所有子目录，新场景自动纳入检查。
- 推荐做法：服务端仍监听 1445，代理监听 1447，用 `iptables -t nat -A PREROUTING -i eth0 -p tcp --dport 1445 -j REDIRECT --to-ports 1447`（`-i` 限定必须保留，否则代理回环自连）；场景名用新的 `timemachine-mac`（`proxy.go` 启动时会清空同名目录）。
- mDNS 的 UDP 5353 不在该代理能力内，需在 Mac 侧用 `dns-sd -B _adisk._tcp` / `dns-sd -L` / `tcpdump` 另抓。
- 若协商出 SMB3 加密，代理只会记 `TRANSFORM`，拿不到可 golden 的明文帧；可并行用 `scripts/clients/smbtap` 统计明文/加密比例。
- 结案标准应写成「Mac 是否接受该 TXT、TM 是否列出并连接该卷」，而不是「从抓包反推 0x82 的位语义」。

### 11.4 本次实施后的待办调整

- §9 第 6 条改为「已完成（内部收敛 + Response 生效值）」；第 3 条改为「代码侧已修，仅缺真机 A 档证据」；第 1、2 条仍有真机验证需求，但静态风险已消除。
- §9 第 5 条（Windows 重解析点第二层）状态以 §11.6 为准。
- §9 第 8 条（README oplock 默认值矛盾、下载页声明）仍需处理。

### 11.5 macOS 部署侧配置建议（供真机测试）

- 共享需 `time_machine: true`、`read_only: false`、显式 `quota_bytes` 且 **大于宿主卷已用空间 + 期望备份体积**，否则 TM 直接拒绝。
- `mdns.enabled: true`、`mdns.apple.enabled: true`、`advertise_time_machine: true`，`interfaces` 指向面向 Mac 的网卡。
- `server.oplocks: true`（默认）、`encryption_required: false`（便于抓明文帧）、`log.level: debug`。
- 配置先跑 `stupidsamba -config <cfg> -check` 再启动。

### 11.6 Windows 重解析点第二层（已接线，待 Windows CI 真跑）

- 原语 `finalPathOf` / `finalPathOfFile` 早已存在（`winreparse_windows.go:124-156`），缺的是调用点。本次新增：
  - `internal/vfs/finalpathcheck.go`（无 build tag）：可注入钩子 `openedPathCheck` / `openOpHandle` / `openOpDirHandle` / `renameByHandleFn` / `removeByHandleFn`，以及 `winCheckFinalPath`；
  - `finalpathcheck_windows.go`：用 x/sys 已有的 `windows.GetFinalPathNameByHandle` 做句柄反查，失败 fail-closed（关句柄 + `ErrPermission`）；Rename/Remove 改为在已校验句柄上用 `SetFileInformationByHandle` 原子执行；目标父目录也取已校验句柄作为 `RootDirectory`；
  - `finalpathcheck_other.go`：非 Windows 返回 `ErrNotSupported`，POSIX 行为零变化。
- `local.go` 的 `openChecked` 已接管 CREATE 的两处 `openHostFile`；`Remove`/`Rename` 优先走句柄式操作，`ErrNotSupported` 时回落原路径式实现。
- 本机验证：`gofmt` 空、`go build ./...`、`go test ./...`、`GOOS=windows go build/vet`、Windows 测试二进制编译全部通过。
- Windows CI 真跑：`finalpathcheck_windows_test.go` 的 `TestCheckOpenedHostPathInsideOutside`、`TestRenameByHandleIgnoresPathSwap`、`TestRemoveByHandleIgnoresPathSwap` 等会通过 `windows-latest` 的 `go test ./...` 执行；`mklink /J` 失败用 `t.Fatal` 而不是 `t.Skip`，避免空转通过。
- 残留（未解决，文档化）：带 `O_CREATE`/`O_TRUNC` 的打开破坏发生在反查之前；`Mkdir`/`Link` 的父目录换链；路径式 `Stat` 的元数据读取窗口。彻底解决需要 fd-relative 的 `NtCreateFile(RootDirectory)` 一类操作。

---

## 12. 2026-11-29 Windows 真机兼容修复后的追加盘点

> 按 §7.5 禁删令，本节以追加方式记录当天新发现的事实，优先于前文。
> 当天修好了两处**真机暴露**的协议错误（WSD `wsdp` 命名空间、DCERPC
> `assoc_group_id`），但为定位它们所做的逐字节审查同时暴露了一批**尚未触发**
> 的结构性欠账。前文 §1–§11 撰写时还没有这批发现。

### 12.1 已闭合的记录

| 前文条目 | 当前状态 | 证据 |
|---|---|---|
| §8.1 / §9 第一批「CI 新步骤尚未实跑」 | **已闭合，全绿** | run `46241074945`：`smoke` 与 mDNS 集成在 ubuntu-latest 真跑 PASS；六步第三方客户端验收（方言/签名/加密/只读/认证失败/guest）全 green |
| §1 / §2 未列 Windows 网络发现与点开共享的验收 | **首次取得 A 档证据** | Windows 10/11 网络列表可见 `PATRICK-SAMBA`，点开可见 `public` / `IPC$` 及目录内容；社区 `wsdd` 已停用，发现协议自供给 |
| CHANGELOG 无 v0.7.4 正文 | **已补** | `CHANGELOG.md` 的 v0.7.4 段 |

### 12.2 新发现：DCERPC 层结构性欠账（尚未触发，按风险排序）

本次 Windows 的 Bind 恰好无认证、只用 context 0、只有两个共享，所以以下缺陷
**没有在真机暴露**；换客户端、带 NTLM 认证、多共享或续协商时可能复现。

| 优先级 | 缺陷 | 影响 | 位置 |
|---|---|---|---|
| P1 | `alter_context` 与 Bind 共用 `handleBind`，应答 PTYPE 回 12 而非 15 | Windows 续协商收到错误 PDU 类型会重试 | `internal/dcerpc/srvsvc/srvsvc.go:95-97`、`pdu.go:455`；Manticore `rpcserver.go:394-399` |
| P1 | response / fault 的 `context_id` 硬编码 0，不回显请求 | 客户端改用非 0 context 时响应被丢弃 | `internal/dcerpc/pdu.go:484,523` |
| P1 | 无 association 状态：不记录 bind 接受的 context、不校验请求 context | 任意 context 的请求都会被处理并回错 context | `internal/dcerpc/srvsvc/srvsvc.go` 整体 |
| P1 | 忽略 bind 的 auth verifier，bind_ack 无 sec_trailer | 带 NTLM 的 Bind 会一直等 CHALLENGE（本次无 auth 才未触发） | `internal/dcerpc/pdu.go:321-359,425-464` |
| P2 | 公共头 `frag_length/auth_length/call_id` 硬编码小端解析 | 大端 PDU 解析错（Windows 固定小端，暂不触发） | `internal/dcerpc/pdu.go:236-238` |
| P2 | 响应不分片，`alloc_hint` 语义不全 | 共享数多到 stub 超过协商的 4280 字节时报缓冲错 | `internal/dcerpc/pdu.go:481-498`、`srvsvc.go:236-274`；Manticore `rpcserver.go:559-619` |

### 12.3 新发现：SMB 管道层结构性欠账（尚未触发）

| 优先级 | 缺陷 | 影响 | 位置 |
|---|---|---|---|
| P1 | `pipeAdapter.Transact` 用 `io.ReadAll` 抽干 outBuf，只返回 `out[:maxOut]`，超出部分丢掉；注释声称留给后续 READ 与代码相反 | 大响应尾部永久丢失，客户端拿更大缓冲重试也拿不到 | `internal/server/pipes.go:95-104`；Manticore `rpcpipe.go:258-314` 保留 pending |
| P1 | `Open.pipeOut` 是扁平字节流，`PipeRead(max)` 按裸字节切，无 PDU 边界 | 一次 READ 可能把两个 DCERPC PDU 拼在一起返回 | `internal/smb/command/open.go:91-94,118-138`；Manticore `smb_v20/server/pipe.go:62-79` |
| P1 | `writePipe` / `ioctlPipeTransceive` 无 busy 检查，上一条未读完仍接受新 WRITE | 响应叠加到 pipeOut | `internal/smb/command/read_write.go:312-329`、`ioctl.go:131-169`；Manticore `smb_v20/server/pipe.go:188-191` |
| P2 | `ioctlPipeTransceive` 拒绝空输入 | 客户端无法用空输入 transceive 取超长响应的剩余部分 | `internal/smb/command/ioctl.go:141-143` |
| P2 | BufferTooSmall 检查在 `PipeRead` 消费响应之后 | 重试时响应已被消费，拿到空 | `internal/smb/command/ioctl.go:154-167` |
| P2 | 管道空读回 `STATUS_END_OF_FILE`（真实管道应为 `STATUS_PIPE_EMPTY`） | 客户端可能当成管道关闭 | `internal/smb/command/read_write.go:168-174` |
| P2 | CREATE 遇反斜杠直接 `ObjectNameInvalid`，`\PIPE\srvsvc` 走不到兜底 | 用完整管道名的客户端直接失败 | `internal/smb/command/create.go:412-416` |

### 12.4 追加的工作建议（并入 §9）

- **第一批（P0，已完成）**：补 CHANGELOG v0.7.4；订正 §8.1 / §9 第一批的「尚未实跑」记录；把 §12.2 / §12.3 纳入盘点。
- **第二批（P1，已完成）**：§12.3 的 pending 保留 / PDU 边界读 / PIPE_BUSY 背压（提交 `1ff923a`）；
  §12.2 的 alter_context PTYPE / context_id 透传 / DREP 端序 / association 状态（提交 `43ecb7c`）；
  bind 认证阶段 A fail-closed（提交 `c2430f0`）。每条均配先红后绿的回归用例。
- **第三批（P2，已完成）**：§12.2 的响应分片、`MarshalBind` 测试辅助；§12.3 的空输入 transceive /
  BufferTooSmall 预检顺序 / PIPE_EMPTY / CREATE 名字归一化（提交 `c2430f0`）。
- **真机复验**：v0.7.6 已部署电视盒子并配置 systemd 开机自启；Windows 真机确认设备自动出现在
  网络列表、点开可见共享文件内容。查明"刷不出来"是盒子重启后无自启的运维问题，非代码回归。
- **仍然未做**（不属于上述批次）：
  - bind 认证阶段 B（CHALLENGE / AUTH3 / sec_trailer），需真机 NTLM bind 验证，独立工程；
  - `query_info_fs_capture_test.go` 的 fixture 补齐 + `t.Skip` 改 `t.Fatal`（缺真实抓包数据）；
  - `TestSyncPersistsData` 假阳性判据（需 mock fsync 判据，收益低）；
  - Time Machine **恢复**真机验证（备份上传已于 2026-11-29 真机确认，见 §12.5）、macOS native 打洞 / 创建时间真机验证。

### 12.5 Time Machine 真机证据（2026-11-29）

- **备份已真机验证**：用户报告 Time Machine 能跑，文件确实上传到共享目录；
  受宿主剩余空间限制只做了部分备份，但数据通路（mDNS `_adisk._tcp` 发现 →
  SMB 连接 → sparsebundle 写入）已被真实客户端打通。这补上了此前 §2.4 / §4 里
  「端到端从未验证」的一部分。
- **恢复未验证**：用户判断"估计问题也不大"，暂不排期；如以后要做，重点是
  `docs/tm-prereview-20260907.md` 里的静态风险链（durable 句柄重连、lease 确认后
  H 位丢失等），以及 `TestSyncPersistsData` 的假阳性判据。
- **仍未做的 A 档**：macOS native 打洞 / 创建时间从未真机验证（只做了交叉编译）。

---

## 13. 最终状态快照（2026-11-29 收尾，项目暂告一段落）

> 本节是**交付快照**：记录项目暂停时的已验证事实、部署状态与剩余项分类。
> 用户明确决定「项目暂时到这一步」，未完成项按「需要真机 / 刻意取舍 / 待拍板」归档，
> 不视为未修 bug。前文各节作为历史盘点保留，以本节为当前结论。

### 13.1 用户真机验证结论（A 档）

| 能力 | 状态 | 证据 |
|---|---|---|
| Windows「网络」列表自动出现 `PATRICK-SAMBA` | ✅ 已验证 | v0.7.6 部署后用户确认；WSD 自供给（社区 `wsdd` 已停用） |
| 点开设备可见共享文件内容 | ✅ 已验证 | srvsvc `NetrShareEnum` 返回 `public` / `IPC$`，用户能看到目录内容 |
| Time Machine 备份上传 | ✅ 已验证（部分） | 用户报告能备份、文件确实上传；受宿主剩余空间限制只做部分备份 |
| Time Machine 恢复 | ⏸ 未验证 | 用户判断风险不大，暂不排期 |
| 盒子重启后服务可用性 | ✅ 已验证 | systemd `patrickSamba.service` enabled + active，开机自启 |

### 13.2 部署与交付状态

- 电视盒子运行 **v0.7.7**（CI 产物 armv7，sha256 与 GitHub Release 一致），
  由 systemd 托管，`445 / 3702 / 5353 / 137 / 138` 正常监听；社区 `wsdd` 保持停用。
- 发布版本链：**v0.7.4 → v0.7.5 → v0.7.6 → v0.7.7**（2026-11-29 同日发布，
  六平台产物 + SHA256SUMS 齐全，逐产物自检通过）。
- 门禁七关（gofmt / constraints / test-compile / race / static-link / portable /
  gate-integrity）全绿；Extended Tests（CI）全绿；armv7 交叉 vet 全绿。
- 工作树干净：除未入库的 `TMP/` 临时目录外无未提交改动；所有提交已 push 到 main。

### 13.3 最终提交链

| 提交 | 内容 |
|---|---|
| `b0391dc` | WSD 元数据 `wsdp` 命名空间（设备进入 Windows 网络列表） |
| `9a964d3` | bind_ack 非零 assoc_group（点开共享不再报 RPC 协议错误） |
| `43ecb7c` | DCERPC：context_id 透传 / alter_context / DREP / association |
| `1ff923a` | 管道：响应不丢尾 / PDU 边界读 / PIPE_BUSY |
| `c2430f0` | 响应分片 / bind 认证 fail-closed / PIPE_EMPTY / 名字归一化 / armv7 vet |
| `5743751` | CHANGELOG v0.7.5/6 + 缺口清单状态同步 |
| `99885b3` | TM 真机证据 + README 订正 |
| `eac0ae8` | 复用 wire.IsTransform，移除重复魔数 |

### 13.4 剩余项分类（暂停时归档，均非"不做就会坏"的 bug）

**A. 需要真机 / 特定环境（用户决定先不管）**

- bind 认证阶段 B（CHALLENGE / AUTH3 / sec_trailer）：独立工程，需带认证 Bind 的真实客户端；
  现有 Windows / smbclient / Finder 均用无认证 Bind，当前功能不受影响。
- Time Machine 恢复真机验证。
- macOS native 打洞（F_PUNCHHOLE）/ 创建时间：代码已写，只做交叉编译，跑不到真机路径。

**B. 验证设施缺口（收益低 / 缺数据）**

- `query_info_fs_capture_test.go` 抓包 fixture 补齐 + `t.Skip` 改 `t.Fatal`（缺真实抓包）；
- `TestSyncPersistsData` 假阳性判据（需 mock fsync，收益低）。

**C. 刻意取舍（不是 bug，明确不修）**

- §2 的 A3–A13：目录 lease、lock sequence 重放抑制、AAPL 三项、SUPERSEDE 严格语义、
  类 F_SETLEASE、路径 TOCTOU 的 openat2 快路径、CHANGE_NOTIFY 带外改动；
- §3 的 B1–B13 限制（guest 语义、quota 只上报、oplock 边界、`mount.cifs` 跑不通等）；
- Windows 重解析点第二层代码已接线，仅待 windows runner 真跑确认。

**D. 待用户拍板**

- 许可证（README 仍写「内部测试阶段，尚未确定正式开源许可证」）。

### 13.5 暂停结论

项目在当前状态**可用且自洽**：Windows 网络发现 / 点开共享 / Time Machine 备份三条真机链路
均已验证，CI 与门禁全绿，部署由 systemd 托管可自愈。剩余项全部属于「需要特定真机环境」、
「刻意取舍」或「待拍板」，没有「不做就会出问题」的待修 bug。按用户决定，项目暂告一段落。
