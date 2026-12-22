# Contributing

Thank you for helping to improve the Crossplane provider for cloud-ipam. Please
[open an issue](https://github.com/Nevana/provider-cloud-ipam/issues/new/choose): it is the way to report a bug,
suggest a feature or ask a question.

The project does not take pull requests from outside. Only collaborators can open them.

## A good issue

- Search the [existing issues](https://github.com/Nevana/provider-cloud-ipam/issues) first.
- One topic per issue. The forms ask for what is needed.
- For a bug: the versions, the steps, what you expected and what you got.
- For a feature: the problem you have, not only the solution you have in mind.
- Remove secrets, tokens and internal hostnames from logs and manifests.

Report vulnerabilities as described in [SECURITY.md](SECURITY.md), not in a public issue. Everyone taking part
follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## Your own changes

The [Apache License 2.0](LICENSE) lets you change the provider and publish your own version under its terms. The
sections below show how to build and test it.

## Set up

You need Go (see `go.mod`; `make` downloads that version), and Docker for `make image` and `make xpkg`.

```sh
make check      # lint, govulncheck, tests, generated files up to date
make e2e        # the provider against envtest and a real cloud-ipam (CLOUD_IPAM_URL, CLOUD_IPAM_TOKEN)
```

`make test` downloads a Kubernetes API server (envtest) and checks the CRDs' validation rules and every
manifest in `examples/` against it. Controller tests run against the in-memory server in
`internal/clients/cloudipam/fakeipam`. Behaviour that depends on the real server also needs a step in
`test/e2e`; CI runs it for every pull request and nightly against the newest cloud-ipam release.

## Layout

| Path | What |
| --- | --- |
| `apis/<group>/v1alpha1/types.go` | Parameters and observations of the managed resources (hand-written) |
| `apis/**/zz_*` | Generated: `hack/mrtypes.sh` (CRD wrappers), controller-gen (deepcopy), angryjet (method sets, reference resolvers) |
| `package/crds` | Generated CRDs |
| `internal/clients/cloudipam` | REST client: retries, If-Match, errors, client cache and server check |
| `internal/controller/mr` | Shared controller setup, connector, diff and late initialization |
| `internal/controller/<group>` | One external client per kind |

## Changing an API

1. Edit `apis/<group>/v1alpha1/types.go`, or the required parameters in `hack/mrtypes.sh`.
2. Run `make generate` and commit the generated files; CI fails when they are out of date.
3. Update the controller, its test and the example in `examples/`.
4. `v1alpha1` may change incompatibly until `v1beta1`; note breaking changes in `CHANGELOG.md`. From
   `v1beta1` on, a change needs a new API version and a conversion.

Field rules: camelCase JSON names; optional fields are pointers (unset means "not managed"); immutable fields
carry `self == oldSelf` CEL rules; required fields go into `REQ` in `hack/mrtypes.sh` so observe-only
resources do not need them; secrets never go into `spec` or `status`.

## For collaborators

- Pick or open an issue. Planned work lives there.
- One logical change per pull request and per commit; use
  [Conventional Commits](https://www.conventionalcommits.org/) for commits and the pull request title (`feat:`,
  `fix:`, `docs:`, `test:`, `ci:`, `build:`; `!` marks a breaking change).
- Add a `CHANGELOG.md` entry.
- Run `make check` before pushing.
