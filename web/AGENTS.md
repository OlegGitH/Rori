# Mission Control (Next.js console)

- Checks before a change is ready: `npm run typecheck`, `npm run lint`, `npm run test:unit`, `npm run build`.
- The browser never calls the Go API directly. It uses the route handlers in `src/app/api`, which add the session
  and accept only listed paths. A new endpoint needs an entry there, not a wider pattern.
- `src/content/documentation.generated.json` is generated from `../docs`. Edit the guide, then run `npm run docs:sync`.
- `src/config/module-status.ts` tells users what each page can and cannot prove. Keep it true when behavior changes.

<!-- BEGIN:nextjs-agent-rules -->

# This is NOT the Next.js you know

This version has breaking changes — APIs, conventions, and file structure may all differ from your training data. Read the relevant guide in `node_modules/next/dist/docs/` (resolved from this file's directory; in monorepos the `next` package may not be visible from the repo root) before writing any code. Heed deprecation notices.

This block is written and re-added by `next dev` — verify at `node_modules/next/dist/server/lib/generate-agent-files.js`. Removing it from a diff only re-creates the uncommitted change; committing it with your work keeps the tree clean.

<!-- END:nextjs-agent-rules -->
