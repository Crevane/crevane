"use client";

/**
 * Browser telemetry (RUM) with OpenTelemetry.
 *  - traces: document load, user interactions (clicks), fetch/XHR to our own origin
 *  - W3C `traceparent` is injected into same-origin fetches, so the browser span is the ROOT of the trace that
 *    continues through ingress -> web BFF -> gateway -> services -> database
 *  - Web Vitals (LCP, INP, CLS, FCP, TTFB) are recorded as spans attributes + events so they are queryable in Tempo
 * Data goes to /otlp (same origin), which the ingress routes to the OTel collector: no CORS, no public collector endpoint.
 */
import { context, trace, type Span } from "@opentelemetry/api";
import { ZoneContextManager } from "@opentelemetry/context-zone";
import { OTLPTraceExporter } from "@opentelemetry/exporter-trace-otlp-http";
import { registerInstrumentations } from "@opentelemetry/instrumentation";
import { DocumentLoadInstrumentation } from "@opentelemetry/instrumentation-document-load";
import { FetchInstrumentation } from "@opentelemetry/instrumentation-fetch";
import { UserInteractionInstrumentation } from "@opentelemetry/instrumentation-user-interaction";
import { resourceFromAttributes } from "@opentelemetry/resources";
import { BatchSpanProcessor } from "@opentelemetry/sdk-trace-base";
import { WebTracerProvider } from "@opentelemetry/sdk-trace-web";
import { onCLS, onFCP, onINP, onLCP, onTTFB, type Metric } from "web-vitals";

let started = false;

export function initTelemetry(opts: { endpoint?: string; version?: string; environment?: string } = {}): void {
  if (started || typeof window === "undefined") return;
  started = true;

  const provider = new WebTracerProvider({
    resource: resourceFromAttributes({
      "service.name": "web-browser",
      "service.namespace": "crevane",
      "service.version": opts.version ?? "dev",
      "deployment.environment.name": opts.environment ?? "local",
    }),
    spanProcessors: [
      new BatchSpanProcessor(new OTLPTraceExporter({ url: `${opts.endpoint ?? "/otlp"}/v1/traces` }), {
        maxQueueSize: 200,
        scheduledDelayMillis: 3000,
      }),
    ],
  });
  provider.register({ contextManager: new ZoneContextManager() });

  registerInstrumentations({
    instrumentations: [
      new DocumentLoadInstrumentation(),
      new UserInteractionInstrumentation({ eventNames: ["click", "submit"] }),
      new FetchInstrumentation({
        // Only inject traceparent for our own origin: never leak trace context to third parties.
        propagateTraceHeaderCorsUrls: [new RegExp(`^${window.location.origin.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}`)],
        // Don't trace the telemetry export itself (would create an infinite loop of spans).
        ignoreUrls: [/\/otlp\//],
        clearTimingResources: true,
      }),
    ],
  });

  const tracer = trace.getTracer("crevane.web.vitals");
  const report = (m: Metric) => {
    // Vitals are emitted as short spans on the current page so they can be filtered by route, rating and navigation type.
    const span: Span = tracer.startSpan(`web-vital ${m.name}`, {
      attributes: {
        "web_vital.name": m.name,
        "web_vital.value": m.value,
        "web_vital.rating": m.rating,
        "web_vital.navigation_type": m.navigationType,
        "web_vital.id": m.id,
        "url.path": window.location.pathname,
      },
    });
    span.end();
  };
  onLCP(report);
  onINP(report);
  onCLS(report);
  onFCP(report);
  onTTFB(report);

  // Unhandled errors become spans too, so JS crashes show up next to the requests that caused them.
  window.addEventListener("error", (e) => recordError("window.error", e.error ?? e.message));
  window.addEventListener("unhandledrejection", (e) => recordError("unhandledrejection", e.reason));
}

export function recordError(kind: string, err: unknown): void {
  const span = trace.getTracer("crevane.web.errors").startSpan(`js-error ${kind}`);
  span.recordException(err instanceof Error ? err : new Error(String(err)));
  span.setAttribute("url.path", typeof window === "undefined" ? "" : window.location.pathname);
  span.setStatus({ code: 2, message: err instanceof Error ? err.message : String(err) });
  span.end();
}

/** Run an async UI action inside a named span (e.g. "ai.chat.send") so it parents the fetches it triggers. */
export async function withSpan<T>(name: string, attrs: Record<string, string | number | boolean>, fn: () => Promise<T>): Promise<T> {
  const tracer = trace.getTracer("crevane.web.ui");
  const span = tracer.startSpan(name, { attributes: attrs });
  try {
    return await context.with(trace.setSpan(context.active(), span), fn);
  } catch (e) {
    span.recordException(e as Error);
    span.setStatus({ code: 2 });
    throw e;
  } finally {
    span.end();
  }
}
