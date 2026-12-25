# 让同伴用自己的 Agent 和模型

讨论草案，依据本地主干 `f7a6d0a`。以下为建议，尚未实施。

## 用户目标

同伴安装 Tutti 后能接入多种 Agent，沿用自己可用的模型。无需复制开发者的配置目录、凭据或启动脚本。

用户补充的约束是部分 Agent 不支持 ACP。接入设计不能以支持 ACP 为前提。

用户进一步明确，本次只扩充 Tutti 的内置 Agent，先看 Antigravity、DSH、ZCode、Qoder、WorkBuddy。内置指 Tutti 已认识这些软件并能使用同伴本机的入口。通用插件系统、Agent 软件分发、市场、重构编排和统一模型管理不在本次范围。下文早期的安装和分发设想仅保留作背景。

## 本轮五个内置 Agent 的接入判断

| 软件 | 证据与建议 |
| --- | --- |
| Qoder | daemon 已内置，发现规则支持 qodercli 或 qoder 加 --acp。作为基准复测默认模型、改选和恢复，不重复注册。 |
| Antigravity | 已有 agy acp 声明，沿用 Qoder 的内置包入口。 |
| DSH | 已有两种启动声明。本机优先命中个人 Ollama 包装脚本。用普通安装验证原生配置和模型来源，不能把这个脚本作为同伴的前置条件。 |
| WorkBuddy | [腾讯文档](https://cloud.tencent.com.cn/document/product/1831/137019)描述 WorkBuddy Code CLI 的 ACP 入口。当前个人脚本调用的 CLI 帮助也有 --acp 和 --model。直接用 Node 启动桌面安装目录的解包脚本缺少模块。需用无个人脚本的安装验证受支持的启动入口、登录态和模型目录，不能把独立 CodeBuddy 的身份当成 WorkBuddy。 |
| ZCode | 本机有社区版和桌面随附的 CLI。桌面版本帮助支持 --prompt、--resume 和 app-server。[官方文档](https://github.com/zai-org/ZCode/blob/main/apps/zcode-cli/docs/usage/13-automation.md)说明结构化输出和显式续聊。优先验证桌面对应配置下的非交互调用、权限和模型。不可假设其 app-server 兼容 Codex。 |

上述为源码、命令发现和帮助信息核对。未发送真实消息，未验证桌面登录态复用或目标模型路由。首个验收条件是干净用户环境无个人启动脚本时仍能连接，模型来自该用户实际使用的入口。

## GitHub 调研后的范围建议

| 参考项目 | 可借鉴的实现 |
| --- | --- |
| [Vibe Kanban 的 Cursor 执行器](https://github.com/BloopAI/vibe-kanban/blob/main/crates/executors/src/executors/cursor.rs)和 [ACP 执行器](https://github.com/BloopAI/vibe-kanban/blob/main/crates/executors/src/executors/acp_server.rs) | 同一产品允许两条路径并存。Cursor 的结构化输出、模型及续聊参数由其执行器处理。Tutti 已有 Cursor 接入，无需重复添加。 |
| [Maestro 的 Agent 定义](https://github.com/RunMaestro/Maestro/blob/main/docs/agent-guides/AGENT-INFRA.md)和[模型发现](https://github.com/RunMaestro/Maestro/blob/main/src/main/agents/detector.ts) | 按具体软件发现模型。OpenCode 会合并命令输出与配置，配置里出现的候选仍需在实际启动入口验证。 |
| [Paperclip 的通用进程适配](https://github.com/paperclipai/paperclip/blob/master/docs/adapters/process.md)和[专用适配器](https://github.com/paperclipai/paperclip/blob/master/docs/adapters/overview.md) | 启动一次命令与跨轮恢复是两种承诺。只把验证过恢复能力的入口当作可续聊的交接目标。 |
| [Agent Deck 的工具支持表](https://github.com/asheshgoplani/agent-deck/blob/main/docs/guide/tools.md) | 自定义终端可扩大启动范围，深度功能因软件而异。无需为此改造 Tutti 的对话界面。 |

**Tutti 的两个接入入口。** [内置注册](../../packages/agent/daemon/providerregistry/registry.go)和[适配器构造](../../packages/agent/daemon/runtime/provider_descriptors.go)已区分多种运行时。动态包在[校验](../../services/tuttid/service/agentextension/package_archive.go)、[探测](../../services/tuttid/service/agentextension/runtime_probe.go)和[构造](../../services/tuttid/service/agentextension/runtime_resolver.go)时依赖标准 ACP。仅放开清单枚举无法接入其他协议。

**建议顺序。** 先核对目标的现有原生接口、兼容桥及发行版可用性。能复用已支持协议的，优先沿用声明与分发路径。确有缺口时，选一款有结构化输出和稳定续聊 ID 的 CLI，通过内置注册、运行时校验与构造实现一个适配器，按需补充状态探测、身份展示和模型发现。只有第二款软件证明存在相同需求时再提取公共逻辑。暂不引入通用终端托管、任意命令编辑器或新版扩展协议。

**首个非 ACP 样例验收。** 干净环境中用同伴的本机配置启动，首次不覆盖原模型。确认目标收到转接引用且能读取指定内容，第二轮和重启后均能沿用同一外部会话，取消后可再次发送。能选模型时，核对实际请求，显式选择不可用时不静默改走其他模型。未提供 Tutti 检索工具的目标需明确提示，允许用户主动选择摘录。

## 先区分软件接入与模型来源

- 现有 [Adapter](../../packages/agent/daemon/runtime/adapter.go) 已有 Codex app-server、Claude SDK、标准 ACP 三种实现。建议在此边界接入其他软件。用户选择软件，Tutti 选择经验证的接入方式。扩展描述文件不能自动补齐缺失的通信协议。
- 有原生接口时按软件能力接入。只有非交互 CLI 时，先验证结果读取、取消、会话 ID 和续聊。只能单次执行时明确标注，不把独立调用显示成连续会话。只有图形界面且无开放接口时，提供手动交接。没有引用读取工具时允许用户选摘录复制。
- 模型来源独立判断。外部 Agent 使用其实际入口的配置，能枚举和能切换分别判断。只有模型接口时，优先复用已有 [Model Access Plans](../architecture/model-access-plans.md) 和支持该方案的运行时。接通模型接口不等于接入原软件的会话或工具。

## 当前限制

- [扩展配置](../../config/tutti.defaults.json)将 DSH、Antigravity、Qoder 设为仅本地包。[内置清单](../../services/tuttid/service/agentextension/bundled_package.go)只有 Qoder。[本地目录覆盖](../../services/tuttid/types/defaults.go)只在开发模式生效。安装 Agent 的 CLI 与让发行版认识该 Agent 是两个步骤。
- [DSH 发现规则](../../config/agent-extensions/dsh/profiles/discovery.json)会尝试不同启动入口。能启动不代表模型、账号和用户常用入口一致。[Claude 的 CC Switch 读取](../../packages/agent/claude-sdk-sidecar/src/ccSwitchModels.ts)只支持两个固定配置，无法代表同伴的任意自定义供应商。
- [现有扩展机制](../architecture/agent-extensions.md)已提供安装、认证、模型发现。远程固定版本扩展优先使用受管运行时，开发快照优先发现本地程序。不能只改变界面文案就声称复用了用户原有安装。

## 建议的最小范围

1. 让 DSH、Antigravity 的声明包随发行版可用，优先验证现有内置包机制，保留单一配置来源。按平台核对安装能力。复核两份 composer 配置的 `full-access` 默认值，首次使用优先选择运行时支持的需确认模式。
2. 在现有 Agent 管理入口显示实际连接来源、登录状态和当前模型。已可用时直接新建，缺少依赖时提供适用的安装、登录、重试动作。只有入口有歧义时才让用户选择。首轮不要求所有人安装额外的供应商管理器。
3. 默认跟随实际连接的 Agent。只在可枚举时展示其模型，只在能切换时提供更改。用同一启动入口、配置和项目上下文发现、校验、发送。显式选择仅作用于目标会话，供应商和模型一起确认。显式选择失效时提示重选。交接到另一 Agent 时沿用目标选择。
4. 扩展声明支持范围，运行时适配器解析真实能力，daemon 负责安装和校验，桌面展示。保留现有 Host 会话生命周期。暂不建设统一模型代理或同步个人配置。

## 验证与待定项

- 在没有源码和开发环境变量的新用户环境安装发行版。用同伴自己的账号接上两种支持续聊的 Agent，至少一种采用非 ACP 接口，分别完成首条消息，并在重启后继续会话。
- 使用两个同名模型的测试供应商，核对实际接收端。切换或移除一个配置，另一会话和外部全局配置应保持原状。验证本地与受管运行时共存的情况。
- 待确认首批用户是否需要从只有 API 凭据开始。若需要，先选一款可安装、能承接该接口的 Agent 打通首次使用。
