"""Make wtnetwork take APN names from Redis even when the operator call fails.

initChinaApnAddr returns immediately unless ML_GetOperatorCode returns 0.
On this SIM that call fails, so the Redis names are never read. Two
instructions force the existing operator-0 path: the code byte becomes 0
and the error return is skipped. Profile 2 then reads
privateAPN-apnName-cmb and profile 1 reads internetAPN-apnName-cmb
(the cun-set key is absent). No routes and no other functions change.
"""
import hashlib
import sys
from pathlib import Path

OLD = bytes.fromhex(
    "0b6c0094e4334039f403002a000100f000341c91020100f042303491"
    "030100f063743491a11e8052e503142a00ecff97b401003400008012"
)
NEW = bytes.fromhex(
    "0b6c0094ff330039f403002a000100f000341c91020100f042303491"
    "030100f063743491a11e8052e503142a00ecff970d00001400008012"
)


def patch(data: bytes) -> bytes:
    found = data.count(OLD)
    if found == 1:
        return data.replace(OLD, NEW, 1)
    if found == 0 and data.count(NEW) == 1:
        return data
    raise SystemExit("APN check not found once (stock %d, patched %d)" % (found, data.count(NEW)))


def main() -> None:
    if len(sys.argv) < 2:
        raise SystemExit("usage: %s <wtnetwork> [out]" % Path(sys.argv[0]).name)
    src = Path(sys.argv[1])
    dst = Path(sys.argv[2]) if len(sys.argv) > 2 else Path(__file__).with_name("wtnetwork.redisapn")
    out = patch(src.read_bytes())
    dst.write_bytes(out)
    print("patched", dst, "sha256", hashlib.sha256(out).hexdigest()[:16])


if __name__ == "__main__":
    main()
