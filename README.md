# gorush

A push notification micro server using [Gin](https://github.com/gin-gonic/gin) framework written in Go (Golang) and see the [demo app](https://github.com/appleboy/flutter-gorush).

[![Run Lint and Testing](https://github.com/appleboy/gorush/actions/workflows/testing.yml/badge.svg)](https://github.com/appleboy/gorush/actions/workflows/testing.yml)
[![Trivy Security Scan](https://github.com/appleboy/gorush/actions/workflows/trivy-scan.yml/badge.svg)](https://github.com/appleboy/gorush/actions/workflows/trivy-daily-scan.yml)
[![GoDoc](https://godoc.org/github.com/appleboy/gorush?status.svg)](https://pkg.go.dev/github.com/appleboy/gorush)
[![codecov](https://codecov.io/gh/appleboy/gorush/branch/master/graph/badge.svg)](https://codecov.io/gh/appleboy/gorush)
[![Docker Pulls](https://img.shields.io/docker/pulls/appleboy/gorush.svg)](https://hub.docker.com/r/appleboy/gorush/)
[![Netlify Status](https://api.netlify.com/api/v1/badges/8ab14c9f-44fd-4d9a-8bba-f73f76d253b1/deploy-status)](https://app.netlify.com/sites/gorush/deploys)
[![Financial Contributors on Open Collective](https://opencollective.com/gorush/all/badge.svg?label=financial+contributors)](https://opencollective.com/gorush)

Gorush is a single, self-hosted server that sends push notifications to iOS (APNs), Android (FCM) and Huawei (HMS) devices. Your backend sends one JSON request over the REST API or gRPC, and gorush delivers it to each platform, retries failures, and keeps success and failure counts. It ships as a single binary or Docker image, so you can run it on a VM, in Kubernetes, or on AWS Lambda.

## Quick Start

Get started with gorush in 3 simple steps:

```bash
# 1. Download the latest binary
wget https://github.com/appleboy/gorush/releases/download/v1.23.0/gorush-1.23.0-linux-amd64 -O gorush
chmod +x gorush

# 2. Start the server (default port 8088)
./gorush

# 3. Send your first notification
curl -X POST http://localhost:8088/api/push \
  -H "Content-Type: application/json" \
  -d '{
    "notifications": [{
      "tokens": ["your_device_token"],
      "platform": 2,
      "title": "Hello World",
      "message": "Your first notification!"
    }]
  }'
```

If you enabled [API Authentication](docs/authentication.md), add `-H "Authorization: Bearer $GORUSH_TOKEN"` to the request.

## Support Platform

📱 Platform codes: `1` = iOS (APNS), `2` = Android (FCM), `3` = Huawei (HMS)

- [APNS](https://developer.apple.com/documentation/usernotifications)
- [FCM](https://firebase.google.com/)
- [HMS](https://developer.huawei.com/consumer/en/hms/)

[A live server on Netlify](https://gorush.netlify.app/) and get notification token on [Firebase Cloud Messaging web](https://fcm-demo-88b40.web.app/). You can use the token to send a notification to the device.

```bash
curl -X POST \
     -H "Content-Type: application/json" \
     -d '{
  "notifications": [
    {
      "tokens": [
        "your_device_token"
      ],
      "platform": 2,
      "title": "Test Title",
      "message": "Test Message"
    }
  ]
}' \
  https://gorush.netlify.app/api/push
```

## Features

- Support [Firebase Cloud Messaging](https://firebase.google.com/docs/cloud-messaging) using [go-fcm](https://github.com/appleboy/go-fcm) library for Android.
- Support [HTTP/2](https://http2.github.io/) Apple Push Notification Service using [apns2](https://github.com/sideshow/apns2) library.
- Support [HMS Push Service](https://developer.huawei.com/consumer/en/hms/huawei-pushkit) using [go-hms-push](https://github.com/msalihkarakasli/go-hms-push) library for Huawei Devices.
- Support [YAML](https://github.com/go-yaml/yaml) configuration.
- Support command line to send single Android or iOS notification.
- Support Web API to send push notification.
- Support [HTTP/2](https://http2.github.io/) or HTTP/1.1 protocol.
- Support notification queue and multiple workers.
- Support `/api/stat/app` show notification success and failure counts.
- Support `/api/config` show your [YAML](https://en.wikipedia.org/wiki/YAML) config.
- Support store app stat to memory, [Redis](http://redis.io/), [BoltDB](https://github.com/boltdb/bolt), [BuntDB](https://github.com/tidwall/buntdb), [LevelDB](https://github.com/syndtr/goleveldb) or [BadgerDB](https://github.com/dgraph-io/badger).
- Support `p8`, `p12` or `pem` format of iOS certificate file.
- Support `/sys/stats` show response time, status code count, etc.
- Support for HTTP, HTTPS or SOCKS5 proxy.
- Support retry send notification if server response is fail.
- Support expose [prometheus](https://prometheus.io/) metrics.
- Support install TLS certificates from [Let's Encrypt](https://letsencrypt.org/) automatically.
- Support send notification through [RPC](https://en.wikipedia.org/wiki/Remote_procedure_call) protocol, we use [gRPC](https://grpc.io/) as default framework.
- Support running in Docker, [Kubernetes](https://kubernetes.io/) or [AWS Lambda](https://aws.amazon.com/lambda) ([Native Support in Golang](https://aws.amazon.com/blogs/compute/announcing-go-support-for-aws-lambda/))
- Support graceful shutdown that workers and queue have been sent to APNs/FCM before shutdown service.
- Support different Queue as backend like [NSQ](https://nsq.io/), [NATS](https://nats.io/) or [Redis streams](https://redis.io/docs/manual/data-types/streams/), default engine is local [Channel](https://tour.golang.org/concurrency/2).

**Performance**: Average memory usage ~28MB. Supports high-throughput notification delivery with configurable workers and queue systems.

## Architecture

![gorush architecture](docs/gorush-architecture.png)

REST requests are enqueued (local channel, NSQ, NATS, or Redis) and consumed by the notify worker; gRPC requests are dispatched directly to the worker in a goroutine. The worker delivers to APNs, FCM, and HMS and records success/failure counts in the configured status storage.

## Documentation

| Topic                                        | What's inside                                                      |
| -------------------------------------------- | ------------------------------------------------------------------ |
| [Installation](docs/installation.md)         | Install script, binaries, Homebrew, `go install`, source, Docker   |
| [Configuration](docs/configuration.md)       | Basic and full YAML configuration                                  |
| [Command Line Usage](docs/cli.md)            | Starting the server, sending from the CLI, all CLI options         |
| [Web API](docs/api.md)                       | Endpoints, examples, statistics, request parameters, response body |
| [iOS Example](docs/platforms/ios.md)         | APNS request examples                                              |
| [Android Example](docs/platforms/android.md) | FCM request examples, FID targeting, migrating to `fids`           |
| [Huawei Example](docs/platforms/huawei.md)   | HMS request examples                                               |
| [gRPC Service](docs/grpc.md)                 | Enabling gRPC and a Go client example                              |
| [API Authentication](docs/authentication.md) | Static bearer tokens, Prometheus scraping, OAuth 2.0 summary       |
| [OAuth 2.0 Guide](docs/oauth.md)             | Full JWT access token guide with IdP examples                      |
| [Deployment](docs/deployment.md)             | Docker, Docker Compose, Kubernetes, Helm, AWS Lambda, Netlify      |
| [FAQ](docs/faq.md)                           | Common issues, performance tips, security best practices           |

## License

Copyright 2026 Bo-Yi Wu [@appleboy](https://github.com/appleboy).

Licensed under the MIT License.
