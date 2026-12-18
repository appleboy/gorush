# Deployment

How to run gorush with Docker, Kubernetes, Helm, AWS Lambda and Netlify Functions.

Back to [README](../README.md).

## Contents

- [Docker Deployment](#docker-deployment)
  - [Docker Quick Start](#docker-quick-start)
  - [Docker Compose](#docker-compose)
- [Kubernetes](#kubernetes)
  - [Quick Deploy](#quick-deploy)
  - [Helm](#helm)
  - [AWS Load Balancer](#aws-load-balancer)
  - [Cleanup](#cleanup)
- [AWS Lambda](#aws-lambda)
  - [Build and Deploy](#build-and-deploy)
  - [Automated Deployment](#automated-deployment)
- [Netlify Functions](#netlify-functions)

## Docker Deployment

### Docker Quick Start

The image reads `/home/gorush/config.yml` when it exists. Android (FCM) is enabled by default, so mount a config file (or an FCM key) or the container exits on startup.

```bash
# Run with a custom config
docker run --rm -p 8088:8088 \
  -v $(pwd)/config.yml:/home/gorush/config.yml \
  appleboy/gorush

# Run in the background
docker run -d --name gorush -p 8088:8088 \
  -v $(pwd)/config.yml:/home/gorush/config.yml \
  appleboy/gorush

# Run with bearer-token authentication (recommended).
# Generate the token first so you can give it to your callers.
export GORUSH_TOKEN="$(openssl rand -hex 32)"
docker run -d --name gorush -p 8088:8088 \
  -v $(pwd)/config.yml:/home/gorush/config.yml \
  -e GORUSH_API_AUTH_TOKENS="$GORUSH_TOKEN" \
  appleboy/gorush
```

### Docker Compose

```yaml
services:
  gorush:
    image: appleboy/gorush
    ports:
      - "8088:8088"
    volumes:
      - ./config.yml:/home/gorush/config.yml
    environment:
      # Set GORUSH_API_AUTH_TOKENS in your shell or a .env file to enable auth
      - GORUSH_API_AUTH_TOKENS=${GORUSH_API_AUTH_TOKENS:-}
      # Use the redis service below for the queue and the stats store
      - GORUSH_QUEUE_ENGINE=redis
      - GORUSH_QUEUE_REDIS_ADDR=redis:6379
      - GORUSH_STAT_ENGINE=redis
      - GORUSH_STAT_REDIS_ADDR=redis:6379
    depends_on:
      - redis
  redis:
    image: redis:alpine
    # No published port: only gorush needs to reach Redis.
```

## Kubernetes

### Quick Deploy

```bash
# Create namespace and config
kubectl create -f k8s/gorush-namespace.yaml
kubectl create -f k8s/gorush-configmap.yaml

# Create the API token Secret (recommended, enables bearer-token auth)
kubectl -n gorush create secret generic gorush-auth \
  --from-literal=tokens="$(openssl rand -hex 32)"

# Deploy Redis (optional, for queue/stats)
kubectl create -f k8s/gorush-redis-deployment.yaml
kubectl create -f k8s/gorush-redis-service.yaml

# Deploy Gorush
kubectl create -f k8s/gorush-deployment.yaml
kubectl create -f k8s/gorush-service.yaml
```

If the `gorush-auth` Secret does not exist, gorush starts without
authentication and logs a WARN. See [API Authentication](authentication.md).

Read the generated token back to configure your callers:

```bash
kubectl -n gorush get secret gorush-auth -o jsonpath='{.data.tokens}' | base64 -d
```

### Helm

```bash
# Chart-managed Secret (quote the --set value: zsh treats [0] as a glob)
export GORUSH_TOKEN="$(openssl rand -hex 32)"
helm install gorush ./helm/gorush --set "auth.tokens[0]=$GORUSH_TOKEN"

# Or reuse an existing Secret (key holds one token or space-separated tokens)
helm install gorush ./helm/gorush \
  --set auth.existingSecret=gorush-auth --set auth.existingSecretKey=tokens
```

### AWS Load Balancer

`k8s/gorush-service.yaml` ships with every `type:` line commented out, so the Service defaults to `ClusterIP` (reachable only inside the cluster). Uncomment the type you need in `spec` before creating it.

For an AWS ELB (classic or NLB), use a `LoadBalancer` Service:

```yaml
# k8s/gorush-service.yaml
spec:
  type: LoadBalancer
```

For an AWS ALB, use a `NodePort` Service and the ALB ingress:

```yaml
# k8s/gorush-service.yaml
spec:
  type: NodePort
```

```bash
kubectl create -f k8s/gorush-aws-alb-ingress.yaml
```

### Cleanup

```bash
kubectl delete -f k8s/
```

## AWS Lambda

### Build and Deploy

```bash
# Build Lambda binary
git clone https://github.com/appleboy/gorush.git
cd gorush
make build_linux_lambda

# Create the deployment package. The provided.al2023 runtime runs a file named bootstrap.
cp release/linux/lambda/gorush bootstrap
zip deployment.zip bootstrap

# Deploy with the AWS CLI (the function must use the provided.al2023 runtime, x86_64)
aws lambda update-function-code \
  --function-name gorush \
  --zip-file fileb://deployment.zip
```

Configure gorush on Lambda with `GORUSH_*` [environment variables](configuration.md#environment-variables), and put the function behind API Gateway or a function URL.

### Automated Deployment

Using [drone-lambda](https://github.com/appleboy/drone-lambda):

```bash
# Export AWS credentials in your shell or CI secrets; don't type them inline
drone-lambda --region us-west-2 \
  --function-name gorush \
  --source release/linux/lambda/gorush
```

## Netlify Functions

Serverless deployment without an AWS account. The repository's `netlify.toml` builds the Lambda binary and routes every request to it:

```toml
# netlify.toml
[build]
command = "make build_linux_lambda"
functions = "release/linux/lambda"

[build.environment]
GO_VERSION = "1.26.12"

[[redirects]]
from = "/*"
status = 200
to = "/.netlify/functions/gorush/:splat"
```
