import { Component, type ErrorInfo, type ReactNode } from "react";
import { RotateCw } from "lucide-react";
import { de } from "../i18n/de";
import { Button } from "./Button";
import { EmptyState } from "./EmptyState";

type State = { error: Error | null };

export class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error(error, info.componentStack);
  }

  render() {
    if (!this.state.error) return this.props.children;
    return (
      <div role="alert">
        <EmptyState titleAs="h1" title={de.errors.crashTitle}>
          <p>{de.errors.crashBody}</p>
          <Button variant="secondary" onClick={() => location.reload()}>
            <RotateCw /> {de.common.reload}
          </Button>
        </EmptyState>
      </div>
    );
  }
}
