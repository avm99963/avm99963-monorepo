# simple_go_vanity

A small HTTP server for custom Go import paths (like
`gomodules.avm99963.com/foo`) that lets Go knows where to fetch the Git repo
for our packages.

## Running it

Container images are published to `ghcr.io/avm99963/simple-go-vanity`:

```sh
docker run --rm -p 8080:8080 \
  -v "$PWD/config.json:/config.json:ro" \
  -e CONFIG_PATH=/config.json \
  ghcr.io/avm99963/simple-go-vanity
```

You can also pass the config inline via `CONFIG_JSON` instead of mounting a
file.

### Environment variables

| Variable | Description | Default |
| :--- | :--- | :--- |
| `LISTEN_ADDR` | Address and port to listen on | `:8080` |
| `CONFIG_PATH` | Path to the JSON config file | — |
| `CONFIG_JSON` | Inline JSON config (use one of `CONFIG_PATH` or `CONFIG_JSON`) | — |

## Configuration

The JSON file defines an optional `host` and an ordered list of `rules` (the
first matching pattern is applied):

- `host` (optional): vanity domain (e.g. `"gomodules.avm99963.com"`). If
  omitted, the request's `Host` header is used.
- `rules`:
    - `patterns`: list of repo root paths, which can include `*` to match a
      single path segment.
        - When a request comes, any extra path segments after the pattern are
          treated as a Go subpackage.
        - When the user sends a request for a literal prefix of a multi-segment
          pattern (such as `/forks` when a rule for `forks/*` exists) return
          `404` instead of falling through to `*`.
    - `vcs` (optional): VCS type for `go-import` (defaults to `"git"`).
    - `repo` (required): repository URL template.
    - `home`, `dir`, `file` (optional): URL templates for `go-source` and
      browser redirects. If all three are set, `<meta name="go-source">` is
      emitted; browser requests to subpackages redirect to `dir`, and repo
      roots redirect to `home` (or `repo` if `home` is unset).

Supported placeholders in URL templates:

- `{path}`: the full matched repo path (e.g. `forks/parsemail`).
- `{1}`, `{2}`, ...: the 1st, 2nd, wildcard capture from the matched pattern
  (the segments with `*`).
- `{/dir}`, `{dir}`, `{file}`, `{line}`: `go-source` subpackage placeholders
  (`{/dir}` and `{dir}` are also expanded on browser redirects).

### Example

See [config.example.json](config.example.json) for a full example (the config
used for `gomodules.avm99963.com`).

## Quick commands for development

```sh
# Run the server locally with the example config (listens on :8080).
CONFIG_PATH="$PWD/services/simple_go_vanity/config.example.json" \
  bazel run //services/simple_go_vanity

# Run all tests.
bazel test //services/simple_go_vanity/...

# build release binary (ignore config to build fast binary for testing).
bazel build --config=release //services/simple_go_vanity:server

# Load container image into Docker/Podman locally and run it.
bazel run //services/simple_go_vanity:load_image
podman run --rm -p 8080:8080 \
  -v "./services/simple_go_vanity/config.example.json:/config.json:ro" \
  -e "CONFIG_PATH=/config.json" \
  docker.io/library/simple-go-vanity:latest
```
