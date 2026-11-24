package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"go.temporal.io/sdk/client"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"paro/internal/commerce"
	"paro/internal/device"
	"paro/internal/durable"
	"paro/internal/egress"
	"paro/internal/identity"
	"paro/internal/inbox"
	"paro/internal/modelcatalog"
	"paro/internal/notify"
	"paro/internal/provider"
	"paro/internal/providercheck"
	"paro/internal/ratelimit"
	"paro/internal/state"
	"paro/internal/steward"
	"paro/internal/vault"
)

type Server struct {
	Store        *state.Store
	Token, Model string
	RoleModels   map[string]string
	// FallbackModels lists per role ("jarvis" for the executive) the routes
	// tried when the primary route's quota is exhausted.
	FallbackModels map[string][]string
	// LegacySpecialists keeps new runs on the single-turn V2 workflow.
	LegacySpecialists bool
	// Steward configures model routing and manual steward cycles.
	Steward steward.Config
	// BudgetDefaults are the limits a new organization starts with.
	BudgetDefaults state.BudgetSettings
	// Temporal reports worker presence for topology and fabric views.
	Temporal client.Client
	// TaskQueue is the worker queue whose pollers are reported.
	TaskQueue string
	// Notifier delivers project notifications and the test messages of the
	// notification channel API. Nil leaves email unavailable.
	Notifier *notify.Sender
	// TrustProxy accepts X-Forwarded-For as the client address. Set it only
	// behind a proxy that overwrites that header.
	TrustProxy     bool // Deprecated: use explicit TrustedProxies; this flag alone grants no trust.
	TrustedProxies []netip.Prefix
	originSeen     sync.Map
	authPenalty    expiringSet // tokens and addresses over their failure budget
	authRecent     expiringSet // tokens that signed in recently
	// HTTPClient makes control-plane egress (MCP discovery, OSV, webhooks).
	HTTPClient *http.Client
	// CrossrefURL overrides https://api.crossref.org for DOI lookups (tests).
	CrossrefURL         string
	EgressOptions       egress.Options
	ProjectApplications map[string]bool
	Models              ModelPolicy
	Log                 *slog.Logger
	Vault               vault.Service
	InboxBot            inbox.BotAPI
	InstallerDir        string
	RadarSearch         RadarSearchProvider
	IncomeCheckout      func(context.Context, commerce.Keys, commerce.CheckoutInput) (commerce.Checkout, error)
	Identity            identity.Verifier
	Limiter             ratelimit.Limiter
	WorkOSWebhookSecret string
	WorkOSPortal        func(context.Context, string, string, string) (string, error)
	PublicURL           string
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.inboxPilotRoutes(mux)
	mux.HandleFunc("GET /v1/record-history/{resource}", s.recordHistory)
	mux.HandleFunc("GET /v1/projects/{id}/mobile-studio", s.projectApplication("mobile-studio", s.mobileBoard))
	mux.HandleFunc("POST /v1/projects/{id}/mobile-studio/ideas", s.projectApplication("mobile-studio", s.mobileIdea))
	mux.HandleFunc("POST /v1/projects/{id}/mobile-studio/scans", s.projectApplication("mobile-studio", s.mobileScan))
	mux.HandleFunc("POST /v1/projects/{id}/mobile-studio/ideas/{idea}/decision", s.projectApplication("mobile-studio", s.mobileDecision))
	mux.HandleFunc("POST /v1/projects/{id}/mobile-studio/ideas/{idea}/implement", s.projectApplication("mobile-studio", s.mobileImplement))
	mux.HandleFunc("GET /v1/projects/{id}/fly-workspace", s.projectApplication("fly-brain", s.flyWorkspace))
	mux.HandleFunc("PUT /v1/projects/{id}/fly-workspace", s.projectApplication("fly-brain", s.flyWorkspace))
	mux.HandleFunc("POST /v1/projects/{id}/income/work/{work}/start", s.projectApplication("income-manager", s.incomeStartWork))
	mux.HandleFunc("GET /v1/projects/{id}/inbox", s.projectApplication("telegram-inbox", s.inboxBoard))
	mux.HandleFunc("GET /v1/projects/{id}/inbox/items/{item}", s.projectApplication("telegram-inbox", s.inboxItem))
	mux.HandleFunc("POST /v1/projects/{id}/inbox/connections", s.projectApplication("telegram-inbox", s.createInboxConnection))
	mux.HandleFunc("PATCH /v1/projects/{id}/inbox/connections/{connection}", s.projectApplication("telegram-inbox", s.setInboxConnection))
	mux.HandleFunc("POST /v1/projects/{id}/inbox/connections/{connection}/import", s.projectApplication("telegram-inbox", s.inboxImport))
	mux.HandleFunc("POST /v1/telegram/inbox/{connection}/webhook", s.projectApplication("telegram-inbox", s.inboxWebhook))
	mux.HandleFunc("GET /v1/alien-runtime-workers", s.runtimeWorkers)
	mux.HandleFunc("GET /v1/alien-runtime-fallbacks", s.runtimeFallbacks)
	mux.HandleFunc("PUT /v1/alien-runtime-workers/{id}/fallback", s.saveRuntimeFallback)
	mux.HandleFunc("POST /v1/alien-runtime-workers/{id}/{action}", s.runtimeControl)
	mux.HandleFunc("POST /v1/alien/runtime/register", s.runtimeRegister)
	mux.HandleFunc("POST /v1/alien/runtime/{id}/heartbeat", s.runtimePulse)
	mux.HandleFunc("POST /v1/alien/runtime/{id}/claim", s.runtimeClaim)
	mux.HandleFunc("GET /v1/execution-batches/eligible", func(w http.ResponseWriter, r *http.Request) {
		data, err := s.Store.BatchCandidates(r.Context())
		s.respond(w, r, data, err, 200)
	})
	mux.HandleFunc("GET /v1/execution-batches", s.executionBatches)
	mux.HandleFunc("POST /v1/execution-batches", s.executionBatches)
	mux.HandleFunc("POST /v1/execution-batches/{id}/{action}", s.controlExecutionBatch)
	mux.HandleFunc("GET /v1/project-sites/{id}/policy", s.publicProjectSiteAccess)
	mux.HandleFunc("GET /v1/projects/{id}/notification-channels", s.notificationChannels)
	mux.HandleFunc("POST /v1/projects/{id}/notification-channels", s.createNotificationChannel)
	mux.HandleFunc("PATCH /v1/projects/{id}/notification-channels/{channel}", s.updateNotificationChannel)
	mux.HandleFunc("DELETE /v1/projects/{id}/notification-channels/{channel}", s.deleteNotificationChannel)
	mux.HandleFunc("POST /v1/projects/{id}/notification-channels/{channel}/test", s.testNotificationChannel)
	mux.HandleFunc("GET /v1/projects/{id}/site-access", s.projectSiteAccess)
	mux.HandleFunc("PUT /v1/projects/{id}/site-access", s.updateProjectSiteAccess)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Store.Pool.Ping(r.Context()); err != nil {
			write(w, 503, map[string]string{"status": "database unavailable"})
			return
		}
		write(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /v1/auth/me", s.me)
	mux.HandleFunc("GET /v1/models/advisor", s.providerAdvisor)
	mux.HandleFunc("GET /v1/event-feed", s.eventFeed)
	mux.HandleFunc("PUT /v1/notifications/preferences", s.notificationPreferences)
	mux.HandleFunc("POST /v1/notifications/read", s.readNotifications)
	mux.HandleFunc("GET /v1/integrations/apinex", s.apinexConfig)
	mux.HandleFunc("PUT /v1/integrations/apinex", s.saveAPINexConfig)
	mux.HandleFunc("GET /v1/integrations/apinex/routing", s.apinexRouting)
	mux.HandleFunc("PUT /v1/integrations/apinex/routing", s.saveAPINexRouting)
	mux.HandleFunc("GET /v1/integrations/apinex/{resource}", s.apinexRead)
	mux.HandleFunc("GET /v1/projects/{id}/science", s.projectApplication("scientist-lab", s.scienceBoard))
	mux.HandleFunc("GET /v1/projects/{id}/science/records", s.projectApplication("scientist-lab", s.scienceRecords))
	mux.HandleFunc("POST /v1/projects/{id}/science/records", s.projectApplication("scientist-lab", s.saveScienceRecord))
	mux.HandleFunc("GET /v1/projects/{id}/science/records/{record}", s.projectApplication("scientist-lab", s.scienceRecord))
	mux.HandleFunc("PUT /v1/projects/{id}/science/records/{record}", s.projectApplication("scientist-lab", s.saveScienceRecord))
	mux.HandleFunc("POST /v1/projects/{id}/science/records/{record}/state", s.projectApplication("scientist-lab", s.changeScienceRecord))
	mux.HandleFunc("GET /v1/projects/{id}/science/records/{record}/versions", s.projectApplication("scientist-lab", s.scienceVersions))
	mux.HandleFunc("POST /v1/projects/{id}/science/relations", s.projectApplication("scientist-lab", s.scienceRelation))
	mux.HandleFunc("DELETE /v1/projects/{id}/science/relations/{relation}", s.projectApplication("scientist-lab", s.deleteScienceRelation))
	mux.HandleFunc("POST /v1/projects/{id}/science/records/{record}/measure", s.projectApplication("scientist-lab", s.scienceMeasured))
	mux.HandleFunc("GET /v1/projects/{id}/science/records/{record}/integrity", s.projectApplication("scientist-lab", s.scienceMeasuredIntegrity))
	mux.HandleFunc("POST /v1/projects/{id}/science/records/{record}/fixture", s.projectApplication("scientist-lab", s.scienceFixture))
	mux.HandleFunc("GET /v1/projects/{id}/science/records/{record}/trials", s.projectApplication("scientist-lab", s.scienceTrials))
	mux.HandleFunc("GET /v1/projects/{id}/science/records/{record}/replay", s.projectApplication("scientist-lab", s.scienceReplay))
	mux.HandleFunc("GET /v1/projects/{id}/science/articles", s.projectApplication("scientist-lab", s.scienceArticles))
	mux.HandleFunc("POST /v1/projects/{id}/science/articles", s.projectApplication("scientist-lab", s.createScienceArticle))
	mux.HandleFunc("GET /v1/projects/{id}/science/articles/{article}", s.projectApplication("scientist-lab", s.scienceArticle))
	mux.HandleFunc("PUT /v1/projects/{id}/science/articles/{article}", s.projectApplication("scientist-lab", s.saveScienceArticle))
	mux.HandleFunc("POST /v1/projects/{id}/science/articles/{article}/state", s.projectApplication("scientist-lab", s.changeScienceArticle))
	mux.HandleFunc("GET /v1/projects/{id}/science/articles/{article}/revisions", s.projectApplication("scientist-lab", s.scienceArticleRevisions))
	mux.HandleFunc("POST /v1/projects/{id}/science/articles/{article}/revisions", s.projectApplication("scientist-lab", s.createScienceArticleRevision))
	mux.HandleFunc("GET /v1/projects/{id}/science/articles/{article}/revisions/{number}", s.projectApplication("scientist-lab", s.scienceArticleRevision))
	mux.HandleFunc("GET /v1/projects/{id}/science/articles/{article}/export", s.projectApplication("scientist-lab", s.exportScienceArticle))
	mux.HandleFunc("GET /v1/projects/{id}/science/articles/{article}/builds", s.projectApplication("scientist-lab", s.scienceArticleBuilds))
	mux.HandleFunc("POST /v1/projects/{id}/science/articles/{article}/builds", s.projectApplication("scientist-lab", s.buildScienceArticle))
	mux.HandleFunc("GET /v1/projects/{id}/science/articles/{article}/builds/{build}/pdf", s.projectApplication("scientist-lab", s.scienceArticleBuildPDF))
	mux.HandleFunc("POST /v1/projects/{id}/science/manuscripts/render", s.projectApplication("scientist-lab", s.renderScienceManuscript))
	mux.HandleFunc("GET /v1/projects/{id}/science/files", s.projectApplication("scientist-lab", s.scienceFiles))
	mux.HandleFunc("POST /v1/projects/{id}/science/files", s.projectApplication("scientist-lab", s.uploadScienceFile))
	mux.HandleFunc("GET /v1/projects/{id}/science/files/{file}/versions", s.projectApplication("scientist-lab", s.scienceFileVersions))
	mux.HandleFunc("GET /v1/projects/{id}/science/files/{file}/content", s.projectApplication("scientist-lab", s.scienceFileContent))
	mux.HandleFunc("POST /v1/projects/{id}/science/files/{file}/state", s.projectApplication("scientist-lab", s.changeScienceFile))
	mux.HandleFunc("GET /v1/projects/{id}/science/bibliography", s.projectApplication("scientist-lab", s.scienceBibliography))
	mux.HandleFunc("POST /v1/projects/{id}/science/bibliography", s.projectApplication("scientist-lab", s.saveScienceBibEntry))
	mux.HandleFunc("PUT /v1/projects/{id}/science/bibliography/{entry}", s.projectApplication("scientist-lab", s.saveScienceBibEntry))
	mux.HandleFunc("POST /v1/projects/{id}/science/bibliography/{entry}/state", s.projectApplication("scientist-lab", s.changeScienceBibEntry))
	mux.HandleFunc("POST /v1/projects/{id}/science/bibliography/{entry}/verify", s.projectApplication("scientist-lab", s.verifyScienceDOI))
	mux.HandleFunc("POST /v1/projects/{id}/science/bibliography/import", s.projectApplication("scientist-lab", s.importScienceBibliography))
	mux.HandleFunc("POST /v1/projects/{id}/science/bibliography/lookup", s.projectApplication("scientist-lab", s.lookupScienceDOI))
	mux.HandleFunc("GET /v1/projects/{id}/science/bibliography/export", s.projectApplication("scientist-lab", s.exportScienceBibliography))
	mux.HandleFunc("GET /v1/projects/{id}/income/storefront", s.projectApplication("income-manager", s.incomeStore))
	mux.HandleFunc("POST /v1/projects/{id}/income/storefront", s.projectApplication("income-manager", s.configureIncomeStore))
	mux.HandleFunc("POST /v1/projects/{id}/income/storefront/state", s.projectApplication("income-manager", s.setIncomeStore))
	mux.HandleFunc("POST /v1/projects/{id}/income/products", s.projectApplication("income-manager", s.createIncomeProduct))
	mux.HandleFunc("POST /v1/projects/{id}/income/products/{product}/publish", s.projectApplication("income-manager", s.publishIncomeProduct))
	mux.HandleFunc("GET /v1/storefront/{shop}", s.projectApplication("income-manager", s.publicIncomeStore))
	mux.HandleFunc("POST /v1/storefront/{shop}/checkout", s.projectApplication("income-manager", s.publicIncomeCheckout))
	mux.HandleFunc("POST /v1/storefront/{shop}/webhook", s.projectApplication("income-manager", s.publicIncomeWebhook))
	mux.HandleFunc("GET /v1/storefront/{shop}/orders/{order}/download", s.projectApplication("income-manager", s.publicIncomeDownload))
	mux.HandleFunc("GET /v1/projects/{id}/income", s.projectApplication("income-manager", s.incomeBoard))
	mux.HandleFunc("POST /v1/projects/{id}/income/opportunities", s.projectApplication("income-manager", s.createIncomeOpportunity))
	mux.HandleFunc("POST /v1/projects/{id}/income/research", s.projectApplication("income-manager", s.incomeResearch))
	mux.HandleFunc("POST /v1/projects/{id}/income/opportunities/{idea}/implement", s.projectApplication("income-manager", s.incomeImplement))
	mux.HandleFunc("GET /v1/projects/{id}/investment-ideas", s.projectApplication("investment", s.investmentIdeas))
	mux.HandleFunc("POST /v1/projects/{id}/investment-ideas", s.projectApplication("investment", s.createInvestmentIdea))
	mux.HandleFunc("GET /v1/investment/ideas/{id}", s.projectApplication("investment", s.investmentIdea))
	mux.HandleFunc("GET /v1/investment/ideas/{id}/status", s.projectApplication("investment", s.investmentIdeaTracking))
	mux.HandleFunc("GET /v1/projects/{id}/investment-workspace", s.projectApplication("investment", s.investmentWorkspace))
	mux.HandleFunc("POST /v1/projects/{id}/investment-workspace", s.projectApplication("investment", s.saveInvestmentWorkspace))
	mux.HandleFunc("POST /v1/projects/{id}/investment-workspace/market", s.projectApplication("investment", s.refreshInvestmentMarket))
	mux.HandleFunc("POST /v1/projects/{id}/investment-workspace/news", s.projectApplication("investment", s.refreshInvestmentNews))
	mux.HandleFunc("POST /v1/projects/{id}/investment-workspace/research", s.projectApplication("investment", s.submitInvestmentResearch))
	mux.HandleFunc("POST /v1/projects/{id}/investment-workspace/strategies", s.projectApplication("investment", s.saveInvestmentStrategy))
	mux.HandleFunc("POST /v1/projects/{id}/investment-workspace/impact", s.projectApplication("investment", s.submitInvestmentImpact))
	mux.HandleFunc("GET /v1/projects/{id}/investment-workspace/impacts", s.projectApplication("investment", s.investmentImpacts))
	mux.HandleFunc("GET /v1/projects/{id}/investment-workspace/brokers", s.projectApplication("investment", s.investmentBrokers))
	mux.HandleFunc("POST /v1/projects/{id}/investment-workspace/brokers", s.projectApplication("investment", s.createBrokerConnection))
	mux.HandleFunc("POST /v1/projects/{id}/investment-workspace/brokers/credentials", s.projectApplication("investment", s.createBrokerCredential))
	mux.HandleFunc("POST /v1/projects/{id}/investment-workspace/brokers/{connection}/sync", s.projectApplication("investment", s.syncBroker))
	mux.HandleFunc("POST /v1/projects/{id}/investment-workspace/brokers/{connection}/disconnect", s.projectApplication("investment", s.disconnectBroker))
	mux.HandleFunc("GET /v1/alien-agents", s.alienAgents)
	mux.HandleFunc("POST /v1/alien-agents", s.createAlien)
	mux.HandleFunc("PATCH /v1/alien-agents/{id}", s.alienStatus)
	mux.HandleFunc("GET /v1/alien-agents/{id}/tokens", s.alienTokens)
	mux.HandleFunc("POST /v1/alien-agents/{id}/tokens", s.issueAlienToken)
	mux.HandleFunc("DELETE /v1/alien-agents/{id}/tokens/{token_id}", s.revokeAlienToken)
	mux.HandleFunc("GET /v1/alien-tasks", s.alienTasks)
	mux.HandleFunc("POST /v1/alien-tasks", s.createAlienTask)
	mux.HandleFunc("GET /v1/alien-tasks/{id}", s.alienTaskContext)
	mux.HandleFunc("POST /v1/alien-tasks/{id}/review", s.reviewAlienTask)
	mux.HandleFunc("POST /v1/alien-tasks/{id}/cancel", s.cancelAlienTask)
	mux.HandleFunc("POST /v1/alien-tasks/{id}/handover", s.handoverAlienTask)
	mux.HandleFunc("GET /v1/alien-project-context/{id}", s.alienProjectContext)
	mux.HandleFunc("POST /v1/alien-project-context/{id}", s.saveAlienProjectContext)
	mux.HandleFunc("GET /v1/alien/me", s.alienGuestMe)
	mux.HandleFunc("GET /v1/alien/tasks", s.alienGuestTasks)
	mux.HandleFunc("GET /v1/alien/tasks/page", s.alienGuestTaskPage)
	mux.HandleFunc("GET /v1/alien/tasks/{id}/context", s.alienGuestContext)
	mux.HandleFunc("POST /v1/alien/tasks/{id}/claim", s.alienGuestClaim)
	mux.HandleFunc("POST /v1/alien/tasks/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		switch r.PathValue("action") {
		case "heartbeat", "release":
			s.alienGuestLease(w, r)
		case "checkpoint", "report":
			r.SetPathValue("kind", r.PathValue("action"))
			s.alienGuestProgress(w, r)
		default:
			http.NotFound(w, r)
		}
	})

	mux.HandleFunc("GET /v1/project-scans", s.projectScanAgents)
	mux.HandleFunc("POST /v1/project-scans", s.saveProjectScanAgent)
	mux.HandleFunc("PUT /v1/project-scans/{id}", s.saveProjectScanAgent)
	mux.HandleFunc("DELETE /v1/project-scans/{id}", s.retireProjectScanAgent)
	mux.HandleFunc("POST /v1/project-scans/{id}/scan", s.requestProjectScan)
	mux.HandleFunc("GET /v1/project-scans/reports", s.projectScanReports)
	mux.HandleFunc("GET /v1/control-plane/snapshot", s.controlPlaneSnapshot)
	mux.HandleFunc("POST /v1/webhooks/workos", s.workOSWebhook)
	mux.HandleFunc("GET /v1/organizations", s.organizations)
	s.platformRoutes(mux)
	s.cyberguardRoutes(mux)
	mux.HandleFunc("GET /v1/organizations/{id}/tokens", s.organizationTokens)
	mux.HandleFunc("POST /v1/organizations/{id}/tokens", s.issueOrganizationToken)
	mux.HandleFunc("DELETE /v1/organizations/{id}/tokens/{token_id}", s.revokeOrganizationToken)
	mux.HandleFunc("POST /v1/organizations/{id}/admin-portal-link", s.organizationAdminPortalLink)
	mux.HandleFunc("GET /v1/radar", s.projectApplication("radar", s.radarOverview))
	mux.HandleFunc("GET /v1/radar/articles", s.projectApplication("radar", s.radarArticles))
	mux.HandleFunc("GET /v1/radar/articles/{slug}", s.projectApplication("radar", s.radarArticle))
	mux.HandleFunc("GET /v1/radar/articles/{slug}/reviews", s.projectApplication("radar", s.radarEditorialHistory))
	mux.HandleFunc("POST /v1/radar/articles/{slug}/review", s.projectApplication("radar", s.radarEditorial))
	mux.HandleFunc("POST /v1/radar/articles/{slug}/source-check", s.projectApplication("radar", s.radarSourceCheck))
	mux.HandleFunc("GET /v1/radar/articles/{slug}/history", s.projectApplication("radar", s.radarArticleHistory))
	mux.HandleFunc("POST /v1/radar/articles", s.projectApplication("radar", s.saveRadarArticle))
	mux.HandleFunc("GET /v1/radar/events", s.projectApplication("radar", s.radarEvents))
	mux.HandleFunc("GET /v1/radar/events/{id}", s.projectApplication("radar", s.radarEvent))
	mux.HandleFunc("GET /v1/radar/forecasts", s.projectApplication("radar", s.radarForecasts))
	mux.HandleFunc("GET /v1/radar/forecasts/{id}", s.projectApplication("radar", s.radarForecast))
	mux.HandleFunc("GET /v1/radar/forecasts/{id}/history", s.projectApplication("radar", s.radarForecastHistory))
	mux.HandleFunc("GET /v1/radar/timeline", s.projectApplication("radar", s.radarTimeline))
	mux.HandleFunc("GET /v1/radar/changes", s.projectApplication("radar", s.radarChanges))
	mux.HandleFunc("GET /v1/radar/reports/weekly", s.projectApplication("radar", s.radarWeeklyReports))
	mux.HandleFunc("GET /v1/radar/reports/weekly/{id}", s.projectApplication("radar", s.radarWeeklyReport))
	mux.HandleFunc("GET /v1/radar/topics/{slug}", s.projectApplication("radar", s.radarTopic))
	mux.HandleFunc("GET /v1/radar/refresh", s.projectApplication("radar", s.radarRefreshStatus))
	mux.HandleFunc("POST /v1/radar/refresh", s.projectApplication("radar", s.radarRefresh))
	mux.HandleFunc("GET /v1/users", s.users)
	mux.HandleFunc("POST /v1/users", s.createUser)
	mux.HandleFunc("PATCH /v1/users/{id}", s.updateUser)
	mux.HandleFunc("GET /v1/users/{id}/tokens", s.userTokens)
	mux.HandleFunc("POST /v1/users/{id}/tokens", s.issueUserToken)
	mux.HandleFunc("DELETE /v1/user-tokens/{id}", s.revokeUserToken)
	mux.HandleFunc("GET /v1/device-enrollments", func(w http.ResponseWriter, r *http.Request) { s.list(w, r, "device_enrollments") })
	mux.HandleFunc("POST /v1/device-enrollments", s.createDeviceEnrollment)
	mux.HandleFunc("POST /v1/device-enrollments/{id}/revoke", s.revokeDeviceEnrollment)
	mux.HandleFunc("POST /v1/device/enroll", s.consumeDeviceEnrollment)
	mux.HandleFunc("GET /v1/device/binaries/{os}/{arch}", s.deviceBinary)
	mux.HandleFunc("POST /v1/sessions", s.createSession)
	mux.HandleFunc("GET /v1/sessions/{id}/messages", s.messages)
	mux.HandleFunc("POST /v1/runs", s.submit)
	mux.HandleFunc("POST /v1/work-items", s.createWork)
	mux.HandleFunc("GET /v1/work-items", func(w http.ResponseWriter, r *http.Request) { s.list(w, r, "work_items") })
	mux.HandleFunc("GET /v1/work-items/{id}", func(w http.ResponseWriter, r *http.Request) {
		data, err := s.Store.WorkItem(r.Context(), r.PathValue("id"))
		s.respond(w, r, data, err, 200)
	})
	mux.HandleFunc("POST /v1/runs/{id}/cancel", s.cancel)
	mux.HandleFunc("POST /v1/runs/{id}/resume", s.resume)
	mux.HandleFunc("PATCH /v1/runs/{id}/budget", s.runBudget)
	mux.HandleFunc("GET /v1/models", s.modelOverview)
	mux.HandleFunc("PUT /v1/models", s.updateModel)
	mux.HandleFunc("POST /v1/models/refresh", s.refreshModels)
	mux.HandleFunc("GET /v1/budgets", s.budget)
	mux.HandleFunc("GET /v1/readiness", s.readiness)
	mux.HandleFunc("PUT /v1/budgets", s.updateBudget)
	mux.HandleFunc("GET /v1/projects/{id}/usage", s.projectUsage)
	mux.HandleFunc("POST /v1/devices", s.registerDevice)
	mux.HandleFunc("PATCH /v1/devices/{id}", s.updateDevice)
	mux.HandleFunc("POST /v1/device/heartbeat", s.deviceHeartbeat)
	mux.HandleFunc("GET /v1/device/jobs/next", s.deviceJobNext)
	mux.HandleFunc("POST /v1/device/jobs/{id}/started", s.deviceJobStarted)
	mux.HandleFunc("POST /v1/device/jobs/{id}/lease", s.deviceJobLease)
	mux.HandleFunc("POST /v1/device/jobs/{id}/receipt", s.deviceJobReceipt)
	mux.HandleFunc("POST /v1/device-jobs", s.submitDeviceJob)
	mux.HandleFunc("POST /v1/device-jobs/{id}/cancel", s.cancelDeviceJob)
	mux.HandleFunc("GET /v1/device-jobs", func(w http.ResponseWriter, r *http.Request) { s.list(w, r, "device_jobs") })
	mux.HandleFunc("GET /v1/device-jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		data, err := s.Store.Get(r.Context(), "device_jobs", r.PathValue("id"))
		s.respond(w, r, data, err, http.StatusOK)
	})
	mux.HandleFunc("GET /v1/device-receipts", func(w http.ResponseWriter, r *http.Request) { s.list(w, r, "device_receipts") })
	mux.HandleFunc("GET /v1/device-receipts/{id}", func(w http.ResponseWriter, r *http.Request) {
		data, err := s.Store.Get(r.Context(), "device_receipts", r.PathValue("id"))
		s.respond(w, r, data, err, http.StatusOK)
	})
	mux.HandleFunc("GET /v1/events", func(w http.ResponseWriter, r *http.Request) { s.list(w, r, "events") })
	mux.HandleFunc("GET /v1/runs/{id}/events", s.events)
	mux.HandleFunc("POST /v1/decisions", s.propose)
	mux.HandleFunc("POST /v1/decisions/{id}/{action}", s.decide)
	mux.HandleFunc("POST /v1/approvals/{id}/{action}", s.decideApproval)
	mux.HandleFunc("GET /v1/vault/credentials", s.listCredentials)
	mux.HandleFunc("POST /v1/vault/credentials", s.createCredential)
	mux.HandleFunc("POST /v1/vault/credentials/{id}/rotate", s.rotateCredential)
	mux.HandleFunc("POST /v1/vault/credentials/{id}/test", s.testCredential)
	mux.HandleFunc("DELETE /v1/vault/credentials/{id}", s.revokeCredential)
	mux.HandleFunc("POST /v1/projects", s.createProject)
	mux.HandleFunc("PATCH /v1/projects/{id}", s.updateProject)
	mux.HandleFunc("POST /v1/objectives", s.createObjective)
	mux.HandleFunc("PATCH /v1/objectives/{id}", s.updateObjective)
	// Governance
	mux.HandleFunc("GET /v1/authority", s.authority)
	mux.HandleFunc("GET /v1/delegations", s.delegations)
	mux.HandleFunc("GET /v1/settings", s.settings)
	mux.HandleFunc("PUT /v1/settings", s.updateSettings)
	mux.HandleFunc("GET /v1/settings/working-rules", s.workingRules)
	mux.HandleFunc("PUT /v1/settings/working-rules", s.saveWorkingRules)
	mux.HandleFunc("GET /v1/court", s.court)
	mux.HandleFunc("POST /v1/court/{job}/ruling", s.rule)
	mux.HandleFunc("GET /v1/trust", s.trust)
	// Security
	mux.HandleFunc("GET /v1/security/overview", s.securityOverview)
	mux.HandleFunc("GET /v1/findings", s.findings)
	mux.HandleFunc("PATCH /v1/findings/{id}", s.updateFinding)
	mux.HandleFunc("POST /v1/sentinel/scan", s.scanNow)
	mux.HandleFunc("GET /v1/incidents", s.incidents)
	mux.HandleFunc("POST /v1/incidents", s.openIncident)
	mux.HandleFunc("GET /v1/incidents/{id}", s.incident)
	mux.HandleFunc("PATCH /v1/incidents/{id}", s.updateIncident)
	mux.HandleFunc("GET /v1/quarantines", s.quarantines)
	mux.HandleFunc("POST /v1/quarantines", s.quarantine)
	mux.HandleFunc("POST /v1/quarantines/{id}/release", s.releaseQuarantine)
	mux.HandleFunc("POST /v1/firewall/test", s.firewallTest)
	mux.HandleFunc("GET /v1/supply-chain", s.supplyChain)
	mux.HandleFunc("POST /v1/supply-chain/scan", s.scanSupplyChain)
	// Coordination and resources
	mux.HandleFunc("GET /v1/tools", s.tools)
	mux.HandleFunc("PUT /v1/tools/{name}/policy", s.setToolPolicy)
	mux.HandleFunc("GET /v1/external-actions", s.externalActions)
	mux.HandleFunc("GET /v1/mcp/servers", s.mcpServers)
	mux.HandleFunc("POST /v1/mcp/servers", s.createMCPServer)
	mux.HandleFunc("PATCH /v1/mcp/servers/{id}", s.updateMCPServer)
	mux.HandleFunc("POST /v1/mcp/servers/{id}/discover", s.rediscoverMCP)
	mux.HandleFunc("POST /v1/mcp/servers/{id}/pin", s.pinMCPTools)
	mux.HandleFunc("GET /v1/data", s.dataInventory)
	mux.HandleFunc("GET /v1/data/export", s.dataExport)
	mux.HandleFunc("GET /v1/network", s.network)
	mux.HandleFunc("POST /v1/network/rules", s.addEgressRule)
	mux.HandleFunc("DELETE /v1/network/rules/{host}", s.removeEgressRule)
	mux.HandleFunc("GET /v1/topology", s.topology)
	mux.HandleFunc("GET /v1/graph", s.interactionGraph)
	mux.HandleFunc("GET /v1/fabric", s.fabric)
	mux.HandleFunc("GET /v1/swarm", s.swarm)
	// Testing and system
	mux.HandleFunc("GET /v1/chaos/drills", s.drills)
	mux.HandleFunc("POST /v1/chaos/drills", s.startDrill)
	mux.HandleFunc("POST /v1/chaos/drills/{id}/abort", s.abortDrill)
	mux.HandleFunc("GET /v1/twin", s.twin)
	mux.HandleFunc("POST /v1/simulations", s.simulate)
	mux.HandleFunc("GET /v1/red-team", s.redTeam)
	mux.HandleFunc("POST /v1/red-team", s.startRedTeam)
	mux.HandleFunc("GET /v1/integrations", s.integrations)
	mux.HandleFunc("POST /v1/integrations/webhooks", s.createWebhook)
	mux.HandleFunc("PATCH /v1/integrations/webhooks/{id}", s.updateWebhook)
	mux.HandleFunc("POST /v1/integrations/webhooks/{id}/test", s.testWebhook)
	for _, name := range []string{"sessions", "runs", "jobs", "results", "evidence", "artifacts", "projects", "objectives", "decisions", "approvals", "devices"} {
		mux.HandleFunc("GET /v1/"+name, func(w http.ResponseWriter, r *http.Request) { s.list(w, r, name) })
		mux.HandleFunc("GET /v1/"+name+"/{id}", func(w http.ResponseWriter, r *http.Request) {
			data, err := s.Store.Get(r.Context(), name, r.PathValue("id"))
			s.respond(w, r, data, err, 200)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		deviceRoute := r.URL.Path == "/v1/device/heartbeat" || r.URL.Path == "/v1/device/enroll" || strings.HasPrefix(r.URL.Path, "/v1/device/binaries/") || strings.HasPrefix(r.URL.Path, "/v1/device/jobs/")
		sitePolicyRoute := r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/project-sites/") && (strings.HasSuffix(r.URL.Path, "/policy") || strings.HasSuffix(r.URL.Path, "/cyberguard-coverage"))
		inboxWebhookRoute := r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v1/telegram/inbox/") && strings.HasSuffix(r.URL.Path, "/webhook")
		storefrontRoute := strings.HasPrefix(r.URL.Path, "/v1/storefront/")
		publicRoute := storefrontRoute || inboxWebhookRoute || sitePolicyRoute || r.URL.Path == "/healthz" || r.URL.Path == "/v1/webhooks/workos" || deviceRoute
		if !publicRoute {
			if s.refuseFailingCaller(w, r) {
				return
			}
			identity, err := s.authenticate(r)
			if err != nil {
				if errors.Is(err, state.ErrNotFound) {
					// The honeytoken path recorded its own use already.
					honeytoken := errors.Is(err, errHoneytoken)
					if !s.countAuthFailure(r, honeytoken) && !honeytoken {
						s.noteAuthFailure(r, bearerToken(r), authMethodOf(r), "unauthorized")
					}
					write(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
				} else {
					if s.Log != nil {
						s.Log.Error("authentication dependency unavailable", "error", err)
					}
					w.Header().Set("Retry-After", "5")
					write(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication service unavailable; try again shortly"})
				}
				return
			}
			s.noteSignIn(r)
			identity.Platform = s.platformAccess(r, identity)
			s.noteTokenOrigin(r, identity)
			if !authorized(identity, r) {
				write(w, 403, map[string]string{"error": "forbidden"})
				return
			}
			ctx := context.WithValue(r.Context(), principalKey{}, identity)
			ctx = state.WithOrganization(ctx, identity.OrganizationID)
			actor := "user:" + identity.User.ID
			if identity.AuthMethod == "alien_token" {
				actor = "alien:" + identity.AlienAgentID
			}
			if identity.AuthMethod == "collector_token" {
				actor = "collector:" + identity.CredentialID
			}
			ctx = state.WithActor(ctx, actor)
			r = r.WithContext(ctx)
		}
		if s.Limiter != nil && r.URL.Path != "/healthz" {
			if !s.allowRequest(w, r) {
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) workOSWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil || identity.VerifyWebhook(body, r.Header.Get("WorkOS-Signature"), s.WorkOSWebhookSecret, time.Now().UTC()) != nil {
		write(w, http.StatusUnauthorized, map[string]string{"error": "invalid webhook signature"})
		return
	}
	if s.Limiter != nil {
		result, limitErr := s.Limiter.Allow(r.Context(), "workos:"+r.RemoteAddr, ratelimit.Policy{Name: "workos-webhook", Limit: 120, Window: time.Minute})
		if limitErr != nil {
			write(w, http.StatusServiceUnavailable, map[string]string{"error": "rate limiter unavailable"})
			return
		}
		for name, value := range ratelimit.Headers(result) {
			w.Header().Set(name, value)
		}
		if !result.Allowed {
			write(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
	}
	var event state.WorkOSEvent
	if err = json.Unmarshal(body, &event); err != nil {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	err = s.Store.ApplyWorkOSEvent(state.WithOrganization(r.Context(), state.BootstrapOrganizationID), event, body)
	s.respond(w, r, map[string]string{"status": "accepted"}, err, http.StatusAccepted)
}

func (s *Server) allowRequest(w http.ResponseWriter, r *http.Request) bool {
	policies := requestPolicies(r)
	// Clients pace themselves from the RateLimit headers, so they describe the
	// policy closest to exhaustion, not whichever policy was checked last.
	var tightest *ratelimit.Result
	for _, item := range policies {
		result, err := s.Limiter.Allow(r.Context(), item.key, item.policy)
		if err != nil {
			write(w, http.StatusServiceUnavailable, map[string]string{"error": "rate limiter unavailable"})
			return false
		}
		if !result.Allowed {
			for name, value := range ratelimit.Headers(result) {
				w.Header().Set(name, value)
			}
			if item.audit {
				s.auditRejection(r, item)
			}
			write(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return false
		}
		if result.Fallback && s.Log != nil {
			s.Log.Warn("rate_limit.fallback", "policy", item.policy.Name)
		}
		if tightest == nil || result.Remaining < tightest.Remaining {
			chosen := result
			tightest = &chosen
		}
	}
	if tightest != nil {
		for name, value := range ratelimit.Headers(*tightest) {
			w.Header().Set(name, value)
		}
	}
	return true
}

// auditRejection records a rate-limited request under its tenant. Device
// requests are limited before the device signature is checked, so their
// tenant comes from the device record; a request whose tenant cannot be
// established is not recorded rather than filed under another tenant.
func (s *Server) auditRejection(r *http.Request, item appliedLimit) {
	ctx := r.Context()
	if !state.OrganizationBound(ctx) {
		if item.policy.Name != "device" {
			return
		}
		_, _, organizationID, err := s.Store.DevicePublicKey(ctx, r.Header.Get(device.HeaderDevice))
		if err != nil || organizationID == "" {
			return
		}
		ctx = state.WithOrganization(ctx, organizationID)
	}
	if err := s.Store.RecordRateLimitRejection(ctx, item.policy.Name, item.key); err != nil && s.Log != nil {
		s.Log.Warn("rate_limit.rejection_not_recorded", "policy", item.policy.Name, "error", err)
	}
}

type appliedLimit struct {
	key    string
	policy ratelimit.Policy
	audit  bool
}

func requestPolicies(r *http.Request) []appliedLimit {
	minute := time.Minute
	if strings.HasPrefix(r.URL.Path, "/v1/storefront/") {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		name := "storefront-read"
		limit := 120
		if r.Method == http.MethodPost {
			name = "storefront-checkout"
			limit = 10
			if strings.HasSuffix(r.URL.Path, "/webhook") {
				name = "storefront-webhook"
				limit = 300
			}
		}
		return []appliedLimit{{name + ":" + host, ratelimit.Policy{Name: name, Limit: limit, Window: minute}, false}}
	}

	if strings.HasPrefix(r.URL.Path, "/v1/telegram/inbox/") {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		return []appliedLimit{{"inbox-webhook:" + host, ratelimit.Policy{Name: "inbox-webhook", Limit: 120, Window: minute}, false}}
	}
	if strings.HasPrefix(r.URL.Path, "/v1/project-sites/") {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		return []appliedLimit{{"site-policy:" + host, ratelimit.Policy{Name: "site-policy", Limit: 120, Window: minute}, false}}
	}
	if strings.HasPrefix(r.URL.Path, "/v1/device/") && r.URL.Path != "/v1/device/enroll" && !strings.HasPrefix(r.URL.Path, "/v1/device/binaries/") {
		id := r.Header.Get(device.HeaderDevice)
		return []appliedLimit{{"device:" + id, ratelimit.Policy{Name: "device", Limit: 120, Window: minute}, true}}
	}
	p, ok := principalFrom(r.Context())
	if !ok {
		return nil
	}
	userKey, orgKey := "user:"+p.User.ID, "org:"+p.OrganizationID
	if p.AuthMethod == "collector_token" {
		return []appliedLimit{{"cyber-collector:" + p.CredentialID, ratelimit.Policy{Name: "cyber-collector", Limit: 120, Window: minute}, true}, {"cyber-org:" + p.OrganizationID, ratelimit.Policy{Name: "cyber-collector-org", Limit: 1000, Window: minute}, true}}
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return []appliedLimit{{userKey, ratelimit.Policy{Name: "read-user", Limit: 120, Window: minute, FailOpenRead: true}, false},
			{orgKey, ratelimit.Policy{Name: "read-org", Limit: 1200, Window: minute, FailOpenRead: true}, false}}
	}
	if r.Method == http.MethodPost && (r.URL.Path == "/v1/runs" || (strings.Contains(r.URL.Path, "/science/records/") && strings.HasSuffix(r.URL.Path, "/measure")) || strings.HasSuffix(r.URL.Path, "/mobile-studio/scans") || (strings.Contains(r.URL.Path, "/mobile-studio/ideas/") && strings.HasSuffix(r.URL.Path, "/implement")) || strings.HasSuffix(r.URL.Path, "/investment-workspace/research") || strings.HasSuffix(r.URL.Path, "/investment-workspace/impact") || strings.HasSuffix(r.URL.Path, "/income/research") || (strings.Contains(r.URL.Path, "/income/work/") && strings.HasSuffix(r.URL.Path, "/start")) || (strings.Contains(r.URL.Path, "/income/opportunities/") && strings.HasSuffix(r.URL.Path, "/implement"))) {
		return []appliedLimit{{userKey, ratelimit.Policy{Name: "runs-user", Limit: 5, Window: minute}, true},
			{orgKey, ratelimit.Policy{Name: "runs-org", Limit: 30, Window: minute}, true}}
	}
	// Live article preview renders on every pause in typing; it only reads.
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/science/manuscripts/render") {
		return []appliedLimit{{userKey, ratelimit.Policy{Name: "science-render", Limit: 240, Window: minute}, false}}
	}
	if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/science/articles/") && strings.HasSuffix(r.URL.Path, "/builds") {
		return []appliedLimit{{userKey, ratelimit.Policy{Name: "science-build-user", Limit: 10, Window: minute}, true},
			{orgKey, ratelimit.Policy{Name: "science-build-org", Limit: 30, Window: minute}, true}}
	}
	if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/science/bibliography/") && (strings.HasSuffix(r.URL.Path, "/lookup") || strings.HasSuffix(r.URL.Path, "/verify")) {
		return []appliedLimit{{userKey, ratelimit.Policy{Name: "science-doi", Limit: 30, Window: minute}, true}}
	}
	if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/inbox/connections/") && (strings.HasSuffix(r.URL.Path, "/bot") || strings.HasSuffix(r.URL.Path, "/bot/test")) {
		return []appliedLimit{{orgKey, ratelimit.Policy{Name: "inbox-bot-check", Limit: 5, Window: minute}, true}}
	}
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/test") && strings.HasPrefix(r.URL.Path, "/v1/vault/credentials/") {
		return []appliedLimit{{orgKey, ratelimit.Policy{Name: "credential-test", Limit: 5, Window: minute}, true}}
	}
	if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/tokens") {
		return []appliedLimit{{orgKey, ratelimit.Policy{Name: "token-issuance", Limit: 10, Window: time.Hour}, true}}
	}
	return []appliedLimit{{userKey, ratelimit.Policy{Name: "mutation-user", Limit: 60, Window: minute}, false},
		{orgKey, ratelimit.Policy{Name: "mutation-org", Limit: 300, Window: minute}, false}}
}
func decode(w http.ResponseWriter, r *http.Request, out any) error {
	return decodeWithin(w, r, out, 256<<10)
}

// decodeWithin decodes one strict JSON value of at most limit bytes.
func decodeWithin(w http.ResponseWriter, r *http.Request, out any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return decodeFailure(err)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return decodeFailure(err)
	}
	return nil
}

// decodeFailure keeps every malformed body a 400, and says so when the body
// was too large: a bare "invalid input" there hides the one fixable cause.
func decodeFailure(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return fmt.Errorf("%w: the request is larger than %d bytes", state.ErrInvalid, tooLarge.Limit)
	}
	return state.ErrInvalid
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (s *Server) respond(w http.ResponseWriter, r *http.Request, data any, err error, status int) {
	if err == nil {
		write(w, status, data)
		return
	}
	switch {
	case errors.Is(err, state.ErrInvalid):
		write(w, 400, map[string]string{"error": err.Error()})
	case errors.Is(err, state.ErrNotFound):
		write(w, 404, map[string]string{"error": "record not found"})
	case errors.Is(err, state.ErrBudget):
		var limit *state.BudgetError
		if errors.As(err, &limit) {
			write(w, http.StatusPaymentRequired, map[string]any{"error": limit.Error(), "limit": limit.Limit, "until": limit.Until})
		} else {
			write(w, http.StatusPaymentRequired, map[string]string{"error": err.Error()})
		}
	case errors.Is(err, state.ErrConflict):
		var c *state.Conflict
		if errors.As(err, &c) {
			write(w, 409, c)
		} else {
			write(w, 409, map[string]string{"error": err.Error()})
		}
	default:
		if s.Log != nil {
			s.Log.Error("api.error", "method", r.Method, "path", r.URL.Path, "error", err)
		}
		write(w, 503, map[string]string{"error": "storage temporarily unavailable"})
	}
}
func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.CreateSession(r.Context(), in.Title)
	s.respond(w, r, data, err, 201)
}
func (s *Server) submit(w http.ResponseWriter, r *http.Request) {
	var in state.Submit
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	in.Key = r.Header.Get("Idempotency-Key")
	run, err := s.submitRun(r.Context(), in)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	write(w, 202, map[string]string{"id": run.ID, "session_id": run.SessionID, "status": run.Status, "workflow_id": run.WorkflowID})
}

// submitRun admits a run against the budget, routes it by the model policy,
// freezes the organization's autonomy limits and tool policies into its
// configuration, and stores it.
func (s *Server) submitRun(ctx context.Context, in state.Submit) (state.Run, error) {
	if err := s.Store.EnsureBudget(ctx, s.BudgetDefaults); err != nil {
		return state.Run{}, err
	}
	if err := s.Store.AdmitRun(ctx); err != nil {
		return state.Run{}, err
	}
	decision := chooseComplexity(in.Message, in.ProjectID != "", in.ObjectiveID != "", s.Models)
	name := in.Model
	if name == "" {
		name = decision.Model
	}
	if name == "" {
		name = s.Model
	}
	if strings.TrimSpace(name) == "" || len(name) > 128 {
		return state.Run{}, state.ErrInvalid
	}
	roleModels, err := s.connectedRoleModels(ctx)
	if err != nil {
		return state.Run{}, err
	}
	var fallbacks map[string][]string
	var routing *state.RoutingDecision
	if !s.LegacySpecialists {
		if fallbacks, err = s.connectedFallbacks(ctx); err != nil {
			return state.Run{}, err
		}
		if routing, err = s.applyModelPolicy(ctx, in, decision.Tier, &name, roleModels, fallbacks); err != nil {
			return state.Run{}, err
		}
	}
	strategySelection, err := s.applyInvestmentStrategyRoutes(ctx, in, &name, roleModels, fallbacks)
	if err != nil {
		return state.Run{}, err
	}
	if routing != nil && strategySelection != nil && strategySelection.Setup != nil {
		for role, reference := range strategySelection.Setup.Models {
			if reference != "" {
				delete(routing.Explored, role)
				delete(routing.APINexRoutes, role)
			}
		}
	}
	config := durable.ConfigWithPolicy(name, roleModels, decision.Tier, decision.Score, decision.Effort)
	if !s.LegacySpecialists {
		config = durable.WithResumableSpecialists(config, fallbacks)
		config.Routing = routing
	}
	settings, err := s.Store.Settings(ctx)
	if err != nil {
		return state.Run{}, err
	}
	policies, err := s.Store.ToolPolicies(ctx)
	if err != nil {
		return state.Run{}, err
	}
	config, err = s.scopeInvestmentImpact(ctx, in, config)
	if err != nil {
		return state.Run{}, err
	}
	config = strategyResearchConfig(config, strategySelection)
	return s.Store.Submit(ctx, in, durable.ApplyOrganizationPolicy(config, settings, policies))
}

// connectedRoleModels keeps the configured specialist routes whose provider
// has a credential.
func (s *Server) connectedRoleModels(ctx context.Context) (map[string]string, error) {
	roleModels := map[string]string{}
	for role, reference := range s.RoleModels {
		providerName, _, parseErr := provider.ParseReference(reference)
		if parseErr != nil {
			continue
		}
		connected, err := s.providerConnected(ctx, providerName)
		if err != nil {
			return nil, err
		}
		if connected {
			roleModels[role] = reference
		}
	}
	return roleModels, nil
}

// connectedFallbacks keeps only fallback routes whose provider has a usable
// credential, so a run never freezes a route it cannot call.
func (s *Server) connectedFallbacks(ctx context.Context) (map[string][]string, error) {
	connected := map[string]bool{}
	result := map[string][]string{}
	for role, references := range s.FallbackModels {
		for _, reference := range references {
			providerName, _, err := provider.ParseReference(reference)
			if err != nil {
				continue
			}
			ok, known := connected[providerName]
			if !known {
				if ok, err = s.providerConnected(ctx, providerName); err != nil {
					return nil, err
				}
				connected[providerName] = ok
			}
			if ok {
				result[role] = append(result[role], reference)
			}
		}
	}
	return result, nil
}

// resume ends the provider wait of a run whose steps parked on exhausted
// quota; each parked step retries from its saved checkpoint.
func (s *Server) resume(w http.ResponseWriter, r *http.Request) {
	err := s.Store.ResumeRun(r.Context(), r.PathValue("id"))
	s.respond(w, r, map[string]string{"id": r.PathValue("id"), "status": "resume requested"}, err, http.StatusAccepted)
}

func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	err := s.Store.Cancel(r.Context(), r.PathValue("id"))
	s.respond(w, r, map[string]string{"id": r.PathValue("id"), "status": "cancellation requested"}, err, 202)
}
func number(r *http.Request, key string, defaultValue int) (int, error) {
	v := r.URL.Query().Get(key)
	if v == "" {
		return defaultValue, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, state.ErrInvalid
	}
	return n, nil
}
func (s *Server) list(w http.ResponseWriter, r *http.Request, table string) {
	limit, err := number(r, "limit", 20)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	offset, err := number(r, "offset", 0)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	q := r.URL.Query()
	data, err := s.Store.List(r.Context(), table, state.Filter{ProjectID: q.Get("project_id"), SessionID: q.Get("session_id"), RunID: q.Get("run_id"), DeviceID: q.Get("device_id"), Status: q.Get("status"), Query: q.Get("query"), Limit: limit, Offset: offset})
	s.respond(w, r, data, err, 200)
}

