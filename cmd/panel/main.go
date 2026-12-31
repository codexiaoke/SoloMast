// Command panel runs the SoloMast Go modular-monolith server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/apps/web"
	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/agents"
	agentspg "solomast/internal/agents/pgstore"
	"solomast/internal/analytics"
	analyticspg "solomast/internal/analytics/pgstore"
	"solomast/internal/appstore"
	apppg "solomast/internal/appstore/pgstore"
	"solomast/internal/artifacts"
	artifactspg "solomast/internal/artifacts/pgstore"
	"solomast/internal/backups"
	backupspg "solomast/internal/backups/pgstore"
	"solomast/internal/configs"
	configpg "solomast/internal/configs/pgstore"
	"solomast/internal/connections"
	connectionspg "solomast/internal/connections/pgstore"
	"solomast/internal/delivery"
	"solomast/internal/delivery/gitlocal"
	deliverypg "solomast/internal/delivery/pgstore"
	"solomast/internal/devices"
	devicespg "solomast/internal/devices/pgstore"
	"solomast/internal/errtrack"
	errtrackpg "solomast/internal/errtrack/pgstore"
	"solomast/internal/feedback"
	feedbackpg "solomast/internal/feedback/pgstore"
	"solomast/internal/harness"
	harnesspg "solomast/internal/harness/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/ingress"
	ingresspg "solomast/internal/ingress/pgstore"
	"solomast/internal/logcenter"
	logcenterpg "solomast/internal/logcenter/pgstore"
	"solomast/internal/mcp"
	"solomast/internal/mesh"
	meshpg "solomast/internal/mesh/pgstore"
	"solomast/internal/notify"
	notifypg "solomast/internal/notify/pgstore"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/platform/redact"
	"solomast/internal/platform/webspec"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
	"solomast/internal/system"
	systempg "solomast/internal/system/pgstore"
	"solomast/internal/topology"
	topologypg "solomast/internal/topology/pgstore"
	"solomast/internal/worker"
)

const (
	panelVersion        = "0.1.0-dev"
	defaultListenAddr   = "127.0.0.1:8080"
	httpReadHeaderLimit = 10 * time.Second
	shutdownGracePeriod = 10 * time.Second
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "solomast-panel: %v\n", err)
		os.Exit(1)
	}
}

