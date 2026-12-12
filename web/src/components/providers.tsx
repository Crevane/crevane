"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useEffect, useState } from "react";

import { ApiError } from "@/lib/api";
import { initTelemetry, recordError } from "@/lib/telemetry";

export function Providers({ children }: { children: React.ReactNode }) {
  const [client] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 15_000,
            refetchOnWindowFocus: false,
            // Don't retry client errors (4xx); retry transient failures twice.
            retry: (n, err) => !(err instanceof ApiError && err.status < 500) && n < 2,
          },
        },
      }),
  );
  useEffect(() => {
    initTelemetry({ version: process.env.NEXT_PUBLIC_APP_VERSION, environment: process.env.NEXT_PUBLIC_ENVIRONMENT });
  }, []);
  return (
    <QueryClientProvider client={client}>
      <ErrorBoundary>{children}</ErrorBoundary>
    </QueryClientProvider>
  );
}

import { Component, type ReactNode } from "react";

class ErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  componentDidCatch(error: Error) {
    recordError("react.render", error);
  }
  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-3">
        <p className="text-lg font-medium">Something went wrong</p>
        <button className="rounded-md bg-primary px-4 py-2 text-sm text-primary-foreground" onClick={() => location.reload()}>Reload</button>
      </div>
    );
  }
}