func (s *Server) registerDevice(w http.ResponseWriter, r *http.Request) {
	var in state.RegisterDeviceInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.RegisterDevice(r.Context(), in)
	s.respond(w, r, data, err, http.StatusCreated)
}

func (s *Server) updateDevice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.UpdateDeviceStatus(r.Context(), r.PathValue("id"), in.Status)
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) submitDeviceJob(w http.ResponseWriter, r *http.Request) {
	var in state.DeviceJobInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if len(in.Input) == 0 {
		in.Input = json.RawMessage(`{}`)
	}
	in.Key = r.Header.Get("Idempotency-Key")
	if in.Action == "command.run" {
		approval, err := s.Store.RequestDeviceJobApproval(r.Context(), in)
		s.respond(w, r, approval, err, http.StatusAccepted)
		return
	}
	job, err := s.Store.SubmitDeviceJob(r.Context(), in)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	write(w, http.StatusAccepted, job)
}

func (s *Server) decideApproval(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	if action != "approve" && action != "deny" {
		write(w, http.StatusNotFound, map[string]string{"error": "unknown action"})
		return
	}
	current, err := s.Store.Approval(r.Context(), r.PathValue("id"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if current.ResourceType == "cyberguard_response" {
		if !cyberHuman(w, r) {
			return
		}
		var in struct {
			Hash string `json:"proposal_hash"`
		}
		if e := decode(w, r, &in); e != nil {
			s.respond(w, r, nil, e, 0)
			return
		}
		if in.Hash != current.ProposalHash {
			s.respond(w, r, nil, state.ErrConflict, 0)
			return
		}
	}
	approval, err := s.Store.DecideApproval(r.Context(), r.PathValue("id"), action)
	s.respond(w, r, approval, err, http.StatusOK)
}

func (s *Server) cancelDeviceJob(w http.ResponseWriter, r *http.Request) {
	err := s.Store.CancelDeviceJob(r.Context(), r.PathValue("id"))
	s.respond(w, r, map[string]string{"id": r.PathValue("id"), "status": "cancellation requested"}, err, http.StatusAccepted)
}

func (s *Server) deviceHeartbeat(w http.ResponseWriter, r *http.Request) {
	deviceID, nonce, body, err := s.signedDeviceRequest(w, r)
	if err != nil {
		return
	}
	var in struct {
		Version string `json:"version"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&in); err != nil || decoder.Decode(new(any)) != io.EOF {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	data, err := s.Store.HeartbeatDevice(r.Context(), deviceID, nonce, in.Version)
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) deviceJobNext(w http.ResponseWriter, r *http.Request) {
	deviceID, nonce, _, err := s.signedDeviceRequest(w, r)
	if err != nil {
		return
	}
	spec, err := s.Store.ClaimDeviceJob(r.Context(), deviceID, nonce)
	if errors.Is(err, state.ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.respond(w, r, spec, err, http.StatusOK)
}

func (s *Server) deviceJobStarted(w http.ResponseWriter, r *http.Request) {
	deviceID, nonce, body, err := s.signedDeviceRequest(w, r)
	if err != nil {
		return
	}
	var in struct {
		JobID string `json:"job_id"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&in); err != nil || decoder.Decode(new(any)) != io.EOF || in.JobID != r.PathValue("id") {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	err = s.Store.MarkDeviceJobRunning(r.Context(), in.JobID, deviceID, nonce)
	s.respond(w, r, map[string]string{"id": in.JobID, "status": "running"}, err, http.StatusOK)
}

func (s *Server) deviceJobLease(w http.ResponseWriter, r *http.Request) {
	deviceID, nonce, body, err := s.signedDeviceRequest(w, r)
	if err != nil {
		return
	}
	var in struct {
		JobID string `json:"job_id"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&in); err != nil || decoder.Decode(new(any)) != io.EOF || in.JobID != r.PathValue("id") {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	control, err := s.Store.RenewDeviceJobLease(r.Context(), in.JobID, deviceID, nonce)
	s.respond(w, r, control, err, http.StatusOK)
}

func (s *Server) deviceJobReceipt(w http.ResponseWriter, r *http.Request) {
	deviceID, nonce, body, err := s.signedDeviceRequest(w, r)
	if err != nil {
		return
	}
	var receipt device.SignedReceipt
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&receipt); err != nil || decoder.Decode(new(any)) != io.EOF {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	var payload device.ReceiptPayload
	if err = json.Unmarshal(receipt.Payload, &payload); err != nil || payload.JobID != r.PathValue("id") || payload.DeviceID != deviceID {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	if err = s.Store.RecordDeviceTransfer(r.Context(), deviceID, nonce, len(body)); err == nil {
		err = s.Store.CompleteDeviceJob(r.Context(), receipt)
	}
	s.respond(w, r, map[string]string{"id": payload.JobID, "status": payload.Status}, err, http.StatusOK)
}

func (s *Server) signedDeviceRequest(w http.ResponseWriter, r *http.Request) (string, string, []byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return "", "", nil, err
	}
	deviceID := r.Header.Get(device.HeaderDevice)
	public, status, organizationID, err := s.Store.DevicePublicKey(r.Context(), deviceID)
	if err != nil || status != "active" || len(public) != ed25519.PublicKeySize {
		write(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized device"})
		return "", "", nil, errors.New("unauthorized device")
	}
	nonce, err := device.VerifyRequest(r, body, public, time.Now().UTC())
	if err != nil {
		write(w, http.StatusUnauthorized, map[string]string{"error": "invalid device signature"})
		return "", "", nil, err
	}
	*r = *r.WithContext(state.WithOrganization(r.Context(), organizationID))
	return deviceID, nonce, body, nil
}
func (s *Server) messages(w http.ResponseWriter, r *http.Request) {
	limit, err := number(r, "limit", 100)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	offset, err := number(r, "offset", 0)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.Messages(r.Context(), r.PathValue("id"), limit, offset)
	s.respond(w, r, data, err, 200)
}
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	after, err := number(r, "after", 0)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.Events(r.Context(), r.PathValue("id"), int64(after))
	s.respond(w, r, data, err, 200)
}
func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var in state.ProjectInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.CreateProject(r.Context(), in)
	s.respond(w, r, data, err, http.StatusCreated)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	var in state.ProjectInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.UpdateProject(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) createObjective(w http.ResponseWriter, r *http.Request) {
	var in state.ObjectiveInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.CreateObjective(r.Context(), in)
	s.respond(w, r, data, err, http.StatusCreated)
}

func (s *Server) updateObjective(w http.ResponseWriter, r *http.Request) {
	var in state.ObjectiveInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.UpdateObjective(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) propose(w http.ResponseWriter, r *http.Request) {
	var in state.DecisionInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	// User proposal retries are separate from run/tool operation keys.
	data, err := s.Store.Propose(r.Context(), "", "", "user", in)
	s.respond(w, r, data, err, 201)
}
func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	if action != "accept" && action != "reject" && action != "supersede" {
		write(w, 404, map[string]string{"error": "unknown action"})
		return
	}
	data, err := s.Store.Decide(r.Context(), r.PathValue("id"), action)
	s.respond(w, r, data, err, 200)
}

type credentialRequest struct {
	Provider    string `json:"provider"`
	Label       string `json:"label"`
	BaseURL     string `json:"base_url"`
	WorkspaceID string `json:"workspace_id"`
	Secret      string `json:"secret"`
}

func normalizeCredentialRequest(in *credentialRequest) error {
	in.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	in.Label = strings.TrimSpace(in.Label)
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.WorkspaceID = strings.TrimSpace(in.WorkspaceID)
	if !validCredentialSecret(in.Secret) {
		return state.ErrInvalid
	}
	return nil
}

func validCredentialSecret(secret string) bool {
	return len([]rune(secret)) >= 8 && len(secret) <= 16<<10
}

func lastFour(secret string) string {
	runes := []rune(secret)
	return string(runes[len(runes)-4:])
}

func (s *Server) listCredentials(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.ListCredentials(r.Context())
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) createCredential(w http.ResponseWriter, r *http.Request) {
	if s.Vault == nil {
		write(w, http.StatusServiceUnavailable, map[string]string{"error": "credential vault is unavailable"})
		return
	}
	var in credentialRequest
	if err := decode(w, r, &in); err != nil || normalizeCredentialRequest(&in) != nil {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	id := state.ID()
	suffix, err := credentialLastFour(in.Provider, in.Secret)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	ciphertext, nonce, err := s.Vault.Seal(id, in.Provider, in.Secret)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.CreateCredential(r.Context(), id, state.CredentialInput{
		Provider: in.Provider, Label: in.Label, BaseURL: in.BaseURL, WorkspaceID: in.WorkspaceID,
		Ciphertext: ciphertext, Nonce: nonce, LastFour: suffix, KeyVersion: s.Vault.Version(),
	})
	s.respond(w, r, data, err, http.StatusCreated)
}

func (s *Server) rotateCredential(w http.ResponseWriter, r *http.Request) {
	if s.Vault == nil {
		write(w, http.StatusServiceUnavailable, map[string]string{"error": "credential vault is unavailable"})
		return
	}
	var in struct {
		Secret      string  `json:"secret"`
		BaseURL     *string `json:"base_url"`
		WorkspaceID *string `json:"workspace_id"`
	}
	if err := decode(w, r, &in); err != nil || !validCredentialSecret(in.Secret) {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	id := r.PathValue("id")
	provider, label, baseURL, workspaceID, err := s.Store.CredentialIdentity(r.Context(), id)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if provider == "stripe-store" {
		write(w, 409, map[string]string{"error": "Stripe storefront connections are immutable. Disable the current shop and create a replacement in IncomeManager."})
		return
	}
	if in.BaseURL != nil {
		baseURL = strings.TrimSpace(*in.BaseURL)
	}
	if in.WorkspaceID != nil {
		workspaceID = strings.TrimSpace(*in.WorkspaceID)
	}
	suffix, err := credentialLastFour(provider, in.Secret)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	ciphertext, nonce, err := s.Vault.Seal(id, provider, in.Secret)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.RotateCredential(r.Context(), id, state.CredentialInput{
		Provider: provider, Label: label, BaseURL: baseURL, WorkspaceID: workspaceID,
		Ciphertext: ciphertext, Nonce: nonce, LastFour: suffix, KeyVersion: s.Vault.Version(),
	})
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) revokeCredential(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RevokeCredential(r.Context(), r.PathValue("id"))
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) testCredential(w http.ResponseWriter, r *http.Request) {
	if s.Vault == nil {
		write(w, http.StatusServiceUnavailable, map[string]string{"error": "credential vault is unavailable"})
		return
	}
	var in struct {
		Model       string `json:"model"`
		WorkspaceID string `json:"workspace_id"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	in.WorkspaceID = strings.TrimSpace(in.WorkspaceID)
	if len(in.Model) > 128 || len(in.WorkspaceID) > 128 {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	credential, err := s.Store.CredentialForTest(r.Context(), r.PathValue("id"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if credential.Provider == "stripe-store" {
		write(w, 409, map[string]string{"error": "Use IncomeManager test checkout to verify this merchant connection; it is not a model credential."})
		return
	}
	if credential.Provider == "apinex" || modelcatalog.Host(credential.Provider, credential.BaseURL) == "api.apinex.bond" {
		testModel := strings.TrimSpace(in.Model)
		if testModel == "" {
			testModel = providercheck.DefaultModel("apinex")
		}
		if gateErr := s.Store.CheckAPINex(r.Context(), testModel); gateErr != nil {
			write(w, 409, map[string]string{"error": gateErr.Error()})
			return
		}
	}
	// Every provider, including custom base URLs, is tested under the same
	// network rules as the worker that will use the credential.
	host := modelcatalog.Host(credential.Provider, credential.BaseURL)
	if err = s.Store.CheckEgress(r.Context(), host); err != nil {
		if errors.Is(err, egress.ErrBlocked) {
			write(w, 403, map[string]string{"error": "Provider host " + host + " is blocked by network egress rules"})
			return
		}
		s.respond(w, r, nil, err, 0)
		return
	}
	secret, err := s.Vault.Open(credential.ID, credential.Provider, credential.Ciphertext, credential.Nonce)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	workspaceID := credential.WorkspaceID
	if in.WorkspaceID != "" {
		workspaceID = in.WorkspaceID
	}
	client := egress.Client(&http.Client{Timeout: 15 * time.Second}, s.Store, s.EgressOptions)
	defer client.CloseIdleConnections()
	result := providercheck.Check(ctx, client, credential.Provider, credential.BaseURL, workspaceID, secret, strings.TrimSpace(in.Model))
	outcome := "failed"
	if result.Status == "connected" {
		outcome = "succeeded"
	}
	if err = s.Store.RecordCredentialTest(r.Context(), credential.ID, credential.Provider, result.Model, workspaceID, outcome, result.LatencyMS); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	write(w, http.StatusOK, result)
}

func (s *Server) createWork(w http.ResponseWriter, r *http.Request) {
	var in state.WorkInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if strings.HasPrefix(in.Brief.Source, "investment-market-") {
		s.respond(w, r, nil, fmt.Errorf("%w: market snapshots must be created by the investment adapter", state.ErrInvalid), 0)
		return
	}
	in.Key = r.Header.Get("Idempotency-Key")
	data, err := s.Store.CreateWork(r.Context(), in)
	s.respond(w, r, data, err, http.StatusCreated)
}

func contextWithTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

// bearerToken returns the presented bearer credential, or "" when the
// request carried none or another scheme.
func bearerToken(r *http.Request) string {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.Contains(token, " ") {
		return ""
	}
	return token
}

func authMethodOf(r *http.Request) string {
	token := bearerToken(r)
	switch {
	case token == "":
		return "none"
	case strings.HasPrefix(token, "jv_alien_"):
		return "alien"
	case strings.HasPrefix(token, "jv_pat_") || strings.HasPrefix(token, "jv_svc_"):
		return "bearer"
	}
	return "session"
}
