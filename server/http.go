package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/pprof"
	"strconv"
	"time"

	api "gopkg.in/fukata/golang-stats-api-handler.v1"

	"github.com/getsentry/sentry-go"
	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-gonic/contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/thoas/picfit"
	"github.com/thoas/picfit/config"
	"github.com/thoas/picfit/failure"
	"github.com/thoas/picfit/middleware"
	"github.com/thoas/picfit/signature"
	"github.com/thoas/stats"
)

type HTTPServer struct {
	config    *config.Config
	engine    *gin.Engine
	processor *picfit.Processor
	timeouts  timeouts
}

func NewHTTPServer(cfg *config.Config, processor *picfit.Processor) (*HTTPServer, error) {
	server := &HTTPServer{
		config:    cfg,
		processor: processor,
	}
	if err := server.Init(); err != nil {
		return nil, err
	}

	return server, nil
}

func (s *HTTPServer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	s.engine.ServeHTTP(w, req)
}

func (s *HTTPServer) Init() error {
	timeouts, err := newTimeouts(s.config.Options)
	if err != nil {
		return err
	}
	s.timeouts = timeouts

	presets, err := middleware.ParsePresets(s.config.Options.Presets)
	if err != nil {
		return fmt.Errorf("options.presets: %w", err)
	}
	if s.config.Options.OnlyPresets && len(presets) == 0 {
		return fmt.Errorf("options.only_presets: no preset is configured")
	}
	algorithms, err := signature.ParseAlgorithms(s.config.Options.SignatureAlgorithms)
	if err != nil {
		return fmt.Errorf("options.signature_algorithms: %w", err)
	}
	cacheControl := s.config.Options.CacheControl
	if cacheControl == "" {
		cacheControl = defaultCacheControl
	}

	var (
		router    = gin.New()
		handlers  = &handlers{processor: s.processor, cacheControl: cacheControl}
		endpoints = []endpoint{
			{
				pattern: "redirect",
				handler: failure.Handle(handlers.redirect),
				method:  router.GET,
				route:   "redirect",
			},
			{
				pattern: "display",
				handler: failure.Handle(handlers.display),
				method:  router.GET,
				route:   "display",
			},
			{
				pattern: "get",
				handler: failure.Handle(handlers.get),
				method:  router.GET,
				route:   "get",
			},
		}
	)

	if s.config.Options.EnableDisplayBody {
		// the source in the body: what a caller holding it already sends, sparing a read of
		// the source storage. The signature of a GET signs its POST alike, and a signed url is
		// public: kept to allowed_ip_addresses, so that its readers cannot replace the image
		// stored under its key.
		endpoints = append(endpoints, endpoint{
			pattern:    "display",
			handler:    failure.Handle(handlers.display),
			method:     router.POST,
			route:      "display",
			restricted: true,
		})
	}

	// the client IP address is read from X-Forwarded-For and X-Real-IP only when the request
	// comes from a trusted proxy: gin trusts every proxy by default, which let any client
	// choose its IP address and pass allowed_ip_addresses
	if err := router.SetTrustedProxies(s.config.Options.TrustedProxies); err != nil {
		return fmt.Errorf("options.trusted_proxies: %w", err)
	}

	router.GET("/healthcheck", handlers.healthcheck(time.Now().UTC()))

	router.Use(middleware.NewLogger(s.processor.Logger))

	if s.config.Debug {
		router.Use(gin.Recovery())
	} else {
		router.Use(middleware.Recover)
	}

	router.Use(middleware.Metrics)

	if s.config.Sentry != nil {
		if err := sentry.Init(sentry.ClientOptions{
			Dsn:  s.config.Sentry.DSN,
			Tags: s.config.Sentry.Tags,
		}); err != nil {
			return err
		}

		router.Use(sentrygin.New(sentrygin.Options{Repanic: true}))
	}

	if s.config.AllowedOrigins != nil && s.config.AllowedMethods != nil {
		allowedOrigins := s.config.AllowedOrigins

		allowAllOrigins := false

		if len(allowedOrigins) == 1 {
			if allowedOrigins[0] == "*" {
				allowAllOrigins = true
			}
		}

		if allowAllOrigins {
			allowedOrigins = nil
		}

		router.Use(cors.New(cors.Config{
			AllowAllOrigins: allowAllOrigins,
			AllowedOrigins:  allowedOrigins,
			AllowedMethods:  s.config.AllowedMethods,
			AllowedHeaders:  s.config.AllowedHeaders,
		}))
	}

	restrictIPAddresses := middleware.RestrictIPAddresses(s.config.Options.AllowedIPAddresses)

	if s.config.Options.EnableStats {
		s := stats.New()

		router.Use(func() gin.HandlerFunc {
			return func(c *gin.Context) {
				beginning, recorder := s.Begin(c.Writer)
				c.Next()
				s.End(beginning, stats.WithRecorder(recorder))
			}
		}())

		router.GET("/sys/stats", restrictIPAddresses, func(c *gin.Context) {
			c.JSON(http.StatusOK, s.Data())
		})
	}

	if s.config.Options.EnableHealth {
		router.GET("/sys/health",
			restrictIPAddresses,
			func(c *gin.Context) {
				c.JSON(http.StatusOK,
					api.GetStats())
			})
	}

	for _, e := range endpoints {
		var views []gin.HandlerFunc
		if e.restricted {
			views = append(views, restrictIPAddresses)
		}
		views = append(views,
			middleware.ParametersParser(),
			middleware.FormatNegotiator(s.config.Engine.AutoFormats, s.config.Engine.Format),
			middleware.KeyParser(),
			middleware.Security(s.config.SecretKey, algorithms),
			middleware.ParametersExpander(middleware.ExpanderOptions{
				Presets:     presets,
				ClientHints: s.config.Options.EnableClientHints,
				OnlyPresets: s.config.Options.OnlyPresets,
			}),
			middleware.URLParser(s.config.Options.MimetypeDetector, s.processor),
			middleware.OperationParser(),
			middleware.RestrictSizes(s.config.Options.AllowedSizes),
			middleware.Route(e.route),
			e.handler,
		)

		e.method(fmt.Sprintf("/%s", e.pattern), views...)

		if s.config.Storage != nil && s.config.Storage.Source != nil {
			e.method(fmt.Sprintf("/%s/*parameters", e.pattern), views...)
		}
	}

	if s.config.Options.EnableInfo {
		router.GET("/info",
			middleware.ParametersParser(),
			middleware.KeyParser(),
			middleware.Security(s.config.SecretKey, algorithms),
			failure.Handle(handlers.info))
	}

	if s.config.Options.EnableUpload {
		router.POST("/upload",
			restrictIPAddresses,
			failure.Handle(handlers.upload))
	}

	if s.config.Options.EnableDelete {
		router.DELETE("/*parameters",
			restrictIPAddresses,
			middleware.ParametersParser(),
			middleware.KeyParser(),
			middleware.ParametersExpander(middleware.ExpanderOptions{Presets: presets}),
			failure.Handle(handlers.delete))
	}

	router.GET("/error", handlers.error)
	router.GET("/panic", handlers.panic)

	if s.config.Options.EnablePrometheus {
		router.GET("/metrics", prometheusHandler())
	}

	if s.config.Options.EnablePprof {
		prefixRouter := router.Group("/debug/pprof")
		{
			prefixRouter.GET("/",
				restrictIPAddresses,
				pprofHandler(pprof.Index))
			prefixRouter.GET("/cmdline",
				restrictIPAddresses,
				pprofHandler(pprof.Cmdline))
			prefixRouter.GET("/profile",
				restrictIPAddresses,
				pprofHandler(pprof.Profile))
			prefixRouter.POST("/symbol",
				restrictIPAddresses,
				pprofHandler(pprof.Symbol))
			prefixRouter.GET("/symbol",
				restrictIPAddresses,
				pprofHandler(pprof.Symbol))
			prefixRouter.GET("/trace",
				restrictIPAddresses,
				pprofHandler(pprof.Trace))
			prefixRouter.GET("/block",
				restrictIPAddresses,
				pprofHandler(pprof.Handler("block").ServeHTTP))
			prefixRouter.GET("/goroutine",
				restrictIPAddresses,
				pprofHandler(pprof.Handler("goroutine").ServeHTTP))
			prefixRouter.GET("/heap",
				restrictIPAddresses,
				pprofHandler(pprof.Handler("heap").ServeHTTP))
			prefixRouter.GET("/mutex",
				restrictIPAddresses,
				pprofHandler(pprof.Handler("mutex").ServeHTTP))
			prefixRouter.GET("/threadcreate",
				restrictIPAddresses,
				pprofHandler(pprof.Handler("threadcreate").ServeHTTP))
		}
	}

	s.engine = router

	return nil
}

