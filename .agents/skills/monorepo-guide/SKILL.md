---
name: monorepo-guide
description: "Getting-started guide to the avm99963-monorepo layout, Bazel/Bzlmod setup, and common commands. Use when starting work in this repo or adding new projects or in general Bazel packages."
---

# Monorepo Guide

Personal projects monorepo built with Bazel (Bzlmod). Open-source projects live
in separate repos.

## Layout

- `services/`: Dynamic/backend services (mostly written in Go).
- `websites/sites/`: Static websites (served via `lighttpd`).
- `infra/`: Infrastructure configs (e.g., Zuul/Copybara mirrors).
- `tools/`: Shared Bazel platforms (`//tools/platforms:*`), stamping
  (`bazel_stamp_vars.sh`), and `preset.bazelrc`.
- `bzl/`: Shared Starlark rules/transitions.
- `playbooks/`, `roles/`, `.zuul.yaml`: Zuul CI.

## Build & Dependencies (Bazel + Bzlmod)

- **Build / test**: `bazel build //...` and `bazel test //...`
- **Release build (stamped + opt)**: `bazel build --config=release <target>`
- **Update Go `BUILD.bazel` files**: `bazel run //:gazelle`
- **After editing `MODULE.bazel`**: run `bazel mod deps --lockfile_mode=update
  && bazel mod tidy` (CI fails if `MODULE.bazel.lock` is stale).
- **JS dependencies**: `bazel run -- @pnpm --dir $(pwd) install`
- **Validate Renovate config**: `bazel test //:renovate_config_test`

## Conventions

- See the `bcr` skill for looking up Bazel module versions and the
  `container-images` skill for building OCI images.