func run(parent context.Context) error {
	ctx, stop := signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if len(os.Args) == 3 && os.Args[1] == "check-certificate-host" {
		if !webspec.PublicHTTPHost(os.Args[2]) {
			return errors.New("not a public certificate host")
		}
		return nil
	}
	if len(os.Args) == 3 && os.Args[1] == "suggest-panel-certificate" {
		return suggestPanelCertificate(ctx, os.Args[2])
	}
	if len(os.Args) == 2 && os.Args[1] == "panel-certificate" {
		return updatePanelCertificate(ctx)
	}

	webTLS, setupEntry, err := panelTLS()
	if err != nil {
		return fmt.Errorf("configure panel HTTPS: %w", err)
	}
	logger := newLogger()
	listenAddr := envOrDefault("SOLOMAST_LISTEN_ADDR", defaultListenAddr)

	gitHost := gitlocal.New(os.Getenv("SOLOMAST_GIT_SOCKET"))
	var gitSvc *delivery.Service
	var gitWebhooks *delivery.WebhookService
	var gitMirrors *delivery.MirrorService
	var gitImports *delivery.ImportService
	var pool *pgxpool.Pool
	if dsn := strings.TrimSpace(os.Getenv("SOLOMAST_DATABASE_URL")); dsn != "" {
		var err error
		pool, err = pgdb.Open(ctx, dsn)
		if err != nil {
			return fmt.Errorf("connect panel database: %w", err)
		}
		defer pool.Close()
		logger.Info("connected to panel PostgreSQL 17")
	} else {
		logger.Warn("SOLOMAST_DATABASE_URL not set; starting panel without database connection")
	}

	var (
		meshSvc      *mesh.Service
		topologySvc  *topology.Service
		hosting      *ingress.Service
		apps         *appstore.Service
		configStore  configs.Service
		driftSvc     *configs.DriftService
		links        *connections.Service
		deviceSvc    *devices.Service
		gateway      *http.Server
		pinger       httpapi.DatabasePinger
		accessSvc    *access.Service
		agentsSvc    *agents.Service
		projectsSvc  *projects.Service
		feedbackSvc  *feedback.Service
		notifySvc    *notify.Service
		errtrackSvc  *errtrack.Service
		artifactsSvc *artifacts.Service
		analyticsSvc *analytics.Service
		logcenterSvc *logcenter.Service
		backupsSvc   *backups.Service
		systemSvc    *system.Service
		harnessSvc   *harness.Service
		mcpGateway   *mcp.Gateway
		bgWorker     *worker.Runner
	)
	sseBroker := httpapi.NewSSEBroker()

	if pool != nil {
		pinger = pool
		clk := clock.Real()
		cipher, err := loadEnvelopeCipher(logger)
		if err != nil {
			return fmt.Errorf("init envelope cipher: %w", err)
		}

		bgWorker, err = worker.New(worker.Config{
			Pool:   pool,
			Logger: logger,
		})
		if err != nil {
			return fmt.Errorf("init river worker: %w", err)
		}

		accessStore := accesspg.New(pool)
		configDB := &configpg.Store{Pool: pool, Audit: accessStore.InsertAuditLogTx}
		configStore = configDB
		deviceStore := devicespg.New(pool)
		deviceSvc = &devices.Service{Store: deviceStore}
		driftSvc = configs.NewDriftService(configDB, deviceSvc)
		deviceSvc.CheckInventory = driftSvc.Schedule
		issuers, err := mesh.LoadIssuers(os.Getenv("SOLOMAST_MESH_ISSUERS"))
		if err != nil {
			return fmt.Errorf("load network issuers: %w", err)
		}
		meshSvc = &mesh.Service{Fleet: deviceSvc, Store: &meshpg.Store{Pool: pool, Audit: accessStore.InsertAuditLogTx}, Issuers: issuers, CLI: os.Getenv("SOLOMAST_EASYTIER_CLI")}
		topologySvc = &topology.Service{
			Store:  &topologypg.Store{Pool: pool, Audit: accessStore.InsertAuditLogTx},
			Online: deviceSvc.Online,
		}
		bgWorker.BindMetricRetention(deviceStore.ExpireMetrics)
		apps = &appstore.Service{Fleet: deviceSvc, Cipher: cipher, Store: &apppg.Store{Pool: pool, Audit: accessStore.InsertAuditLogTx}}
		hosting = &ingress.Service{Apps: apps, Cipher: cipher, Store: &ingresspg.Store{Pool: pool, Audit: accessStore.InsertAuditLogTx, Schedule: bgWorker.EnqueueRenewalTx}}
		bgWorker.BindHosting(hosting)
		if os.Getenv("SOLOMAST_PANEL_ACME_TERMS") == "1" && os.Getenv("SOLOMAST_LOCAL_BIND") != "" {
			host := os.Getenv("SOLOMAST_PANEL_TLS_HOST")
			closeGateway, err := startPanelGateway(ctx, panelGatewaySocket, host, logger, func(ctx context.Context) error {
				return refreshThroughGateway(ctx, host, accessStore, hosting)
			})
			if err != nil {
				logger.Warn("panel certificate gateway unavailable", "error", err)
			} else {
				defer closeGateway()
			}
		}
		if addr := os.Getenv("SOLOMAST_DEVICE_LISTEN"); addr != "" {
			deviceSvc.Address = os.Getenv("SOLOMAST_DEVICE_ADDRESS")
			gateway, err = httpapi.DeviceGateway(ctx, deviceSvc, accessStore, addr, os.Getenv("SOLOMAST_DEVICE_CERT"), os.Getenv("SOLOMAST_DEVICE_KEY"), os.Getenv("SOLOMAST_LOCAL_BIND"))
			if err != nil {
				return fmt.Errorf("configure device gateway: %w", err)
			}
		}
		accessSvc, err = access.New(accessStore, access.Config{
			Cipher:         cipher,
			Clock:          clk,
			AdminEntryPath: strings.TrimSpace(os.Getenv("SOLOMAST_ADMIN_ENTRY_PATH")),
		})
		if err != nil {
			return fmt.Errorf("init access service: %w", err)
		}
		// Refuse to put reusable credentials behind a key that disappears on restart.
		if strings.TrimSpace(os.Getenv("SOLOMAST_MASTER_KEY")) != "" || strings.TrimSpace(os.Getenv("SOLOMAST_MASTER_KEY_FILE")) != "" {
			links = &connections.Service{
				Vault: access.NewVault(accessSvc, accessStore),
				Store: &connectionspg.Store{Pool: pool, Audit: accessStore.InsertAuditLogTx, Check: accesspg.RequireVaultSession},
				Probe: connections.ReadProbe,
			}
			hosting.PresentDNS = func(ctx context.Context, a appstore.Actor, v webspec.Spec, rows []webspec.HTTPProof) (func() error, error) {
				return links.PresentACME(ctx, access.VaultActor{Actor: access.Actor{UserID: a.User}, Workspace: a.Workspace}, v, rows)
			}
		}

		gitStore := deliverypg.New(pool, accessStore.InsertAuditLogTx)
		gitSvc = delivery.New(gitStore, accessSvc, gitHost)
		gitStore.BindBackupQueue(bgWorker.EnqueueGitBackupTx)
		bgWorker.BindGitBackupHandler(gitSvc)
		gitMirrors = delivery.NewMirrorService(gitSvc, deliverypg.NewMirrorStore(gitStore, bgWorker.EnqueueGitMirrorTx), accessSvc, gitHost)
		bgWorker.BindGitMirrorHandler(gitMirrors)
		gitStore.BindWebhookOutboxQueue(bgWorker.EnqueueGitWebhookOutboxTx)
		gitWebhooks = delivery.NewWebhookService(gitSvc, deliverypg.NewWebhookStore(gitStore, bgWorker.EnqueueGitWebhookTx), accessSvc)
		bgWorker.BindGitWebhookHandler(gitWebhooks)
		systemStore := systempg.New(pool, bgWorker.EnqueueTaskJobTx)
		systemSvc, err = system.New(
			systemStore,
			accessSvc,
			clk,
			system.WithJobCanceler(bgWorker),
			system.WithEventSink(sseBroker),
		)
		if err != nil {
			return fmt.Errorf("init system service: %w", err)
		}
		bgWorker.BindSystemService(systemSvc)
		gitImports = delivery.NewImportService(gitStore, accessSvc, accessSvc, gitHost, systemSvc, bgWorker.EnqueueGitImport)
		bgWorker.BindGitImportHandler(gitImports.ExecuteImport, gitStore.ReserveImportTx)

		harnessStore := harnesspg.New(pool)

		// Compose cross-domain timeline, audit, and research carry-over hooks at the process
		// boundary so projects/pgstore stays decoupled from access, system, and harness pgstores.
		projectsStore := projectspg.New(pool, projectspg.TxHooks{
			OnTimeline: func(txCtx context.Context, tx pgx.Tx, rec projects.TimelineRecord) error {
				return systemStore.InsertTimelineEventTx(txCtx, tx, system.TimelineEvent{
					ID:           rec.ID,
					WorkspaceID:  rec.WorkspaceID,
					OperationID:  rec.OperationID,
					EventType:    rec.EventType,
					ActorID:      rec.ActorID,
					ProjectID:    rec.ProjectID,
					ResourceType: rec.ResourceType,
					ResourceID:   rec.ResourceID,
					Summary:      rec.Summary,
					Metadata:     rec.Metadata,
					OccurredAt:   rec.OccurredAt,
					ReceivedAt:   clk.Now().UTC(),
				})
			},
			OnAudit: func(txCtx context.Context, tx pgx.Tx, rec projects.AuditRecord) error {
				return accessStore.InsertAuditLogTx(txCtx, tx, access.AuditEntry{
					ID:          rec.ID,
					WorkspaceID: rec.WorkspaceID,
					OperationID: rec.OperationID,
					ActorID:     rec.ActorID,
					Action:      rec.Action,
					TargetType:  rec.TargetType,
					TargetID:    rec.TargetID,
					Result:      access.AuditResult(rec.Result),
					IPAddr:      rec.IPAddr,
					Details:     rec.Details,
				})
			},
			LoadIdeaResearch: func(txCtx context.Context, tx pgx.Tx, workspaceID id.WorkspaceID, ideaID id.IdeaID) ([]projects.ResearchCarryOver, error) {
				reports, rErr := harnessStore.ListIdeaResearchReportsTx(txCtx, tx, workspaceID, ideaID)
				if rErr != nil {
					return nil, rErr
				}
				out := make([]projects.ResearchCarryOver, 0, len(reports))
				for _, rpt := range reports {
					out = append(out, projects.ResearchCarryOver{
						ReportID:     rpt.ID.String(),
						Topic:        rpt.Topic,
						Summary:      rpt.Summary,
						MarkdownBody: rpt.MarkdownBody,
						StopReason:   string(rpt.StopReason),
						SourceCount:  len(rpt.Sources),
					})
				}
				return out, nil
			},
		})
		projectsSvc, err = projects.New(projectsStore, accessSvc, clk)
		if err != nil {
			return fmt.Errorf("init projects service: %w", err)
		}
		projectsSvc.SetProjectVisibilityChecker(accessSvc)

		feedbackStore := feedbackpg.New(pool, accessStore.InsertAuditLogTx)
		feedbackSvc, err = feedback.New(feedbackStore, accessSvc, &projectsFeedbackAdapter{svc: projectsSvc}, clk)
		if err != nil {
			return fmt.Errorf("init feedback service: %w", err)
		}

		notifyStore := notifypg.New(pool, accessStore.InsertAuditLogTx, bgWorker.EnqueueNotifyDeliveryTx)
		notifySvc, err = notify.New(notifyStore, accessSvc, cipher, clk, notify.WithEventSink(sseBroker))
		if err != nil {
			return fmt.Errorf("init notify service: %w", err)
		}
		bgWorker.BindNotifyDeliveryHandler(notifySvc)
		accessSvc.SetSecurityAlertHook(func(hookCtx context.Context, alert access.SecurityAlert) {
			sev := notify.SeverityInfo
			switch alert.Severity {
			case "warn":
				sev = notify.SeverityWarn
			case "critical":
				sev = notify.SeverityCritical
			}
			_, nErr := notifySvc.Dispatch(hookCtx, notify.DispatchInput{
				WorkspaceID:  alert.WorkspaceID,
				Category:     notify.CategorySecurity,
				EventType:    alert.EventType,
				Severity:     sev,
				Title:        alert.Title,
				Body:         alert.Body,
				LinkPath:     "/settings?tab=security",
				ResourceType: "security_audit",
				ResourceID:   alert.ActorID.String(),
			})
			if nErr != nil {
				logger.Warn("dispatch security alert notification failed", "event_type", alert.EventType, "err", nErr)
			}
		})
		feedbackSvc.SetOnPublicSubmitted(func(hookCtx context.Context, portal feedback.Portal, item feedback.Item) {
			portalName := portal.DisplayName
			if portalName == "" {
				portalName = portal.ProjectName
			}
			_, nErr := notifySvc.Dispatch(hookCtx, notify.DispatchInput{
				WorkspaceID:  item.WorkspaceID,
				Category:     notify.CategoryFeedback,
				EventType:    "feedback.submitted",
				Severity:     notify.SeverityInfo,
				Title:        fmt.Sprintf("[%s] 收到新用户反馈：%s", portalName, item.Title),
				Body:         item.Detail,
				LinkPath:     fmt.Sprintf("/feedback?feedbackId=%s", item.ID),
				ResourceType: "feedback_item",
				ResourceID:   item.ID,
			})
			if nErr != nil {
				logger.Warn("dispatch public feedback notification failed", "feedback_id", item.ID, "err", nErr)
			}
		})

		errtrackStore := errtrackpg.New(pool, accessStore.InsertAuditLogTx)
		errtrackSvc, err = errtrack.New(errtrackStore, accessSvc, &projectsFeedbackAdapter{svc: projectsSvc}, clk)
		if err != nil {
			return fmt.Errorf("init errtrack service: %w", err)
		}

		artifactsDir := strings.TrimSpace(os.Getenv("SOLOMAST_ARTIFACTS_DIR"))
		if artifactsDir == "" {
			artifactsDir = "/tmp/solomast-artifacts"
		}
		artifactsDisk, err := artifacts.NewDiskStorage(artifactsDir)
		if err != nil {
			return fmt.Errorf("init artifacts storage: %w", err)
		}
		artifactsSvc, err = artifacts.New(artifactspg.New(pool, accessStore.InsertAuditLogTx), accessSvc, artifactsDisk, clk)
		if err != nil {
			return fmt.Errorf("init artifacts service: %w", err)
		}

		analyticsSvc, err = analytics.New(analyticspg.New(pool), accessSvc, clk)
		if err != nil {
			return fmt.Errorf("init analytics service: %w", err)
		}

		logcenterSvc, err = logcenter.New(logcenterpg.New(pool), accessSvc, clk)
		if err != nil {
			return fmt.Errorf("init logcenter service: %w", err)
		}

		backupsDir := strings.TrimSpace(os.Getenv("SOLOMAST_BACKUPS_DIR"))
		if backupsDir == "" {
			backupsDir = "/tmp/solomast-backups"
		}
		backupsDisk, err := backups.NewDiskArchiveStorage(backupsDir)
		if err != nil {
			return fmt.Errorf("init backups storage: %w", err)
		}
		backupsSvc, err = backups.New(backupspg.New(pool), accessSvc, backupsDisk, newRedactedBackupProvider(pool), clk)
		if err != nil {
			return fmt.Errorf("init backups service: %w", err)
		}
		// Wire read-only cross-domain error and feedback counts at the composition root.
		analyticsSvc.SetHealthLinkProvider(func(hctx context.Context, wsID id.WorkspaceID) (map[id.ProjectID]analytics.ProjectHealthCounts, error) {
			out := make(map[id.ProjectID]analytics.ProjectHealthCounts)
			if erows, qerr := pool.Query(hctx,
				`SELECT project_id, COUNT(*)::bigint FROM errtrack.issues WHERE workspace_id = $1 AND status IN ('open', 'regressed') GROUP BY project_id`,
				wsID.String(),
			); qerr == nil {
				for erows.Next() {
					var pid string
					var cnt int64
					if scanErr := erows.Scan(&pid, &cnt); scanErr == nil {
						cur := out[id.ProjectID(pid)]
						cur.OpenErrors = cnt
						out[id.ProjectID(pid)] = cur
					}
				}
				erows.Close()
			}
			if frows, qerr := pool.Query(hctx,
				`SELECT project_id, COUNT(*)::bigint FROM feedback.items WHERE workspace_id = $1 AND status IN ('new', 'triaged', 'planned', 'in_progress') GROUP BY project_id`,
				wsID.String(),
			); qerr == nil {
				for frows.Next() {
					var pid string
					var cnt int64
					if scanErr := frows.Scan(&pid, &cnt); scanErr == nil {
						cur := out[id.ProjectID(pid)]
						cur.OpenFeedback = cnt
						out[id.ProjectID(pid)] = cur
					}
				}
				frows.Close()
			}
			return out, nil
		})
		errtrackSvc.SetAlertHook(func(hookCtx context.Context, ev errtrack.AlertEvent) {
			sev := notify.SeverityWarn
			if ev.Issue.Level == errtrack.LevelFatal || ev.Regressed {
				sev = notify.SeverityCritical
			}
			prefix := "新应用异常"
			eventType := "error.new"
			if ev.Regressed {
				prefix = "已修复异常复发"
				eventType = "error.regressed"
			}
			_, nErr := notifySvc.Dispatch(hookCtx, notify.DispatchInput{
				WorkspaceID:  ev.WorkspaceID,
				Category:     notify.CategorySystem,
				EventType:    eventType,
				Severity:     sev,
				Title:        fmt.Sprintf("[%s] %s (%s): %s", ev.ProjectName, prefix, ev.Issue.ShortCode, ev.Issue.Title),
				Body:         fmt.Sprintf("平台: %s · 环境: %s · 版本: %s · 位置: %s", ev.Issue.Platform, ev.Issue.Environment, ev.Issue.LastRelease, ev.Issue.Culprit),
				LinkPath:     fmt.Sprintf("/errors?issueId=%s", ev.Issue.ID),
				ResourceType: "error_issue",
				ResourceID:   ev.Issue.ID,
			})
			if nErr != nil {
				logger.Warn("dispatch error alert notification failed", "issue_id", ev.Issue.ID, "err", nErr)
			}
		})

		agentsStore := agentspg.New(pool, agentspg.TxHooks{
			OnTimeline: func(txCtx context.Context, tx pgx.Tx, rec agents.TimelineRecord) error {
				return systemStore.InsertTimelineEventTx(txCtx, tx, system.TimelineEvent{
					ID:           rec.ID,
					WorkspaceID:  rec.WorkspaceID,
					OperationID:  rec.OperationID,
					EventType:    rec.EventType,
					ActorID:      rec.ActorID,
					ProjectID:    rec.ProjectID,
					ResourceType: rec.ResourceType,
					ResourceID:   rec.ResourceID,
					Summary:      rec.Summary,
					Metadata:     rec.Metadata,
					OccurredAt:   rec.OccurredAt,
					ReceivedAt:   clk.Now().UTC(),
				})
			},
			OnAudit: func(txCtx context.Context, tx pgx.Tx, rec agents.AuditRecord) error {
				return accessStore.InsertAuditLogTx(txCtx, tx, access.AuditEntry{
					ID:          rec.ID,
					WorkspaceID: rec.WorkspaceID,
					OperationID: rec.OperationID,
					ActorID:     rec.ActorID,
					Action:      rec.Action,
					TargetType:  rec.TargetType,
					TargetID:    rec.TargetID,
					Result:      access.AuditResult(rec.Result),
					IPAddr:      rec.IPAddr,
					Details:     rec.Details,
				})
			},
		})
		agentsSvc, err = agents.New(agentsStore, accessSvc, clk)
		if err != nil {
			return fmt.Errorf("init agents service: %w", err)
		}
		mcpGateway = mcp.NewGateway(mcp.Config{
			Configs: configStore,
			OnAgentReport: func(wsID id.WorkspaceID) {
				sseBroker.PublishWorkspaceEvent(wsID, "agent.reported", struct{}{})
			},
			OnEnvironmentChange: func(wsID id.WorkspaceID) {
				sseBroker.PublishWorkspaceEvent(wsID, "environment.changed", struct{}{})
			},
			OnPlanChange: func(wsID id.WorkspaceID) {
				sseBroker.PublishWorkspaceEvent(wsID, "iteration.changed", struct{}{})
			},
			OnDocumentChange: func(wsID id.WorkspaceID) {
				sseBroker.PublishWorkspaceEvent(wsID, "document.changed", struct{}{})
			},
			OnWorkItemChange: func(wsID id.WorkspaceID) {
				sseBroker.PublishWorkspaceEvent(wsID, "work_item.changed", struct{}{})
			},
			Agents:   agentsSvc,
			Projects: projectsSvc,
			Logger:   logger,
			Version:  panelVersion,
		})

		harnessSvc, err = harness.New(
			harnessStore,
			accessSvc,
			accessSvc,
			clk,
			harness.WithIdeaReader(&projectsHarnessAdapter{svc: projectsSvc}),
			harness.WithProjectReader(&projectsHarnessAdapter{svc: projectsSvc}),
			harness.WithResearchTaskQueue(&systemResearchQueueAdapter{svc: systemSvc}),
			harness.WithStreamSink(sseBroker),
		)
		if err != nil {
			return fmt.Errorf("init harness service: %w", err)
		}
		bgWorker.BindResearchHandler(func(jobCtx context.Context, task system.BackgroundTask) (map[string]any, error) {
			payload, pErr := harness.ParseResearchJobPayload(task.WorkspaceID, task.ActorID, task.ID, task.OperationID, task.Payload)
			if pErr != nil {
				return nil, pErr
			}
			return harnessSvc.ExecuteResearchJob(jobCtx, payload)
		})
	} else {
		var err error
		bgWorker, err = worker.New(worker.Config{Logger: logger})
		if err != nil {
			return fmt.Errorf("init idle worker: %w", err)
		}
	}

	bundle, err := web.Bundle()
	if err != nil {
		return fmt.Errorf("open embedded workbench: %w", err)
	}
	handler := httpapi.NewServer(httpapi.Deps{
		Mesh:              meshSvc,
		Topology:          topologySvc,
		Drift:             driftSvc,
		Web:               bundle,
		Configs:           configStore,
		Connections:       links,
		Hosting:           hosting,
		Apps:              apps,
		Devices:           deviceSvc,
		Feedback:          feedbackSvc,
		Notify:            notifySvc,
		ErrTrack:          errtrackSvc,
		Artifacts:         artifactsSvc,
		Analytics:         analyticsSvc,
		LogCenter:         logcenterSvc,
		Backups:           backupsSvc,
		SetupEntry:        setupEntry,
		Version:           panelVersion,
		Git:               gitSvc,
		GitMirrors:        gitMirrors,
		GitWebhooks:       gitWebhooks,
		GitImports:        gitImports,
		GitHost:           gitHost,
		Logger:            logger,
		DB:                pinger,
		Clock:             clock.Real(),
		Access:            accessSvc,
		Agents:            agentsSvc,
		Projects:          projectsSvc,
		System:            systemSvc,
		Harness:           harnessSvc,
		MCP:               mcpGateway,
		SSE:               sseBroker,
		CookieSecure:      envBool("SOLOMAST_COOKIE_SECURE"),
		RequireAdminEntry: envBool("SOLOMAST_REQUIRE_ADMIN_ENTRY"),
		TrustProxyHeaders: envBool("SOLOMAST_TRUST_PROXY_HEADERS"),
	})

	httpSrv := &http.Server{
		Addr:              listenAddr,
		Handler:           handler,
		TLSConfig:         webTLS,
		ReadHeaderTimeout: httpReadHeaderLimit,
	}
	httpSrv.RegisterOnShutdown(sseBroker.Shutdown)

	if driftSvc != nil {
		life, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			driftSvc.Run(life, func(err error) { logger.Warn("check configuration drift", "error", err) })
		}()
		defer func() { cancel(); <-done }()
	}
	workerDone := make(chan error, 1)
	go func() {
		workerDone <- bgWorker.Start(ctx)
	}()

	errCh := make(chan error, 2)
	if gateway != nil {
		defer func() { _ = gateway.Close() }()
		go func() {
			if err := gateway.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("serve devices: %w", err)
			}
		}()
	}
	go func() {
		logger.Info("solomast panel listening", "addr", listenAddr, "https", webTLS != nil, "version", panelVersion)
		serve := httpSrv.ListenAndServe
		if webTLS != nil {
			serve = func() error { return httpSrv.ListenAndServeTLS("", "") }
		}
		err := serve()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()

	select {
	case err := <-errCh:
		stop()
		if wErr := <-workerDone; wErr != nil && err == nil {
			return fmt.Errorf("background worker: %w", wErr)
		}
		return err
	case <-ctx.Done():
		logger.Info("shutting down solomast panel")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGracePeriod)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown http server: %w", err)
		}
		if wErr := <-workerDone; wErr != nil {
			return fmt.Errorf("background worker: %w", wErr)
		}
		return <-errCh
	}
}

