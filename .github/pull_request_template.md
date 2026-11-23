## Summary

<!-- What does this change do, and why? Link the issue it resolves. -->

Closes #

## How it was tested

<!-- Commands you ran and what you checked by hand. -->

- [ ] `make test`
- [ ] `make vet`
- [ ] `make web-check` (console or documentation changes)
- [ ] `make integration` (repository or migration changes)
- [ ] `make e2e` (console flows that cross the API)

## Checklist

- [ ] Tests cover the behaviour change.
- [ ] Documentation is updated, and `cd web && npm run docs:sync` was run after editing `docs/`.
- [ ] New migrations are new files; no shipped migration was edited.
- [ ] No approval, capability grant, budget or egress check is bypassed.
- [ ] New console routes are registered in `web/src/config/module-status.ts` with an honest label.
- [ ] No secrets, tokens or personal data are included.
- [ ] Screenshots are attached for visible console changes (desktop and 390 px wide).
