#!/usr/bin/env python3
"""Mock interview: asks random questions from docs/interview/02-questions.md and shows the model answer after you have
tried. Nothing is graded; the point is to say the answer out loud first.

  scripts/mock-interview.py                  10 random questions
  scripts/mock-interview.py -n 5 -s E        5 questions from section E (SLOs and alerting)
  scripts/mock-interview.py --list           show the sections
"""
import argparse, pathlib, random, re, sys

DOC = pathlib.Path(__file__).resolve().parent.parent / "docs/interview/02-questions.md"


def load():
    section, out = "", []
    cur = None
    for line in DOC.read_text().splitlines():
        m = re.match(r"^## ([A-Z])\. (.+)$", line)
        if m:
            section = m.group(1)
            titles[section] = m.group(2)
            continue
        q = re.match(r"^\*\*(\d+)\. (.+)\*\*$", line)
        if q:
            cur = {"id": int(q.group(1)), "section": section, "q": q.group(2), "a": []}
            out.append(cur)
        elif cur is not None and line.strip() != "---":
            cur["a"].append(line)
    for item in out:
        item["a"] = "\n".join(item["a"]).strip()
    return out


titles: dict[str, str] = {}
ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
ap.add_argument("-n", type=int, default=10, help="number of questions")
ap.add_argument("-s", "--section", help="limit to one section letter, for example E")
ap.add_argument("--list", action="store_true", help="list sections and exit")
args = ap.parse_args()

bank = load()
if args.list:
    for k, v in titles.items():
        print(f"  {k}  {v} ({sum(1 for b in bank if b['section'] == k)})")
    sys.exit(0)
if args.section:
    bank = [b for b in bank if b["section"] == args.section.upper()]
    if not bank:
        sys.exit(f"no section {args.section!r}; try --list")

picked = random.sample(bank, min(args.n, len(bank)))
seen = 0
for i, item in enumerate(picked, 1):
    print(f"\n[{i}/{len(picked)}] ({titles[item['section']]})\n\n  {item['q']}\n")
    try:
        input("  Answer out loud, then press Enter to see the model answer... ")
    except EOFError:
        break
    print("\n" + "\n".join("  " + l for l in item["a"].splitlines()))
    seen += 1
    if i < len(picked):
        try:
            if input("\n  Enter for the next question, q to stop: ").strip().lower() == "q":
                break
        except EOFError:
            break
print(f"\nDone: {seen} question(s). Anything you stumbled on is worth saying out loud once more.")
