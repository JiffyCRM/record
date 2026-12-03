#!/usr/bin/env bash
set -euo pipefail

echo "Installing protoc-gen-go and protoc-gen-go-grpc..."
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.1

export PATH="$PATH:$(go env GOPATH)/bin"

PROTO_DIR="api/proto/record/v1"

echo "Generating Go stubs from $PROTO_DIR/record.proto..."
protoc \
  --proto_path=api/proto \
  --proto_path=/usr/include \
  --go_out=api --go_opt=paths=source_relative \
  --go-grpc_out=api --go-grpc_opt=paths=source_relative \
  "$PROTO_DIR/record.proto"

echo "Generating Go stubs from api/proto/mcp/v1/mcp.proto..."
protoc \
  --proto_path=api/proto \
  --proto_path=/usr/include \
  --go_out=api --go_opt=paths=source_relative \
  --go-grpc_out=api --go-grpc_opt=paths=source_relative \
  api/proto/mcp/v1/mcp.proto

echo "Done. Generated stubs in api/record/v1/ and api/mcp/v1/"

echo "Done. Generated stubs in $OUT_DIR"
