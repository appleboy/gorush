package rpc

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"math"
	"net"
	"runtime/debug"
	"strings"
	"sync"

	"firebase.google.com/go/v4/messaging"
	"github.com/appleboy/gorush/config"
	"github.com/appleboy/gorush/core"
	"github.com/appleboy/gorush/logx"
	"github.com/appleboy/gorush/notify"
	"github.com/appleboy/gorush/rpc/proto"

	grpc_middleware "github.com/grpc-ecosystem/go-grpc-middleware"
	grpc_recovery "github.com/grpc-ecosystem/go-grpc-middleware/recovery"
	grpc_prometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"go.opencensus.io/plugin/ocgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

// Server is used to implement gorush grpc server.
type Server struct {
	cfg *config.ConfYaml
	mu  sync.Mutex
	// statusMap stores the serving status of the services this Server monitors.
	statusMap map[string]proto.HealthCheckResponse_ServingStatus
}

// NewServer returns a new Server.
func NewServer(cfg *config.ConfYaml) *Server {
	return &Server{
		cfg:       cfg,
		statusMap: make(map[string]proto.HealthCheckResponse_ServingStatus),
	}
}

// Check implements `service Health`.
func (s *Server) Check(
	ctx context.Context,
	in *proto.HealthCheckRequest,
) (*proto.HealthCheckResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if in.Service == "" {
		// check the server overall health status.
		return &proto.HealthCheckResponse{
			Status: proto.HealthCheckResponse_SERVING,
		}, nil
	}
	if status, ok := s.statusMap[in.Service]; ok {
		return &proto.HealthCheckResponse{
			Status: status,
		}, nil
	}
	return nil, status.Error(codes.NotFound, "unknown service")
}

// Send implements helloworld.GreeterServer
func (s *Server) Send(
	ctx context.Context,
	in *proto.NotificationRequest,
) (*proto.NotificationReply, error) {
	notification := newPushNotification(in)

	// Count before sending: the send goroutine may rewrite Tokens/Fids on retry.
	// Same counting as the HTTP router.
	counts, err := safeIntToInt32(notification.TargetCount())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	go func() {
		ctx := context.Background()
		_, err := notify.SendNotification(ctx, notification, s.cfg)
		if err != nil {
			logx.LogError.Error(err)
		}
	}()

	return &proto.NotificationReply{
		Success: true,
		Counts:  counts,
	}, nil
}

// newPushNotification maps a gRPC NotificationRequest to a PushNotification.
func newPushNotification(in *proto.NotificationRequest) *notify.PushNotification {
	badge := int(in.Badge)
	notification := &notify.PushNotification{
		ID:               in.ID,
		Platform:         int(in.Platform),
		Tokens:           in.Tokens,
		Fids:             in.Fids,
		Message:          in.Message,
		Title:            in.Title,
		Topic:            in.Topic,
		Category:         in.Category,
		Sound:            in.Sound,
		ContentAvailable: in.ContentAvailable,
		ThreadID:         in.ThreadID,
		MutableContent:   in.MutableContent,
		Image:            in.Image,
		Priority:         strings.ToLower(in.GetPriority().String()),
		PushType:         in.PushType,
		Development:      in.Development,
	}

	if badge > 0 {
		notification.Badge = &badge
	}

	if in.Topic != "" && in.Platform == core.PlatFormAndroid {
		notification.Topic = in.Topic
	}

	if in.Alert != nil {
		notification.Alert = notify.Alert{
			Title:        in.Alert.Title,
			Body:         in.Alert.Body,
			Subtitle:     in.Alert.Subtitle,
			Action:       in.Alert.Action,
			ActionLocKey: in.Alert.ActionLocKey,
			LaunchImage:  in.Alert.LaunchImage,
			LocArgs:      in.Alert.LocArgs,
			LocKey:       in.Alert.LocKey,
			TitleLocArgs: in.Alert.TitleLocArgs,
			TitleLocKey:  in.Alert.TitleLocKey,
		}
	}

	if in.Data != nil {
		notification.Data = in.Data.AsMap()
	}

	if in.FcmOptions != nil {
		notification.FCMOptions = &messaging.FCMOptions{
			AnalyticsLabel: in.FcmOptions.AnalyticsLabel,
		}
	}

	return notification
}

// safeIntToInt32 converts an int to an int32, returning an error if the int is out of range.
func safeIntToInt32(n int) (int32, error) {
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0, errors.New("integer overflow: value out of int32 range")
	}
	return int32(n), nil
}

// healthCheckMethod is the full gRPC method name of the health check, which
// stays unauthenticated so probes keep working when auth is enabled.
const healthCheckMethod = "/proto.Health/Check"

