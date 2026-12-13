#!/usr/bin/env bash
# Rebuild every diagram: Python -> SVG, then headless Chrome -> PNG (for viewers that do not render SVG).
set -euo pipefail
cd "$(dirname "$0")"
for f in hld_*.py wf_*.py; do [ -f "$f" ] && python3 "$f"; done
cd ..
CHROME="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
for svg in *.svg; do
  read -r w h < <(python3 -c "import re,sys;m=re.search(r'<svg[^>]* width=\"(\\d+)\" height=\"(\\d+)\"',open(sys.argv[1]).read());print(m.group(1),m.group(2))" "$svg")
  "$CHROME" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=2 --window-size="$w,$h" \
    --screenshot="${svg%.svg}.png" "file://$PWD/$svg" >/dev/null 2>&1
  echo "rendered ${svg%.svg}.png (${w}x${h})"
done
