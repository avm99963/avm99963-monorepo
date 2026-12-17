---
name: container-images
description: "How OCI container images are built, stamped, loaded locally, and pushed in this monorepo using rules_img."
---

# Building Container Images

Images are built declaratively in Bazel with `@rules_img` and `@rules_pkg` (no
Dockerfiles).

## Base Images

- Declare pulled bases in `MODULE.bazel` using `pull(...)` with a `#
  renovate-handled:` comment immediately above so Renovate updates digests
  (existing bases: `@distroless_base`, `@lighttpd_image`).
- Use `@distroless_base` if possible for Go binaries.
- (Discouraged, but use if necessary) If creating `scratch` images, omit `base`
  on `image_manifest` (and, if using Go, use `pure = "on"` on `go_binary` for
  static binaries).

## Standard Target Pattern

Reference examples: `services/wizzair_automation/cmd/service/BUILD.bazel`,
`websites/sites/archive.avm99963.com/server/BUILD.bazel`.

1. **Layers**: For `pkg_files`, package them with `pkg_tar` and create the
   layer with `layer_from_tar` (this is a non-ideal workaround). If you have
   individual files, you can use `image_layer`.
2. **Manifest**: `image_manifest(name = "image", base = ..., entrypoint =
   [...], layers = [...])`.
3. **Multi-arch index**: `image_index(name = "server", manifests = [":image"],
   platforms = ["//tools/platforms:linux_amd64",
   "//tools/platforms:linux_arm64"], annotations = {...})`.
   - Standard stamped OCI annotations use `tools/bazel_stamp_vars.sh` vars:
     `STABLE_REVISION` (`v0.0.{{.STABLE_REVISION}}`), `STABLE_GIT_COMMIT`
     (guarded by `STABLE_GIT_DIRTY == "clean"`), and `FORMATTED_DATE_RFC3339`.
     Please use the following annotations as a base template:
     ```
     annotations = {
         "org.opencontainers.image.title": "service_name", # We usually use the name of the root Bazel package
         "org.opencontainers.image.description": "Description for the service/website. See examples in the monorepo.",
         "org.opencontainers.image.source": "https://gerrit.avm99963.com/plugins/gitiles/avm99963-monorepo/+/HEAD/path/to/root/bazel/package/for/service",
         "org.opencontainers.image.authors": "Adrià Vilanova Martínez (avm99963)",
         "org.opencontainers.image.version": "{{if .STABLE_REVISION}}v0.0.{{.STABLE_REVISION}}{{else}}{{end}}",
         "org.opencontainers.image.revision": "{{if and .STABLE_GIT_COMMIT (eq .STABLE_GIT_DIRTY \"clean\")}}{{.STABLE_GIT_COMMIT}}{{else}}{{end}}",
         "org.opencontainers.image.created": "{{if .FORMATTED_DATE_RFC3339}}{{.FORMATTED_DATE_RFC3339}}{{end}}",
     },
     ```
4. **Local load**: `image_load(name = "load_image", image = ":image", tag =
"<name>:latest")`.
5. **Push**: `image_push` with `stamp = "enabled"` and `tag_list = ["latest",
"{{if .STABLE_REVISION}}v0.0.{{.STABLE_REVISION}}{{else}}{{end}}"]`:
   - Private registry: `docker-registry.corp.avm99963.com/<repo>`
   - Public registry (if applicable, you should prompt the user whether they
     want to publish to public registry or not): `ghcr.io/avm99963/<repo>`
   - Combine multiple pushes with `@rules_multirun` (`name = "push_all"`).

## Commands

- Build multi-arch index: `bazel build --config=release <pkg>:server`
- Load into local daemon: `bazel run <pkg>:load_image`
- Push stamped image(s): `bazel run --config=release <pkg>:push_all` (or
  `:push_image`)
