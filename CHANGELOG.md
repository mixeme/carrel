# Changelog

All notable changes to Carrel are documented here. Carrel is one product with
one version: the number in [`VERSION`](VERSION) at the root of this
repository, and the highest `## v` entry below. The server and the client are
built together into one binary and deployed together, so they no longer carry
versions of their own.

Entries are told apart by what they touch:

- **server** — the running instance: addresses, view models, storage, DAV;
- **client** — the screens drawn in the browser;
- **both** — the usual case, where a step spans the contract and the screens.

Numbers like `v0.0.N` in [`carrel/server/CHANGELOG.md`](carrel/server/CHANGELOG.md)
and [`carrel/client/CHANGELOG.md`](carrel/client/CHANGELOG.md) named steps of
those two modules up to `v0.4.56` and `v0.11.85`; both files are closed and
kept as an archive. This file tells consumers what to do, not what the authors
did.

## v0.5.0 — 2026-12-10

**One version for the product.** Carrel has been one program for a while —
`carrel/server/Dockerfile` builds the client into the server's binary, and
`deploy.sh` has always shipped both at once — but the two modules kept two
numbers, and every step advanced both whether or not it changed both. The
owner's decision of 10.12.2026: one number, `v0.5.0` first.

- `VERSION` at the root is the source; it now reads `0.5.0`. The file had
  declared itself the product's version since v0.2.33 and had no reader;
  now `carrel/server/scripts/deploy.sh` and `.github/workflows/image.yml`
  take the version from it instead of parsing a changelog.
- This file is where versions grow. `carrel/server/CHANGELOG.md` (last entry
  `v0.4.56`) and `carrel/client/CHANGELOG.md` (last entry `v0.11.85`) are
  closed as archives with a pointer at the top.
- The milestone rule stays as it was (docs/development.md, «Веха — минор,
  шаг — патч»), now about the product: a passed milestone raises the minor
  version in the commit that closes it and puts a git tag `vX.Y.Z`;
  `v1.0.0` is a mature working state, not earlier. Existing tags
  `server-v0.3.0`, `server-v0.4.0` and `client-v0.2.0`…`client-v0.11.0` are
  kept; they are history, not the scheme.
- `0.5.0`, not `0.4.57`: the product number must stand above the server's
  last `0.4.56`, and `1.0.0` means a mature state by the same rule. From
  here on `v0.5.N` is a step, `v0.6.0` a milestone.

### For consumers

`/about` and the rail's foot show `0.5.0` and the build commit: `version` is
now the product's. The image tag is `ghcr.io/<owner>/carrel:0.5.0`. A server
deployed from an earlier commit reports its own `0.4.N` or `0.11.N` there —
that is a build, not this version.
