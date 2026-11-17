#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
case "${1:-all}" in
  all) python3 apk/build_apk.py; python3 apk-net/build_apk.py ;;
  link) python3 apk/build_apk.py ;;
  net) python3 apk-net/build_apk.py ;;
  *) echo "Usage: $0 [all|link|net]" >&2; exit 2 ;;
esac
