# Docker Setup Guide

This guide explains how to run NATS with the go-tasks-worker using Docker and Docker Compose.

## Prerequisites

- Docker (version 20.10+)
- Docker Compose (version 1.29+)

## Quick Start

### 1. Start NATS Server

```bash
# Navigate to the project directory
cd go-tasks-worker

# Start NATS server with Docker Compose
docker-compose up -d

# Verify NATS is running
docker-compose logs nats
```

### 2. Verify NATS is Ready

```bash
# Wait for health check to pass (this will show "healthy")
docker-compose ps

# Or check NATS monitoring API
curl http://localhost:8222/varz
```

### 3. Run Your Application

```bash
# Terminal 1: Start consumer
go run examples/simple_consumer.go

# Terminal 2: Start producer (in another terminal)
go run examples/simple_producer.go
```

### 4. Stop NATS

```bash
# Stop containers
docker-compose down

# Stop and remove volumes (WARNING: loses data!)
docker-compose down -v
```

## Configuration

### Environment Variables

Copy `.env.example` to `.env` and customize:

```bash
cp .env.example .env
```

Edit `.env`:

```
NATS_URL=nats://localhost:4222
NATS_PORT=4222
NATS_MONITOR_PORT=8222
TASKS_STREAM=tasks-stream
TASKS_KV_BUCKET=tasks-kv
MAX_WORKERS=5
BATCH_SIZE=10
```

### NATS Configuration

The `nats.conf` file defines NATS server settings:

- **JetStream**: Enabled for message persistence
- **Storage**: `/data/jetstream` (volume-mounted)
- **Memory Limit**: 1GB (configurable)
- **Disk Limit**: 10GB (configurable)
- **HTTP Monitoring**: Port 8222

#### Custom NATS Configuration

Edit `nats.conf` to customize:

```conf
jetstream {
  enabled: true
  store_dir: "/data/jetstream"
  max_mem: 2GB          # Increase memory limit
  max_file: 20GB        # Increase disk limit
  domain: "production"  # Change domain
}
```

Then restart:

```bash
docker-compose restart nats
```

## Docker Compose Services

### NATS Service

```yaml
nats:
  image: nats:latest
  ports:
    - "4222:4222"      # NATS client port
    - "8222:8222"      # HTTP monitoring API
  volumes:
    - nats-data:/data/jetstream
    - ./nats.conf:/etc/nats/nats.conf
  healthcheck:
    test: ["CMD", "curl", "-f", "http://localhost:8222/varz"]
    interval: 10s
```

**Ports:**
- `4222` — NATS client connection
- `8222` — HTTP monitoring API

**Volumes:**
- `nats-data` — Persistent JetStream storage
- `nats.conf` — Configuration file

## Monitoring

### View Logs

```bash
# Real-time logs
docker-compose logs -f nats

# Last 50 lines
docker-compose logs --tail=50 nats
```

### Access Monitoring API

```bash
# Server information
curl http://localhost:8222/varz

# Connections
curl http://localhost:8222/connz

# Subscriptions
curl http://localhost:8222/subsz

# JetStream info
curl http://localhost:8222/jsz
```

### Web UI

NATS provides a dashboard:

```bash
# View streaming metrics in real-time
nats --server=nats://localhost:4222 rtt
nats --server=nats://localhost:4222 account info
```

Install `nats` CLI:

```bash
# macOS
brew install nats-io/nats-tools/nats

# Linux
go install github.com/nats-io/natscli/nats@latest

# Windows
choco install nats-cli
```

## Advanced Usage

### Connect from Another Container

If your Go app runs in a separate container:

```yaml
# docker-compose.yml
services:
  nats:
    # ... (existing config)

  app:
    build: .
    depends_on:
      nats:
        condition: service_healthy
    environment:
      - NATS_URL=nats://nats:4222  # Use service name
    networks:
      - nats-network
```

Then use:

```go
tasker, err := util.NewTasker("nats://nats:4222", "tasks-stream", "tasks-kv")
```

### Enable Authentication

Edit `nats.conf`:

```conf
users: [
  {
    user: "admin"
    password: "secure_password_here"
    permissions: {
      publish: ">"
      subscribe: ">"
    }
  }
]
```

Then connect with:

```go
opts := nats.DefaultOptions
opts.Url = "nats://admin:secure_password_here@localhost:4222"
conn, _ := opts.Connect()
```

### Enable TLS/SSL

Generate certificates:

```bash
# Generate self-signed cert
openssl req -x509 -newkey rsa:4096 -keyout nats.key -out nats.crt -days 365 -nodes
```

Update `nats.conf`:

```conf
tls {
  cert_file: "/etc/nats/nats.crt"
  key_file: "/etc/nats/nats.key"
}
```

Update `docker-compose.yml`:

```yaml
volumes:
  - ./nats.crt:/etc/nats/nats.crt
  - ./nats.key:/etc/nats/nats.key
```

Connect with:

```go
opts := nats.DefaultOptions
opts.Url = "nats://localhost:4222"
opts.Secure = true
conn, _ := opts.Connect()
```

## Troubleshooting

### "Connection refused"

```bash
# Verify container is running
docker-compose ps

# Check logs
docker-compose logs nats

# Restart
docker-compose restart nats
```

### "JetStream not enabled"

Verify `nats.conf` includes:

```conf
jetstream {
  enabled: true
  store_dir: "/data/jetstream"
}
```

Then restart:

```bash
docker-compose restart nats
```

### "Permission denied on /data/jetstream"

```bash
# Fix volume permissions
docker-compose down
docker volume rm go-tasks-worker_nats-data
docker-compose up -d
```

### Port Already in Use

Change ports in `.env`:

```
NATS_PORT=4223
NATS_MONITOR_PORT=8223
```

Update `docker-compose.yml` to use variables or restart conflicting services.

## Production Deployment

For production, consider:

1. **Use specific NATS version** (not `latest`):
   ```yaml
   image: nats:2.10.17
   ```

2. **Add resource limits**:
   ```yaml
   resources:
     limits:
       cpus: '2'
       memory: 2G
     reservations:
       cpus: '1'
       memory: 1G
   ```

3. **Enable authentication** in `nats.conf`

4. **Setup clustering** for high availability

5. **Configure persistent storage** with proper backup strategy

6. **Add monitoring and alerting** for container health

7. **Use secrets management** for credentials (Docker Secrets, env files, etc.)

## Cleanup

### Stop Services

```bash
docker-compose stop
```

### Remove Containers

```bash
docker-compose down
```

### Remove Data (WARNING: destructive!)

```bash
docker-compose down -v
```

### Remove Everything (images, containers, volumes)

```bash
docker-compose down -v --rmi all
```

## See Also

- [NATS Documentation](https://docs.nats.io/)
- [NATS JetStream Documentation](https://docs.nats.io/nats-concepts/jetstream)
- [Docker Compose Reference](https://docs.docker.com/compose/compose-file/)
- [go-tasks-worker README](./README.md)