func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if strings.EqualFold(os.Getenv("SOLOMAST_LOG_LEVEL"), "debug") {
		level = slog.LevelDebug
	}
	opts := &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: redact.ReplaceAttr,
	}
	if strings.EqualFold(os.Getenv("SOLOMAST_LOG_FORMAT"), "text") {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string) bool {
	v := strings.TrimSpace(os.Getenv(key))
	return strings.EqualFold(v, "true") || v == "1"
}

func loadEnvelopeCipher(logger *slog.Logger) (*crypto.EnvelopeCipher, error) {
	if raw := strings.TrimSpace(os.Getenv("SOLOMAST_MASTER_KEY")); raw != "" {
		return crypto.DeriveEnvelopeCipher(raw)
	}
	if keyFile := strings.TrimSpace(os.Getenv("SOLOMAST_MASTER_KEY_FILE")); keyFile != "" {
		data, err := os.ReadFile(keyFile) //nolint:gosec // G304: master key file path is configured explicitly by the host administrator
		if err != nil {
			return nil, fmt.Errorf("read master key file: %w", err)
		}
		return crypto.DeriveEnvelopeCipher(string(data))
	}

	ephemeral, err := crypto.RandomToken(32)
	if err != nil {
		return nil, fmt.Errorf("generate ephemeral master key: %w", err)
	}
	logger.Warn("SOLOMAST_MASTER_KEY not set; using ephemeral master key (encrypted secrets will not persist across restarts)")
	return crypto.DeriveEnvelopeCipher(ephemeral)
}

