# Fly-Brain NeuroAI: shared project workspace

Fly-Brain is a separate research idea map at [localhost:3200](http://127.0.0.1:3200). Version0.1.2 saves private project ideas in Rori's PostgreSQL database, so another authenticated browser can retrieve the same collection. It does not execute neuroscience experiments.

## Open or migrate your ideas

1. Sign in with a Rori personal token authorized for this project.
2. An empty private workspace starts empty. **Copy bundled examples** explicitly imports the demonstration ideas; their suggested progress and ratings are not measured scientific results.
3. If this browser has an older local collection, use the explicit migration action. Export it first if you want an independent backup. Browser data is never silently merged over a saved server version.
4. Edit or import ideas. Check the save indicator for the acknowledged server version. A second browser sees that version when it loads the project.

Administrators and operators can save; viewers can inspect. Making the website public publishes only bundled demonstrations. Public pages never read private browser storage, drafts or database ideas. Private workspace endpoints remain authenticated even in public website mode.

## Save failures and concurrent editing

- Saves use a version check. If another browser has changed the collection, the server returns a conflict instead of overwriting it.
- Export your preserved draft before loading the latest server version, then merge deliberately.
- Retry after an interrupted response reuses the original operation key. A previously committed save is recovered without a second revision or audit event.
- Unsaved drafts are retained in this tab's session storage under the authenticated user, organization and project scope. They are not a substitute for an acknowledged database save. Closing the tab may lose an unacknowledged draft; export important work.
- Each save retains an immutable snapshot and audit event. The initial limit is1,000ideas and256KiB per request. Provider tools or permissions cannot be granted by idea text.

## Startup and verification

Run the protected Go API with migration38, then:

```sh
FLY_BRAIN_PROJECT_ID=your_saved_project_id \
JARVIS_API_URL=http://127.0.0.1:8080 \
FLY_BRAIN_PUBLIC_URL=http://127.0.0.1:3200 \
HOST=127.0.0.1 PORT=3200 node web/fly-brain/server.mjs
```

The application does not receive a bootstrap or provider key in this command. It uses the signed-in user's HTTP-only cookie to call its configured project's typed backend endpoints. Remote connections require protected HTTPS configuration.

Run `node --test web/fly-brain/server.test.mjs` for BFF and save-controller checks. The portfolio delivery report records a real PostgreSQL acceptance using two independent browsers and an isolated, subsequently archived test project. Production image promotion and actual connectome/experiment integrations remain separate work.
