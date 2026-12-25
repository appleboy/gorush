# Installation

Ways to install gorush: the install script, release binaries, package managers, building from source, and Docker.

Back to [README](../README.md).

## Recommended: Install Script

The easiest way to install gorush is using the install script:

```bash
curl -fsSL https://raw.githubusercontent.com/appleboy/gorush/master/install.sh | bash
```

This will automatically:

- Detect your OS and architecture
- Download the latest version
- Install to `~/.gorush/bin`
- Add to your PATH

### Options

```bash
# Install a specific version (replace X.Y.Z with the desired version, e.g. 1.23.0)
curl -fsSL https://raw.githubusercontent.com/appleboy/gorush/master/install.sh | VERSION=X.Y.Z bash

# Custom install directory
curl -fsSL https://raw.githubusercontent.com/appleboy/gorush/master/install.sh | INSTALL_DIR=/usr/local/bin bash

# Skip SSL verification (not recommended)
curl -fsSL https://raw.githubusercontent.com/appleboy/gorush/master/install.sh | INSECURE=1 bash
```

Put the variables after the pipe, right before `bash`: they must reach the script, not `curl`.

## Manual Download

Download the binary for your OS and architecture from the [releases page](https://github.com/appleboy/gorush/releases), make it executable, and put it on your `PATH`:

```bash
wget https://github.com/appleboy/gorush/releases/download/v1.23.0/gorush-1.23.0-linux-amd64 -O gorush
chmod +x gorush
sudo mv gorush /usr/local/bin/
```

## Package Managers

### Homebrew (macOS/Linux)

```bash
brew tap appleboy/tap
brew install gorush
```

### Go Install

```bash
# Latest stable version
go install github.com/appleboy/gorush@latest

# Development version
go install github.com/appleboy/gorush@master
```

## Build from Source

**Requirements**: [Go 1.26+](https://go.dev/dl/), [Git](http://git-scm.com/)

```bash
git clone https://github.com/appleboy/gorush.git
cd gorush
make build
# The binary is written to release/gorush
```

## Docker

Android (FCM) is enabled by default, so mount a config file or pass FCM credentials; otherwise the container exits on startup.

```bash
# With a custom config
docker run --rm -p 8088:8088 -v $(pwd)/config.yml:/home/gorush/config.yml appleboy/gorush

# With an FCM service account key only
docker run --rm -p 8088:8088 \
  -v $(pwd)/fcm-key.json:/home/gorush/fcm-key.json \
  -e GOOGLE_APPLICATION_CREDENTIALS=/home/gorush/fcm-key.json \
  appleboy/gorush
```