type projectsHarnessAdapter struct {
	svc *projects.Service
}

func (a *projectsHarnessAdapter) ReadIdeaForHarness(
	ctx context.Context,
	actorID id.UserID,
	workspaceID id.WorkspaceID,
	ideaID id.IdeaID,
) (harness.IdeaSnapshot, error) {
	idea, err := a.svc.GetIdea(ctx, actorID, workspaceID, ideaID)
	if err != nil {
		return harness.IdeaSnapshot{}, err
	}
	return harness.IdeaSnapshot{
		ID:       idea.ID,
		Title:    idea.Title,
		Summary:  idea.Summary,
		Category: idea.Category,
		Tags:     idea.Tags,
		Status:   string(idea.Status),
	}, nil
}

func (a *projectsHarnessAdapter) ReadProjectForHarness(
	ctx context.Context,
	actorID id.UserID,
	workspaceID id.WorkspaceID,
	projectID id.ProjectID,
) (harness.ProjectSnapshot, error) {
	prj, err := a.svc.GetProject(ctx, actorID, workspaceID, projectID)
	if err != nil {
		return harness.ProjectSnapshot{}, err
	}
	return harness.ProjectSnapshot{
		ID:      prj.ID,
		Name:    prj.Name,
		Slug:    prj.Slug,
		Summary: prj.Summary,
		Stage:   string(prj.Stage),
		RepoURL: prj.RepoURL,
	}, nil
}

