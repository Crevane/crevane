"""OpenTelemetry setup for the Python services: traces, metrics, logs (OTLP/gRPC) and trace-correlated JSON logging.

Endpoint/protocol/intervals come from the standard OTEL_* environment variables. OTEL_SDK_DISABLED=true turns exporting off.
"""
from __future__ import annotations

import json
import logging
import os
import sys
import time

from opentelemetry import metrics, trace
from opentelemetry.sdk.metrics import MeterProvider
from opentelemetry.sdk.metrics.export import PeriodicExportingMetricReader
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.trace import format_span_id, format_trace_id

_SERVICE = "unknown"


class JsonFormatter(logging.Formatter):
    """One JSON object per line, with trace_id/span_id so Loki -> Tempo correlation works (same fields as the Go services)."""

    def format(self, record: logging.LogRecord) -> str:
        out = {
            "time": time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(record.created)) + f".{int(record.msecs):03d}Z",
            "level": record.levelname,
            "msg": record.getMessage(),
            "service": _SERVICE,
            "logger": record.name,
        }
        ctx = trace.get_current_span().get_span_context()
        if ctx.is_valid:
            out["trace_id"] = format_trace_id(ctx.trace_id)
            out["span_id"] = format_span_id(ctx.span_id)
        extra = getattr(record, "fields", None)
        if extra:
            out.update(extra)
        if record.exc_info:
            out["error"] = self.formatException(record.exc_info)
        return json.dumps(out, default=str)


def setup_logging(service: str) -> None:
    global _SERVICE
    _SERVICE = service
    handler = logging.StreamHandler(sys.stdout)
    handler.setFormatter(JsonFormatter())
    root = logging.getLogger()
    root.handlers[:] = [handler]
    root.setLevel(os.getenv("LOG_LEVEL", "INFO").upper())
    for noisy in ("uvicorn.access", "httpx", "httpcore", "aiokafka"):
        logging.getLogger(noisy).setLevel(logging.WARNING)  # access logs come from our own middleware / spans


def setup_telemetry(service: str, version: str = "dev"):
    """Install global tracer/meter providers. Returns a shutdown callable."""
    setup_logging(service)
    if os.getenv("OTEL_SDK_DISABLED", "").lower() == "true":
        return lambda: None

    from opentelemetry.exporter.otlp.proto.grpc.metric_exporter import OTLPMetricExporter
    from opentelemetry.exporter.otlp.proto.grpc.trace_exporter import OTLPSpanExporter

    # OTEL_RESOURCE_ATTRIBUTES (set by the Helm chart: namespace, environment, pod name) is merged by Resource.create.
    resource = Resource.create({"service.name": service, "service.version": version})
    tp = TracerProvider(resource=resource)
    tp.add_span_processor(BatchSpanProcessor(OTLPSpanExporter()))
    trace.set_tracer_provider(tp)

    mp = MeterProvider(resource=resource, metric_readers=[PeriodicExportingMetricReader(OTLPMetricExporter())])
    metrics.set_meter_provider(mp)

    from opentelemetry.instrumentation.system_metrics import SystemMetricsInstrumentor

    SystemMetricsInstrumentor().instrument()

    def shutdown() -> None:
        tp.shutdown()
        mp.shutdown()

    return shutdown


def instrument_app(app) -> None:
    """Server + outbound HTTP auto-instrumentation. Health probes are excluded to keep traces meaningful."""
    from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor
    from opentelemetry.instrumentation.httpx import HTTPXClientInstrumentor

    FastAPIInstrumentor.instrument_app(app, excluded_urls="healthz,readyz")
    HTTPXClientInstrumentor().instrument()
