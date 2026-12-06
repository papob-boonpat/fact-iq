import { Component, type ErrorInfo, type ReactNode } from 'react';
import { ErrorState } from '@/shared/ui/States';

/** Shows a recoverable message instead of a blank screen when rendering fails. */
export class ErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  override state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  override componentDidCatch(error: Error, info: ErrorInfo) {
    // Send this to the error-tracking service once one is chosen.
    console.error(error, info.componentStack);
  }

  override render() {
    if (!this.state.failed) return this.props.children;
    // A full reload also recovers from a page chunk that failed to download.
    return <ErrorState message="เกิดข้อผิดพลาดในการแสดงผล" onRetry={() => window.location.reload()} />;
  }
}
