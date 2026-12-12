// Server-side (BFF) telemetry. Next.js calls register() once at startup. Incoming requests carry the browser's
// `traceparent`, so BFF spans are children of the browser trace; outgoing fetches to the gateway continue it.
export async function register() {
  if (process.env.NEXT_RUNTIME !== "nodejs" || process.env.OTEL_SDK_DISABLED === "true") return;
  const { registerOTel } = await import("@vercel/otel");
  registerOTel({
    serviceName: "web",
    attributes: {
      "service.namespace": "crevane",
      "service.version": process.env.NEXT_PUBLIC_APP_VERSION ?? "dev",
      "deployment.environment.name": process.env.NEXT_PUBLIC_ENVIRONMENT ?? "local",
    },
    // Propagate trace context on outgoing fetch() to the in-cluster gateway.
    instrumentationConfig: { fetch: { propagateContextUrls: [/./], ignoreUrls: [/\/otlp\//] } },
  });
}
