# Third-Party Notices

This project includes third-party Go modules and container base images.

The project itself is licensed under the MIT License. Third-party components remain under their respective licenses.

## Scope

This notice file covers the primary runtime and build dependencies currently used by the exporter binary defined in `./cmd/mos-exporter`.

## Go Module Dependencies

### Apache License 2.0

- `github.com/prometheus/client_golang` v1.22.0
- `github.com/prometheus/client_model` v0.6.1
- `github.com/prometheus/common` v0.62.0
- `github.com/prometheus/procfs` v0.15.1

Notes:

- These components include Apache-2.0 license text.
- Some of them also include `NOTICE` files.
- If you redistribute this project in binary or container form, keep this notice file and preserve upstream attribution and notice requirements.

### MIT License

- `github.com/beorn7/perks` v1.0.1
- `github.com/cespare/xxhash/v2` v2.3.0

### BSD-Style Licenses

- `github.com/munnerz/goautoneg` v0.0.0-20191010083416-a7dc8b61c822
- `golang.org/x/sys` v0.30.0
- `google.golang.org/protobuf` v1.36.5

### Mixed Apache-2.0 / MIT

- `gopkg.in/yaml.v3` v3.0.1

Notes:

- `gopkg.in/yaml.v3` includes both Apache-2.0 and MIT-covered parts.

## Container Base Images

The Docker build currently uses:

- `golang:1.22-alpine` for build stage
- `gcr.io/distroless/static-debian12:nonroot` for runtime stage

These images may contain their own licenses and notices separate from the Go modules listed above. If you publish container images, review and preserve any upstream image license requirements as part of your release process.

## Recommendation

For redistribution, keep the following files together:

- `LICENSE`
- `THIRD_PARTY_NOTICES.md`

If you want stricter compliance hygiene, add a `licenses/` directory with copied upstream `LICENSE` and `NOTICE` files for the dependencies listed above and include that directory in release artifacts or container images.

## Disclaimer

This file is a practical attribution and compliance aid, not legal advice. If this project is distributed commercially or in a regulated setting, a formal legal review is recommended.
