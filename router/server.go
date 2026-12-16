package router

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"

	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/core"
	"github.com/appleboy/gorush/logx"
	"github.com/appleboy/gorush/metric"
	"github.com/appleboy/gorush/notify"
	"github.com/appleboy/gorush/status"

	api "github.com/appleboy/gin-status-api"
	"github.com/gin-contrib/logger"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/golang-queue/queue"
	"github.com/mattn/go-isatty"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/thoas/stats"
	"golang.org/x/crypto/acme/autocert"
)

var doOnce sync.Once

func abortWithError(c *gin.Context, code int, message string) {
	c.AbortWithStatusJSON(code, gin.H{
		"code":    code,
		"message": message,
	})
}

func rootHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"text": "Welcome to notification server.",
	})
}

func heartbeatHandler(c *gin.Context) {
	c.AbortWithStatus(http.StatusOK)
}

func versionHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"source":  "https://github.com/appleboy/gorush",
		"version": GetVersion(),
	})
}

func pushHandler(cfg *config.ConfYaml, q *queue.Queue) gin.HandlerFunc {
	return func(c *gin.Context) {
		var form notify.RequestPush
		var msg string

		if err := c.ShouldBindWith(&form, binding.JSON); err != nil {
			msg = "Missing notifications field."
			logx.LogAccess.Debug(err)
			abortWithError(c, http.StatusBadRequest, msg)
			return
		}

		if len(form.Notifications) == 0 {
			msg = "Notifications field is empty."
			logx.LogAccess.Debug(msg)
			abortWithError(c, http.StatusBadRequest, msg)
			return
		}

		if int64(len(form.Notifications)) > cfg.Core.MaxNotification {
			msg = fmt.Sprintf(
				"Number of notifications(%d) over limit(%d)",
				len(form.Notifications),
				cfg.Core.MaxNotification,
			)
			logx.LogAccess.Debug(msg)
			abortWithError(c, http.StatusBadRequest, msg)
			return
		}

		// "tokens" is no longer a required JSON field (FID- or topic-only
		// pushes are valid), so reject notifications with no target at all
		// here to keep returning 400 for them.
		for i := range form.Notifications {
			if !form.Notifications[i].HasTarget() {
				msg = fmt.Sprintf(
					"Notification %d has no target (tokens, fids, to, topic or condition).",
					i,
				)
				logx.LogAccess.Debug(msg)
				abortWithError(c, http.StatusBadRequest, msg)
				return
			}
		}

		// NOTE: the full notify.CheckMessage validation runs in the worker.
		// In sync mode its rejection is returned as failed entries in "logs".

		// Use the request context directly so the context lifecycle is tied
		// to the HTTP request. This avoids leaking a context.WithCancel on
		// every request when running in async mode (sync: false), which was
		// the root cause of the memory leak described in:
		// https://github.com/appleboy/gorush/issues/422
		// https://github.com/appleboy/gorush/issues/518
		ctx := c.Request.Context()

		counts, logs := handleNotification(ctx, cfg, form, q)

		c.JSON(http.StatusOK, gin.H{
			"success": "ok",
			"counts":  counts,
			"logs":    logs,
		})
	}
}

func configHandler(cfg *config.ConfYaml) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.YAML(http.StatusOK, cfg.SanitizedCopy())
	}
}

func metricsHandler(c *gin.Context) {
	promhttp.Handler().ServeHTTP(c.Writer, c.Request)
}

