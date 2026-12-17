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

```bash
# Run with default config
docker run --rm -p 8088:8088 appleboy/gorush

# Run with custom config
docker run --rm -p 8088:8088 \
  -v $(pwd)/config.yml:/home/gorush/config.yml \
  appleboy/gorush

# Run in background
docker run -d --name gorush -p 8088:8088 appleboy/gorush

# Run with bearer-token authentication (recommended)
docker run -d --name gorush -p 8088:8088 \
  -e GORUSH_API_AUTH_TOKENS="$(openssl rand -hex 32)" \
  appleboy/gorush
```

### Docker Compose

```yaml
version: "3"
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
  redis:
    image: redis:alpine
    ports:
      - "6379:6379"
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

### Helm

```bash
# Chart-managed Secret
helm install gorush ./helm/gorush --set auth.tokens[0]="$(openssl rand -hex 32)"

# Or reuse an existing Secret (key holds one token or space-separated tokens)
helm install gorush ./helm/gorush \
  --set auth.existingSecret=gorush-auth --set auth.existingSecretKey=tokens
```

### AWS Load Balancer

For AWS ELB:

```bash
kubectl create -f k8s/gorush-service.yaml
```

For AWS ALB, modify service type:

```yaml
# k8s/gorush-service.yaml
spec:
  type: NodePort # Change from LoadBalancer
```

Then deploy ingress:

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

# Create deployment package
zip deployment.zip release/linux/lambda/gorush

# Deploy with AWS CLI
aws lambda update-function-code \
  --function-name gorush \
  --zip-file fileb://deployment.zip
```

### Automated Deployment

Using [drone-lambda](https://github.com/appleboy/drone-lambda):

```bash
AWS_ACCESS_KEY_ID=your_key \
AWS_SECRET_ACCESS_KEY=your_secret \
drone-lambda --region us-west-2 \
  --function-name gorush \
  --source release/linux/lambda/gorush
```

## Netlify Functions

Alternative serverless deployment without AWS:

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
