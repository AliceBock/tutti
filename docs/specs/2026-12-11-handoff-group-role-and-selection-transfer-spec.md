# Tutti Handoff 组会话角色、划选转接与共享分支自动同步规格说明

## Problem Statement

在 Tutti Desktop 的手动多 Agent 协作工作流中（例如用户先在 Codex / Antigravity 中结合 `my-writing-plan` 生成方案，再手动转接给 DeepSeek Harness 写代码，最后转回原会话审改动并多轮收敛），存在四个高频摩擦点：

1. **转接内容废话多且需要二次整理**：单条回复转接会把整段包含铺垫、客套和反问的原文塞进目标会话，且 `draftPrompt` 为空；为了压出干净指令，用户往往还要多等一轮模型整理（或手动框选删字）。
2. **无法直接划选回复中的核心片段转接**：面对长回复里最关键的几条修改动作，用户目前只能先整条转接再在引用草稿里反向删文字，而消息划选浮条目前只支持「添加到对话」和「在侧边聊天中提问」。
3. **会话身份与转接指令缺少低摩擦联动**：同一 Handoff 组内不同会话的分工（规划 `Plan`、执行 `Exec`、审核 `Rev`）缺乏直观可见的会话级身份标记，每次转接仍需重复手打或点选约束指令。
4. **组内共享 Git 分支状态需要手动更新**：在切分支或完成提交后，用户必须额外打开组内共享面板手动预览并保存，无法在 Handoff / 转接动作时顺带自动同步最新分支与提交。

## Solution

在不引入额外 LLM 整理调用（0 额外模型费用、0 额外等待轮次）的前提下，对 Tutti Desktop 的 Handoff 组协作链路做四项克制增强：

1. **会话级角色胶囊（`Plan` / `Exec` / `Rev`）**：在左侧会话列表的会话行尾部展示英文角色胶囊。新建会话按工作区「编排角色」配置（`planner` / `executor` / `reviewer`）自动继承初始身份；用户可在鼠标 hover 或点击胶囊时原位单点切换当前会话的角色，且只覆盖该会话本身，不影响全局编排角色配置。
2. **单消息转接按目标角色自动预填精简 `draftPrompt`**：保留底部整会话「Handoff」按键仅转接背景的原语义；当用户触发单条回复转接或划选文本转接时，读取目标会话当前生效角色（`Plan` / `Exec` / `Rev`），自动预填对应的极简、零客套约束文案，同时保持全程不自动 commit 的工作流习惯。
3. **复用划选浮条支持「转接所选」**：在现有消息文本划选浮条（与「添加到对话」「在侧边聊天中提问」并列）增加「转接所选」入口，复用现有目标选择菜单与单消息转接链路，将划选文本直接作为 `draftQuote` 转接给目标会话。
4. **Handoff / 转接时静默自动同步组内共享 Git 状态**：在整会话 Handoff 与单消息/划选转接解析目标会话的共用路径中，静默检查源会话当前 Git `{Repository, Branch, SHA}`；仅在相对组内当前快照发生变化时自动记录新版本，未变化或非 Git 环境静默跳过，绝不阻塞转接。

## User Stories

1. As a Tutti Desktop user working in a Handoff group, I want each session row in the left conversation rail to display its current English role badge (`Plan` / `Exec` / `Rev`) inherited by default from the workspace Orchestrator role bindings, so that I can see the team's division of labor at a glance without manually configuring every new session.
2. As a Tutti Desktop user transitioning a planning session into code review after delegating implementation, I want to hover or click the session's role badge in the left rail and switch it from `Plan` to `Rev` in a single click without switching the active conversation or mutating global Orchestrator role settings, so that subsequent handoffs to that session automatically use review mode.
3. As a Tutti Desktop user handing off a reply or selected excerpt to another session, I want the destination composer's `draftPrompt` to be automatically prefilled with the concise, zero-fluff instruction matching the destination session's effective role (`Plan`, `Exec`, or `Rev`), so that I can review and press Enter immediately without retyping constraints or paying for an extra summarization turn.
4. As a Tutti Desktop user starting a new collaboration with the composer's bottom Handoff button, I want whole-conversation Handoff to keep transferring only conversation background without adding role selectors or altering its existing prompt behavior, so that initial session creation stays simple.
5. As a Tutti Desktop user reading a long reply that contains a concise action list at the end, I want to highlight just that portion of text and click a transfer action directly in the existing floating text-selection toolbar, so that only the selected excerpt is handed off without carrying preceding fluff.
6. As a Tutti Desktop user switching Git branches or committing completed work within a Handoff group, I want triggering Handoff or reply/selection transfer to silently refresh the group's shared Git commit snapshot whenever `{Repository, Branch, SHA}` has changed (and do nothing when unchanged or unavailable), so that destination sessions receive up-to-date shared branch context without manual panel updates.

