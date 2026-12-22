# Tutti Bot

Bot 定义属于当前 Tutti 本地用户。Agent 会话侧栏在搜索和新建会话下方显示同一份 Bot 目录，可折叠。独立对话、来源会话调用、已授权的 Handoff 组材料、经验和触发规则各自按工作区保存。

## 首次配置

1. 按 [贡献指南](../../CONTRIBUTING.zh-CN.md) 安装依赖并运行 Tutti。在 **Agent 设置**启用 Codex 或 Claude Code。Codex 使用自己的登录或 Model Plan。Claude Code Bot 使用 Anthropic 兼容的 Model Plan，也可从启动 Tutti 的环境读取显式 API 凭据。普通 Claude Code 会话中的登录、个人配置和 CC Switch 档案不会导入 Bot。Bot 可以直接选本机运行时，也可以选当前工作区里使用该运行时的命名 Agent 及其 Model Plan。命名 Agent 只提供运行时和模型路由，Bot 使用自己的核心指令、Skill 文本和权限上限。命名 Agent 只在所属工作区可调用。
2. 在 Agent 会话侧栏的 **Bot** 分区点 **+** 新建，或通过 **管理 Bot** 打开目录。点击 Bot 行直接进入该 Bot 的独立对话和详情。可以新建空白定义、从审查员和研究员模板创建，也可以导入选中的 Orca Bot 目录。目录应含 `bot.json`，建议含 `SOUL.md`。导入只复制选中的文本，原目录和工作区 Agent 设置保持原样。
3. 明确选择 Agent 来源，保存名称、职责、权限上限、可选模型和推理强度。模型留空时采用所选 Agent 的模型设置。更换来源时，表单清空上一来源的模型和推理强度。Bot 面板留空来源会话 ID，即可发送独立消息和查看历史。

