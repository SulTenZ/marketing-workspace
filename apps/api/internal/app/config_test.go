package app

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func lookupMap(values map[string]string) Lookup {
	return func(key string) (string, bool) { value, ok := values[key]; return value, ok }
}

func devEnv() map[string]string {
	return map[string]string{
		"APP_ENV": "development", "APP_ORIGIN": "http://127.0.0.1:5173",
		"DATABASE_URL": "postgres://synthetic@127.0.0.1:1/none", "CSRF_SECRET": "synthetic-csrf-secret-0123456789abcdef",
		"RATE_LIMIT_SECRET": "synthetic-rate-secret-0123456789abcdef", "IDEMPOTENCY_SECRET": "synthetic-idem-secret-0123456789abcdef",
	}
}

func TestConfigValidEnvironments(t *testing.T) {
	for _, env := range []string{"development", "preview", "production"} {
		t.Run(env, func(t *testing.T) {
			values := devEnv()
			values["APP_ENV"], values["VERCEL_ENV"] = env, env
			if env != "development" {
				values["APP_ORIGIN"] = "https://web.example.invalid"
			}
			cfg, err := LoadConfig(lookupMap(values))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Environment != env || cfg.AppOrigin != values["APP_ORIGIN"] ||
				cfg.RequestTimeout != 10*time.Second || cfg.HTTPAddr != "127.0.0.1:8080" {
				t.Fatalf("configuration not preserved: %+v", cfg)
			}
		})
	}
}

func TestConfigFailsClosed(t *testing.T) {
	cases := []struct{ field, value string }{
		{"APP_ENV", ""}, {"APP_ENV", "staging"}, {"APP_ENV", "production"},
		{"APP_ORIGIN", ""}, {"APP_ORIGIN", "*"}, {"APP_ORIGIN", "null"},
		{"APP_ORIGIN", "http://localhost:5173/"}, {"APP_ORIGIN", "http://user:private@localhost"},
		{"APP_ORIGIN", "http://localhost?token=private"}, {"APP_ORIGIN", "http://localhost#private"},
		{"APP_ORIGIN", "http://localhost#"}, {"APP_ORIGIN", "http://localhost:65536"},
		{"APP_ORIGIN", "http://localhost:80"}, {"APP_ORIGIN", "http://localhost:"},
		{"APP_ORIGIN", "http://LOCALHOST:5173"}, {"APP_ORIGIN", "http://localhost:5173\n"},
		{"APP_ORIGIN", "https://web.example.invalid"}, {"APP_ORIGIN", "http://127.1:5173"},
		{"HTTP_ADDR", "0.0.0.0:8080"}, {"HTTP_ADDR", "private.invalid:8080"},
		{"HTTP_ADDR", "127.0.0.1:65536"}, {"HTTP_ADDR", ""},
		{"REQUEST_TIMEOUT", ""}, {"REQUEST_TIMEOUT", "999h"}, {"REQUEST_TIMEOUT", "0s"},
		{"REQUEST_TIMEOUT", "1ms"}, {"REQUEST_TIMEOUT", "invalid-private-value"},
		{"LOG_LEVEL", "private-value"}, {"LOG_LEVEL", ""},
		{"VERCEL_ENV", "preview"}, {"VERCEL_ENV", ""},
		{"DATABASE_URL", ""}, {"CSRF_SECRET", ""}, {"RATE_LIMIT_SECRET", "private-short"},
		{"IDEMPOTENCY_SECRET", "synthetic-csrf-secret-0123456789abcdef"}, {"MONITORING_TOKEN", ""}, {"PROXY_SECRET", "private-short"},
		{"DRIVE_CLIENT_ID", "private-only"}, {"DRIVE_FOLDER_ID", ""}, {"CRON_SECRET", "private-short"}, {"CRON_SECRET", ""},
		{"PUSH_ENABLED", "true"}, {"CRON_ENABLED", "true"}, {"PUSH_ENABLED", ""},
	}
	for _, test := range cases {
		t.Run(test.field+"/"+test.value, func(t *testing.T) {
			values := devEnv()
			values[test.field] = test.value
			cfg, err := LoadConfig(lookupMap(values))
			var invalid *ConfigError
			if !errors.As(err, &invalid) || cfg != (Config{}) {
				t.Fatalf("invalid config accepted: %+v, %v", cfg, err)
			}
			if strings.Contains(err.Error(), "private") {
				t.Fatalf("configuration value leaked: %v", err)
			}
		})
	}
}

