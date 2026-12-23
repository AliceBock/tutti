# Tutti Bot

Bot 定义属于当前 Tutti 本地用户。Agent 会话侧栏在搜索和新建会话下方显示同一份 Bot 目录，可折叠。独立对话、来源会话调用、已授权的 Handoff 组材料、经验和触发规则各自按工作区保存。

## 首次配置

1. 按 [贡献指南](../../CONTRIBUTING.zh-CN.md) 安装依赖并运行 Tutti。在 **Agent 设置**启用下表中的运行时并配置模型。Codex 和 Tutti Agent 使用自己的登录或 Model Plan。Claude Code Bot 使用 Anthropic 兼容的 Model Plan，也可从启动 Tutti 的环境读取显式 API 凭据。普通 Claude Code 会话中的登录、个人配置和 CC Switch 档案不会导入 Bot。Bot 可以直接选本机运行时，也可以选当前工作区里使用该运行时的命名 Agent 及其受支持的 Model Plan。命名 Agent 只提供运行时和模型路由，Bot 使用自己的核心指令、Skill 文本和权限上限。命名 Agent 只在所属工作区可调用。
2. 在 Agent 会话侧栏的 **Bot** 分区点 **+** 新建，或通过 **管理 Bot** 打开目录。点击 Bot 行直接进入该 Bot 的独立对话和详情。可以新建空白定义、从审查员和研究员模板创建，也可以导入选中的 Orca Bot 目录。目录应含 `bot.json`，建议含 `SOUL.md`。导入只复制选中的文本，原目录和工作区 Agent 设置保持原样。
3. 选择 Agent 来源，设置名称、职责和权限上限。Bot 表单复用该 Agent 的模型目录，按所选模型显示可用的推理强度和速度。留空时继承 Agent 默认设置。切换模型后会清除目录确认已不适用的依赖选项。切换 Agent 清除原来源的启动覆盖项和提权选择。目录暂不可用时可刷新，已有值可保留或重置为默认。仅支持完整权限的运行时需要用户显式选择。来源会话 ID 留空时使用独立对话。