// authUnaryInterceptor requires "authorization: Bearer <token>" metadata
// accepted by auth, and pushScope (when non-empty) on the principal. The
// principal is stored in the handler context (core.PrincipalFromContext).
// When auth is nil or disabled it passes every call through. The health check
// is always allowed.
func authUnaryInterceptor(auth core.Authenticator, pushScope string) grpc.UnaryServerInterceptor {
	enabled := auth != nil && auth.Enabled()

	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		if !enabled || info.FullMethod == healthCheckMethod {
			return handler(ctx, req)
		}

		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "missing or invalid bearer token")
		}
		values := md.Get("authorization")
		if len(values) != 1 {
			return nil, status.Error(codes.Unauthenticated, "missing or invalid bearer token")
		}
		token, ok := core.ParseBearerToken(values[0])
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "missing or invalid bearer token")
		}

		principal, err := auth.Authenticate(ctx, token)
		if err != nil {
			if errors.Is(err, core.ErrAuthUnavailable) {
				logx.LogError.Errorf("bearer token verification unavailable: %v", err)
				return nil, status.Error(
					codes.Unavailable, "token verification failed, retry later",
				)
			}
			logx.LogAccess.Debugf("bearer token rejected: %v", err)
			return nil, status.Error(codes.Unauthenticated, "missing or invalid bearer token")
		}
		if !principal.HasScope(pushScope) {
			return nil, status.Error(
				codes.PermissionDenied, "token lacks required scope "+pushScope,
			)
		}

		return handler(core.WithPrincipal(ctx, principal), req)
	}
}

// RunGRPCServer run gorush grpc server. auth guards Send; nil falls back to
// the static tokens in cfg.API.Auth.Tokens.
func RunGRPCServer(ctx context.Context, cfg *config.ConfYaml, auth core.Authenticator) error {
	if !cfg.GRPC.Enabled {
		logx.LogAccess.Info("gRPC server is disabled.")
		return nil
	}

	if auth == nil {
		auth = core.NewTokenAuth(cfg.API.Auth.Tokens)
	}

	recoveryOpt := grpc_recovery.WithRecoveryHandlerContext(
		func(ctx context.Context, p any) error {
			log.Printf("[PANIC] %s\n%s", p, string(debug.Stack()))
			return status.Error(codes.Internal, "system has been broken")
		},
	)

	unaryInterceptors := []grpc.UnaryServerInterceptor{
		grpc_prometheus.UnaryServerInterceptor,
		grpc_recovery.UnaryServerInterceptor(recoveryOpt),
		authUnaryInterceptor(auth, cfg.API.Auth.OAuth.Scopes.Push),
	}

	if !auth.Enabled() {
		logx.LogAccess.Warn(
			"gRPC API authentication is disabled: anyone who can reach this server " +
				"can send push notifications. Set api.auth.tokens (GORUSH_API_AUTH_TOKENS) " +
				"to require a bearer token.",
		)
	}

	var s *grpc.Server

	if cfg.Core.SSL && cfg.Core.CertPath != "" && cfg.Core.KeyPath != "" {
		tlsCert, err := tls.LoadX509KeyPair(cfg.Core.CertPath, cfg.Core.KeyPath)
		if err != nil {
			logx.LogError.Error("failed to load tls cert file: ", err)
			return err
		}

		tlsConfig := &tls.Config{
			Certificates: []tls.Certificate{tlsCert},
			ClientAuth:   tls.NoClientCert,
			MinVersion:   tls.VersionTLS12, // Set minimum TLS version to TLS 1.2
		}

		s = grpc.NewServer(
			grpc.Creds(credentials.NewTLS(tlsConfig)),
			grpc.StatsHandler(&ocgrpc.ServerHandler{}),
			grpc.UnaryInterceptor(grpc_middleware.ChainUnaryServer(unaryInterceptors...)),
		)
	} else {
		s = grpc.NewServer(
			grpc.StatsHandler(&ocgrpc.ServerHandler{}),
			grpc.UnaryInterceptor(grpc_middleware.ChainUnaryServer(unaryInterceptors...)),
		)
	}

	rpcSrv := NewServer(cfg)
	proto.RegisterGorushServer(s, rpcSrv)
	proto.RegisterHealthServer(s, rpcSrv)

	// Register reflection service on gRPC server.
	reflection.Register(s)

	lc := &net.ListenConfig{}
	lis, err := lc.Listen(context.Background(), "tcp", ":"+cfg.GRPC.Port)
	if err != nil {
		logx.LogError.Fatalln(err)
		return err
	}
	logx.LogAccess.Info("gRPC server is running on " + cfg.GRPC.Port + " port.")
	go func() {
		<-ctx.Done()
		s.GracefulStop() // graceful shutdown
		logx.LogAccess.Info("shutdown the gRPC server")
	}()
	if err = s.Serve(lis); err != nil {
		logx.LogError.Fatalln(err)
	}
	return err
}
