import { Component, type ReactNode } from "react";
import { AgentGUIConversationRailLoadError } from "./AgentGUIConversationRailLoadError";

interface Props {
  children: ReactNode;
  errorLabel: string;
  retryLabel: string;
}

const railCommitWindowMs = 100;
const railCommitHistoryLimit = 64;

export class AgentGUIConversationRailRenderBoundary extends Component<
  Props,
  { failed: boolean }
> {
  static displayName = "AgentGUIConversationRailRenderBoundary";
  override state = { failed: false };
  private readonly railCommitTimes: number[] = [];

  static getDerivedStateFromError() {
    return { failed: true };
  }

  override componentDidMount(): void {
    if (!this.state.failed) this.recordRailContentCommit();
  }

  override componentDidUpdate(): void {
    if (!this.state.failed) this.recordRailContentCommit();
  }

  getRecoveryDiagnostics(): Record<string, number> {
    const windowStart = performance.now() - railCommitWindowMs;
    return {
      railBoundaryCommitWindowMs: railCommitWindowMs,
      // Descendant-only commits do not run the boundary's update lifecycle.
      railBoundaryCommits: this.railCommitTimes.filter(
        (time) => time >= windowStart
      ).length
    };
  }

  private recordRailContentCommit(): void {
    this.railCommitTimes.push(performance.now());
    if (this.railCommitTimes.length > railCommitHistoryLimit) {
      this.railCommitTimes.shift();
    }
  }

  override render(): ReactNode {
    if (this.state.failed) {
      return (
        <AgentGUIConversationRailLoadError
          errorLabel={this.props.errorLabel}
          onRetry={() => this.setState({ failed: false })}
          retryLabel={this.props.retryLabel}
        />
      );
    }
    return this.props.children;
  }
}
