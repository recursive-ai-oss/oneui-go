#!/bin/sh
# Builds main.wasm and copies the loader from the Go release that built it. Serve this folder
# with any static file server and open index.html.
set -eu
cd "$(dirname "$0")"
GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -o main.wasm .
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" wasm_exec.js
