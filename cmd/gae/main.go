package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	cloudfr "cloud.google.com/go/firestore"
	"github.com/markxp/govanityurls"
	"github.com/markxp/govanityurls/auth/iap"
	"github.com/markxp/govanityurls/contrib/bitbucket"
	"github.com/markxp/govanityurls/contrib/gcp/cloudsourcerepo"
	firestorestore "github.com/markxp/govanityurls/contrib/gcp/firestore"
	"github.com/markxp/govanityurls/contrib/gcp/gcplog"
	"github.com/markxp/govanityurls/contrib/github"
	"github.com/markxp/govanityurls/registry"
)

func main() {
	projectID := os.Getenv("GOOGLE_CLOUD_PROJECT")
	logger := gcplog.New(os.Stdout, projectID, slog.LevelInfo)
	slog.SetDefault(logger)

	if projectID == "" {
		slog.Error("GOOGLE_CLOUD_PROJECT or PROJECT_ID environment variable is not set")
		os.Exit(1)
	}

	collection := os.Getenv("FIRESTORE_COLLECTION")
	if collection == "" {
		collection = "vanity_urls"
	}

	ctx := context.Background()
	firestoreClient, err := cloudfr.NewClient(ctx, projectID)
	if err != nil {
		slog.Error("Failed to initialize Firestore client", slog.Any("error", err))
		os.Exit(1)
	}

	store, err := firestorestore.NewStorage(firestoreClient, collection)
	if err != nil {
		slog.Error("Invalid Firestore storage configuration", slog.Any("error", err))
		os.Exit(1)
	}

	ghReg, err := github.NewRegistry()
	if err != nil {
		slog.Error("Failed to initialize GitHub registry", slog.Any("error", err))
		os.Exit(1)
	}
	bbReg, err := bitbucket.NewRegistry()
	if err != nil {
		slog.Error("Failed to initialize Bitbucket registry", slog.Any("error", err))
		os.Exit(1)
	}
	registries := []registry.Registry{ghReg, bbReg}

	vanityHost := os.Getenv("VANITY_HOST")
	cacheMaxAgeSec := 300
	if maxAgeStr := os.Getenv("CACHE_MAX_AGE"); maxAgeStr != "" {
		if val, err := strconv.Atoi(maxAgeStr); err == nil {
			cacheMaxAgeSec = val
		}
	}

	iapAudience := os.Getenv("IAP_AUDIENCE")
	if iapAudience == "" {
		slog.Warn("IAP_AUDIENCE environment variable is not set; all IAP-protected requests will fail validation")
	}

	appOpts := []govanityurls.AppOption{
		govanityurls.WithHost(vanityHost),
		govanityurls.WithCacheMaxAge(cacheMaxAgeSec),
		govanityurls.WithLogger(logger),
	}

	if csrProjectID := strings.TrimSpace(os.Getenv("CSR_PROJECT_ID")); csrProjectID != "" {
		csrReg, err := cloudsourcerepo.NewRegistry(ctx, csrProjectID)
		if err != nil {
			slog.Error("Failed to initialize Cloud Source Repositories registry", slog.Any("error", err))
			os.Exit(1)
		}
		registries = append(registries, csrReg)
		appOpts = append(appOpts, govanityurls.WithFallback(csrReg))
	}
	appOpts = append(appOpts, govanityurls.WithRegistries(registries...))

	app := govanityurls.NewApp(store, appOpts...)

	mux := http.NewServeMux()
	iapMiddleware := iap.New(iapAudience, iap.WithLogger(logger))
	app.RegisterHandlers(mux, govanityurls.WithPrivateMiddleware(iapMiddleware))

	mux.HandleFunc("GET /_ah/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
		BaseContext: func(l net.Listener) context.Context {
			return ctx
		},
	}

	app.RegisterShutdownFunc(server)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		slog.Info("Starting HTTP server", slog.String("port", port))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Failed to start server", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	<-stop
	slog.Info("Shutting down server gracefully...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("Failed to gracefully shutdown server", slog.Any("error", err))
		os.Exit(1)
	}

	slog.Info("Server stopped")
}
