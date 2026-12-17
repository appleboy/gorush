//go:build lambda

package router

import (
	"context"
	"net/http"

	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/core"
	"github.com/appleboy/gorush/logx"

	"github.com/apex/gateway"
	"github.com/golang-queue/queue"
)

// RunHTTPServer provide run http or https protocol. auth guards the protected
// routes; nil falls back to the static tokens in cfg.API.Auth.Tokens.
func RunHTTPServer(
	ctx context.Context,
	cfg *config.ConfYaml,
	q *queue.Queue,
	auth core.Authenticator,
	s ...*http.Server,
) (err error) {
	if !cfg.Core.Enabled {
		logx.LogAccess.Debug("httpd server is disabled.")
		return nil
	}

	logx.LogAccess.Info("HTTPD server is running on " + cfg.Core.Port + " port.")

	return gateway.ListenAndServe(
		cfg.Core.Address+":"+cfg.Core.Port,
		routerEngine(cfg, q, auth),
	)
}
