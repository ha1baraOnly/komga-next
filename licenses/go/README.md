# Go dependency notices

This directory records license and copyright materials for the Go application binary. Original module and toolchain files are copied byte-for-byte from the selected module cache or Go 1.26.6 distribution; supplemental upstream files are copied from the pinned public revisions identified below.

## Scope and reproduction

- Entry point: `./cmd/komga`. Targets: `linux/amd64` and `linux/arm64`, with `CGO_ENABLED=0` and build tags `go_json,embed_ui`.
- Selection: `GOOS=linux GOARCH=<arch> CGO_ENABLED=0 go list -deps -json -tags=go_json,embed_ui ./cmd/komga`, using Go 1.26.6, the project `go.mod` and its resolved module cache. An overlay supplied a temporary `webui/dist/index.html` because the frontend bundle had not yet been built; it does not change Go imports. Each list completed without package errors.
- Both targets select 100 third-party modules. [packages.tsv](packages.tsv) records every listed package, its owner and its selected architecture. A listed dependency can be eliminated by the Go linker; this inventory intentionally covers the full package graph.
- For each selected module, files whose names contain `LICENSE`, `LICENCE`, `COPYING`, `NOTICE`, `COPYRIGHT`, `PATENTS` or `AUTHORS` are included from the module root, selected package directories and their ancestors. Source and shell code files are excluded from this filename search. Paths and versions come from `go list`, not inferred from repository names. Exact module-cache paths and download mirrors are machine-specific and are not asserted here.
- Go toolchain root notices, notices in selected standard-library package directories and their ancestors, and notices for selected Go standard-library vendor packages are also included. The vendored dependency versions are from `src/vendor/modules.txt` in that Go distribution.
- Some selected sources contain complete third-party notices in comments; their unmodified comment headers are included separately below. This is not a claim that every third-party copyright in every source file has been independently audited.
- [source-copyrights.tsv](source-copyrights.tsv) records selected module source lines that mention a copyright and a year or named author within the first 60 lines. It is a search aid, not a complete inventory of all source-level notices; backslashes and tabs in source text are escaped.
- Frontend dependencies, runtime image packages, build-only tools and dependencies used only by tests are outside this inventory.

## Source notices requiring attention

- Every selected third-party module has a module-root license file in the local cache; no such file was missing. License identifiers are not inferred from filenames, and the copied texts govern the applicable terms.
- `go.yaml.in/yaml/v3` identifies Apache License 2.0 but its `LICENSE` gives a URL and abbreviated Apache notice rather than the complete Apache text. A complete unmodified copy from the selected `github.com/prometheus/client_golang` module is available in its [LICENSE](modules/github.com/prometheus/client_golang@v1.23.2/LICENSE); the yaml module’s own LICENSE, NOTICE and libyaml source header are also included.
- `github.com/klauspost/compress` selected `fse` and `zstd` source files say they are based on work by Yann Collet under a BSD license. The module-root LICENSE does not name Yann Collet. Upstream notices whose provenance and historical context can be checked are provided below; the exact upstream revision used by each copied implementation has not been established.
- The `github.com/gin-gonic/gin` selected files `path.go` and `tree.go` explicitly point to the `julienschmidt/httprouter` BSD license; the Gin module's root license is MIT. The referenced upstream BSD notice is provided below.

## Supplemental upstream notices

These files are supplemental to the module-cache files and are not claimed to be modules in the application dependency graph. The linked source URLs identify the exact public revisions from which each unchanged notice was retrieved.

