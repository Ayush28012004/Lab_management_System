# Go Master PC backend

This is the replacement backend boundary for the legacy Next.js/file-store server.
It uses PostgreSQL through `pgxpool` and defines the client/admin contract in
`proto/lab/v1/lab.proto`.

## Generate protobuf code

Install `protoc`, `protoc-gen-go`, and `protoc-gen-go-grpc`, then run:

```powershell
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
Set-Location ..
.\scripts\generate-proto.ps1
```

The generated files are produced from the shared contract and should not be
edited by hand.
