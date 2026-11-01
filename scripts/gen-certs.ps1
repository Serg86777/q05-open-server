param(
  [string]$HostName = "q05.example.com"
)
$ErrorActionPreference = "Stop"
$Dir = Join-Path (Split-Path $PSScriptRoot -Parent) "certs"
New-Item -ItemType Directory -Force -Path $Dir | Out-Null
Push-Location $Dir
try {
  openssl genrsa -out ca.key 4096
  openssl req -x509 -new -nodes -key ca.key -sha256 -days 3650 -subj "/CN=q05-local-ca" -out ca.crt
  openssl genrsa -out server.key 2048
  openssl req -new -key server.key -subj "/CN=$HostName" -out server.csr
  @"
basicConstraints=CA:FALSE
keyUsage=digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth
subjectAltName=DNS:$HostName,IP:127.0.0.1
"@ | Set-Content -Encoding ASCII server.ext
  openssl x509 -req -in server.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out server.crt -days 825 -sha256 -extfile server.ext
  Remove-Item server.csr, server.ext, ca.srl -ErrorAction SilentlyContinue
  Write-Host "wrote certs for $HostName in $Dir"
} finally {
  Pop-Location
}
