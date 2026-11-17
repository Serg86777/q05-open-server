"""Validate build-time server and installer settings."""
import os
import re


def read_build_config():
    host = os.environ.get("Q05_HOST", "")
    gate = os.environ.get("Q05_ISSUE_GATE", "")
    if not host:
        raise SystemExit("Set Q05_HOST to the server hostname")
    if len(host) > 253 or any(not re.fullmatch(r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?", part) for part in host.split(".")):
        raise SystemExit("Q05_HOST must be a hostname without scheme, port or path")
    if not gate:
        raise SystemExit("Set Q05_ISSUE_GATE to the same value for server and APK")
    if not re.fullmatch(r"[A-Za-z0-9_.~-]+", gate):
        raise SystemExit("Q05_ISSUE_GATE may contain only letters, digits, _, -, . and ~")
    return host, gate


if __name__ == "__main__":
    read_build_config()
