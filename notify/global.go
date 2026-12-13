package notify

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/appleboy/go-fcm"
	"github.com/appleboy/go-hms-push/push/core"
	"github.com/sideshow/apns2"
)

var (
	// ApnsClient is apns client
	ApnsClient *apns2.Client
	// apnsClientMu guards replacing ApnsClient while push workers read it.
	apnsClientMu sync.RWMutex
	// FCMClient is apns client
	FCMClient *fcm.Client
	// HMSClient is Huawei push client
	HMSClient *core.HMSClient
	// MaxConcurrentIOSPushes pool to limit the number of concurrent iOS pushes
	MaxConcurrentIOSPushes chan struct{}

	transport = &http.Transport{
		DialContext: (&net.Dialer{
			Timeout: 5 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
		MaxIdleConns:        5,
		MaxIdleConnsPerHost: 5,
		MaxConnsPerHost:     20,
		Proxy:               http.ProxyFromEnvironment, // Support proxy
	}
	feedbackClient = &http.Client{
		Transport: transport,
	}
)

const (
	HIGH   = "high"
	NORMAL = "normal"
)
