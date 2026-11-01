"""Clear the MQTT socket mark in wttspClient.

conn_prepare_callback sets SO_MARK to 0xfff8 before connect. That mark misses
the cellular route and the local proxy, so ssl://0.0.0.0:9961 times out.
One instruction becomes mov w8, #0. DNS, HTTP and TLV keep the old mark.
No routes, no iptables, no Redis.
"""
import hashlib
import shutil
import sys
from pathlib import Path

OLD = bytes.fromhex("a33300d108ff9f52a8431fb8e00740b9210080528204805284008052")
NEW = bytes.fromhex("a33300d108008052a8431fb8e00740b9210080528204805284008052")


def patch(data: bytes) -> bytes:
    found = data.count(OLD)
    if found == 1:
        return data.replace(OLD, NEW, 1)
    if found == 0 and data.count(NEW) == 1:
        return data
    raise SystemExit("mark instruction not found once (stock %d, patched %d)" % (found, data.count(NEW)))


def main() -> None:
    if len(sys.argv) < 2:
        raise SystemExit("usage: %s <wttspClient> [out]" % Path(sys.argv[0]).name)
    src = Path(sys.argv[1])
    dst = Path(sys.argv[2]) if len(sys.argv) > 2 else Path(__file__).with_name("wttspClient.mqtt")
    data = src.read_bytes()
    out = patch(data)
    if dst.resolve() != src.resolve():
        dst.write_bytes(out)
    else:
        bak = src.with_suffix(src.suffix + ".stock")
        if not bak.exists():
            shutil.copy2(src, bak)
        src.write_bytes(out)
    print("patched", dst, "sha256", hashlib.sha256(out).hexdigest()[:16], "mark0", out.count(NEW))


if __name__ == "__main__":
    main()
