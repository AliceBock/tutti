export const zhCNAgentGuiComposer = {
  botRunning: "运行中",
  botCanceled: "已取消",
  botCancel: "取消 Bot 调用",
  botCancelFailed: "取消 Bot 调用失败",
  botCallFailed: "Bot 调用失败，请检查选中的 Bot、引用和 Agent 设置",
  copyBotReference: "复制 Bot 消息引用",
  sessionOrchestrator: {
    name: "Orchestrator",
    configure: "配置 Orchestrator",
    planner: "规划",
    executor: "执行",
    reviewer: "审核",
    agent: "Agent",
    default: "默认",
    loading: "加载中…",
    invalid: "模型或推理强度不可用，请重新选择或恢复默认",
    storageError: "无法保存组合",
    refresh: "刷新模型",
    refreshFailed: "模型列表加载失败，请刷新或选择其他 Agent",
    reset: "恢复默认",
    cancel: "取消",
    save: "保存组合",
    hint: "简单操作由当前 Agent 直接完成，复杂任务交给执行 Agent，独立审核交给审核 Agent。你也可以直接指定模型"
  },
  modelProviderSwitch: {
    title: "切换模型供应商？",
    description:
      "下次发送消息时，已有对话内容可能会一并发送给 {{name}}。本次切换只影响当前会话",
    confirm: "切换供应商",
    cancel: "取消",
    defaultProvider: "默认供应商"
  },
  loadingOptions: "正在加载",
  composerOptionsLoadFailed: "配置加载失败",
  composerOptionsRetry: "重试",
  composerOptionsRetryTooltip: "共享 Agent 信息加载失败，点击重试",
  sendFailed: "消息未能发送",
  returnToConversation: "回到会话",
  continueAnswering: "继续回答",
  inheritedUnavailable: "继承 / 不可用",
  modelConsumptionSpeedLabel: "消耗速度",
  modelConsumptionMultiplierSuffix: "倍率"
};