## Implementation Decisions

### Delivery Constraints

- **零额外模型费用与轮次**：所有角色约束与转接预填均由本地规则和现有 UI 状态驱动，禁止在转接路径中新增额外的 LLM 摘要/提炼请求。
- **保持底部整会话 Handoff 原语义**：整会话交接（无 `draftQuote`）继续只传递来源会话背景（复用现有整会话交接 prompt 构建逻辑），不在整会话 Handoff 菜单中新增角色选择器；单消息转接与划选转接（有 `draftQuote`）才按目标会话角色预填 `draftPrompt`。
- **不干扰 `my-writing-plan` 与不自动提交**：
  - `Plan` 角色预设仅约束零客套、不复述背景、落定后直接收口不反问，不覆盖方案编写规范；
  - `Exec` 角色预设明确禁止 `git commit` / `git push`，要求核对真实代码后修改，并以 4 行结构交差；
  - `Rev` 角色预设明确只看不改、自查 `git diff HEAD` 与新建未跟踪文件、明确保留项不再争论、不报低风险和代码风格，仅报未修全或新增的高/中风险。
- **兼容现有组内共享去重与交付语义**：自动同步只通过现有的预览与记录共享提交接口写入，沿用既有 `expectedRevision` 乐观锁、广播通知与目标会话去重规则；任何非 Git、无提交、409 冲突或网络异常都必须静默降级，不得导致转接失败。
- **保护左侧栏可读性与防误触**：默认收起为紧凑英文角色徽章（`Plan` / `Exec` / `Rev`），不挤占长 Agent 名称；点击或切换角色按钮必须阻止事件冒泡，禁止误触发会话切换或删除动作。

### Module Boundaries & Ownership

1. **会话角色模型与预设文案（新增共享纯逻辑模块）**
   - **Module**: `packages/agent/gui/agent-gui/agentGuiNode/model/agentHandoffSessionRole.ts`
   - **Responsibilities**:
     - 定义会话角色枚举与英文展示标签：`plan` (`Plan`)、`exec` (`Exec`)、`review` (`Rev`)。
     - 提供默认角色解析函数：输入 `agentTargetId` 与工作区编排角色配置（来源为工作区设置服务 `WorkspaceSettingsService` 提供的 `OrchestratorRoleProfile`，与编排角色设置页共用同一数据源，不依赖 Tutti Mode 面板是否打开）。
     - **多角色绑定优先级**：同一 `agentTargetId` 同时绑定多个角色时，按固定优先级 **`planner` (`Plan`) > `executor` (`Exec`) > `reviewer` (`Rev`)** 解析默认角色；未命中上述三类角色时回退 `plan`（`repair_planner`、`architecture_advisor` 不覆盖前述优先级）。
     - 提供有效角色解析函数：`sessionOverride ?? defaultRole`。
     - 提供各角色对应的精简 `draftPrompt` 预设文案映射（保持零客套约束）。
   - **Consuming Callers**: 左侧会话列表项组件（展示与切换）、转接编排入口（单消息与划选转接预填 `draftPrompt`）；两者必须读取同一份角色状态（默认配置 + 会话级覆盖）。
   - **Failure / State Effects**: 纯函数无副作用；输入缺失编排配置或未知 `agentTargetId` 时安全回退为 `plan`。

2. **会话级角色覆盖持久化（复用桌面偏好/本地状态层）**
   - **Owner**: Desktop workspace-agent UI 状态层（随 workspace 维度存储 `Record<agentSessionId, AgentHandoffSessionRole>`，并随会话删除清理或按需读取）。
   - **Behavior**: 仅记录用户手动切换过的会话覆盖值；新建会话无记录，自动走默认角色解析；刷新/重启后保持已手动切换的会话身份。

3. **左侧会话列表行尾角色胶囊（修改现有 Rail 组件）**
   - **Owner**: 现有会话列表项与分组容器（`AgentGUIConversationRailItem` / `AgentGUIConversationRailSection`）。
   - **Interaction**:
     - 展示范围：优先在会话行尾部展示紧凑当前角色胶囊（`Plan` / `Exec` / `Rev`）；当鼠标 hover 该行或点击胶囊时，原位展开 3 个微型切换按钮，单点即更新该会话角色。
     - 事件隔离：在 `onPointerDown` / `onMouseDown` / `onClick` 上阻断冒泡，避免触发选中会话或焦点跳动；在 `isPendingDeleteConversation` 或拖拽/锁定态下自动避让，不与删除确认按钮冲突。