Orca 的 `agent`、名称、头像符号、可选模型、推理强度和 `SOUL.md` 可导入。支持 Orca 的 `claude`、`claude-code` 和 `codex` 标识。缺少来源或来源不可用时，须显式选择 Agent，替换时重新指定模型和推理强度。导入默认只读。所选 `MEMORY.md` 和 `memory/` 文本在独立对话范围内可检索为候选资料。导入后可展开预览 `skills/<名称>/SKILL.md`，逐项勾选后保存。已启用的文本指令总量上限为 12 KB。撤回 Skill 后，下一次调用使用新的运行会话。附带脚本、外部工具、授权和计划默认禁用。Tutti 自带的模板没有个人记忆或连接。Orca 的导入发现和配置计划是另一套流程，Tutti 读用户选中的已有 Bot 目录。 [Orca 创建说明](https://orca.dev/docs/bots) · [Orca 导入说明](https://orca.dev/docs/bots/import)

## Agent 来源

Bot 表单、保存和调用使用 daemon 的运行时能力判定。工作区目录会显示无法用作 Bot 的来源及原因。关闭或移除来源后，已有 Bot 定义仍可查看，继续调用需要恢复来源或编辑选择其他来源。

| 来源                                                   | Bot 可用能力                                                                                                              |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------- |
| Codex                                                  | 独立对话、来源会话 `@`、受沙箱约束的明确授权写入                                                                          |
| Claude Code                                            | 独立对话、来源会话 `@`。接收 Tutti 提供的指令、授权引用和范围内记忆。模型计划使用 Anthropic 协议。Claude 原生工具全部关闭 |
| Tutti Agent                                            | 普通 Agent 会话。虽然使用共享 app-server，运行准备仍可读取普通 Tutti Agent 的配置及 Skill，缺少 Bot 专用隔离              |
| DeepSeek Harness、Google Antigravity、Qoder、Kimi Code | 普通 Agent 会话。ACP 连接和会话目录本身不提供可强制验证的 Bot 无工具启动契约                                              |
| Hermes Agent                                           | 通过 Hermes ACP 供普通会话使用。Bot 可选用范围隔离的 Hermes 记忆适配器，执行来源须另选 Codex 或 Claude Code               |
| Cursor、OpenCode、Nexight、OpenClaw 及其他自定义来源   | 可按其各自配置用于普通会话。目前没有经过验证的 Bot 工具和用户状态隔离契约                                                 |

## 在工作会话中调用

在现有会话的普通输入框用 `@架构师 请审查这些约束`。带空格的名称写作 `@"Design Reviewer" Review this decision`。名称按本地 Bot 目录精确匹配。既有 Agent Target 和会话提及继续使用原来的路径。Bot 提及支持纯文本和消息引用。带文件、图片或其他结构化内容的消息继续发给原会话的 Agent，并保留附件。目录查询暂时失败时，普通消息仍发给原会话的 Agent。

可用消息下方的 **复制 Bot 消息引用** 按钮，把引用粘贴到 `@Bot` 指令中。引用只读取对应的那一条原始消息，支持来源会话和同一活动 Handoff 组内的消息。每次最多八条，单条文本最多 2,800 字节，补充资料合计最多 24,000 字节。正文作为引用资料传递，不能改变调用授权。组成员可以复用已在同组明确交给这个 Bot 的材料。无组调用、其他组和独立对话各用自己的运行会话。原始消息和历史 Bot 回复保存在各自来源。

在关联会话中打开 **Handoff 共享信息 → Handoff 共享资料**，可发布文本产物、已确认的决定或任务状态，也可先选择一个不超过 4 KB 的文本文件。组内可保存最多 16 项，合计不超过 20 KB。允许引用的 Bot 只接收组成员明确发布的资料和已有共享 Git 提交的信息，后续调用按组记录阅读进度。撤回或替换资料会使后续调用开启新的运行会话。已生成的历史回复仍可在原来源查看。

调用接受后，来源会话会显示 Bot 名称和 **运行中**，可直接点 **取消 Bot 调用**。调用结算后，同一条消息会显示署名回复、错误或已取消状态。默认到此结束。需要当前 Agent 接续时，在 Bot 请求中另起一行写 `/continue 执行明确指定的后续操作`。Bot 成功并且来源范围仍有效时，Tutti 使用同一调用的稳定标识向当前 Agent 提交一次。失败、取消、超时和守护进程中断不会盲目重发。接续提交及失败状态可在 Bot 面板查看。

Bot 默认运行于独立空工作目录。Bot 本身不继承 Tutti CLI 命令、连接器 MCP、用户 MCP、插件或个人 Skill。Claude Code Bot 在专用配置目录中，以 SDK 最小启动模式运行。它关闭本机工具、MCP、用户和项目设置、原生自动记忆及斜杠命令，并使用明确绑定的模型凭据。会话状态只用于本 Bot 对应讨论范围的接续。执行项目写入要求 Bot 使用 Codex，并同时满足 Bot 设置、来源会话的 Codex 权限和实际项目目录。用户也需另起一行写 `/allow-write`。权限上限变更后，后续调用使用新的运行会话。项目写入受 Codex 运行时沙箱约束，关闭命令网络、提权审批和附加可写目录。Bot 需要交互确认时会取消该轮并报告失败。 [Claude Agent SDK 隔离选项](https://code.claude.com/docs/en/agent-sdk/claude-code-features)

## 经验和可选资料

在独立对话或 `@Bot` 中以 `纠正：`、`更正：` 或 `Correction:` 开头，Tutti 会在对应讨论范围保存候选经验。Bot 面板选择同一来源会话即可检索。连续中文可用自然语言查询，例如已保存“湿度阈值是40%”，输入“请检查湿度阈值是否合理”也能找到。支持和反对证据分别保存，同一证据的重复输入不会增加记录。用户可验证、争议或撤回经验。核心指令始终通过 Bot 设置由用户显式保存。

- **Hermes**。在 Bot 设置启用。经验面板显示该 Bot、工作区、讨论和定义修订的专属 Hermes home。可把独立 Hermes 进程的 `HERMES_HOME` 设为该目录，使用 Hermes 原生工具写入 `memories/MEMORY.md`。每个 home 同一时间只供一个 Hermes 进程使用。Tutti 只读其本地笔记，并标为候选。启用了外部记忆提供方、声明插件或工作区资料范围内的目录被重定向时，此来源不可用。Tutti 的用户数据目录及其上级目录可以由系统联接或符号链接定位。当前适配器只读取各自 home 的原生本地记忆。可使用独立 Hermes 进程验证记忆；Bot 不会自动启动它。Hermes ACP 对话需要可验证的仅记忆工具和进程隔离，当前安装版本的 ACP 会启用终端和文件工具，因此 Tutti 会拒绝以该 ACP 运行 Bot。[Hermes 原生记忆](https://hermesagent.com/docs/user-guide/features/memory) · [Hermes 外部记忆提供方](https://hermesagent.com/docs/user-guide/features/memory-providers)
- **PersonalAgent**。在独立 Bot 的经验面板可搜索 PersonalAgent。填写其 `config/` 目录下的配置文件绝对路径，选用可信的本地安装，并在该安装目录内准备 `.venv`。本地 `run.py` 需要支持 `knowledge search --summary --json`。输入暂停 300 毫秒后查询。修改关键词会取消上一条查询，只显示当前请求的结果。Tutti 只查询该接口的摘要，外部经验以候选显示，独立验证数保留为来源信息。也可选择下面的 JSON 导出格式。两种入口可任选一种。清除路径可关闭。来源不可用时，本地经验仍可使用。导出格式为 `{"version":1,"records":[{"id":"note-1","revision":"1","scope":{"workspaceId":"<workspace ID>","kind":"independent","id":""},"text":"Example convention","support":[],"against":[]}]}`。其他范围使用 `session` 或 `handoff` 以及对应的准确会话或组标识。

## 自动化、存储和升级

Bot 默认没有活动规则。Bot 面板可添加以分钟计的定时规则，或针对指定来源普通 Agent 会话的完成事件规则。先添加为禁用，再手动启用。Bot 自动调用保持只读，不接续当前 Agent。规则可以单独禁用或用 **删除规则** 移除。禁用和删除都会阻止新触发，已发生的调用留在历史中。删除 Bot 会移除其规则、目录定义和本地经验。已写回源会话的历史回复作为原会话记录保留。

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