type systemResearchQueueAdapter struct {
	svc *system.Service
}

func (a *systemResearchQueueAdapter) EnqueueResearchTask(
	ctx context.Context,
	req harness.EnqueueResearchTaskRequest,
) (harness.QueuedResearchTask, error) {
	task, err := a.svc.EnqueueTask(ctx, system.EnqueueTaskInput{
		ActorID:      req.ActorID,
		WorkspaceID:  req.WorkspaceID,
		Kind:         worker.KindResearch,
		Queue:        worker.QueueResearch,
		Title:        req.Title,
		CurrentStep:  "queued for research",
		ResourceType: "idea",
		ResourceID:   req.IdeaID.String(),
		IdeaID:       req.IdeaID,
		Payload:      req.Payload,
	})
	if err != nil {
		return harness.QueuedResearchTask{}, err
	}
	return harness.QueuedResearchTask{
		TaskID:      task.ID,
		OperationID: task.OperationID,
	}, nil
}

type projectsFeedbackAdapter struct {
	svc *projects.Service
}

func (a *projectsFeedbackAdapter) CreateProjectTask(
	ctx context.Context,
	workspaceID id.WorkspaceID,
	projectID id.ProjectID,
	actorID id.UserID,
	title, description, priority string,
) (id.WorkItemID, error) {
	prio := projects.WorkItemPriorityMedium
	if priority != "" {
		prio = projects.WorkItemPriority(priority)
	}
	created, err := a.svc.CreateWorkItem(ctx, projects.CreateWorkItemInput{
		ActorID:     actorID,
		WorkspaceID: workspaceID,
		ProjectID:   projectID,
		Title:       title,
		Description: description,
		Status:      projects.WorkItemStatusTodo,
		Priority:    prio,
		Tags:        []string{"feedback"},
	})
	if err != nil {
		return "", err
	}
	return created.ID, nil
}

func (a *systemResearchQueueAdapter) UpdateResearchProgress(
	ctx context.Context,
	workspaceID id.WorkspaceID,
	taskID id.TaskID,
	step string,
	progress *int16,
) error {
	_, err := a.svc.UpdateTaskProgress(ctx, workspaceID, taskID, step, progress)
	return err
}