func appStatusHandler(q *queue.Queue) gin.HandlerFunc {
	return func(c *gin.Context) {
		result := status.App{}

		result.Version = GetVersion()
		result.BusyWorkers = q.BusyWorkers()
		result.SuccessTasks = q.SuccessTasks()
		result.FailureTasks = q.FailureTasks()
		result.SubmittedTasks = q.SubmittedTasks()
		result.TotalCount = status.StatStorage.GetTotalCount()
		result.Ios.PushSuccess = status.StatStorage.GetIosSuccess()
		result.Ios.PushError = status.StatStorage.GetIosError()
		result.Android.PushSuccess = status.StatStorage.GetAndroidSuccess()
		result.Android.PushError = status.StatStorage.GetAndroidError()
		result.Huawei.PushSuccess = status.StatStorage.GetHuaweiSuccess()
		result.Huawei.PushError = status.StatStorage.GetHuaweiError()

		c.JSON(http.StatusOK, result)
	}
}

func sysStatsHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, status.Stats.Data())
	}
}

// AuthMiddleware requires "Authorization: Bearer <token>" matching one of the
// configured tokens. When no non-empty token is configured it is a no-op, which
// keeps the API backward compatible.
func AuthMiddleware(tokens []string) gin.HandlerFunc {
	auth := core.NewTokenAuth(tokens)
	if !auth.Enabled() {
		return func(c *gin.Context) {
			c.Next()
		}
	}

	return func(c *gin.Context) {
		if !auth.ValidAuthorization(c.GetHeader("Authorization")) {
			c.Header("WWW-Authenticate", `Bearer realm="gorush"`)
			abortWithError(
				c,
				http.StatusUnauthorized,
				"Unauthorized: missing or invalid bearer token.",
			)
			return
		}
		c.Next()
	}
}

// StatMiddleware response time, status code count, etc.
func StatMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		beginning, recorder := status.Stats.Begin(c.Writer)
		c.Next()
		status.Stats.End(beginning, stats.WithRecorder(recorder))
	}
}

func autoTLSServer(cfg *config.ConfYaml, q *queue.Queue) *http.Server {
	m := autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(cfg.Core.AutoTLS.Host),
		Cache:      autocert.DirCache(cfg.Core.AutoTLS.Folder),
	}

	//nolint:gosec // TLS MinVersion is managed by autocert, not manually configured
	return &http.Server{
		Addr:      ":https",
		TLSConfig: &tls.Config{GetCertificate: m.GetCertificate},
		Handler:   routerEngine(cfg, q),
	}
}

func routerEngine(cfg *config.ConfYaml, q *queue.Queue) *gin.Engine {
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	if cfg.Core.Mode == "debug" {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	}

	log.Logger = zerolog.New(os.Stdout).With().Timestamp().Logger()

	isTerm := isatty.IsTerminal(os.Stdout.Fd())
	if isTerm {
		log.Logger = log.Output(
			zerolog.ConsoleWriter{
				Out:     os.Stdout,
				NoColor: false,
			},
		)
	}

	// Support metrics
	doOnce.Do(func() {
		m := metric.NewMetrics(q)
		prometheus.MustRegister(m)
	})

	// set server mode
	gin.SetMode(cfg.Core.Mode)

	r := gin.New()

	// Global middleware
	r.Use(logger.SetLogger(
		logger.WithUTC(true),
		logger.WithSkipPath([]string{
			cfg.API.HealthURI,
			cfg.API.MetricURI,
		}),
	))
	r.Use(gin.Recovery())
	r.Use(VersionMiddleware())
	r.Use(StatMiddleware())

	// Public routes: never require authentication.
	r.GET(cfg.API.HealthURI, heartbeatHandler)
	r.HEAD(cfg.API.HealthURI, heartbeatHandler)
	r.GET("/version", versionHandler)
	r.GET("/", rootHandler)

	// Protected routes: require a bearer token when api.auth.tokens is set.
	protected := r.Group("", AuthMiddleware(cfg.API.Auth.Tokens))
	protected.GET(cfg.API.StatGoURI, api.GinHandler)
	protected.GET(cfg.API.StatAppURI, appStatusHandler(q))
	protected.GET(cfg.API.ConfigURI, configHandler(cfg))
	protected.GET(cfg.API.SysStatURI, sysStatsHandler())
	protected.POST(cfg.API.PushURI, pushHandler(cfg, q))
	protected.GET(cfg.API.MetricURI, metricsHandler)

	return r
}

