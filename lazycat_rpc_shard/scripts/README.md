# Development Scripts

## Quick Start

### 1. Start Everything (Recommended)
```bash
./scripts/start-dev-cluster.sh
```

This will:
- Clean up any existing NATS processes
- Start Docker NATS cluster (3 nodes)
- Verify health status
- Show resource usage

Then in separate terminals:
```bash
# Terminal 2: Start RPC Server
./scripts/dev.sh rpc

# Terminal 3: Start Node Server
./scripts/dev.sh node

# Terminal 4: Monitor Resources (optional)
./scripts/monitor-resources.sh
```

### 2. Stop Everything
```bash
./scripts/cleanup-nats.sh
```

Then manually stop RPC and Node servers (Ctrl+C in their terminals).

---

## Script Reference

### `start-dev-cluster.sh`
**Purpose:** Complete setup for development cluster

**What it does:**
1. Stops all existing NATS instances (native + Docker)
2. Starts Docker NATS cluster (3 nodes)
3. Waits for health checks
4. Shows baseline resource usage

**Usage:**
```bash
./scripts/start-dev-cluster.sh
```

---

### `dev.sh`
**Purpose:** Start individual components in development mode

**Usage:**
```bash
# Start RPC Server
./scripts/dev.sh rpc

# Start Node Server
./scripts/dev.sh node
```

**Features:**
- Auto-creates `.env` from `.env.example` if missing
- Runs with `go run` for hot reloading
- Shows logs in terminal

---

### `cleanup-nats.sh`
**Purpose:** Stop all NATS instances (native + Docker)

**Usage:**
```bash
./scripts/cleanup-nats.sh
```

**What it does:**
- Stops native NATS processes (requires sudo)
- Stops and removes Docker NATS containers
- Verifies cleanup

---

### `monitor-resources.sh`
**Purpose:** Real-time resource monitoring

**Usage:**
```bash
./scripts/monitor-resources.sh
```

**Features:**
- Live CPU and memory usage
- Process status (NATS, RPC, Node)
- Alerts for high resource usage
- Alerts for duplicate NATS instances
- Updates every 3 seconds

**Press Ctrl+C to stop**

---

## Troubleshooting

### CPU Usage at 100%
**Cause:** Duplicate NATS instances running (native + Docker)

**Solution:**
```bash
./scripts/cleanup-nats.sh
./scripts/start-dev-cluster.sh
```

### "Address already in use"
**Cause:** Port conflict (another process using the port)

**Solution:**
```bash
# Check what's using the port
lsof -i :9000  # For node
lsof -i :8080  # For RPC

# Kill the process or change port in .env
```

### "Failed to connect to NATS"
**Cause:** NATS not running or wrong URL

**Solution:**
```bash
# Check NATS status
docker ps | grep nats

# Restart NATS
./scripts/start-dev-cluster.sh
```

### RPC/Node crashes immediately
**Cause:** Missing configuration or database issues

**Solution:**
```bash
# Check logs for errors
./scripts/dev.sh rpc   # Look for error messages
./scripts/dev.sh node  # Look for error messages

# Verify .env files exist
ls -la .env runtime/.env
```

---

## Development Workflow

### Daily Development
```bash
# Morning: Start cluster
./scripts/start-dev-cluster.sh

# Terminal 2: Start RPC
./scripts/dev.sh rpc

# Terminal 3: Start Node
./scripts/dev.sh node

# Terminal 4: Monitor (optional)
./scripts/monitor-resources.sh

# Evening: Stop everything
./scripts/cleanup-nats.sh
# Ctrl+C in RPC and Node terminals
```

### Testing Changes
```bash
# Make code changes
vim services/dealer.go

# Restart affected component
# Ctrl+C in terminal, then:
./scripts/dev.sh rpc  # Restarts with changes
```

---

## Resource Expectations

### Normal Operation
- **CPU:** 15-30% (idle), 40-60% (under load)
- **Memory:** 2-4 GB total
  - NATS: 300-500 MB (3 containers)
  - RPC Server: 600 MB - 1.2 GB
  - Node Server: 300-700 MB

### Warning Signs
- **CPU > 80%:** Check for duplicate NATS or infinite loops
- **Memory > 80%:** Check for memory leaks or large datasets
- **Disk I/O > 100 MB/s:** Normal during ingestion, investigate if sustained

---

## Port Reference

### NATS Cluster (Docker)
- **nats-1:** 4222 (client), 6222 (cluster), 8222 (monitoring)
- **nats-2:** 4223 (client), 6223 (cluster), 8223 (monitoring)
- **nats-3:** 4224 (client), 6224 (cluster), 8224 (monitoring)

### Application
- **RPC Server:** 8080 (HTTP), 50051 (gRPC)
- **Node Server:** 9000 (TCP)

---

## Tips

1. **Always use `start-dev-cluster.sh`** to avoid duplicate NATS instances
2. **Monitor resources** when testing ingestion or high load
3. **Check logs** if something doesn't work - errors are usually clear
4. **Use separate terminals** for each component to see logs clearly
5. **Clean up** at end of day to avoid resource leaks

---

## Quick Commands

```bash
# Status check
docker ps | grep nats
ps aux | grep -E '(rpc_server|node)' | grep -v grep

# Resource check
top -bn1 | grep "Cpu(s)"
free -h

# Port check
netstat -tuln | grep -E ':(4222|8080|9000)'

# Logs
docker logs nats-1
# RPC/Node logs are in their terminal windows
```
