#!/usr/bin/env python3
"""Seed a small, realistic demo dataset through the public API (so it exercises the same path as real traffic: outbox, Kafka, worker, scorer).

Idempotent enough for demos: names are fixed, so running it twice adds duplicates only for leads and deals. Needs `make gw-forward`.
Usage: scripts/seed-demo.py [base_url]
"""
import json
import random
import sys
import urllib.request

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:18080"
random.seed(11)


def call(method, path, body=None, token=None):
    req = urllib.request.Request(BASE + path, method=method, data=json.dumps(body).encode() if body is not None else None)
    req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", f"Bearer {token}")
    with urllib.request.urlopen(req, timeout=30) as r:
        raw = r.read()
        return json.loads(raw) if raw else {}


token = call("POST", "/api/v1/auth/login", {"email": "demo@example.com", "password": "demo-password"})["token"]

ACCOUNTS = [
    ("Northwind Logistics", "logistics", 480), ("Helio Robotics", "manufacturing", 220), ("Marlow & Finch", "legal", 65),
    ("Brightwave Energy", "energy", 900), ("Quanta Health", "healthcare", 1500), ("Ledgerly", "fintech", 85),
    ("Alder Retail Group", "retail", 3200), ("Fernhill Education", "education", 410), ("Orbit Freight", "logistics", 150),
    ("Lumen Analytics", "software", 120), ("Cobalt Insurance", "insurance", 760), ("Terrace Hotels", "hospitality", 1900),
]
STAGES = ["prospecting", "qualification", "proposal", "negotiation", "won", "lost"]
WEIGHTS = [6, 5, 4, 3, 3, 1]
accounts = []
for name, industry, size in ACCOUNTS:
    a = call("POST", "/api/v1/accounts", {"name": name, "industry": industry, "size": size, "website": f"https://www.{name.split()[0].lower().strip('&')}.example"}, token)
    accounts.append(a)
    call("POST", f"/api/v1/accounts/{a['id']}/contacts", {"name": "Priya Nair", "email": f"priya@{name.split()[0].lower().strip('&')}.example", "title": "Head of Operations"}, token)

for acc in accounts:
    for i in range(random.randint(2, 4)):
        d = call("POST", "/api/v1/deals", {"account_id": acc["id"], "name": f"{acc['name']} {random.choice(['expansion', 'renewal', 'platform rollout', 'pilot'])}", "amount_cents": random.randint(8, 240) * 100_000}, token)
        stage = random.choices(STAGES, WEIGHTS)[0]
        if stage != "prospecting":
            call("PUT", f"/api/v1/deals/{d['id']}/stage", {"stage": stage}, token)

LEADS = [("Tomas Eklund", "Fjord Maritime", "web"), ("Aisha Rahman", "Cedar Biotech", "referral"), ("Diego Alvarez", "Sol y Mar Foods", "event"),
         ("Hannah Park", "Pinecone Studios", "web"), ("Ravi Menon", "Kite Logistics", "outbound"), ("Chloe Dubois", "Atelier Nord", "referral")]
for n, c, s in LEADS:
    call("POST", "/api/v1/leads", {"name": n, "email": n.split()[0].lower() + "@" + c.split()[0].lower() + ".example", "company": c, "source": s}, token)

PRODUCTS = [("CRV-STD", "Standard plan, per seat", 4900), ("CRV-PRO", "Professional plan, per seat", 9900), ("CRV-ENT", "Enterprise plan, per seat", 19900),
            ("CRV-SUP", "Premium support", 150000), ("CRV-ONB", "Onboarding package", 500000)]
for sku, name, price in PRODUCTS:
    try:
        call("POST", "/api/v1/products", {"sku": sku, "name": name, "price_cents": price, "currency": "USD"}, token)
    except urllib.error.HTTPError as e:
        if e.code != 409:
            raise
print("seeded:", len(accounts), "accounts,", len(LEADS), "leads,", len(PRODUCTS), "products, and deals across all stages")
