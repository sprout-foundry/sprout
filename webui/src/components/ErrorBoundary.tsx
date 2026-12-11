/**
 * Error Boundary Component
 *
 * Catches JavaScript errors anywhere in the child component tree,
 * logs those errors, and displays a fallback UI.
 */

import { TriangleAlert } from 'lucide-react';
import { Component, type ErrorInfo, type ReactNode } from 'react';
import { ApiService } from '../services/api';
import { copy, formatCopy } from '../config/copy';
import { error as logError } from '../utils/log';

interface ErrorBoundaryProps {
  children: ReactNode;
  fallback?: ReactNode;
  onError?: (error: Error, errorInfo: ErrorInfo) => void;
  /** Optional name displayed in the fallback UI to identify which panel failed. */
  panelName?: string;
}

interface ErrorBoundaryState {
  hasError: boolean;
  error: Error | null;
  errorInfo: ErrorInfo | null;
}

/**
 * Error Boundary Class Component
 *
 * Wraps child components to catch and handle errors gracefully
 */
export class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  constructor(props: ErrorBoundaryProps) {
    super(props);
    this.state = {
      hasError: false,
      error: null,
      errorInfo: null,
    };
  }

  static getDerivedStateFromError(_error: Error): Partial<ErrorBoundaryState> {
    // Update state so the next render will show the fallback UI
    return { hasError: true };
  }

  componentDidCatch(error: Error, errorInfo: ErrorInfo) {
    // Log the error using the centralized logging utility
    logError(
      'Error Boundary caught an error: ' + String(error) + (errorInfo ? ' ' + String(errorInfo.componentStack) : ''),
    );

    // Call the onError callback if provided (consumers should show user-facing notification there)
    // Note: notification is handled by the onError callback — do NOT call notificationBus here
    // to avoid duplicate notifications (App.tsx already notifies via its onError handler).
    if (this.props.onError) {
      this.props.onError(error, errorInfo);
    }

    // Update state with error details
    this.setState({
      error,
      errorInfo,
    });
  }

  handleReset = () => {
    this.setState({
      hasError: false,
      error: null,
      errorInfo: null,
    });
  };

  handleReload = () => {
    window.location.reload();
  };

  render() {
    if (this.state.hasError) {
      // Use custom fallback if provided
      if (this.props.fallback) {
        return this.props.fallback;
      }

      // Default error UI
      const heading = this.props.panelName
        ? formatCopy('error.in.name', { name: this.props.panelName })
        : copy('something.went.wrong');
      return (
        <div className="error-boundary" data-testid="app-error-banner">
          <div className="error-boundary-content">
            <h2>
              <TriangleAlert size={24} className="inline-block mr-2 align-text-bottom" /> {heading}
            </h2>
            <p className="error-message">{this.state.error && this.state.error.toString()}</p>
            <details className="error-details">
              <summary>{copy('error.details')}</summary>
              <pre className="error-stack">{this.state.errorInfo && this.state.errorInfo.componentStack}</pre>
            </details>
            <div className="error-actions">
              <button className="error-reset-button" onClick={this.handleReset}>
                {copy('try.again')}
              </button>
              <button className="error-reload-button" onClick={this.handleReload}>
                {copy('reload.page')}
              </button>
              <button
                className="error-reload-button"
                onClick={() => {
                  ApiService.getInstance()
                    .exportSupportBundle()
                    .catch((err) => {
                      logError('Failed to export support bundle: ' + String(err));
                    });
                }}
              >
                {copy('export.diagnostics')}
              </button>
            </div>
            <p className="error-log-hint">
              {copy('logs.are.written.to')} <code>~/.config/sprout/logs/</code> (desktop: <code>userData/logs/</code> in
              the app data folder).
            </p>
          </div>
        </div>
      );
    }

    return this.props.children;
  }
}

export default ErrorBoundary;