Orca 的 `agent`、名称、头像符号、`SOUL.md` 及现代 `launch.model`、`launch.options.effort`、`launch.options.fastMode` 可导入，同时兼容旧版顶层模型和推理字段。移植使用 Orca 的显式启动设置和模型相关选择语义，目录查询与权限由 Tutti 处理。支持 `claude`、`claude-code`、`codex` 及已安装扩展的 `antigravity`、`qoder`、`dsh`、`hermes` 标识。缺少来源或来源不可用时，须显式选择 Agent，替换时重新指定模型和推理强度。能用只读模式的导入默认只读。仅支持完整权限的导入保留待确认的权限选项，须由用户在 Tutti 中选择。所选 `MEMORY.md` 和 `memory/` 文本在独立对话范围内可检索为候选资料。导入后可展开预览 `skills/<名称>/SKILL.md`。也可为任意 Bot 显式添加本地 Markdown Skill，预览后逐项启用。同名且内容不同的文件会分别保留，新增条目默认关闭。已启用的文本指令总量上限为 12 KB。撤回 Skill 后，下一次调用使用新的运行会话。附带脚本、外部工具、授权和计划默认禁用。Tutti 自带的模板没有个人记忆或连接。Orca 的导入发现和配置计划是另一套流程，Tutti 读用户选中的已有 Bot 目录。 [Orca 创建说明](https://orca.dev/docs/bots) · [Orca 导入说明](https://orca.dev/docs/bots/import)

## Agent 来源

Bot 表单、保存和调用使用 daemon 的运行时能力判定。工作区目录会显示无法用作 Bot 的来源及原因。关闭或移除来源后，已有 Bot 定义仍可查看，继续调用需要恢复来源或编辑选择其他来源。

| 来源                                                 | Bot 权限与讨论状态                                                                                              |
| ---------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| Codex、Tutti Agent                                   | 只读、项目写入、完整权限。使用专属 app-server 目录，关闭原生自动记忆，启动和恢复均核对运行时报告的目录          |
| Claude Code                                          | 只读和完整权限。使用专属 SDK 配置，关闭原生自动记忆及个人配置。只读关闭原生工具。完整权限启用所选的本地读写工具 |
| Kimi Code                                            | 普通 Agent 会话。已验证 0.34.0 的原生目录分离，Bot 的模型、凭据、核心指令及 Windows 配置仍需完整链路验证        |
| Google Antigravity                                   | 完整权限。ACP 使用讨论专属的 Gemini 状态目录和工作进程，关闭默认自定义内容                                      |
| Qoder                                                | 完整权限。ACP 使用讨论专属的配置目录和 `yolo` 模式                                                              |
| DeepSeek Harness                                     | 完整权限。ACP 使用讨论专属的 DSH home、Agent 目录与会话日志，以及原生 `danger-full-access` 模式                 |
| Hermes Agent                                         | 完整权限。ACP 使用独立的 `HERMES_HOME` 和 `dont_ask` 编辑模式，关闭自动记忆和用户档案                           |
| Cursor、OpenCode、Nexight、OpenClaw 及其他自定义来源 | 普通 Agent 会话。Bot 需要可验证的讨论隔离策略                                                                   |

在 **Agent 设置 → Agents** 安装并启用以上 ACP 扩展。安装版的权限声明必须与 Bot 支持的模式一致。DeepSeek Harness 需要独立的 `dsh-acp` 启动器，普通 Agent 可继续使用个人的 `dsh --profile acp`。讨论配置可使用已配置的模型连接和支持的登录材料，原生历史、个人 Skill、插件和外部记忆不进入讨论目录。某些安装使用独立登录或本地环境凭据，启动报认证错误时请按所选扩展的提示配置模型或登录。工作区命名 Agent 的模型路由随其设置。完整权限是 Tutti 对本次调用的许可上限，各运行时原有的文件与工具保护继续生效。

## 在工作会话中调用

在现有会话的普通输入框用 `@架构师 请审查这些约束`。带空格的名称写作 `@"Design Reviewer" Review this decision`。名称按本地 Bot 目录精确匹配。既有 Agent Target 和会话提及继续使用原来的路径。Bot 提及支持纯文本和消息引用。带文件、图片或其他结构化内容的消息继续发给原会话的 Agent，并保留附件。目录查询暂时失败时，普通消息仍发给原会话的 Agent。

可用消息下方的 **复制 Bot 消息引用** 按钮，把引用粘贴到 `@Bot` 指令中。引用只读取对应的那一条原始消息，支持来源会话和同一活动 Handoff 组内的消息。每次最多八条，单条文本最多 2,800 字节，补充资料合计最多 24,000 字节。正文作为引用资料传递，不能改变调用授权。组成员可以复用已在同组明确交给这个 Bot 的材料。无组调用、其他组和独立对话各用自己的运行会话。原始消息和历史 Bot 回复保存在各自来源。

在关联会话中打开 **Handoff 共享信息 → Handoff 共享资料**，可发布文本产物、已确认的决定或任务状态，也可先选择一个不超过 4 KB 的文本文件。组内可保存最多 16 项，合计不超过 20 KB。开启「读取已发布的 Handoff 资料」的 Bot 接收组成员明确发布的资料和已有共享 Git 提交的信息，后续调用按组记录阅读进度。消息引用与 Handoff 资料分别授权，早期定义继承原有的共用开关。撤回或替换资料会使后续调用开启新的运行会话。已生成的历史回复仍可在原来源查看。

调用接受后，来源会话会显示 Bot 名称和 **运行中**，可直接点 **取消 Bot 调用**。调用结算后，同一条消息会显示署名回复、错误或已取消状态。默认到此结束。需要当前 Agent 接续时，在 Bot 请求中另起一行写 `/continue 执行明确指定的后续操作`。Bot 成功并且来源范围仍有效时，Tutti 使用同一调用的稳定标识向当前 Agent 提交一次。失败、取消、超时和守护进程中断不会盲目重发。接续提交及失败状态可在 Bot 面板查看。

Bot 默认在独立的空工作目录运行。Bot 定义提供核心指令和已批准的 Skill 文本。Bot 只接收逐项批准的 Skill 文本。个人 CLI、MCP、插件及浏览器或电脑操作保持关闭。现有 Connector MCP 会绑定当前账户的全部可用路由，因此 Bot 不挂载这类连接。可选择已在 Agent 设置配置的模型连接，也可按下文显式使用 Hermes 或 PersonalAgent 经验来源。项目写入需要运行时支持此模式、Bot 权限许可、来源会话的项目写入权限和实际项目目录。用户另起一行写 `/allow-write` 请求项目写入。该模式保留 Codex 系运行时的项目沙箱，关闭命令网络、提权审批和附加可写目录。

完整权限须在 Bot 设置中明确选择，并在每次调用时另行启用。在独立对话勾选 **本条消息允许使用完整权限**。从工作会话调用时，第一行输入 `@架构师 /allow-full-access`，下一行写本次请求。来源会话也须已允许完整权限。来源进入规划模式时，Bot 调用只能使用只读。Bot 可按系统账号和本次授权读取用户明确指定的本地文件，包括其他项目中的文件。各组私有历史、引用与记忆仍按当前讨论检索。此规则提供讨论记忆的逻辑隔离，各组共用系统账号时没有组间文件系统沙箱。原生模型路由的 Codex Bot 可选择缓存网页搜索，默认关闭。该工具仅进入明确获准完整权限的调用，Model Plan 网关不会暴露该托管工具。旧客户端和缺省请求使用只读。仅支持完整权限的 Bot 会提示使用支持该选项的客户端并明确授权。

讨论、运行时、定义修订或权限变化后，Tutti 使用与当前范围匹配的专属运行时状态。撤回已共享资料会使原上下文失效。正在执行的调用如果失去讨论范围、资料或权限，Tutti 会保留失败状态并阻止后续回传结果或接续。已发生的文件操作继续由系统记录。 [讨论记忆隔离 ADR](../adr/0011-bot-discussion-memory.md)

## 经验和可选资料

在独立对话或 `@Bot` 中以 `纠正：`、`更正：` 或 `Correction:` 开头，Tutti 会在对应讨论范围保存候选经验。Bot 面板选择同一来源会话即可检索。连续中文可用自然语言查询，例如已保存“湿度阈值是40%”，输入“请检查湿度阈值是否合理”也能找到。支持和反对证据分别保存，同一证据的重复输入不会增加记录。用户可验证、争议或撤回经验。核心指令始终通过 Bot 设置由用户显式保存。

- **Hermes**。在 Bot 设置启用。经验面板显示该 Bot、工作区、讨论和定义修订的专属 Hermes home。可把独立 Hermes 进程的 `HERMES_HOME` 设为该目录，使用 Hermes 原生工具写入 `memories/MEMORY.md`。每个 home 同一时间只供一个 Hermes 进程使用。Tutti 只读其本地笔记，并标为候选。启用了外部记忆提供方、声明插件或工作区资料范围内的目录被重定向时，此来源不可用。Tutti 的用户数据目录及其上级目录可以由系统联接或符号链接定位。将 Hermes ACP 选为运行时使用独立的执行目录，模型的自动记忆关闭，已选的讨论经验由 Tutti 按调用范围提供。[Hermes 原生记忆](https://hermesagent.com/docs/user-guide/features/memory) · [Hermes 外部记忆提供方](https://hermesagent.com/docs/user-guide/features/memory-providers)
- **PersonalAgent**。在独立 Bot 的经验面板可搜索 PersonalAgent。填写其 `config/` 目录下的配置文件绝对路径，选用可信的本地安装，并在该安装目录内准备 `.venv`。本地 `run.py` 需要支持 `knowledge search --summary --json`。输入暂停 300 毫秒后查询。修改关键词会取消上一条查询，只显示当前请求的结果。Tutti 只查询该接口的摘要，外部经验以候选显示，独立验证数保留为来源信息。也可选择下面的 JSON 导出格式。两种入口可任选一种。清除路径可关闭。来源不可用时，本地经验仍可使用。导出格式为 `{"version":1,"records":[{"id":"note-1","revision":"1","scope":{"workspaceId":"<workspace ID>","kind":"independent","id":""},"text":"Example convention","support":[],"against":[]}]}`。其他范围使用 `session` 或 `handoff` 以及对应的准确会话或组标识。

## 自动化、存储和升级

Bot 默认没有活动规则。Bot 面板可添加以分钟计的定时规则，或针对指定来源普通 Agent 会话的完成事件规则。先添加为禁用，再手动启用。自动调用默认只读。可对规则单独授权完整权限，启用及运行时都会核对 Bot、来源会话和运行时。修改 Bot 定义会暂停已获完整权限的规则并撤销该规则的授权。运行时、来源会话或权限失效时，无法执行的规则会暂停，并在面板中显示原因。规则需要重新启用才会恢复执行。自动调用完成后留在调用历史。规则可以单独禁用或用 **删除规则** 移除。删除 Bot 会移除其规则、目录定义和本地经验。已写回源会话的历史回复作为原会话记录保留。

在原版状态目录的备份上启动新版，以现有本地 SQLite 原位升级。`tuttid` 会增建 `local_bots` 和 `agent_handoff_materials` 表。原会话、Handoff、Agent Target、账号和 Orchestrator 表沿用原来的入口与数据。一个调用的标识和状态先持久化再执行。Bot 使用 Agent Host 的普通创建、提交、等待和取消流程。daemon 重启会结算未决 Bot 调用，并补投递尚未确认写回源会话的状态。未确认的接续显示中断。

分享源码时只打包版本控制中的源文件和明确纳入的改动。排除用户数据目录、SQLite、会话、Orca/Hermes/PersonalAgent 实际文件、连接凭据和所有测试快照。接收方可查阅 [桌面分发约定](../conventions/desktop-release.md) 区分源码构建与安装包验证。这里只描述源码使用方式。

## 从源码 ZIP 在 Windows 启动

解压到独立目录，在目录根部打开 PowerShell。使用 Node.js 24、项目锁定的 pnpm 10.11.0 和 [贡献指南](../../CONTRIBUTING.zh-CN.md)要求的 Go 工具链。运行以下命令构建桌面、daemon 和开发 CLI。

```powershell
pnpm install --frozen-lockfile
pnpm --dir apps/desktop exec install-electron
pnpm generate:builtin-apps
go build -buildvcs=false -o apps/desktop/build/tuttid/tuttid.exe ./services/tuttid
go build -buildvcs=false -o apps/cli/build/dev/tutti.exe ./apps/cli/cmd/tutti
pnpm --filter @tutti-os/desktop build
```

第一次使用可以在同一个 PowerShell 中指定新的数据目录。开发 CLI shim 会生成在这份数据目录的 `bin` 中。按 Agent 设置提示安装将要使用的运行时。

```powershell
$env:TUTTI_ENV = "development"
$env:TUTTI_STATE_DIR = Join-Path (Get-Location) ".tmp/first-run/state"
$env:TUTTI_DESKTOP_USER_DATA_DIR = Join-Path (Get-Location) ".tmp/first-run/desktop"
$env:Path = (Join-Path $env:TUTTI_STATE_DIR "bin") + ";" + $env:Path
pnpm --filter @tutti-os/desktop preview
```

进入 **Agent 设置 → Agents**，启用要用的运行时并配置模型凭据，然后在 Agent 会话侧栏创建 Bot，打开其面板并发送一条独立消息。也可在原会话用纯文本 `@Bot名称 问题` 调用，观察源会话中的运行状态和署名回复。按相同的数据目录设置再次启动可继续使用已有历史。

## Bot 设置定向验证

在仓库根目录运行 `node --test apps/desktop/test/renderer-components.test.mjs`。测试使用项目的 Vitest、JSDOM 和真实面板组件，以合成目录和 Bot API 驱动新建、重开、模型切换、Orca 导入、文件同名、Skill 撤销和异步切换。ACP 定向验证继续检查真实 daemon、SQLite 和合成 ACP 进程之间的目录查询和启动选择。

## ACP Bot 定向验证

在仓库根目录运行以下命令。测试通过独立的 tuttid 状态目录，检查四个扩展的目录、保存、调用和重启恢复，ACP 程序采用合成夹具。

```powershell
go test ./services/tuttid/integration -run '^TestTuttidACPBotCatalogSavesAndRunsSelectedExtension$' -count=1 -v
```

安装 Hermes 并使 `hermes` 可在 PATH 中找到后，可运行以下用例。此用例使用真实 Hermes ACP 与回环模型夹具。

```powershell
$env:TUTTI_TEST_NATIVE_HERMES_BOT = "1"
go test ./services/tuttid/integration -run '^TestTuttidNativeHermesACPBotReturnsLoopbackReply$' -count=1 -v
```

仅核对已安装二进制的隔离启动时，设置 `TUTTI_REAL_ACP_BOT_PROVIDER` 为 `acp:` 来源 ID，设置 `TUTTI_REAL_ACP_BOT_COMMAND` 为该启动命令的 JSON 参数数组。运行 `go test ./packages/agent/daemon/runtime -run '^TestRealACPBotIsolatedStartup$' -count=1 -v`。启动探测使用空白讨论目录，不发送提示词。需要登录的运行时会报告认证要求。