func TestNonDevelopmentRequiresHTTPSAndCanonicalHost(t *testing.T) {
	for _, origin := range []string{
		"http://web.example.invalid", "https://localhost", "https://[::1]", "https://*",
		"https://foo..invalid", "https://bad_name.invalid", "https://web.example.invalid.",
		"https://web.example.invalid:443", "https://[::1%25private]",
	} {
		t.Run(origin, func(t *testing.T) {
			values := devEnv()
			values["APP_ENV"], values["APP_ORIGIN"] = "preview", origin
			if _, err := LoadConfig(lookupMap(values)); err == nil {
				t.Fatal("unsafe or non-canonical origin accepted")
			}
		})
	}
}

func TestConfigOverrides(t *testing.T) {
	values := devEnv()
	values["HTTP_ADDR"], values["REQUEST_TIMEOUT"], values["LOG_LEVEL"] = "[::1]:0", "3s", "warn"
	values["PUSH_ENABLED"], values["CRON_ENABLED"] = "false", "false"
	cfg, err := LoadConfig(lookupMap(values))
	if err != nil || cfg.HTTPAddr != "[::1]:0" || cfg.RequestTimeout != 3*time.Second {
		t.Fatalf("valid overrides rejected: %+v %v", cfg, err)
	}
	values["APP_ORIGIN"] = "http://[::1]:5173"
	if _, err := LoadConfig(lookupMap(values)); err != nil {
		t.Fatal(err)
	}
}

func TestDriveConfig(t *testing.T) {
	keys := []string{"DRIVE_CLIENT_ID", "DRIVE_CLIENT_SECRET", "DRIVE_REFRESH_TOKEN", "DRIVE_FOLDER_ID"}
	full := func() map[string]string {
		values := devEnv()
		for _, key := range keys {
			values[key] = "synthetic"
		}
		return values
	}
	cfg, err := LoadConfig(lookupMap(full()))
	if err != nil || cfg.Drive.ClientID != "synthetic" || cfg.Drive.FolderID != "synthetic" {
		t.Fatalf("konfigurasi lengkap: %v", err)
	}
	for _, missing := range keys {
		values := full()
		delete(values, missing)
		var invalid *ConfigError
		if _, err := LoadConfig(lookupMap(values)); !errors.As(err, &invalid) || invalid.Field != missing {
			t.Fatalf("tanpa %s: %v", missing, err)
		}
	}

	values := full()
	values["DRIVE_BASE_URL"] = "http://127.0.0.1:9000"
	if cfg, err := LoadConfig(lookupMap(values)); err != nil || cfg.Drive.BaseURL != "http://127.0.0.1:9000" {
		t.Fatalf("Drive tiruan lokal: %v", err)
	}
	for _, address := range []string{"", "https://drive.example.invalid", "http://127.0.0.1:9000/x", "http://user:private@127.0.0.1"} {
		values["DRIVE_BASE_URL"] = address
		if _, err := LoadConfig(lookupMap(values)); err == nil {
			t.Fatalf("DRIVE_BASE_URL %q diterima", address)
		}
	}
	values["DRIVE_BASE_URL"] = "http://127.0.0.1:9000"
	values["APP_ENV"], values["APP_ORIGIN"] = "preview", "https://web.example.invalid"
	if _, err := LoadConfig(lookupMap(values)); err == nil {
		t.Fatal("DRIVE_BASE_URL diterima di preview")
	}
}
