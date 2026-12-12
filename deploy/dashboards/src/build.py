"""Render every dashboard module into a Grafana-sidecar ConfigMap under ../generated/. Run: make dashboards"""
import importlib, pathlib, sys

sys.path.insert(0, str(pathlib.Path(__file__).parent))
from lib import configmap  # noqa: E402

OUT = pathlib.Path(__file__).parent.parent / "generated"
MODULES = ["d_red", "d_k8s", "d_kafka", "d_data", "d_llm", "d_web", "d_slo"]  # extended as dashboards are added

OUT.mkdir(exist_ok=True)
for m in MODULES:
    d = importlib.import_module(m).build()
    (OUT / f"{d['uid']}.yaml").write_text(configmap(f"dash-{d['uid']}", d["uid"], d))
    print("rendered", d["uid"], f"({len(d['panels'])} panels)")
