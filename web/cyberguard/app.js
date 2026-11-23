/* CyberGuard site. Plain browser JavaScript; every number comes from the Rori
   API through this site's allowlisted proxy. Nothing is stored in the page. */
(() => {
  const $ = (sel, root = document) => root.querySelector(sel);
  const el = (tag, attrs = {}, children = []) => {
    const node = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (k === "class") node.className = v;
      else if (k === "text") node.textContent = v;
      else if (k === "html") node.innerHTML = v;
      else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
      else if (v !== undefined && v !== null && v !== false) node.setAttribute(k, v === true ? "" : v);
    }
    for (const child of [children].flat(Infinity)) if (child !== null && child !== undefined) node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    return node;
  };
  const words = (s) => String(s ?? "").replace(/_/g, " ");
  const when = (iso) => iso ? new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(new Date(iso)) : "never";
  const pill = (text, tone = "") => el("span", { class: `pill ${tone}`, text });
  const notice = (text, ok = false) => { const n = $("#notice"); n.textContent = text; n.className = `notice${ok ? " ok" : ""}`; n.hidden = !text; };

  async function api(path, init = {}) {
    const { optionalAuth = false, ...request } = init;
    const response = await fetch(`/api/${path}`, { ...request, cache: "no-store", headers: { ...(request.body ? { "Content-Type": "application/json" } : {}), ...request.headers } });
    const body = await response.json().catch(() => ({}));
    if (response.status === 401 && optionalAuth) return null;
    if (response.status === 401 && !path.startsWith("public")) { window.location.href = "/login"; throw new Error("Sign in to continue."); }
    if (!response.ok) throw new Error(body.error || `Request failed (${response.status})`);
    return body;
  }
  const cg = (path, init) => api(`cyberguard/${path}`, init);

  const state = { session: null, overview: null, investigations: null, failures: null, publicOnly: false, errors: {}, secret: null, refreshing: false };
  const canWrite = () => ["admin", "operator"].includes(state.session?.role);
  const ops=window.CyberOperations({el,pill,when,words,cg,act,canWrite,state,notice});
  const tabs = ["overview", "investigations", "assets", "hypotheses", "signins", "honeytokens",...ops.tabs];
  function showTab() {
    let tab = (window.location.hash || "#overview").slice(1);
    if (!tabs.includes(tab)) tab = "overview";
    if (state.publicOnly && tab !== "overview") { window.location.hash = "#overview"; return; }
    for (const name of tabs) { $(`#${name}`).hidden = name !== tab; }
    if (state.session) void ops.show(tab);
    for (const link of document.querySelectorAll(".tabs a")) { if (link.dataset.tab === tab) link.setAttribute("aria-current", "page"); else link.removeAttribute("aria-current"); }
  }
  window.addEventListener("hashchange", showTab);

  async function load() {
    try {
      state.session = await api("session", { optionalAuth: true });
      if (!state.session) {
        state.publicOnly = true;
 $("#refresh-status").textContent="Public capability map · private records require sign-in";$("#refresh").hidden=true;
        const summary = await api("public-summary");
        renderPublic(summary);
        $("#session").replaceChildren(el("a", { href: "/login", text: "Sign in" }));
        document.querySelectorAll(".tabs a").forEach((a) => { if (a.dataset.tab !== "overview") a.remove(); });
        showTab();
        return;
      }
      const form = el("form", { method: "post", action: "/logout" }, el("button", { class: "quiet", type: "submit", text: "Sign out" }));
      $("#session").replaceChildren(el("span", { text: `${state.session.name || "Signed in"} · ${state.session.role}` }), state.session.console ? el("a", { href: state.session.console, text: "Open Rori" }) : null, form);
      await refresh();
      showTab();
    } catch (error) { notice(error.message); }
  }
  async function refresh(background = false) {
    if (state.refreshing) return;
    state.refreshing = true;
    try {
      const keys = ["overview", "investigations", "failures"];
      const results = await Promise.allSettled([cg("overview"), cg("investigations"), cg("auth-failures?hours=24")]);
      for (let i=0;i<keys.length;i++) {
        if (results[i].status === "fulfilled") { state[keys[i]]=results[i].value; delete state.errors[keys[i]]; }
        else state.errors[keys[i]]=results[i].reason?.message || "Evidence unavailable";
      }
      $("#refresh-status").textContent = Object.keys(state.errors).length ? "Some records unavailable · retained data may be stale" : `${background ? "Overview checked" : "Records reloaded"} ${when(new Date().toISOString())}${background ? " · active operational view refreshes while you are not editing" : ""}`;
      if (!state.overview) { notice(state.errors.overview || "Overview unavailable"); return; }
      renderOverview();
      if (!background) { renderInvestigations(); renderAssets(); renderHypotheses(); renderSignIns(); renderHoneytokens(); }
      ops.invalidate();
      notice(Object.values(state.errors).join(" · "));
    } finally { state.refreshing = false; }
  }
  $("#refresh").addEventListener("click", () => { if (!state.publicOnly) void refresh(); });
  const timer = setInterval(() => { if (state.session && !document.hidden) void refresh(true); }, 15000);
  window.addEventListener("pagehide", () => { clearInterval(timer); state.secret=null;ops.dispose();document.querySelectorAll(".once").forEach(node=>node.replaceChildren()); });
  async function act(label, work) {
    notice("");
    try { await work(); await refresh(); if (label) notice(label, true); } catch (error) { notice(error.message); }
  }

  function renderPublic(summary) {
    const covered = summary.techniques.filter((t) => t.covered).length;
    $("#overview").replaceChildren(
      el("div", { class: "cards" }, [
        el("div", { class: "card" }, [el("p", { class: "eyebrow", text: "Rule mappings available" }), el("p", { class: "big", text: `${covered} / ${summary.techniques.length}` })]),
        el("div", { class: "card" }, [el("p", { class: "eyebrow", text: "Live state" }), el("p", { class: "big", text: "Members only" }), el("p", { class: "muted", text: "assets, findings, sign-ins and hypotheses need sign-in" })]),
      ]),
      el("div", { class: "block" }, [el("header", {}, el("h2", { text: "Detection capabilities" })), el("p", { class: "muted", text: "This project's website is public. What is shown here is the product's detection map, not this organization's records." }), techniqueTable(summary.techniques)]),
    );
  }
  function techniqueTable(techniques) {
    return el("div", { class: "scroll" }, el("table", {}, [
      el("thead", {}, el("tr", {}, [el("th", { text: "Technique" }), el("th", { text: "Tactic" }), el("th", { text: "Rule mapping" })])),
      el("tbody", {}, techniques.map((t) => el("tr", {}, [el("td", {}, [el("b", { text: t.id }), ` ${t.name}`]), el("td", { text: t.tactic }), el("td", {}, t.covered ? el("span", { class: "mono", text: (t.rules || []).join(", ") || "rule" }) : [pill("blind", "warn"), " ", t.note || "needs telemetry"])]))),
    ]));
  }
  function renderOverview() {
    const o = state.overview, open = (kind) => Object.values(o.findings[kind] || {}).reduce((sum, count) => sum + count, 0);
    const covered = o.techniques.filter((t) => t.covered).length, active = o.honeytokens.filter((h) => !h.revoked_at), trips = active.reduce((n, h) => n + h.trips, 0);
    const security = open("identity") + open("authority") + open("honeytoken");
    $("#overview").replaceChildren(
      el("div", { class: "cards" }, [
        el("div", { class: `card ${o.auth_failures_24h >= 20 ? "warn" : ""}` }, [el("p", { class: "eyebrow", text: "Refused sign-ins, 24h" }), el("p", { class: "big", text: String(o.auth_failures_24h) }), el("p", { class: "muted", text: o.unattributed_24h === undefined ? "attributed to this organization" : `${o.unattributed_24h} more not attributable to any organization` })]),
        el("div", { class: `card ${trips ? "bad" : ""}` }, [el("p", { class: "eyebrow", text: "Honeytokens" }), el("p", { class: "big", text: String(active.length) }), el("p", { class: "muted", text: trips ? `${trips} use${trips === 1 ? "" : "s"} recorded: someone copied a decoy` : "decoys planted; none used" })]),
        el("div", { class: `card ${security ? "warn" : ""}` }, [el("p", { class: "eyebrow", text: "Identity and authority findings" }), el("p", { class: "big", text: String(security) }), el("p", { class: "muted", text: `last scan ${when(o.last_scan)}` })]),
        el("div", { class: `card ${o.firewall_mode === "off" || !o.egress_enforced ? "warn" : ""}` }, [el("p", { class: "eyebrow", text: "Rori context / egress policy" }), el("p", { class: "big", text: o.firewall_mode }), el("p", { class: "muted", text: o.egress_enforced ? "egress allowlist enforced" : "egress allowlist not enforced" })]),
      ]),
      el("div", { class: "block" }, [el("header", {}, [el("h2", { text: "Detection capabilities" }), el("span", { class: "muted", text: `${covered} of ${o.techniques.length} rule mappings available; not verified protection` })]), techniqueTable(o.techniques)]),
    );
  }

  function renderInvestigations() {
    const inv = state.investigations || { tasks: [], agents: [] }, agents = inv.agents || [], tasks = inv.tasks || [];
    const select = el("select", { name: "agent_id", required: true }, [el("option", { value: "", text: agents.length ? "Choose an agent…" : "No registered agent has access to this project" }), ...agents.map((a) => el("option", { value: a.id, text: `${a.ref} · ${a.name} (${a.runtime})` }))]);
    const note = el("input", { name: "note", maxlength: "2000", placeholder: "Optional focus, e.g. the burst from 203.0.113.9" });
 const caseID=el("input",{name:"case_id",placeholder:"Optional frozen case ID"});
 const mode=el("select",{name:"mode"},[el("option",{value:"investigate",text:"Investigate observed events"}),el("option",{value:"anticipate",text:"Anticipate from evidence"})]);
    const form = el("form", { class: "form", onsubmit: (e) => { e.preventDefault(); act("Investigation assigned. The agent must claim it with its own token.", () => cg("investigations", { method: "POST", body: JSON.stringify({ agent_id: select.value, note: note.value,case_id:caseID.value,mode:mode.value,operation_key:crypto.randomUUID() }) })); } }, [
      el("label", {}, ["Alien agent", select]), el("label", { class: "wide" }, ["Focus", note]),el("label",{},["Frozen case",caseID]),el("label",{},["Mode",mode]), el("div", {}, el("button", { type: "submit", disabled: !agents.length, text: "Assign investigation" })),
    ]);
    const console_ = state.session?.console || "";
    $("#investigations").replaceChildren(el("div", { class: "block" }, [
      el("header", {}, el("h2", { text: "Investigator" })),
      el("p", { class: "muted", text: "An investigation is an Alien task: a registered external agent (a Codex or Claude session, or any guest-protocol client) claims it, reads this organization's evidence read-only, and files a report that waits for human review in Rori. No model runs inside Rori for it." }),
      canWrite() ? form : el("p", { class: "muted", text: "View-only access. An operator can assign an investigation." }),
      state.errors.investigations ? el("p", { class: "issue", text: state.errors.investigations + "; no clean state can be inferred." }) : null,
      el("div", { class: "scroll" }, el("table", {}, [
        el("thead", {}, el("tr", {}, [el("th", { text: "Task" }), el("th", { text: "Status" }), el("th", { text: "Agent" }), el("th", { text: "Created" }), el("th", { text: "" })])),
        el("tbody", {}, tasks.length ? tasks.map((t) => el("tr", {}, [el("td", {}, [el("b", { text: t.ref }), " ", t.title]), el("td", {}, pill(words(t.status), t.status === "awaiting_review" ? "warn" : t.status === "accepted" ? "ok" : t.status === "running" ? "info" : "")), el("td", { class: "mono", text: (agents.find((a) => a.id === t.agent_id) || {}).ref || t.agent_id.slice(0, 8) }), el("td", { text: when(t.created_at) }), el("td", {}, console_ ? el("a", { href: `${console_}/alien-agents#task=${encodeURIComponent(t.id)}`, text: "Review in Rori" }) : null)])) : el("tr", {}, el("td", { colspan: "5", class: "muted", text: "No investigation assigned yet." }))),
      ])),
    ]));
  }

  function renderAssets() {
    const o = state.overview;
    const fields = { name: el("input", { name: "name", required: true, maxlength: "120" }), kind: el("select", { name: "kind" }, ["application", "service", "endpoint", "database", "identity_provider", "repository"].map((k) => el("option", { value: k, text: words(k) }))), url: el("input", { name: "url", maxlength: "500", placeholder: "https://" }), version: el("input", { name: "version", maxlength: "64" }), exposure: el("select", { name: "exposure" }, ["private", "invited", "public"].map((k) => el("option", { value: k, text: k }))) };
    const checks = el("div", { class: "checks" }, o.telemetry_kinds.map((k) => el("label", {}, [el("input", { type: "checkbox", value: k }), words(k)])));
    const form = el("form", { class: "form", onsubmit: (e) => { e.preventDefault(); const telemetry = [...checks.querySelectorAll("input:checked")].map((i) => i.value); act("Asset enrolled.", () => cg("assets", { method: "POST", body: JSON.stringify({ name: fields.name.value, kind: fields.kind.value, url: fields.url.value, version: fields.version.value, exposure: fields.exposure.value, telemetry }) })); } }, [
      el("label", {}, ["Name", fields.name]), el("label", {}, ["Kind", fields.kind]), el("label", {}, ["Address", fields.url]), el("label", {}, ["Version", fields.version]), el("label", {}, ["Exposure", fields.exposure]),
      el("div", { class: "wide" }, [el("p", { class: "eyebrow", text: "Expected telemetry (collection configured separately)" }), checks]), el("div", {}, el("button", { type: "submit", text: "Enroll asset" })),
    ]);
    $("#assets").replaceChildren(el("div", { class: "block" }, [
      el("header", {}, [el("h2", { text: "Protected assets" }), el("span", { class: "muted", text: "inventory is not proof of active collection or protection" })]),
      el("div", { class: "scroll" }, el("table", {}, [
        el("thead", {}, el("tr", {}, [el("th", { text: "Asset" }), el("th", { text: "Exposure" }), el("th", { text: "Telemetry" }), el("th", { text: "" })])),
        el("tbody", {}, o.assets.length ? o.assets.map((a) => el("tr", {}, [el("td", {}, [el("b", { text: a.name }), ` ${a.ref} · ${words(a.kind)}${a.version ? ` · v${a.version}` : ""}`, a.url ? el("div", { class: "mono muted", text: a.url }) : null]), el("td", {}, [pill(a.exposure, a.exposure === "public" ? "warn" : a.exposure === "invited" ? "info" : "ok"), a.status === "retired" ? pill("retired") : null]), el("td", { text: a.telemetry.length ? a.telemetry.map(words).join(", ") : "none" }), el("td", {}, canWrite() && a.status === "active" ? el("button", { class: "quiet", text: "Retire", onclick: () => act("Asset retired.", () => cg(`assets/${encodeURIComponent(a.id)}`, { method: "PATCH", body: JSON.stringify({ status: "retired" }) })) }) : canWrite() ? el("button", { class: "quiet", text: "Remove", onclick: () => act("Asset removed.", () => cg(`assets/${encodeURIComponent(a.id)}`, { method: "DELETE" })) }) : null)])) : el("tr", {}, el("td", { colspan: "4", class: "muted", text: "No assets enrolled." }))),
      ])),
      canWrite() ? form : el("p", { class: "muted", text: "View-only asset inventory." }),
    ]));
  }

  function renderHypotheses() {
    const o = state.overview, next = { proposed: ["under_review", "contradicted"], under_review: ["supported", "contradicted", "unresolved"], supported: ["contradicted", "under_review"], contradicted: ["under_review"], expired: ["under_review"], unresolved: ["under_review"] };
    const tone = { proposed: "info", under_review: "warn", supported: "bad", contradicted: "ok", expired: "", unresolved: "" };
    const title = el("input", { name: "title", required: true, maxlength: "200" }), horizon = el("select", { name: "horizon_days" }, [7, 30, 90].map((d) => el("option", { value: d, text: `${d} days` })));
    horizon.value = "30";
    const areas = Object.fromEntries(o.hypothesis_fields.map((k) => [k, el("textarea", { name: k, maxlength: "4000" })]));
    const refs = el("input",{placeholder:"Evidence IDs, comma separated",name:"evidence_ids"});
    const assetRefs = el("input",{placeholder:"Asset IDs, comma separated",name:"assets"});
    const form = el("form", { class: "form", onsubmit: (e) => { e.preventDefault(); const fields = Object.fromEntries(Object.entries(areas).filter(([, t]) => t.value.trim()).map(([k, t]) => [k, t.value])); act("Hypothesis recorded.", () => cg("hypotheses", { method: "POST", body: JSON.stringify({ title: title.value, horizon_days: Number(horizon.value), fields, evidence_ids:refs.value.split(",").map(x=>x.trim()).filter(Boolean), assets:assetRefs.value.split(",").map(x=>x.trim()).filter(Boolean) }) })); } }, [
      el("label", { class: "wide" }, ["Title", title]), el("label", {}, ["Horizon", horizon]),
      el("label",{},["Evidence references",refs]),el("label",{},["Asset references",assetRefs]),
      ...o.hypothesis_fields.map((k) => el("label", { class: k === "sequence" || k === "preconditions" ? "wide" : "" }, [words(k), areas[k]])),
      el("div", {}, el("button", { type: "submit", text: "Save hypothesis" })),
    ]);
    const details = el("details", {}, [el("summary", { text: "Record a hypothesis" }), form]);
    $("#hypotheses").replaceChildren(el("div", { class: "block" }, [
      el("header", {}, [el("h2", { text: "Threat hypotheses" }), el("span", { class: "muted", text: "a supported hypothesis is still not an incident; expired ones close automatically" })]),
      canWrite() ? details : null,
      ...(o.hypotheses.length ? o.hypotheses.map((h) => el("article", { class: "card" }, [
        el("div", {}, [pill(words(h.status), tone[h.status] || ""), " ", el("b", { text: h.title }), el("div", { class: "muted", text: `${h.ref} · ${h.horizon_days}-day horizon · review ${when(h.review_at)} · expires ${when(h.expires_at)} · revision ${h.revision}` })]),
        el("details", {}, [el("summary", { text: "Details" }), el("dl", {}, Object.entries(h.fields).filter(([, v]) => v).flatMap(([k, v]) => [el("dt", { text: words(k) }), el("dd", { text: v })]))]),
        el("div", { class: "checks" }, (canWrite() ? next[h.status] || [] : []).map((s) => el("button", { class: "quiet", text: `Mark ${words(s)}`, onclick: () => act(`Marked ${words(s)}.`, () => cg(`hypotheses/${encodeURIComponent(h.id)}`, { method: "PATCH", body: JSON.stringify({ status: s,expected_revision:h.revision }) })) }))),
      ])) : [el("p", { class: "muted", text: "No hypotheses yet. Assign an investigation and record what survives review." })]),
    ]));
  }

  function renderSignIns() {
    const rows = state.failures || [];
    if (state.errors.failures) { $("#signins").replaceChildren(el("p", {class:"issue", text:"Refused sign-ins unavailable. This does not mean there were no attempts."})); return; }
    $("#signins").replaceChildren(el("div", { class: "block" }, [
      el("header", {}, [el("h2", { text: "Refused sign-ins, last 24 hours" }), el("span", { class: "muted", text: "only failures attributable to this organization's tokens; the hint identifies a token without revealing it" })]),
      el("div", { class: "scroll" }, el("table", {}, [
        el("thead", {}, el("tr", {}, ["When", "Address", "Method", "Token hint", "Path", "Reason"].map((t) => el("th", { text: t })))),
        el("tbody", {}, rows.length ? rows.slice(0, 200).map((f) => el("tr", {}, [el("td", { text: when(f.created_at) }), el("td", { class: "mono", text: f.remote_ip }), el("td", {}, f.method === "honeytoken" ? pill("honeytoken", "bad") : f.method), el("td", { class: "mono", text: f.token_hint || "—" }), el("td", { class: "mono", text: f.path }), el("td", { text: f.reason })])) : el("tr", {}, el("td", { colspan: "6", class: "muted", text: "Nothing presented an expired, revoked or decoy token of this organization." }))),
      ])),
    ]));
  }

  function renderHoneytokens() {
    const o = state.overview, admin = state.session?.role === "admin";
    const label = el("input", { name: "label", required: true, maxlength: "120", placeholder: "decoy in CI secrets" }), placement = el("input", { name: "placement", maxlength: "500", placeholder: "GitHub Actions secret RORI_TOKEN" });
    const once = el("div", { class: "once", hidden: !state.secret });
    if (state.secret) once.replaceChildren(el("b", {text:"Copy the decoy now; it is shown once."}), el("code", {text:state.secret}), el("div", {}, [el("button", {type:"button",class:"quiet",text:"Copy",onclick:()=>navigator.clipboard.writeText(state.secret).catch(()=>notice("Clipboard unavailable; copy the displayed value."))}), el("button", {type:"button",class:"quiet",text:"Done",onclick:()=>{state.secret=null;renderHoneytokens();}})]));
    const form = el("form", { class: "form", onsubmit: (e) => { e.preventDefault(); act("", async () => { const h = await cg("honeytokens", { method: "POST", body: JSON.stringify({ label: label.value, placement: placement.value }) }); state.secret = h.token; label.value = ""; placement.value = ""; }); } }, [
      el("label", {}, ["Label", label]), el("label", {}, ["Where you will plant it", placement]), el("div", {}, el("button", { type: "submit", text: "Plant decoy" })),
    ]);
    $("#honeytokens").replaceChildren(el("div", { class: "block" }, [
      el("header", {}, [el("h2", { text: "Honeytokens" }), el("span", { class: "muted", text: "a decoy that looks like a personal token and grants nothing; any use opens an incident" })]),
      once,
      el("div", { class: "scroll" }, el("table", {}, [
        el("thead", {}, el("tr", {}, ["Decoy", "Planted at", "Uses", ""].map((t) => el("th", { text: t })))),
        el("tbody", {}, o.honeytokens.length ? o.honeytokens.map((h) => el("tr", {}, [el("td", {}, [el("b", { text: h.label }), ` ${h.ref}`, h.revoked_at ? [" ", pill("revoked")] : null]), el("td", { text: h.placement || "—" }), el("td", {}, h.trips ? el("b", { class: "issue", text: `${h.trips}, last ${when(h.last_tripped_at)}` }) : "0"), el("td", {}, admin && !h.revoked_at ? el("button", { class: "quiet", text: "Revoke", onclick: () => act("Honeytoken revoked.", () => cg(`honeytokens/${encodeURIComponent(h.id)}`, { method: "DELETE" })) }) : null)])) : el("tr", {}, el("td", { colspan: "4", class: "muted", text: admin ? "No decoys planted. Plant one below." : "No decoys planted. An administrator can plant one." }))),
      ])),
      admin ? form : el("p", { class: "muted", text: "Only an administrator can plant or revoke a decoy." }),
    ]));
  }

  load();
})();