// markFailedNotification adds failure logs for all tokens in push notification
func markFailedNotification(
	cfg *config.ConfYaml,
	notification *notify.PushNotification,
	reason string,
) []logx.LogPushEntry {
	logx.LogError.Error(reason)
	logs := make([]logx.LogPushEntry, 0)
	targets := make([]string, 0, len(notification.Tokens)+len(notification.Fids))
	targets = append(targets, notification.Tokens...)
	targets = append(targets, notification.Fids...)
	for _, token := range targets {
		logs = append(logs, logx.GetLogPushEntry(&logx.InputLog{
			ID:        notification.ID,
			Status:    core.FailedPush,
			Token:     token,
			Message:   notification.Message,
			Platform:  notification.Platform,
			Error:     errors.New(reason),
			HideToken: cfg.Log.HideToken,
			Format:    cfg.Log.Format,
		}))
	}

	return logs
}

// isPlatformEnabled checks if the notification platform is enabled in config.
func isPlatformEnabled(cfg *config.ConfYaml, platform int) bool {
	switch platform {
	case core.PlatFormIos:
		return cfg.Ios.Enabled
	case core.PlatFormAndroid:
		return cfg.Android.Enabled
	case core.PlatFormHuawei:
		return cfg.Huawei.Enabled
	default:
		return false
	}
}

// filterEnabledNotifications filters notifications to only those with enabled platforms.
func filterEnabledNotifications(
	cfg *config.ConfYaml, notifications []notify.PushNotification,
) []*notify.PushNotification {
	result := make([]*notify.PushNotification, 0, len(notifications))
	for i := range notifications {
		if isPlatformEnabled(cfg, notifications[i].Platform) {
			result = append(result, &notifications[i])
		}
	}
	return result
}

// countNotificationTargets counts the total number of targets (tokens + fids + topics) in a notification.
func countNotificationTargets(notification *notify.PushNotification) int {
	return notification.TargetCount()
}

// HandleNotification add notification to queue list.
func handleNotification(
	_ context.Context,
	cfg *config.ConfYaml,
	req notify.RequestPush,
	q *queue.Queue,
) (int, []logx.LogPushEntry) {
	// Sync mode only works with the local queue. Keep the result in a local
	// variable because every request shares cfg.
	isLocalSync := core.IsLocalQueue(core.Queue(cfg.Queue.Engine)) && cfg.Core.Sync

	notifications := filterEnabledNotifications(cfg, req.Notifications)

	var (
		count int
		wg    sync.WaitGroup
		mu    sync.Mutex
		logs  = make([]logx.LogPushEntry, 0)
	)

	appendLogs := func(entries []logx.LogPushEntry) {
		mu.Lock()
		logs = append(logs, entries...)
		mu.Unlock()
	}

	for _, notification := range notifications {
		if isLocalSync {
			wg.Add(1)
			if err := q.QueueTask(func(ctx context.Context) error {
				defer wg.Done()
				resp, err := notify.SendNotification(ctx, notification, cfg)
				// keep partial logs even on error (e.g. HMS returns resp and err)
				switch {
				case resp != nil:
					appendLogs(resp.Logs)
				case err != nil:
					// rejected before sending (e.g. CheckMessage failed)
					appendLogs(markFailedNotification(cfg, notification, err.Error()))
				}
				return err
			}); err != nil {
				// QueueTask failed, so the task won't run and won't call wg.Done
				wg.Done()
				appendLogs(markFailedNotification(cfg, notification, err.Error()))
			}
		} else if err := q.Queue(notification); err != nil {
			appendLogs(markFailedNotification(cfg, notification, "max capacity reached"))
		}

		count += countNotificationTargets(notification)
	}

	wg.Wait()

	status.StatStorage.AddTotalCount(int64(count))

	return count, logs
}
