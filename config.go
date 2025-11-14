package advmetrics

import (
	"errors"
	"time"
)

// Default settings
const (
	DefaultPushInterval = 30 * time.Second
	DefaultPushTimeout  = 1 * time.Minute // final push only
	DefaultPullEndpoint = "/metrics"
	DefaultPullBindAddr = "localhost:6000"
	DefaultPullTimeout  = 30 * time.Second
	DefaultNamespaceEnv = "NAMESPACE"
)

// Modes supported by [New].
const (
	ModePull    = "pull"
	ModePush    = "push"
	ModeHybrid  = "hybrid"
	DefaultMode = ModePush
)

type OnlineConf interface {
	Path(string) string
	GetBool(string, bool) bool
	GetString(string, string) string
	GetStringIfExists(string) (string, bool)
	GetDuration(string, time.Duration) time.Duration
	GetDurationIfExists(string) (time.Duration, bool)
}

type config struct {
	OnlineConf
}

func (c config) getMode() string {
	return c.GetString("/mode", DefaultMode)
}

func (c config) getPushURL() (string, error) {
	pushURL, ok := c.GetStringIfExists("/push_url")
	if !ok {
		return "", errors.New("advmetrics: " + c.Path("/push_url") + " isn't configured")
	}

	return pushURL, nil
}

func (c config) getPushInterval() (time.Duration, bool) {
	interval, ok := c.GetDurationIfExists("/push_interval")
	if !ok {
		return DefaultPushInterval, false
	}

	return interval, true
}

func (c config) getPushTimeout() time.Duration {
	return c.GetDuration("/push_timeout", DefaultPushTimeout)
}

func (c config) getNamespaceEnv() string {
	return c.GetString("/namespace_env", DefaultNamespaceEnv)
}

func (c config) getExtraLabels() string {
	return c.GetString("/extra_labels", "")
}

func (c config) getPullEndpoint() string {
	return c.GetString("/pull_endpoint", DefaultPullEndpoint)
}

func (c config) getPullBindAddr() string {
	return c.GetString("/pull_bind_addr", DefaultPullBindAddr)
}

func (c config) getPullTimeout() time.Duration {
	return c.GetDuration("/pull_timeout", DefaultPullTimeout)
}

func (c config) getWriteSystemMetrics() bool {
	return c.GetBool("/write_system_metrics", false)
}
