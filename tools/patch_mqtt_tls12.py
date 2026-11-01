"""Cap MQTT TLS at 1.2 inside libmqttsm.

SSLSocket_createContext finishes by calling SSL_CTX_ctrl to set
SSL_MODE_ACCEPT_MOVING_WRITE_BUFFER. The same call now sets the maximum
protocol to TLS 1.2. OpenSSL 3 on the board signs TLS 1.3 with a key loaded
through PEM_read_bio_PrivateKey in a way the server rejects, while TLS 1.2
with the same files is accepted. The moving-write mode is the call this replaces.
"""
import hashlib
import sys
from pathlib import Path

OLD = bytes.fromhex("602240f92104805242008052e3031faa14a7ff97")
NEW = bytes.fromhex("602240f9810f805262608052e3031faa14a7ff97")


def patch(data: bytes) -> bytes:
    found = data.count(OLD)
    if found == 1:
        return data.replace(OLD, NEW, 1)
    if found == 0 and data.count(NEW) == 1:
        return data
    raise SystemExit("tls cap not found once (stock %d, patched %d)" % (found, data.count(NEW)))


def main() -> None:
    if len(sys.argv) < 2:
        raise SystemExit("usage: %s <libmqttsm.so> [out]" % Path(sys.argv[0]).name)
    src = Path(sys.argv[1])
    dst = Path(sys.argv[2]) if len(sys.argv) > 2 else Path(__file__).with_name("libmqttsm.tls12")
    out = patch(src.read_bytes())
    dst.write_bytes(out)
    print("wrote", dst.name, "sha256", hashlib.sha256(out).hexdigest()[:16])


if __name__ == "__main__":
    main()
