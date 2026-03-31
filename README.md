# Docker to Kubernetes PVC Migration Tool

A powerful tool to migrate data from local Docker volumes to Kubernetes PersistentVolumeClaims (PVCs).

## Features

- **Two Migration Modes**:
  - `kompose`: Parses PVC definitions from local YAML files (ideal for Kompose-generated projects).
  - `existing`: Fetches and uses already existing PVCs directly from your Kubernetes cluster.
- **Intelligent Matching**: Automatically matches Docker volumes to PVCs based on naming patterns, with interactive overrides.
- **Parallel Migration**: Migrates multiple volumes concurrently to minimize downtime.
- **Atomic Safety Checks**: 
  - Validates that all target PVCs are available (not in use) before starting any data transfer.
  - Skips Docker volumes that are currently in use by active containers to prevent data corruption.
- **Clean Migration**: Automatically clears the target PVC directory before copying new data.
- **Interactive Node Selection**: Allows you to choose which Kubernetes node to run the migration on (ensures access to local Docker volumes).
- **Dry Run Support**: Preview the entire migration plan before committing any changes.

## Prerequisites

- `kubectl` configured with access to your cluster.
- Docker installed and running on the same machine where you run the tool.
- For `kompose` mode: A directory containing Kubernetes YAML files.

## Installation

```bash
git clone https://github.com/LuukBlankenstijn/docker-pvc-migration.git
cd docker-pvc-migration
go build .
```

## Usage

### Mode 1: From YAML Files (Kompose)

Use this when you have generated Kubernetes YAML files (e.g., using `kompose convert`) and want to create the PVCs and migrate data in one go.

```bash
./docker-pvc-migration --mode=kompose --namespace=my-app ./kubernetes-yaml/
```

### Mode 2: To Existing PVCs

Use this when your PVCs are already created in the cluster and you just want to migrate the data.

```bash
./docker-pvc-migration --mode=existing --namespace=my-app
```

### Common Flags

- `--execute`: Actually perform the migration. Without this flag, the tool runs in **dry-run mode**.
- `--namespace`: The Kubernetes namespace where your PVCs are located (default: `default`).
- `--mode`: Either `kompose` or `existing` (default: `kompose`).

## Safety First

⚠️  **WARNING**: 
- This tool will **DELETE ALL EXISTING DATA** in the target Kubernetes PVCs before copying the new data.
- It will **ABORT** if any of the target PVCs are currently being used by active pods.
- It will **SKIP** Docker volumes that are currently attached to running containers.

## How it Works

1. **Analysis**: The tool scans your Docker volumes and Kubernetes PVCs (or YAML files).
2. **Matching**: It tries to match volumes based on name. If it finds a `docker-compose.yml`, it uses that for better context.
3. **Validation**: It checks if any pods are using the target PVCs and if any containers are using the source volumes.
4. **Migration**: 
   - Spins up a temporary `busybox` pod on the selected node.
   - Mounts both the local Docker volume (via `hostPath`) and the Kubernetes PVC.
   - Clears the PVC and copies the data using `cp -av`.
   - Cleans up the temporary pod.

## License

MIT
