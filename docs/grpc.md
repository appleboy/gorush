# gRPC Service

How to enable the gorush gRPC server and call it from a Go client.

Back to [README](../README.md).

Enable gRPC server for high-performance applications:

```yaml
# config.yml
grpc:
  enabled: true
  port: 9000
```

Or via environment:

```bash
GORUSH_GRPC_ENABLED=true GORUSH_GRPC_PORT=9000 gorush
```

When [API Authentication](authentication.md) is enabled, send the token in
the `authorization` metadata:

```bash
grpcurl -plaintext -H 'authorization: Bearer <token>' \
  -d '{"platform":2,"tokens":["device_token"],"message":"Hello gRPC!"}' \
  localhost:9000 proto.Gorush/Send
```

## gRPC Client Example (Go)

```go
package main

import (
    "context"
    "log"
    "github.com/appleboy/gorush/rpc/proto"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
    "google.golang.org/grpc/metadata"
)

func main() {
    conn, err := grpc.NewClient("localhost:9000", grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil {
        log.Fatal(err)
    }
    defer conn.Close()

    client := proto.NewGorushClient(conn)

    // Only needed when api.auth.tokens is configured.
    ctx := metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer <token>")

    resp, err := client.Send(ctx, &proto.NotificationRequest{
        Platform: 2,
        // Android: prefer Firebase Installation IDs; registration tokens
        // (Tokens) are deprecated by Firebase but still supported.
        Fids:     []string{"firebase_installation_id"},
        Message:  "Hello gRPC!",
        Title:    "Test Notification",
    })

    if err != nil {
        log.Fatal(err)
    }
    log.Printf("Success: %v, Count: %d", resp.Success, resp.Counts)
}
```
