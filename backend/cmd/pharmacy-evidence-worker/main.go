package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cloud.google.com/go/storage"
	"github.com/gin-gonic/gin"
	"github.com/tesserix/helivanta/internal/config"
	"github.com/tesserix/helivanta/internal/httpserver"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/logging"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	if err := run(); err != nil {
		slog.Error("pharmacy evidence worker stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()
	// Pharmacy has no fallback to another module's worker credential.
	cfg.DocumentWorkerDatabaseURL = os.Getenv("PHARMACY_EVIDENCE_WORKER_DATABASE_URL")
	slog.SetDefault(logging.New(cfg.LogLevel))
	slog.Info("starting pharmacy evidence worker", "version", version, "commit", commit)
	if err := cfg.RequireDocumentWorker(); err != nil {
		return errors.New("pharmacy evidence worker requires independent database credentials, private storage, scanner and Temporal configuration")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	db, err := tenantdb.OpenRuntime(ctx, cfg.DocumentWorkerDatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			slog.Error("pharmacy evidence database close unavailable")
		}
	}()
	cloud, err := storage.NewClient(ctx)
	if err != nil {
		return errors.New("private pharmacy evidence storage identity unavailable")
	}
	defer func() {
		if err := cloud.Close(); err != nil {
			slog.Error("pharmacy evidence storage close unavailable")
		}
	}()
	files, err := attachments.NewGCS(cloud, cfg.DocumentQuarantineBucket, cfg.DocumentReleasedBucket)
	if err != nil {
		return err
	}
	scanner, err := attachments.NewClamAV(cfg.ClamAVAddress, 90*time.Second, attachments.MaxFileBytes)
	if err != nil {
		return err
	}
	processor, err := pharmacy.NewPrescriptionImageProcessor(ctx, db, files, scanner)
	if err != nil {
		return err
	}
	licenceProcessor, err := pharmacy.NewLicenceEvidenceProcessor(ctx, db, files, scanner)
	if err != nil {
		return err
	}
	sourceProcessor, err := pharmacy.NewCatalogueSourceProcessor(ctx, db, files, scanner)
	if err != nil {
		return err
	}
	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	c, err := client.DialContext(startup, client.Options{HostPort: cfg.TemporalAddress, Namespace: cfg.TemporalNamespace, Logger: slog.Default()})
	if err != nil {
		return errors.New("private pharmacy evidence workflow client unavailable")
	}
	defer c.Close()
	w := worker.New(c, pharmacy.PrescriptionImageTaskQueue, worker.Options{MaxConcurrentActivityExecutionSize: 2, WorkerStopTimeout: 90 * time.Second})
	w.RegisterWorkflowWithOptions(pharmacy.PrescriptionImageWorkflow, workflow.RegisterOptions{Name: pharmacy.PrescriptionImageWorkflowName})
	w.RegisterActivityWithOptions(processor.ProcessActivity, activity.RegisterOptions{Name: pharmacy.PrescriptionImageActivityName})
	w.RegisterWorkflowWithOptions(pharmacy.LicenceEvidenceWorkflow, workflow.RegisterOptions{Name: pharmacy.LicenceEvidenceWorkflowName})
	w.RegisterActivityWithOptions(licenceProcessor.ProcessActivity, activity.RegisterOptions{Name: pharmacy.LicenceEvidenceActivityName})
	w.RegisterWorkflowWithOptions(pharmacy.CatalogueSourceWorkflow, workflow.RegisterOptions{Name: pharmacy.CatalogueSourceWorkflowName})
	w.RegisterActivityWithOptions(sourceProcessor.ProcessActivity, activity.RegisterOptions{Name: pharmacy.CatalogueSourceActivityName})
	if err := w.Start(); err != nil {
		return errors.New("private pharmacy evidence workflow worker unavailable")
	}
	defer w.Stop()
	cancel()
	gin.SetMode(gin.ReleaseMode)
	gin.DefaultErrorWriter = logging.NewRedactingWriter(gin.DefaultErrorWriter)
	probes := httpserver.New([]httpserver.ReadyCheck{
		{Name: "postgres", Check: db.PingContext},
		{Name: "temporal", Check: func(ctx context.Context) error {
			_, err := c.CheckHealth(ctx, &client.CheckHealthRequest{})
			return err
		}},
		{Name: "scanner", Check: scanner.Ready},
	}, nil)
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: http.TimeoutHandler(probes.Engine, 5*time.Second, "readiness deadline exceeded"), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second}
	errorsCh := make(chan error, 1)
	go func() { errorsCh <- srv.ListenAndServe() }()
	select {
	case <-ctx.Done():
	case err := <-errorsCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return errors.New("pharmacy evidence worker health server unavailable")
		}
	}
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return srv.Shutdown(shutdown)
}
