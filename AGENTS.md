# Agent instructions

- Planned work lives in GitHub issues, not in files.
- Each open issue gets exactly one `priority: high|medium|low` label, its type
  (`bug`, `enhancement`, `documentation`) and `human test` when a person must
  check it by hand. Check `gh label list` first.
- Conventional Commits; one logical change per commit. Mark breaking changes with `!`.
- After changing `apis/` run `make generate` and commit the generated files.
- Run `make check` before pushing; run `make e2e` when a change touches API
  behaviour and a cloud-ipam is available. If a suite cannot run, say so; never
  claim it passed.