func prometheusHandler() gin.HandlerFunc {
	h := promhttp.Handler()
	return func(c *gin.Context) {
		h.ServeHTTP(c.Writer, c.Request)
	}
}

// Run loads a new http server
func (s *HTTPServer) Run(ctx context.Context) error {
	addr := fmt.Sprintf(":%s", strconv.Itoa(s.config.Port))
	srv := &http.Server{
		Addr:              addr,
		Handler:           s.engine.Handler(),
		ReadHeaderTimeout: s.timeouts.readHeader,
		ReadTimeout:       s.timeouts.read,
		IdleTimeout:       s.timeouts.idle,
	}

	cerr := make(chan error, 1)
	go func() {
		s.processor.Logger.Debug(fmt.Sprintf("Starting HTTP server on %s", addr))
		cerr <- srv.ListenAndServe()
	}()
	select {
	case err := <-cerr:
		return err
	case <-ctx.Done():
		s.processor.Logger.Debug("Shutting down HTTP server")
		ctx, cancel := context.WithTimeout(context.Background(), s.timeouts.shutdown)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			return fmt.Errorf("requests are still processed at shutdown: %w", err)
		}
		// the images displayed are stored after their response
		if err := s.processor.Wait(ctx); err != nil {
			return err
		}

		s.processor.Logger.Debug("HTTP server exiting")

		return nil
	}
}
