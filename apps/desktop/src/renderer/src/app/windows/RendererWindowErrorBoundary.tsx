import { Component, type ReactNode } from "react";
import { Button } from "@tutti-os/ui-system/components";
import { translate } from "../../i18n";

export class RendererWindowErrorBoundary extends Component<
  { children: ReactNode },
  { failed: boolean }
> {
  static displayName = "RendererWindowErrorBoundary";
  override state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  override render(): ReactNode {
    if (this.state.failed) {
      return (
        <main className="grid h-screen min-h-0 place-items-center bg-background px-6 text-foreground">
          <div className="flex max-w-sm flex-col items-center gap-4 text-center">
            <h1 className="text-base font-medium" role="alert">
              {translate("rendererWindowError.title")}
            </h1>
            <Button
              type="button"
              variant="outline"
              onClick={() => this.setState({ failed: false })}
            >
              {translate("common.retry")}
            </Button>
          </div>
        </main>
      );
    }
    return this.props.children;
  }
}
