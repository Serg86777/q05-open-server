#!/usr/bin/env bash
# Generate a local CA and a server certificate for q05-server.
# Usage: ./scripts/gen-certs.sh q05.example.com
set -euo pipefail
HOST="${1:-q05.example.com}"
DIR="$(cd "$(dirname "$0")/.." && pwd)/certs"
mkdir -p "$DIR"
openssl genrsa -out "$DIR/ca.key" 4096
openssl req -x509 -new -nodes -key "$DIR/ca.key" -sha256 -days 3650 \
  -subj "/CN=q05-local-ca" -out "$DIR/ca.crt"
openssl genrsa -out "$DIR/server.key" 2048
openssl req -new -key "$DIR/server.key" -subj "/CN=$HOST" -out "$DIR/server.csr"
cat > "$DIR/server.ext" <<EOF
basicConstraints=CA:FALSE
keyUsage=digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth
subjectAltName=DNS:$HOST,IP:127.0.0.1
EOF
openssl x509 -req -in "$DIR/server.csr" -CA "$DIR/ca.crt" -CAkey "$DIR/ca.key" \
  -CAcreateserial -out "$DIR/server.crt" -days 825 -sha256 -extfile "$DIR/server.ext"
rm -f "$DIR/server.csr" "$DIR/server.ext" "$DIR/ca.srl"
chmod 600 "$DIR/ca.key" "$DIR/server.key"
echo "wrote $DIR/ca.crt ca.key server.crt server.key for $HOST"
