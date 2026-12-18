# gRPC Service

How to enable the gorush gRPC server and call it from a Go client.

Back to [README](../README.md).

Enable the gRPC server in the config file:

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

The service is defined in [`rpc/proto/gorush.proto`](../rpc/proto/gorush.proto). The server enables gRPC reflection, so tools such as [`grpcurl`](https://github.com/fullstorydev/grpcurl) work without the proto file:

```bash
grpcurl -plaintext \
  -d '{"platform":2,"fids":["firebase_installation_id"],"message":"Hello gRPC!"}' \
  localhost:9000 proto.Gorush/Send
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

	// Only needed when API authentication is enabled.
	ctx := metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer <token>")

	resp, err := client.Send(ctx, &proto.NotificationRequest{
		Platform: 2,
		// Android: prefer Firebase Installation IDs; registration tokens
		// (Tokens) are deprecated by Firebase but still supported.
		Fids:    []string{"firebase_installation_id"},
		Message: "Hello gRPC!",
		Title:   "Test Notification",
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Success: %v, Count: %d", resp.Success, resp.Counts)
}
```
