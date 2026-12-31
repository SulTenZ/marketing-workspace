package app

import (
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"unggulmart/marketing-workspace/apps/api/internal/drive"
)

// Lookup membatasi pembacaan konfigurasi ke nama yang dipakai fondasi HTTP.
type Lookup func(string) (string, bool)

const minSecretBytes = 32

type Config struct {
	Environment    string
	AppOrigin      string
	HTTPAddr       string
	RequestTimeout time.Duration
	LogLevel       slog.Level
	OnVercel       bool

	// Rahasia: jangan pernah masuk log atau error.
	DatabaseURL       string
	CSRFSecret        string
	RateLimitSecret   string
	IdempotencySecret string
	MonitoringToken   string
	ProxySecret       string
	CronSecret        string
	// Drive kosong berarti fitur file tidak tersedia.
	Drive drive.Config
}

// ConfigError hanya menyimpan nama field; nilai environment tidak masuk error/log.
type ConfigError struct{ Field string }

func (e *ConfigError) Error() string { return "Konfigurasi tidak valid: " + e.Field }

func LoadConfig(lookup Lookup) (Config, error) {
	cfg := Config{
		HTTPAddr:       "127.0.0.1:8080",
		RequestTimeout: 10 * time.Second,
		LogLevel:       slog.LevelInfo,
	}
	cfg.Environment, _ = lookup("APP_ENV")
	cfg.AppOrigin, _ = lookup("APP_ORIGIN")
	if marker, ok := lookup("VERCEL_ENV"); ok && (marker == "" || marker != cfg.Environment) {
		return Config{}, &ConfigError{Field: "VERCEL_ENV"}
	}
	_, cfg.OnVercel = lookup("VERCEL_ENV")
	cfg.DatabaseURL, _ = lookup("DATABASE_URL")
	cfg.CSRFSecret, _ = lookup("CSRF_SECRET")
	cfg.RateLimitSecret, _ = lookup("RATE_LIMIT_SECRET")
	cfg.IdempotencySecret, _ = lookup("IDEMPOTENCY_SECRET")
	for _, item := range []struct {
		key  string
		into *string
	}{
		{"MONITORING_TOKEN", &cfg.MonitoringToken}, {"PROXY_SECRET", &cfg.ProxySecret}, {"CRON_SECRET", &cfg.CronSecret},
	} {
		if value, ok := lookup(item.key); ok {
			if len(value) < minSecretBytes {
				return Config{}, &ConfigError{Field: item.key}
			}
			*item.into = value
		}
	}
	if err := loadDrive(lookup, &cfg); err != nil {
		return Config{}, err
	}
	if addr, ok := lookup("HTTP_ADDR"); ok {
		cfg.HTTPAddr = addr
	}
	if timeout, ok := lookup("REQUEST_TIMEOUT"); ok {
		value, err := time.ParseDuration(timeout)
		if err != nil {
			return Config{}, &ConfigError{Field: "REQUEST_TIMEOUT"}
		}
		cfg.RequestTimeout = value
	}
	if level, ok := lookup("LOG_LEVEL"); ok {
		switch level {
		case "debug":
			cfg.LogLevel = slog.LevelDebug
		case "info":
			cfg.LogLevel = slog.LevelInfo
		case "warn":
			cfg.LogLevel = slog.LevelWarn
		case "error":
			cfg.LogLevel = slog.LevelError
		default:
			return Config{}, &ConfigError{Field: "LOG_LEVEL"}
		}
	}
	// Cron reminder dan push belum diimplementasikan. Jangan menerima konfigurasi yang seolah
	// mengaktifkannya, pada environment mana pun, sebelum milestone terkait.
	for _, key := range []string{"PUSH_ENABLED", "CRON_ENABLED"} {
		if value, ok := lookup(key); ok && value != "false" {
			return Config{}, &ConfigError{Field: key}
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// loadDrive menerima keempat nilai lengkap atau tidak sama sekali.
func loadDrive(lookup Lookup, cfg *Config) error {
	present, missing := false, ""
	for _, item := range []struct {
		key  string
		into *string
	}{
		{"DRIVE_CLIENT_ID", &cfg.Drive.ClientID}, {"DRIVE_CLIENT_SECRET", &cfg.Drive.ClientSecret},
		{"DRIVE_REFRESH_TOKEN", &cfg.Drive.RefreshToken}, {"DRIVE_FOLDER_ID", &cfg.Drive.FolderID},
	} {
		value, ok := lookup(item.key)
		present = present || ok
		if value == "" && missing == "" {
			missing = item.key
		}
		*item.into = value
	}
	if present && missing != "" {
		return &ConfigError{Field: missing}
	}
	base, ok := lookup("DRIVE_BASE_URL")
	if !ok {
		return nil
	}
	// Drive tiruan hanya untuk mesin lokal; kunci asli tidak boleh terkirim ke tempat lain.
	u, err := url.Parse(base)
	if err != nil || cfg.Environment != "development" || u.Scheme != "http" ||
		!net.ParseIP(u.Hostname()).IsLoopback() || u.Scheme+"://"+u.Host != base {
		return &ConfigError{Field: "DRIVE_BASE_URL"}
	}
	cfg.Drive.BaseURL = base
	return nil
}

func (c Config) Validate() error {
	switch c.Environment {
	case "development", "preview", "production":
	default:
		return &ConfigError{Field: "APP_ENV"}
	}
	u, err := url.Parse(c.AppOrigin)
	if err != nil || u == nil || u.Hostname() == "" || u.User != nil ||
		u.Opaque != "" || u.Path != "" || u.RawQuery != "" || u.ForceQuery ||
		u.Fragment != "" || u.RawFragment != "" ||
		(u.Scheme != "http" && u.Scheme != "https") ||
		strings.ContainsAny(c.AppOrigin, " \t\r\n\\") {
		return &ConfigError{Field: "APP_ORIGIN"}
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return &ConfigError{Field: "APP_ORIGIN"}
		}
	}
	loopback := strings.EqualFold(u.Hostname(), "localhost")
	if ip := net.ParseIP(u.Hostname()); ip != nil {
		if ip.String() != u.Hostname() {
			return &ConfigError{Field: "APP_ORIGIN"}
		}
		loopback = ip.IsLoopback()
	} else if !validHostname(u.Hostname()) {
		return &ConfigError{Field: "APP_ORIGIN"}
	}
	if (c.Environment == "development" && !loopback) ||
		(c.Environment != "development" && (u.Scheme != "https" || loopback)) {
		return &ConfigError{Field: "APP_ORIGIN"}
	}
	// Simpan origin dalam bentuk canonical yang persis dikirim browser. Menolak
	// default port eksplisit/trailing slash menghindari konfigurasi yang tak cocok.
	if u.String() != c.AppOrigin || u.Host != strings.ToLower(u.Host) ||
		(u.Scheme == "http" && u.Port() == "80") ||
		(u.Scheme == "https" && u.Port() == "443") || strings.HasSuffix(u.Host, ":") {
		return &ConfigError{Field: "APP_ORIGIN"}
	}
	host, port, err := net.SplitHostPort(c.HTTPAddr)
	ip := net.ParseIP(host)
	n, portErr := strconv.Atoi(port)
	if err != nil || ip == nil || !ip.IsLoopback() || portErr != nil || n < 0 || n > 65535 {
		return &ConfigError{Field: "HTTP_ADDR"}
	}
	if c.DatabaseURL == "" {
		return &ConfigError{Field: "DATABASE_URL"}
	}
	for _, secret := range []struct{ field, value string }{
		{"CSRF_SECRET", c.CSRFSecret}, {"RATE_LIMIT_SECRET", c.RateLimitSecret}, {"IDEMPOTENCY_SECRET", c.IdempotencySecret},
	} {
		if len(secret.value) < minSecretBytes {
			return &ConfigError{Field: secret.field}
		}
	}
	if c.CSRFSecret == c.RateLimitSecret || c.CSRFSecret == c.IdempotencySecret || c.RateLimitSecret == c.IdempotencySecret {
		return &ConfigError{Field: "CSRF_SECRET"}
	}
	if c.RequestTimeout < time.Second || c.RequestTimeout > 30*time.Second {
		return &ConfigError{Field: "REQUEST_TIMEOUT"}
	}
	if c.LogLevel != slog.LevelDebug && c.LogLevel != slog.LevelInfo &&
		c.LogLevel != slog.LevelWarn && c.LogLevel != slog.LevelError {
		return &ConfigError{Field: "LOG_LEVEL"}
	}
	return nil
}

func configField(err error) string {
	if field, ok := err.(*ConfigError); ok {
		return field.Field
	}
	return "CONFIG"
}

func validHostname(host string) bool {
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, char := range label {
			if !((char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-') {
				return false
			}
		}
	}
	return true
}
