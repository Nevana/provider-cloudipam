# Agent instructions

- Planned work lives in GitHub issues, not in files.
- Every issue follows the forms in `.github/ISSUE_TEMPLATE/`, also when it is
  created through the API, which skips them: a title like a Conventional Commit
  and the form's field labels as `###` headings, in the same order. Leave out
  optional sections that would be empty.
- When closing an issue, tick the criteria that were checked and say which were
  not.
- Each open issue gets exactly one `priority: high|medium|low` label (none if
  `on hold`) and milestone `next` or `backlog` (`on hold` is always `backlog`).
  Do not work on `on hold` issues unless asked.
- Name dependencies in the body (`Blocked by #11`).
- Also label each issue with its type (`bug`, `enhancement`, `documentation`)
  and `human test` when a person must check it by hand. Check `gh label list`
  first.
- Conventional Commits; one logical change per commit. Mark breaking changes
  with `!`.
- After changing `apis/` run `make generate` and commit the generated files.
- Run `make check` before pushing; run `make e2e` when a change touches API
  behaviour and a cloudipam is available. If a suite cannot run, say so; never
  claim it passed.
