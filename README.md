# Disclaimer

Generative AI has been used to create this Exporter for the MOS API Endpoints.

# MOS API Prometheus Exporter

This is a small exporter written in Go that runs in a Docker Container
It polls MOS API endpoints, maps JSON fields to Prometheus metrics, and exposes them via `/metrics`.

## Features

- Small Go binary with distroless runtime image
- Built-in default MOS metric configuration
- Runtime configuration via environment variables or `.env`
- Optional override YAML for custom metric definitions
- `/metrics`, `/healthz`, `/readyz`
- Optional authentication for `/metrics`
- MOS API auth via bearer token, custom header, or Basic auth
- Support for variable lists such as disks, pools, Docker, LXC, VMs, and network interfaces

## Default Coverage

The embedded default configuration includes metrics from:

- `/system/load`
- `/system/memory`
- `/mos/system/network/interfaces`
- `/disks`
- `/pools`
- `/docker/containers/json?all=true`
- `/lxc/containers/usage`
- `/vm/machines/usage`

This covers CPU, temperatures, memory, network, disks, pools, and virtualization/container counts.

## Configuration

Required:

- `MOS_API_BASE_URL`
- `MOS_API_TOKEN`

Common optional variables:

- `MOS_INSTANCE`
- `MOS_SITE`
- `MOS_POLL_INTERVAL`
- `MOS_HTTP_TIMEOUT`
- `MOS_LISTEN_ADDR`
- `MOS_ENABLED_TARGETS`
- `MOS_EXPORTER_OVERRIDE_CONFIG`
- `MOS_TLS_INSECURE_SKIP_VERIFY`
- `MOS_METRICS_AUTH_TYPE`
- `MOS_METRICS_AUTH_USER`
- `MOS_METRICS_AUTH_PASS`
- `MOS_METRICS_AUTH_HEADER`
- `MOS_METRICS_AUTH_TOKEN`

Example Files:

- `.env.example`
- `.env.override.example`
- `config.override.example.yaml`

## Notes

- The default configuration is based on the MOS API docs at `http://<MOS-IP>/api-docs/`.
- `/system/sensors` is intentionally not covered by default because its raw JSON is host-specific.
- SMART detail data may be incomplete when disks are sleeping.