- [FiniteStateEntropy LICENSE](upstream/Cyan4973/FiniteStateEntropy/f7a8382d07c097059f5c83bd7fcd3a38f43054ca/LICENSE), [upstream source at commit `f7a8382d07c097059f5c83bd7fcd3a38f43054ca`](https://github.com/Cyan4973/FiniteStateEntropy/blob/f7a8382d07c097059f5c83bd7fcd3a38f43054ca/LICENSE): the copyright holder and year match the selected `fse` source header; the module's `fse/README.md` references this project.
- [Zstandard LICENSE](upstream/facebook/zstd/4ded9e591cbed57c54fc8f7a50412af5980e23a7/LICENSE), [upstream source at commit `4ded9e591cbed57c54fc8f7a50412af5980e23a7`](https://github.com/facebook/zstd/blob/4ded9e591cbed57c54fc8f7a50412af5980e23a7/LICENSE): the module's `fse/README.md` identifies Zstandard as an implementation of FSE, and its zstd sources reference work by Yann Collet. This historical license predates 2019; it does not by itself establish which upstream revision was used.
- [httprouter LICENSE](upstream/julienschmidt/httprouter/21a0ca1f7c060b1e886398e1cba0ebd595750cd5/LICENSE), [upstream source at commit `21a0ca1f7c060b1e886398e1cba0ebd595750cd5`](https://github.com/julienschmidt/httprouter/blob/21a0ca1f7c060b1e886398e1cba0ebd595750cd5/LICENSE): the source files name this repository and copyright holder directly; the pinned notice predates the selected Gin release.

## Go 1.26.6 distribution

Source: the Go 1.26.6 `GOROOT`, including selected standard-library package ancestors. `src/crypto/internal/boring/LICENSE` also describes a conditional BoringSSL build; its presence here does not imply that `GOEXPERIMENT=boringcrypto` was enabled.

- [toolchain/go1.26.6/LICENSE](toolchain/go1.26.6/LICENSE)
- [toolchain/go1.26.6/PATENTS](toolchain/go1.26.6/PATENTS)
- [toolchain/go1.26.6/src/crypto/internal/boring/LICENSE](toolchain/go1.26.6/src/crypto/internal/boring/LICENSE)
- [toolchain/go1.26.6/src/vendor/golang.org/x/crypto/LICENSE](toolchain/go1.26.6/src/vendor/golang.org/x/crypto/LICENSE)
- [toolchain/go1.26.6/src/vendor/golang.org/x/crypto/PATENTS](toolchain/go1.26.6/src/vendor/golang.org/x/crypto/PATENTS)
- [toolchain/go1.26.6/src/vendor/golang.org/x/net/LICENSE](toolchain/go1.26.6/src/vendor/golang.org/x/net/LICENSE)
- [toolchain/go1.26.6/src/vendor/golang.org/x/net/PATENTS](toolchain/go1.26.6/src/vendor/golang.org/x/net/PATENTS)
- [toolchain/go1.26.6/src/vendor/golang.org/x/sys/LICENSE](toolchain/go1.26.6/src/vendor/golang.org/x/sys/LICENSE)
- [toolchain/go1.26.6/src/vendor/golang.org/x/sys/PATENTS](toolchain/go1.26.6/src/vendor/golang.org/x/sys/PATENTS)
- [toolchain/go1.26.6/src/vendor/golang.org/x/text/LICENSE](toolchain/go1.26.6/src/vendor/golang.org/x/text/LICENSE)
- [toolchain/go1.26.6/src/vendor/golang.org/x/text/PATENTS](toolchain/go1.26.6/src/vendor/golang.org/x/text/PATENTS)

### Go standard-library vendor modules

| Module | Vendored version | Targets | Notices |
| --- | --- | --- | --- |
| `golang.org/x/crypto` | `v0.46.1-0.20251210140736-7dacc380ba00` | amd64, arm64 | [toolchain/go1.26.6/src/vendor/golang.org/x/crypto/LICENSE](toolchain/go1.26.6/src/vendor/golang.org/x/crypto/LICENSE), [toolchain/go1.26.6/src/vendor/golang.org/x/crypto/PATENTS](toolchain/go1.26.6/src/vendor/golang.org/x/crypto/PATENTS) |
| `golang.org/x/net` | `v0.47.1-0.20260731170545-cb1d721f7fb3` | amd64, arm64 | [toolchain/go1.26.6/src/vendor/golang.org/x/net/LICENSE](toolchain/go1.26.6/src/vendor/golang.org/x/net/LICENSE), [toolchain/go1.26.6/src/vendor/golang.org/x/net/PATENTS](toolchain/go1.26.6/src/vendor/golang.org/x/net/PATENTS) |
| `golang.org/x/sys` | `v0.39.0` | amd64 | [toolchain/go1.26.6/src/vendor/golang.org/x/sys/LICENSE](toolchain/go1.26.6/src/vendor/golang.org/x/sys/LICENSE), [toolchain/go1.26.6/src/vendor/golang.org/x/sys/PATENTS](toolchain/go1.26.6/src/vendor/golang.org/x/sys/PATENTS) |
| `golang.org/x/text` | `v0.32.0` | amd64, arm64 | [toolchain/go1.26.6/src/vendor/golang.org/x/text/LICENSE](toolchain/go1.26.6/src/vendor/golang.org/x/text/LICENSE), [toolchain/go1.26.6/src/vendor/golang.org/x/text/PATENTS](toolchain/go1.26.6/src/vendor/golang.org/x/text/PATENTS) |

## Notices embedded in selected source headers

Each excerpt is the original comment header from the named source file; the trailing Go code is omitted.

| Selected module | Source file | Original header |
| --- | --- | --- |
| `github.com/gin-gonic/gin@v1.11.0` | `path.go` | [source-headers/github.com/gin-gonic/gin@v1.11.0/path.go.txt](source-headers/github.com/gin-gonic/gin@v1.11.0/path.go.txt) |
| `github.com/gin-gonic/gin@v1.11.0` | `tree.go` | [source-headers/github.com/gin-gonic/gin@v1.11.0/tree.go.txt](source-headers/github.com/gin-gonic/gin@v1.11.0/tree.go.txt) |
| `github.com/goccy/go-json@v0.10.5` | `internal/encoder/int.go` | [source-headers/github.com/goccy/go-json@v0.10.5/internal/encoder/int.go.txt](source-headers/github.com/goccy/go-json@v0.10.5/internal/encoder/int.go.txt) |
| `github.com/goccy/go-json@v0.10.5` | `internal/encoder/string.go` | [source-headers/github.com/goccy/go-json@v0.10.5/internal/encoder/string.go.txt](source-headers/github.com/goccy/go-json@v0.10.5/internal/encoder/string.go.txt) |
| `github.com/prometheus/client_golang@v1.23.2` | `prometheus/internal/almost_equal.go` | [source-headers/github.com/prometheus/client_golang@v1.23.2/prometheus/internal/almost_equal.go.txt](source-headers/github.com/prometheus/client_golang@v1.23.2/prometheus/internal/almost_equal.go.txt) |
| `go.yaml.in/yaml/v3@v3.0.4` | `apic.go` | [source-headers/go.yaml.in/yaml/v3@v3.0.4/apic.go.txt](source-headers/go.yaml.in/yaml/v3@v3.0.4/apic.go.txt) |
| `google.golang.org/protobuf@v1.36.10` | `types/known/timestamppb/timestamp.pb.go` | [source-headers/google.golang.org/protobuf@v1.36.10/types/known/timestamppb/timestamp.pb.go.txt](source-headers/google.golang.org/protobuf@v1.36.10/types/known/timestamppb/timestamp.pb.go.txt) |
| `modernc.org/libc@v1.66.3` | `int128.go` | [source-headers/modernc.org/libc@v1.66.3/int128.go.txt](source-headers/modernc.org/libc@v1.66.3/int128.go.txt) |
| `github.com/klauspost/compress@v1.18.0` | `fse/bitreader.go` | [source-headers/github.com/klauspost/compress@v1.18.0/fse/bitreader.go.txt](source-headers/github.com/klauspost/compress@v1.18.0/fse/bitreader.go.txt) |
| `github.com/klauspost/compress@v1.18.0` | `zstd/blockdec.go` | [source-headers/github.com/klauspost/compress@v1.18.0/zstd/blockdec.go.txt](source-headers/github.com/klauspost/compress@v1.18.0/zstd/blockdec.go.txt) |
| `go.uber.org/multierr@v1.11.0` | `error.go` | [source-headers/go.uber.org/multierr@v1.11.0/error.go.txt](source-headers/go.uber.org/multierr@v1.11.0/error.go.txt) |
| `go.uber.org/zap@v1.27.0` | `array.go` | [source-headers/go.uber.org/zap@v1.27.0/array.go.txt](source-headers/go.uber.org/zap@v1.27.0/array.go.txt) |
| `go.uber.org/zap@v1.27.0` | `error.go` | [source-headers/go.uber.org/zap@v1.27.0/error.go.txt](source-headers/go.uber.org/zap@v1.27.0/error.go.txt) |
| `go.uber.org/zap@v1.27.0` | `internal/level_enabler.go` | [source-headers/go.uber.org/zap@v1.27.0/internal/level_enabler.go.txt](source-headers/go.uber.org/zap@v1.27.0/internal/level_enabler.go.txt) |
| `go.uber.org/zap@v1.27.0` | `internal/pool/pool.go` | [source-headers/go.uber.org/zap@v1.27.0/internal/pool/pool.go.txt](source-headers/go.uber.org/zap@v1.27.0/internal/pool/pool.go.txt) |
| `go.uber.org/zap@v1.27.0` | `sink.go` | [source-headers/go.uber.org/zap@v1.27.0/sink.go.txt](source-headers/go.uber.org/zap@v1.27.0/sink.go.txt) |
| `go.uber.org/zap@v1.27.0` | `zapcore/buffered_write_syncer.go` | [source-headers/go.uber.org/zap@v1.27.0/zapcore/buffered_write_syncer.go.txt](source-headers/go.uber.org/zap@v1.27.0/zapcore/buffered_write_syncer.go.txt) |
| `go.uber.org/zap@v1.27.0` | `zapcore/increase_level.go` | [source-headers/go.uber.org/zap@v1.27.0/zapcore/increase_level.go.txt](source-headers/go.uber.org/zap@v1.27.0/zapcore/increase_level.go.txt) |

## Third-party modules

The source for each row is the Go module cache entry selected by `go list` for the stated module path and version. Notice paths are relative to this directory.

| Module | Version | Targets | Original notices |
| --- | --- | --- | --- |
| `github.com/KyleBanks/depth` | `v1.2.1` | amd64, arm64 | [modules/github.com/KyleBanks/depth@v1.2.1/LICENSE](modules/github.com/KyleBanks/depth@v1.2.1/LICENSE) |
| `github.com/andybalholm/brotli` | `v1.2.0` | amd64, arm64 | [modules/github.com/andybalholm/brotli@v1.2.0/LICENSE](modules/github.com/andybalholm/brotli@v1.2.0/LICENSE) |
| `github.com/beorn7/perks` | `v1.0.1` | amd64, arm64 | [modules/github.com/beorn7/perks@v1.0.1/LICENSE](modules/github.com/beorn7/perks@v1.0.1/LICENSE) |
| `github.com/bodgit/plumbing` | `v1.3.0` | amd64, arm64 | [modules/github.com/bodgit/plumbing@v1.3.0/LICENSE](modules/github.com/bodgit/plumbing@v1.3.0/LICENSE) |
| `github.com/bodgit/sevenzip` | `v1.6.1` | amd64, arm64 | [modules/github.com/bodgit/sevenzip@v1.6.1/LICENSE](modules/github.com/bodgit/sevenzip@v1.6.1/LICENSE) |
| `github.com/bodgit/windows` | `v1.0.1` | amd64, arm64 | [modules/github.com/bodgit/windows@v1.0.1/LICENSE](modules/github.com/bodgit/windows@v1.0.1/LICENSE) |
| `github.com/cespare/xxhash/v2` | `v2.3.0` | amd64, arm64 | [modules/github.com/cespare/xxhash/v2@v2.3.0/LICENSE.txt](modules/github.com/cespare/xxhash/v2@v2.3.0/LICENSE.txt) |
| `github.com/clipperhouse/uax29/v2` | `v2.2.0` | amd64, arm64 | [modules/github.com/clipperhouse/uax29/v2@v2.2.0/LICENSE](modules/github.com/clipperhouse/uax29/v2@v2.2.0/LICENSE) |
| `github.com/coreos/go-oidc/v3` | `v3.16.0` | amd64, arm64 | [modules/github.com/coreos/go-oidc/v3@v3.16.0/LICENSE](modules/github.com/coreos/go-oidc/v3@v3.16.0/LICENSE), [modules/github.com/coreos/go-oidc/v3@v3.16.0/NOTICE](modules/github.com/coreos/go-oidc/v3@v3.16.0/NOTICE) |
| `github.com/dustin/go-humanize` | `v1.0.1` | amd64, arm64 | [modules/github.com/dustin/go-humanize@v1.0.1/LICENSE](modules/github.com/dustin/go-humanize@v1.0.1/LICENSE) |
| `github.com/gabriel-vasile/mimetype` | `v1.4.11` | amd64, arm64 | [modules/github.com/gabriel-vasile/mimetype@v1.4.11/LICENSE](modules/github.com/gabriel-vasile/mimetype@v1.4.11/LICENSE) |
| `github.com/gin-contrib/sse` | `v1.1.0` | amd64, arm64 | [modules/github.com/gin-contrib/sse@v1.1.0/LICENSE](modules/github.com/gin-contrib/sse@v1.1.0/LICENSE) |
| `github.com/gin-gonic/gin` | `v1.11.0` | amd64, arm64 | [modules/github.com/gin-gonic/gin@v1.11.0/AUTHORS.md](modules/github.com/gin-gonic/gin@v1.11.0/AUTHORS.md), [modules/github.com/gin-gonic/gin@v1.11.0/LICENSE](modules/github.com/gin-gonic/gin@v1.11.0/LICENSE) |
| `github.com/go-jose/go-jose/v4` | `v4.1.3` | amd64, arm64 | [modules/github.com/go-jose/go-jose/v4@v4.1.3/LICENSE](modules/github.com/go-jose/go-jose/v4@v4.1.3/LICENSE), [modules/github.com/go-jose/go-jose/v4@v4.1.3/json/LICENSE](modules/github.com/go-jose/go-jose/v4@v4.1.3/json/LICENSE) |
| `github.com/go-logr/logr` | `v1.4.3` | amd64, arm64 | [modules/github.com/go-logr/logr@v1.4.3/LICENSE](modules/github.com/go-logr/logr@v1.4.3/LICENSE) |
| `github.com/go-logr/stdr` | `v1.2.2` | amd64, arm64 | [modules/github.com/go-logr/stdr@v1.2.2/LICENSE](modules/github.com/go-logr/stdr@v1.2.2/LICENSE) |
| `github.com/go-openapi/jsonpointer` | `v0.22.3` | amd64, arm64 | [modules/github.com/go-openapi/jsonpointer@v0.22.3/LICENSE](modules/github.com/go-openapi/jsonpointer@v0.22.3/LICENSE), [modules/github.com/go-openapi/jsonpointer@v0.22.3/NOTICE](modules/github.com/go-openapi/jsonpointer@v0.22.3/NOTICE) |
| `github.com/go-openapi/jsonreference` | `v0.21.3` | amd64, arm64 | [modules/github.com/go-openapi/jsonreference@v0.21.3/LICENSE](modules/github.com/go-openapi/jsonreference@v0.21.3/LICENSE), [modules/github.com/go-openapi/jsonreference@v0.21.3/NOTICE](modules/github.com/go-openapi/jsonreference@v0.21.3/NOTICE) |
| `github.com/go-openapi/spec` | `v0.22.1` | amd64, arm64 | [modules/github.com/go-openapi/spec@v0.22.1/LICENSE](modules/github.com/go-openapi/spec@v0.22.1/LICENSE) |
| `github.com/go-openapi/swag/conv` | `v0.25.4` | amd64, arm64 | [modules/github.com/go-openapi/swag/conv@v0.25.4/LICENSE](modules/github.com/go-openapi/swag/conv@v0.25.4/LICENSE) |
| `github.com/go-openapi/swag/jsonname` | `v0.25.4` | amd64, arm64 | [modules/github.com/go-openapi/swag/jsonname@v0.25.4/LICENSE](modules/github.com/go-openapi/swag/jsonname@v0.25.4/LICENSE) |
| `github.com/go-openapi/swag/jsonutils` | `v0.25.4` | amd64, arm64 | [modules/github.com/go-openapi/swag/jsonutils@v0.25.4/LICENSE](modules/github.com/go-openapi/swag/jsonutils@v0.25.4/LICENSE) |
| `github.com/go-openapi/swag/loading` | `v0.25.4` | amd64, arm64 | [modules/github.com/go-openapi/swag/loading@v0.25.4/LICENSE](modules/github.com/go-openapi/swag/loading@v0.25.4/LICENSE) |
| `github.com/go-openapi/swag/stringutils` | `v0.25.4` | amd64, arm64 | [modules/github.com/go-openapi/swag/stringutils@v0.25.4/LICENSE](modules/github.com/go-openapi/swag/stringutils@v0.25.4/LICENSE) |
| `github.com/go-openapi/swag/typeutils` | `v0.25.4` | amd64, arm64 | [modules/github.com/go-openapi/swag/typeutils@v0.25.4/LICENSE](modules/github.com/go-openapi/swag/typeutils@v0.25.4/LICENSE) |
| `github.com/go-openapi/swag/yamlutils` | `v0.25.4` | amd64, arm64 | [modules/github.com/go-openapi/swag/yamlutils@v0.25.4/LICENSE](modules/github.com/go-openapi/swag/yamlutils@v0.25.4/LICENSE) |
| `github.com/go-playground/locales` | `v0.14.1` | amd64, arm64 | [modules/github.com/go-playground/locales@v0.14.1/LICENSE](modules/github.com/go-playground/locales@v0.14.1/LICENSE) |
| `github.com/go-playground/universal-translator` | `v0.18.1` | amd64, arm64 | [modules/github.com/go-playground/universal-translator@v0.18.1/LICENSE](modules/github.com/go-playground/universal-translator@v0.18.1/LICENSE) |
| `github.com/go-playground/validator/v10` | `v10.28.0` | amd64, arm64 | [modules/github.com/go-playground/validator/v10@v10.28.0/LICENSE](modules/github.com/go-playground/validator/v10@v10.28.0/LICENSE) |
| `github.com/goccy/go-json` | `v0.10.5` | amd64, arm64 | [modules/github.com/goccy/go-json@v0.10.5/LICENSE](modules/github.com/goccy/go-json@v0.10.5/LICENSE) |
| `github.com/goccy/go-yaml` | `v1.19.0` | amd64, arm64 | [modules/github.com/goccy/go-yaml@v1.19.0/LICENSE](modules/github.com/goccy/go-yaml@v1.19.0/LICENSE) |
| `github.com/golang-jwt/jwt/v5` | `v5.3.0` | amd64, arm64 | [modules/github.com/golang-jwt/jwt/v5@v5.3.0/LICENSE](modules/github.com/golang-jwt/jwt/v5@v5.3.0/LICENSE) |
| `github.com/google/uuid` | `v1.6.0` | amd64, arm64 | [modules/github.com/google/uuid@v1.6.0/LICENSE](modules/github.com/google/uuid@v1.6.0/LICENSE) |
| `github.com/hashicorp/golang-lru/v2` | `v2.0.7` | amd64, arm64 | [modules/github.com/hashicorp/golang-lru/v2@v2.0.7/LICENSE](modules/github.com/hashicorp/golang-lru/v2@v2.0.7/LICENSE), [modules/github.com/hashicorp/golang-lru/v2@v2.0.7/simplelru/LICENSE_list](modules/github.com/hashicorp/golang-lru/v2@v2.0.7/simplelru/LICENSE_list) |
| `github.com/hhrutter/lzw` | `v1.0.0` | amd64, arm64 | [modules/github.com/hhrutter/lzw@v1.0.0/LICENSE](modules/github.com/hhrutter/lzw@v1.0.0/LICENSE) |
| `github.com/hhrutter/pkcs7` | `v0.2.0` | amd64, arm64 | [modules/github.com/hhrutter/pkcs7@v0.2.0/LICENSE](modules/github.com/hhrutter/pkcs7@v0.2.0/LICENSE) |
| `github.com/hhrutter/tiff` | `v1.0.2` | amd64, arm64 | [modules/github.com/hhrutter/tiff@v1.0.2/LICENSE](modules/github.com/hhrutter/tiff@v1.0.2/LICENSE) |
| `github.com/jackc/pgpassfile` | `v1.0.0` | amd64, arm64 | [modules/github.com/jackc/pgpassfile@v1.0.0/LICENSE](modules/github.com/jackc/pgpassfile@v1.0.0/LICENSE) |
| `github.com/jackc/pgservicefile` | `v0.0.0-20240606120523-5a60cdf6a761` | amd64, arm64 | [modules/github.com/jackc/pgservicefile@v0.0.0-20240606120523-5a60cdf6a761/LICENSE](modules/github.com/jackc/pgservicefile@v0.0.0-20240606120523-5a60cdf6a761/LICENSE) |
| `github.com/jackc/pgx/v5` | `v5.7.6` | amd64, arm64 | [modules/github.com/jackc/pgx/v5@v5.7.6/LICENSE](modules/github.com/jackc/pgx/v5@v5.7.6/LICENSE) |
| `github.com/jackc/puddle/v2` | `v2.2.2` | amd64, arm64 | [modules/github.com/jackc/puddle/v2@v2.2.2/LICENSE](modules/github.com/jackc/puddle/v2@v2.2.2/LICENSE) |
| `github.com/jmoiron/sqlx` | `v1.4.0` | amd64, arm64 | [modules/github.com/jmoiron/sqlx@v1.4.0/LICENSE](modules/github.com/jmoiron/sqlx@v1.4.0/LICENSE) |
| `github.com/joho/godotenv` | `v1.5.1` | amd64, arm64 | [modules/github.com/joho/godotenv@v1.5.1/LICENCE](modules/github.com/joho/godotenv@v1.5.1/LICENCE) |
| `github.com/klauspost/compress` | `v1.18.0` | amd64, arm64 | [modules/github.com/klauspost/compress@v1.18.0/LICENSE](modules/github.com/klauspost/compress@v1.18.0/LICENSE), [modules/github.com/klauspost/compress@v1.18.0/internal/snapref/LICENSE](modules/github.com/klauspost/compress@v1.18.0/internal/snapref/LICENSE), [modules/github.com/klauspost/compress@v1.18.0/zstd/internal/xxhash/LICENSE.txt](modules/github.com/klauspost/compress@v1.18.0/zstd/internal/xxhash/LICENSE.txt) |
| `github.com/leodido/go-urn` | `v1.4.0` | amd64, arm64 | [modules/github.com/leodido/go-urn@v1.4.0/LICENSE](modules/github.com/leodido/go-urn@v1.4.0/LICENSE) |
| `github.com/makiuchi-d/gozxing` | `v0.1.1` | amd64, arm64 | [modules/github.com/makiuchi-d/gozxing@v0.1.1/LICENSE](modules/github.com/makiuchi-d/gozxing@v0.1.1/LICENSE) |
| `github.com/mattn/go-isatty` | `v0.0.20` | amd64, arm64 | [modules/github.com/mattn/go-isatty@v0.0.20/LICENSE](modules/github.com/mattn/go-isatty@v0.0.20/LICENSE) |
| `github.com/mattn/go-runewidth` | `v0.0.19` | amd64, arm64 | [modules/github.com/mattn/go-runewidth@v0.0.19/LICENSE](modules/github.com/mattn/go-runewidth@v0.0.19/LICENSE) |
| `github.com/mfridman/interpolate` | `v0.0.2` | amd64, arm64 | [modules/github.com/mfridman/interpolate@v0.0.2/LICENSE.txt](modules/github.com/mfridman/interpolate@v0.0.2/LICENSE.txt) |
| `github.com/munnerz/goautoneg` | `v0.0.0-20191010083416-a7dc8b61c822` | amd64, arm64 | [modules/github.com/munnerz/goautoneg@v0.0.0-20191010083416-a7dc8b61c822/LICENSE](modules/github.com/munnerz/goautoneg@v0.0.0-20191010083416-a7dc8b61c822/LICENSE) |
| `github.com/nwaples/rardecode/v2` | `v2.2.2` | amd64, arm64 | [modules/github.com/nwaples/rardecode/v2@v2.2.2/LICENSE](modules/github.com/nwaples/rardecode/v2@v2.2.2/LICENSE) |
| `github.com/pdfcpu/pdfcpu` | `v0.11.1` | amd64, arm64 | [modules/github.com/pdfcpu/pdfcpu@v0.11.1/LICENSE.txt](modules/github.com/pdfcpu/pdfcpu@v0.11.1/LICENSE.txt) |
| `github.com/pelletier/go-toml/v2` | `v2.2.4` | amd64, arm64 | [modules/github.com/pelletier/go-toml/v2@v2.2.4/LICENSE](modules/github.com/pelletier/go-toml/v2@v2.2.4/LICENSE) |
| `github.com/pierrec/lz4/v4` | `v4.1.22` | amd64, arm64 | [modules/github.com/pierrec/lz4/v4@v4.1.22/LICENSE](modules/github.com/pierrec/lz4/v4@v4.1.22/LICENSE) |
| `github.com/pkg/errors` | `v0.9.1` | amd64, arm64 | [modules/github.com/pkg/errors@v0.9.1/LICENSE](modules/github.com/pkg/errors@v0.9.1/LICENSE) |
| `github.com/pressly/goose/v3` | `v3.26.0` | amd64, arm64 | [modules/github.com/pressly/goose/v3@v3.26.0/LICENSE](modules/github.com/pressly/goose/v3@v3.26.0/LICENSE) |
| `github.com/prometheus/client_golang` | `v1.23.2` | amd64, arm64 | [modules/github.com/prometheus/client_golang@v1.23.2/LICENSE](modules/github.com/prometheus/client_golang@v1.23.2/LICENSE), [modules/github.com/prometheus/client_golang@v1.23.2/NOTICE](modules/github.com/prometheus/client_golang@v1.23.2/NOTICE), [modules/github.com/prometheus/client_golang@v1.23.2/internal/github.com/golang/gddo/LICENSE](modules/github.com/prometheus/client_golang@v1.23.2/internal/github.com/golang/gddo/LICENSE) |
| `github.com/prometheus/client_model` | `v0.6.2` | amd64, arm64 | [modules/github.com/prometheus/client_model@v0.6.2/LICENSE](modules/github.com/prometheus/client_model@v0.6.2/LICENSE), [modules/github.com/prometheus/client_model@v0.6.2/NOTICE](modules/github.com/prometheus/client_model@v0.6.2/NOTICE) |
| `github.com/prometheus/common` | `v0.67.4` | amd64, arm64 | [modules/github.com/prometheus/common@v0.67.4/LICENSE](modules/github.com/prometheus/common@v0.67.4/LICENSE), [modules/github.com/prometheus/common@v0.67.4/NOTICE](modules/github.com/prometheus/common@v0.67.4/NOTICE) |
| `github.com/prometheus/otlptranslator` | `v1.0.0` | amd64, arm64 | [modules/github.com/prometheus/otlptranslator@v1.0.0/LICENSE](modules/github.com/prometheus/otlptranslator@v1.0.0/LICENSE) |
| `github.com/prometheus/procfs` | `v0.19.2` | amd64, arm64 | [modules/github.com/prometheus/procfs@v0.19.2/LICENSE](modules/github.com/prometheus/procfs@v0.19.2/LICENSE), [modules/github.com/prometheus/procfs@v0.19.2/NOTICE](modules/github.com/prometheus/procfs@v0.19.2/NOTICE) |
| `github.com/quic-go/qpack` | `v0.6.0` | amd64, arm64 | [modules/github.com/quic-go/qpack@v0.6.0/LICENSE.md](modules/github.com/quic-go/qpack@v0.6.0/LICENSE.md) |
| `github.com/quic-go/quic-go` | `v0.57.1` | amd64, arm64 | [modules/github.com/quic-go/quic-go@v0.57.1/LICENSE](modules/github.com/quic-go/quic-go@v0.57.1/LICENSE) |
| `github.com/remyoudompheng/bigfft` | `v0.0.0-20230129092748-24d4a6f8daec` | amd64, arm64 | [modules/github.com/remyoudompheng/bigfft@v0.0.0-20230129092748-24d4a6f8daec/LICENSE](modules/github.com/remyoudompheng/bigfft@v0.0.0-20230129092748-24d4a6f8daec/LICENSE) |
| `github.com/sethvargo/go-retry` | `v0.3.0` | amd64, arm64 | [modules/github.com/sethvargo/go-retry@v0.3.0/LICENSE](modules/github.com/sethvargo/go-retry@v0.3.0/LICENSE) |
| `github.com/spf13/afero` | `v1.11.0` | amd64, arm64 | [modules/github.com/spf13/afero@v1.11.0/LICENSE.txt](modules/github.com/spf13/afero@v1.11.0/LICENSE.txt) |
| `github.com/swaggo/files` | `v1.0.1` | amd64, arm64 | [modules/github.com/swaggo/files@v1.0.1/LICENSE](modules/github.com/swaggo/files@v1.0.1/LICENSE) |
| `github.com/swaggo/gin-swagger` | `v1.6.1` | amd64, arm64 | [modules/github.com/swaggo/gin-swagger@v1.6.1/LICENSE](modules/github.com/swaggo/gin-swagger@v1.6.1/LICENSE) |
| `github.com/swaggo/swag` | `v1.16.6` | amd64, arm64 | [modules/github.com/swaggo/swag@v1.16.6/license](modules/github.com/swaggo/swag@v1.16.6/license) |
| `github.com/ugorji/go/codec` | `v1.3.1` | amd64, arm64 | [modules/github.com/ugorji/go/codec@v1.3.1/LICENSE](modules/github.com/ugorji/go/codec@v1.3.1/LICENSE) |
| `github.com/ulikunitz/xz` | `v0.5.12` | amd64, arm64 | [modules/github.com/ulikunitz/xz@v0.5.12/LICENSE](modules/github.com/ulikunitz/xz@v0.5.12/LICENSE) |
| `go.opentelemetry.io/auto/sdk` | `v1.2.1` | amd64, arm64 | [modules/go.opentelemetry.io/auto/sdk@v1.2.1/LICENSE](modules/go.opentelemetry.io/auto/sdk@v1.2.1/LICENSE) |
| `go.opentelemetry.io/otel` | `v1.39.0` | amd64, arm64 | [modules/go.opentelemetry.io/otel@v1.39.0/LICENSE](modules/go.opentelemetry.io/otel@v1.39.0/LICENSE) |
| `go.opentelemetry.io/otel/exporters/prometheus` | `v0.61.0` | amd64, arm64 | [modules/go.opentelemetry.io/otel/exporters/prometheus@v0.61.0/LICENSE](modules/go.opentelemetry.io/otel/exporters/prometheus@v0.61.0/LICENSE) |
| `go.opentelemetry.io/otel/metric` | `v1.39.0` | amd64, arm64 | [modules/go.opentelemetry.io/otel/metric@v1.39.0/LICENSE](modules/go.opentelemetry.io/otel/metric@v1.39.0/LICENSE) |
| `go.opentelemetry.io/otel/sdk` | `v1.39.0` | amd64, arm64 | [modules/go.opentelemetry.io/otel/sdk@v1.39.0/LICENSE](modules/go.opentelemetry.io/otel/sdk@v1.39.0/LICENSE) |
| `go.opentelemetry.io/otel/sdk/metric` | `v1.39.0` | amd64, arm64 | [modules/go.opentelemetry.io/otel/sdk/metric@v1.39.0/LICENSE](modules/go.opentelemetry.io/otel/sdk/metric@v1.39.0/LICENSE) |
| `go.opentelemetry.io/otel/trace` | `v1.39.0` | amd64, arm64 | [modules/go.opentelemetry.io/otel/trace@v1.39.0/LICENSE](modules/go.opentelemetry.io/otel/trace@v1.39.0/LICENSE) |
| `go.uber.org/multierr` | `v1.11.0` | amd64, arm64 | [modules/go.uber.org/multierr@v1.11.0/LICENSE.txt](modules/go.uber.org/multierr@v1.11.0/LICENSE.txt) |
| `go.uber.org/zap` | `v1.27.0` | amd64, arm64 | [modules/go.uber.org/zap@v1.27.0/LICENSE](modules/go.uber.org/zap@v1.27.0/LICENSE) |
| `go.yaml.in/yaml/v2` | `v2.4.3` | amd64, arm64 | [modules/go.yaml.in/yaml/v2@v2.4.3/LICENSE](modules/go.yaml.in/yaml/v2@v2.4.3/LICENSE), [modules/go.yaml.in/yaml/v2@v2.4.3/LICENSE.libyaml](modules/go.yaml.in/yaml/v2@v2.4.3/LICENSE.libyaml), [modules/go.yaml.in/yaml/v2@v2.4.3/NOTICE](modules/go.yaml.in/yaml/v2@v2.4.3/NOTICE) |
| `go.yaml.in/yaml/v3` | `v3.0.4` | amd64, arm64 | [modules/go.yaml.in/yaml/v3@v3.0.4/LICENSE](modules/go.yaml.in/yaml/v3@v3.0.4/LICENSE), [modules/go.yaml.in/yaml/v3@v3.0.4/NOTICE](modules/go.yaml.in/yaml/v3@v3.0.4/NOTICE) |
| `go4.org` | `v0.0.0-20200411211856-f5505b9728dd` | amd64, arm64 | [modules/go4.org@v0.0.0-20200411211856-f5505b9728dd/AUTHORS](modules/go4.org@v0.0.0-20200411211856-f5505b9728dd/AUTHORS), [modules/go4.org@v0.0.0-20200411211856-f5505b9728dd/LICENSE](modules/go4.org@v0.0.0-20200411211856-f5505b9728dd/LICENSE) |
| `golang.org/x/crypto` | `v0.45.0` | amd64, arm64 | [modules/golang.org/x/crypto@v0.45.0/LICENSE](modules/golang.org/x/crypto@v0.45.0/LICENSE), [modules/golang.org/x/crypto@v0.45.0/PATENTS](modules/golang.org/x/crypto@v0.45.0/PATENTS) |
| `golang.org/x/exp` | `v0.0.0-20250620022241-b7579e27df2b` | amd64, arm64 | [modules/golang.org/x/exp@v0.0.0-20250620022241-b7579e27df2b/LICENSE](modules/golang.org/x/exp@v0.0.0-20250620022241-b7579e27df2b/LICENSE), [modules/golang.org/x/exp@v0.0.0-20250620022241-b7579e27df2b/PATENTS](modules/golang.org/x/exp@v0.0.0-20250620022241-b7579e27df2b/PATENTS) |
| `golang.org/x/image` | `v0.33.0` | amd64, arm64 | [modules/golang.org/x/image@v0.33.0/LICENSE](modules/golang.org/x/image@v0.33.0/LICENSE), [modules/golang.org/x/image@v0.33.0/PATENTS](modules/golang.org/x/image@v0.33.0/PATENTS) |
| `golang.org/x/mod` | `v0.30.0` | amd64, arm64 | [modules/golang.org/x/mod@v0.30.0/LICENSE](modules/golang.org/x/mod@v0.30.0/LICENSE), [modules/golang.org/x/mod@v0.30.0/PATENTS](modules/golang.org/x/mod@v0.30.0/PATENTS) |
| `golang.org/x/net` | `v0.47.0` | amd64, arm64 | [modules/golang.org/x/net@v0.47.0/LICENSE](modules/golang.org/x/net@v0.47.0/LICENSE), [modules/golang.org/x/net@v0.47.0/PATENTS](modules/golang.org/x/net@v0.47.0/PATENTS) |
| `golang.org/x/oauth2` | `v0.33.0` | amd64, arm64 | [modules/golang.org/x/oauth2@v0.33.0/LICENSE](modules/golang.org/x/oauth2@v0.33.0/LICENSE) |
| `golang.org/x/sync` | `v0.18.0` | amd64, arm64 | [modules/golang.org/x/sync@v0.18.0/LICENSE](modules/golang.org/x/sync@v0.18.0/LICENSE), [modules/golang.org/x/sync@v0.18.0/PATENTS](modules/golang.org/x/sync@v0.18.0/PATENTS) |
| `golang.org/x/sys` | `v0.39.0` | amd64, arm64 | [modules/golang.org/x/sys@v0.39.0/LICENSE](modules/golang.org/x/sys@v0.39.0/LICENSE), [modules/golang.org/x/sys@v0.39.0/PATENTS](modules/golang.org/x/sys@v0.39.0/PATENTS) |
| `golang.org/x/text` | `v0.31.0` | amd64, arm64 | [modules/golang.org/x/text@v0.31.0/LICENSE](modules/golang.org/x/text@v0.31.0/LICENSE), [modules/golang.org/x/text@v0.31.0/PATENTS](modules/golang.org/x/text@v0.31.0/PATENTS) |
| `golang.org/x/tools` | `v0.39.0` | amd64, arm64 | [modules/golang.org/x/tools@v0.39.0/LICENSE](modules/golang.org/x/tools@v0.39.0/LICENSE), [modules/golang.org/x/tools@v0.39.0/PATENTS](modules/golang.org/x/tools@v0.39.0/PATENTS) |
| `golang.org/x/xerrors` | `v0.0.0-20220907171357-04be3eba64a2` | amd64, arm64 | [modules/golang.org/x/xerrors@v0.0.0-20220907171357-04be3eba64a2/LICENSE](modules/golang.org/x/xerrors@v0.0.0-20220907171357-04be3eba64a2/LICENSE), [modules/golang.org/x/xerrors@v0.0.0-20220907171357-04be3eba64a2/PATENTS](modules/golang.org/x/xerrors@v0.0.0-20220907171357-04be3eba64a2/PATENTS) |
| `google.golang.org/protobuf` | `v1.36.10` | amd64, arm64 | [modules/google.golang.org/protobuf@v1.36.10/LICENSE](modules/google.golang.org/protobuf@v1.36.10/LICENSE), [modules/google.golang.org/protobuf@v1.36.10/PATENTS](modules/google.golang.org/protobuf@v1.36.10/PATENTS) |
| `gopkg.in/yaml.v2` | `v2.4.0` | amd64, arm64 | [modules/gopkg.in/yaml.v2@v2.4.0/LICENSE](modules/gopkg.in/yaml.v2@v2.4.0/LICENSE), [modules/gopkg.in/yaml.v2@v2.4.0/LICENSE.libyaml](modules/gopkg.in/yaml.v2@v2.4.0/LICENSE.libyaml), [modules/gopkg.in/yaml.v2@v2.4.0/NOTICE](modules/gopkg.in/yaml.v2@v2.4.0/NOTICE) |
| `modernc.org/libc` | `v1.66.3` | amd64, arm64 | [modules/modernc.org/libc@v1.66.3/AUTHORS](modules/modernc.org/libc@v1.66.3/AUTHORS), [modules/modernc.org/libc@v1.66.3/COPYRIGHT-MUSL](modules/modernc.org/libc@v1.66.3/COPYRIGHT-MUSL), [modules/modernc.org/libc@v1.66.3/LICENSE](modules/modernc.org/libc@v1.66.3/LICENSE), [modules/modernc.org/libc@v1.66.3/LICENSE-GO](modules/modernc.org/libc@v1.66.3/LICENSE-GO) |
| `modernc.org/mathutil` | `v1.7.1` | amd64, arm64 | [modules/modernc.org/mathutil@v1.7.1/AUTHORS](modules/modernc.org/mathutil@v1.7.1/AUTHORS), [modules/modernc.org/mathutil@v1.7.1/LICENSE](modules/modernc.org/mathutil@v1.7.1/LICENSE) |
| `modernc.org/memory` | `v1.11.0` | amd64, arm64 | [modules/modernc.org/memory@v1.11.0/AUTHORS](modules/modernc.org/memory@v1.11.0/AUTHORS), [modules/modernc.org/memory@v1.11.0/LICENSE](modules/modernc.org/memory@v1.11.0/LICENSE), [modules/modernc.org/memory@v1.11.0/LICENSE-GO](modules/modernc.org/memory@v1.11.0/LICENSE-GO), [modules/modernc.org/memory@v1.11.0/LICENSE-LOGO](modules/modernc.org/memory@v1.11.0/LICENSE-LOGO), [modules/modernc.org/memory@v1.11.0/LICENSE-MMAP-GO](modules/modernc.org/memory@v1.11.0/LICENSE-MMAP-GO) |
| `modernc.org/sqlite` | `v1.38.2` | amd64, arm64 | [modules/modernc.org/sqlite@v1.38.2/AUTHORS](modules/modernc.org/sqlite@v1.38.2/AUTHORS), [modules/modernc.org/sqlite@v1.38.2/LICENSE](modules/modernc.org/sqlite@v1.38.2/LICENSE), [modules/modernc.org/sqlite@v1.38.2/SQLITE-LICENSE](modules/modernc.org/sqlite@v1.38.2/SQLITE-LICENSE) |