4. **消息划选浮条「转接所选」（复用现有划选浮条与转接菜单）**
   - **Owner**: 现有文本划选浮条组件与时间线视图（`AgentGUITextSelectionActions` / `AgentGUIDetailTimeline`）。
   - **Interaction**:
     - 在「添加到对话」「在侧边聊天中提问」右侧新增「转接所选」入口，内部复用共享的 `AgentHandoffMenu`（展示组内已有会话及新建会话子菜单）。
     - **选区锁定约束**：当「转接所选」下拉菜单打开期间，锁定当前划选文本快照，忽略因菜单获得焦点导致的 `selectionchange` 自动隐藏；选定目标 Agent 后，关闭菜单、清空浏览器选区、关闭浮条，并调用与单条回复相同的 `onHandoff(target, { id, text: snapshot.text, type: "quote" })`。
     - 当目标会话收到划选转接的 `draftQuote` 时，继续沿用现有引用署名与来源会话链接格式。

5. **转接编排与 `draftPrompt` 预填（修改现有转接入口与草稿追加契约）**
   - **Owner**: 回复转接 Hook（`useAgentGUIDetailHandoff`）、Desktop 转接处理函数（`DesktopAgentGUIWorkbenchBody` 的 `handleHandoffConversation`）以及草稿追加控制器（`useAgentGUIComposerAppendRequest`）。
   - **Contract Change（解除引用与正文互斥）**:
     - 现有 `AgentGUIComposerAppendRequest` 及 Desktop 侧 `composerAppend` 组装将 `quote` 与 `prompt` 定义为互斥分支（`quote` 分支中 `prompt?: never`）。必须扩展该联合类型与 `resolveAgentGUIComposerAppendRequest`，允许同一条追加请求同时携带 `quote`、`prompt` 与 `sharedContext`，一次写入目标草稿。
     - 追加正文时复用现有正文去重逻辑（`appendAgentGUIComposerPrompt`）：保留目标草稿中用户已有的未发送正文，同时避免重复转接时多次拼接完全相同的角色预设文案。
   - **Behavior**:
     - 当 `draftQuote` 不存在（底部整会话 Handoff）：`draftPrompt` 维持原样（来源会话背景引用），不注入角色预设。
     - 当 `draftQuote` 存在（单条回复转接或划选转接）：在解析出最终目标 `agentSessionId` 后，读取目标会话的有效角色（考虑既有会话覆盖或新建会话的默认角色），将其精简预设文案作为 `draftPrompt` 与 `draftQuote`、`sharedContext` 一起传入目标草稿。

6. **组内共享 Git 分支状态静默自动同步（新增轻量服务辅助模块）**
   - **Module**: `apps/desktop/src/renderer/src/features/workspace-agent/services/internal/syncDesktopHandoffSharedCommit.ts`
   - **Inputs**: `workspaceId`、`sourceAgentSessionId`、现有 `IWorkspaceAgentActivityService`（`getHandoffShared` / `previewHandoffSharedCommit` / `recordHandoffSharedCommit`）、可选通知通道名。
   - **Outputs**: 返回同步结果摘要（`updated` / `unchanged` / `skipped`），**不抛出未捕获异常**。
   - **Behavior**:
     1. 在有界超时内读取源会话当前组快照与 `previewHandoffSharedCommit`（确保慢请求或异常不会无限阻塞打开目标会话）；
     2. 比较 `{ repository, branch, sha }` 与 `snapshot.commit`：完全一致时直接返回 `unchanged`，不写库、不推进 revision；
     3. 发生变化时调用 `recordHandoffSharedCommit`，保留已有 `note` 与 `expectedRevision = snapshot.commit?.revision ?? 0`，成功后通过既有 `BroadcastChannel("tutti-handoff-shared:" + workspaceId)` 广播刷新；
     4. 遇到 `handoff_commit_unavailable`、409 冲突、超时或其它异常时静默返回 `skipped`，继续原转接流程。
   - **Consuming Caller**: `DesktopAgentGUIWorkbenchBody` 的 `handleHandoffConversation`，在 `resolveHandoffSession` 完成后、`getHandoffShared(..., agentSessionId)` 读取目标共享上下文之前执行。

