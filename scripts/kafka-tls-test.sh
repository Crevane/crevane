#!/usr/bin/env bash
# Proves the Go and Python Kafka clients negotiate TLS against a real broker: starts a throwaway TLS Redpanda in the
# `scratch` namespace with a self-signed certificate, runs both clients against it, then removes everything.
# IAM auth cannot be exercised here (only MSK implements it); the signing is covered by unit tests instead.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d); ns=scratch; port=19093
cleanup() {
  [ -n "${pf_pid:-}" ] && kill "$pf_pid" 2>/dev/null || true
  kubectl delete ns "$ns" --wait=false >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

openssl req -x509 -newkey rsa:2048 -nodes -keyout "$work/key.pem" -out "$work/cert.pem" -days 1 \
  -subj "/CN=localhost" -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" 2>/dev/null
kubectl get ns "$ns" >/dev/null 2>&1 || kubectl create ns "$ns" >/dev/null
kubectl -n "$ns" create secret generic certs --from-file="$work/cert.pem" --from-file="$work/key.pem" >/dev/null
image=$(kubectl -n crevane get statefulset redpanda -o jsonpath='{.spec.template.spec.containers[0].image}')
kubectl apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata: {name: rp-tls, namespace: $ns}
spec:
  containers:
    - name: rp
      image: $image
      imagePullPolicy: IfNotPresent
      args:
        - redpanda
        - start
        - --mode=dev-container
        - --smp=1
        - --memory=400M
        - --reserve-memory=0M
        - --overprovisioned
        - --node-id=0
        - --kafka-addr=tls://0.0.0.0:$port
        - --advertise-kafka-addr=tls://localhost:$port
        - --set
        - redpanda.kafka_api_tls=[{"name":"tls","enabled":true,"cert_file":"/certs/cert.pem","key_file":"/certs/key.pem","require_client_auth":false}]
        - --set
        - redpanda.auto_create_topics_enabled=true
      resources: {limits: {memory: 700Mi}}
      volumeMounts: [{name: certs, mountPath: /certs}]
  volumes:
    - name: certs
      secret: {secretName: certs, defaultMode: 0444}
YAML
kubectl -n "$ns" wait --for=condition=Ready pod/rp-tls --timeout=180s >/dev/null
kubectl -n "$ns" port-forward pod/rp-tls "$port:$port" >/dev/null 2>&1 &
pf_pid=$!
sleep 3

export KAFKA_TLS_TEST_BROKER="localhost:$port" KAFKA_TLS_CA_FILE="$work/cert.pem"
echo "== Go (franz-go)"
go test ./internal/platform/kafka -run 'TLS|Plaintext' -count=1 -v | grep -E '^(---|ok|FAIL)'
echo "== Python (aiokafka)"
(cd ai && .venv/bin/python - <<'PY'
import asyncio, os
os.environ["KAFKA_SECURITY"] = "tls"
from aiokafka import AIOKafkaConsumer, AIOKafkaProducer
from crevane_ai.common.kafka_security import kafka_security_kwargs

async def main():
    sec, b = kafka_security_kwargs(), os.environ["KAFKA_TLS_TEST_BROKER"]
    p = AIOKafkaProducer(bootstrap_servers=b, acks="all", enable_idempotence=True, **sec)
    await p.start(); await p.send_and_wait("py-tls", b"hello"); await p.stop()
    c = AIOKafkaConsumer("py-tls", bootstrap_servers=b, group_id="py", auto_offset_reset="earliest", **sec)
    await c.start()
    m = await asyncio.wait_for(c.getone(), 15)
    await c.stop()
    assert m.value == b"hello", m.value
    print("--- PASS: python TLS round trip")

asyncio.run(main())
PY
)
