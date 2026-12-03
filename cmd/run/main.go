package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	gcloudtasks "cloud.google.com/go/cloudtasks/apiv2"
	cloudfr "cloud.google.com/go/firestore"
	"github.com/markxp/govanityurls"
	oo "github.com/markxp/govanityurls/auth/oauth2"
	"github.com/markxp/govanityurls/auth/oidc"
	"github.com/markxp/govanityurls/contrib/bitbucket"
	"github.com/markxp/govanityurls/contrib/gcp/cloudsourcerepo"
	"github.com/markxp/govanityurls/contrib/gcp/cloudtasks"
	firestorestore "github.com/markxp/govanityurls/contrib/gcp/firestore"
	"github.com/markxp/govanityurls/contrib/gcp/gcplog"
	"github.com/markxp/govanityurls/contrib/github"
	"github.com/markxp/govanityurls/registry"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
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

	clientID := strings.TrimSpace(os.Getenv("OAUTH_CLIENT_ID"))
	clientSecret := strings.TrimSpace(os.Getenv("OAUTH_CLIENT_SECRET"))
	redirectURL := strings.TrimSpace(os.Getenv("OAUTH_REDIRECT_URL"))

	oauthConfig := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURL,
		Scopes:       []string{"openid", "email"},
		Endpoint:     google.Endpoint,
	}

	var allowedEmails []string
	if emailsStr := os.Getenv("ALLOWED_EMAILS"); emailsStr != "" {
		for _, e := range strings.Split(emailsStr, ",") {
			if trimmed := strings.TrimSpace(e); trimmed != "" {
				allowedEmails = append(allowedEmails, trimmed)
			}
		}
	}

	var allowedDomains []string
	if domainsStr := os.Getenv("ALLOWED_DOMAINS"); domainsStr != "" {
		for _, d := range strings.Split(domainsStr, ",") {
			if trimmed := strings.TrimSpace(d); trimmed != "" {
				allowedDomains = append(allowedDomains, trimmed)
			}
		}
	}

	// Required: Cloud Run scales horizontally, and /_admin/login and /_admin/callback
	// may land on different instances, so every instance must share the same key.
	stateSecretStr := os.Getenv("OAUTH_STATE_SECRET")
	if err := validateAuthConfig(clientID, clientSecret, redirectURL, stateSecretStr, allowedEmails, allowedDomains); err != nil {
		slog.Error("Invalid OAuth/authorization configuration", slog.Any("error", err))
		os.Exit(1)
	}
	stateSecret := []byte(stateSecretStr)

	authMiddleware, loginHandler, callbackHandler := oo.New(
		oauthConfig,
		stateSecret,
		"/_admin/login",
		"/_admin",
		oo.WithAllowedEmails(allowedEmails),
		oo.WithAllowedDomains(allowedDomains),
		oo.WithLogger(logger),
	)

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

	var internalMiddleware govanityurls.Middleware
	if queuePath := strings.TrimSpace(os.Getenv("CLOUD_TASKS_QUEUE")); queuePath != "" {
		targetURL := strings.TrimSpace(os.Getenv("CLOUD_TASKS_TARGET_URL"))
		taskSA := strings.TrimSpace(os.Getenv("CLOUD_TASKS_SERVICE_ACCOUNT"))
		if targetURL == "" || taskSA == "" {
			slog.Error("CLOUD_TASKS_TARGET_URL and CLOUD_TASKS_SERVICE_ACCOUNT must be set when CLOUD_TASKS_QUEUE is configured")
			os.Exit(1)
		}
		audience := strings.TrimSpace(os.Getenv("CLOUD_TASKS_OIDC_AUDIENCE"))
		if audience == "" {
			audience = targetURL
		}

		tasksClient, err := gcloudtasks.NewClient(ctx)
		if err != nil {
			slog.Error("Failed to initialize Cloud Tasks client", slog.Any("error", err))
			os.Exit(1)
		}
		submitter, err := cloudtasks.NewSubmitter(
			tasksClient,
			queuePath,
			targetURL,
			taskSA,
			cloudtasks.WithAudience(audience),
			cloudtasks.WithLogger(logger),
		)
		if err != nil {
			slog.Error("Invalid Cloud Tasks submitter configuration", slog.Any("error", err))
			os.Exit(1)
		}
		appOpts = append(appOpts, govanityurls.WithTaskSubmitter(submitter))
		internalMiddleware = oidc.New(audience, []string{taskSA}, oidc.WithLogger(logger))
	}

	app := govanityurls.NewApp(store, appOpts...)

	mux := http.NewServeMux()
	registerRoutes(mux, app, authMiddleware, loginHandler, callbackHandler, internalMiddleware)

	healthPort := os.Getenv("HEALTH_PORT")
	if healthPort == "" {
		healthPort = "8081"
	}

	healthServer := &http.Server{
		Addr: ":" + healthPort,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("ok"))
		}),
	}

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
		slog.Info("Starting health check server on Cloud Run", slog.String("port", healthPort))
		if err := healthServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Failed to start health check server", slog.Any("error", err))
		}
	}()

	go func() {
		slog.Info("Starting HTTP server on Cloud Run", slog.String("port", port))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Failed to start server", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	<-stop
	slog.Info("Shutting down server gracefully...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := healthServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("Failed to gracefully shutdown health check server", slog.Any("error", err))
	}

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("Failed to gracefully shutdown server", slog.Any("error", err))
		os.Exit(1)
	}

	slog.Info("Server stopped")
}

func registerRoutes(
	mux *http.ServeMux,
	app *govanityurls.App,
	authMiddleware govanityurls.Middleware,
	loginHandler http.Handler,
	callbackHandler http.Handler,
	internalMiddleware govanityurls.Middleware,
) {
	mux.Handle("GET /_admin/login", loginHandler)
	mux.Handle("GET /_admin/callback", callbackHandler)

	opts := []govanityurls.HandlerOption{
		govanityurls.WithAdminMiddleware(authMiddleware),
	}
	if internalMiddleware != nil {
		opts = append(opts, govanityurls.WithInternalMiddleware(internalMiddleware))
	}

	app.RegisterHandlers(mux, opts...)
}

func validateAuthConfig(clientID, clientSecret, redirectURL, stateSecret string, allowedEmails, allowedDomains []string) error {
	if clientID == "" {
		return errors.New("OAUTH_CLIENT_ID environment variable is not set")
	}
	if clientSecret == "" {
		return errors.New("OAUTH_CLIENT_SECRET environment variable is not set")
	}
	if redirectURL == "" {
		return errors.New("OAUTH_REDIRECT_URL environment variable is not set")
	}
	if len(stateSecret) < 32 {
		return errors.New("OAUTH_STATE_SECRET must be set to at least 32 bytes (shared across all instances)")
	}
	if len(allowedEmails) == 0 && len(allowedDomains) == 0 {
		return errors.New("at least one of ALLOWED_EMAILS or ALLOWED_DOMAINS must be configured")
	}
	return nil
}