### Role Prompt Presets (Concise Baseline)

- `plan` (`Plan`): 零客套、不复述背景；方案或待修项落定后直接收口，禁止反问“需要我整理成指令吗”。
- `exec` (`Exec`): 按引用清单修改，动手前先核对真实代码；不 commit、不 push、不写实现科普。改完只回 4 行：`结果 / 改动(每文件1行) / 验证命令与结果 / 遗留`。
- `review` (`Rev`): 只看不改，自行检查 `git diff HEAD` 与新建未跟踪文件；零客套、不报低风险和代码风格，明确保留项不再争论。只报未修全或新增的高/中风险；有待修项末尾直接附文件级执行清单，无问题回“结案”。

## Testing Decisions

测试优先复用现有最高层组件与服务单测接缝（只测外部可观测行为与状态，不耦合内部实现细节）：

- **Prior Art & Existing Seams**:
  - 划选浮条：`packages/agent/gui/agent-gui/agentGuiNode/view/AgentGUITextSelectionActions.spec.tsx`
  - 回复转接与草稿：`packages/agent/gui/agent-gui/agentGuiNode/view/AgentGUIReplyHandoff.spec.tsx`、`packages/agent/gui/agent-gui/agentGuiNode/composer/AgentHandoffMenu.spec.tsx`
  - 会话列表与分组：`packages/agent/gui/agent-gui/agentGuiNode/view/AgentGUIConversationRailSection.spec.tsx`
  - Desktop 转接与共享上下文：`apps/desktop/src/renderer/src/features/workspace-agent/services/internal/resolveDesktopAgentHandoffSession.test.ts`、`apps/desktop/src/renderer/src/features/workspace-agent/services/internal/workspaceAgentActivityService.test.ts`

### Agreed Acceptance Scenarios

| ID | Entry & Steps | Expected Result & State | Evidence to Collect | Runtime Target & Prerequisites | Owning Stage |
| --- | --- | --- | --- | --- | --- |
| `SC-1` | 配置工作区编排角色（含单角色如 DeepSeek=`executor`、多角色如 Codex 同时绑定 `planner`+`reviewer`），打开 Handoff 组左侧会话列表 | Codex 按 `planner > executor > reviewer` 显示 `Plan`，DeepSeek 显示 `Exec`；未配置目标回退显示 `Plan`；长名称不被遮挡 | 自动化单测断言（Execution）；Desktop 真实渲染截图（Acceptance） | Vitest（Execution）+ Windows Desktop（Acceptance） | Execution（单测）+ Acceptance（真机） |
| `SC-2` | 在左侧列表 hover 或点击 Codex 会话行尾的 `Plan` 胶囊，单点切换为 `Rev` | 该会话胶囊切换为 `Rev`；当前激活会话不被误切换；全局编排角色保持不变；同目标新建会话仍初始为 `Plan` | 单测断言（含 `stopPropagation` 与状态持久化校验） | Vitest 组件/状态测试 | Execution |
| `SC-3` | 在目标会话预先留一段未发送正文；先从 Codex 回复点击「转接此回复」选择 DeepSeek（`Exec`）并重复转接一次；再从 DeepSeek 回复转回已切为 `Rev` 的 Codex | 目标原有未发送正文保留；引用摘录与对应角色 `draftPrompt` 同时进入草稿且相同提示不重复拼接；转给 DeepSeek 带 `Exec` 提示，转回 Codex 带 `Rev` 提示 | `useAgentGUIComposerAppendRequest` 与转接链路单测断言（Execution）；Desktop 实操截图（Acceptance） | Vitest（Execution）+ Windows Desktop（Acceptance） | Execution（单测）+ Acceptance（真机） |
| `SC-4` | 点击对话栏底部整会话「Handoff」按键并选择新建或已有会话 | 目标草稿仅包含既有来源会话背景引用，不注入角色预设文案，菜单中不出现角色选择器 | 单测断言整会话路径未回归 | Vitest | Execution |
| `SC-5` | 在长回复中用鼠标划选其中 4 条修改清单，在浮条点击「转接所选」分别测试：① 展开菜单后取消；② 展开菜单后选定目标会话（DeepSeek） | 展开菜单期间浮条不提前消失；取消后选区锁定正确解除；选定目标后浮条关闭、选区清空，目标草稿仅包含划选文本作为 `draftQuote` 并预填目标角色对应 `draftPrompt` | `AgentGUITextSelectionActions.spec.tsx` 断言（Execution）；Desktop 真实划选验收（Acceptance） | Vitest（Execution）+ Windows Desktop（Acceptance） | Execution（单测）+ Acceptance（真机） |
| `SC-6` | 场景 A：源会话所在 Git 仓库切到新分支或有新 commit 后点击转接；场景 B：Git 未变化再次转接；场景 C：非 Git 目录或 `previewHandoffSharedCommit` 失败/超时时点击转接 | A：自动调用 `recordHandoffSharedCommit` 保留原 `note`，目标会话收到最新共享分支上下文；B：不调用 `recordHandoffSharedCommit`，无多余 revision；C：静默跳过，转接照常成功打开目标草稿 | `syncDesktopHandoffSharedCommit` 单测断言（Execution）；Desktop Handoff 组实测（Acceptance） | Vitest（Execution）+ Windows Desktop（Acceptance） | Execution（单测）+ Acceptance（真机） |

### Measured Quality Gates

- **Scoped Verification**: 执行受影响包（`@tutti-os/agent-gui` 与 `apps/desktop` 相关测试与类型检查）的目标测试集与回归检查。
- **Dryer (Duplication)**: **applicable (scoped)** — 划选转接与单消息转接必须复用同一 `onHandoff` / `AgentHandoffMenu` / `draftQuote` 组装链路，避免复制两套转接目标构建逻辑；角色解析逻辑集中于单一共享模块。
- **CRAP (Complexity/Coverage)**: **advisory** — 无项目强制硬阈值，若新增的 `syncDesktopHandoffSharedCommit` 或角色解析分支复杂，以行为单测覆盖全分支（变更/未变/异常/默认回退）。
- **Consequential Unknowns to Verify in Execution**:
  - 确认 Desktop 侧直接进入 Handoff 组（未打开编排设置页或 Tutti Mode 面板）时，从 `WorkspaceSettingsService` 读取 `OrchestratorRoleProfile` 的加载时机不引入额外渲染阻塞。
  - 确认 `AgentGUITextSelectionActions` 内嵌 Radix `DropdownMenu` 时，展开菜单、选定目标、点击空白取消三种路径下，`MenuSurface` 的 `onPointerDown={(e) => e.preventDefault()}` 不会导致焦点卡死或选区锁无法解除。
  - 确认前端调用 `previewHandoffSharedCommit` / `recordHandoffSharedCommit` 具备有界超时保护，不会在 Git 挂起时阻塞转接。

## Out of Scope

- 不新增任何基于 LLM 的自动摘要/提炼转接功能（不产生额外模型调用费用）。
- 不修改底部整会话「Handoff」的菜单结构或背景转接语义。
- 不修改 `tutti-handoff` 托管 Skill 协议、CLI 或移动端界面。
- 不改变 `handoff_shared_commit` 后端数据结构（继续使用现有的 `Repository` / `Branch` / `SHA` / `Note` 与乐观锁修订机制），也不在任务中途自动执行 `git commit`。
- 不新增独立于现有快捷提示词库的复杂角色提示词编辑器 UI（本期使用内置精简常量预设，后续如需自定义再单独扩展）。

## Further Notes

- 如需进一步提升“交出方”回复末尾自带精准动作清单的命中率，可另行在用户工作区非托管规则中补充一句“给出方案或分析完错误后直接给可执行清单，不反问是否整理”，与本规格无强耦合，可独立启用。

## Implementation Handoff

- **Repository**: `C:\Users\HHY\1_Phd\AI_CHAT\tutti`
- **Baseline**: branch `main`, commit `ae8e2a3`（当前工作区已有未提交改动 `M AGENTS.md`，执行时请勿覆盖或带入无关改动）。
- **Worktree**: 请执行方从当前基线创建或复用一个独立的 Git worktree（具体路径由执行方决定）开展开发与验证，完成后向用户汇报最终 worktree 路径，并**保留最终 worktree 原貌**（不擅自清理或合并），以便独立 Review 直接核对本规格、基线与实际改动。
- **Execution Reference**: 目标、交付约束、模块边界、新增模块契约与验收场景请直接遵循本规格的 **Solution**、**Implementation Decisions** 与 **Testing Decisions** 章节。
- **Stopping Point**: 执行方完成上述实现与 `SC-1`–`SC-6` 对应的自动化测试及类型检查后停止，汇报改动文件清单、验证命令与结果及工作树路径；保留最终 worktree 供验收方在 Windows Desktop 中补齐 `SC-1`、`SC-3`、`SC-5`、`SC-6` 的真机实操验收，再由用户决定提交与合并。
