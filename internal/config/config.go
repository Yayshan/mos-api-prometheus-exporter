package config

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

//go:embed default.mos.yaml
var embeddedFiles embed.FS

type Config struct {
	BaseURL        string            `yaml:"base_url"`
	PollInterval   time.Duration     `yaml:"poll_interval"`
	ListenAddr     string            `yaml:"listen_addr"`
	HTTPTimeout    time.Duration     `yaml:"http_timeout"`
	Auth           AuthConfig        `yaml:"auth"`
	MetricsAuth    AuthConfig        `yaml:"metrics_auth"`
	TLS            TLSConfig         `yaml:"tls"`
	StaticLabels   map[string]string `yaml:"static_labels"`
	EnabledTargets []string          `yaml:"enabled_targets"`
	Targets        []Target          `yaml:"targets"`
}

type AuthConfig struct {
	Type   string `yaml:"type"`
	Token  string `yaml:"token"`
	Header string `yaml:"header"`
	User   string `yaml:"user"`
	Pass   string `yaml:"pass"`
}

type TLSConfig struct {
	InsecureSkipVerify bool `yaml:"insecure_skip_verify"`
}

type Target struct {
	Name               string        `yaml:"name"`
	Path               string        `yaml:"path"`
	Method             string        `yaml:"method"`
	Timeout            time.Duration `yaml:"timeout"`
	ItemsPath          string        `yaml:"items_path"`
	DiscoveryPath      string        `yaml:"discovery_path"`
	DiscoveryItemsPath string        `yaml:"discovery_items_path"`
	PathParams         []Label       `yaml:"path_params"`
	Metrics            []Metric      `yaml:"metrics"`
}

type Metric struct {
	Name         string            `yaml:"name"`
	Help         string            `yaml:"help"`
	ValuePath    string            `yaml:"value_path"`
	ValueType    string            `yaml:"value_type"`
	Aggregate    string            `yaml:"aggregate"`
	FilterPath   string            `yaml:"filter_path"`
	FilterEquals string            `yaml:"filter_equals"`
	Labels       []Label           `yaml:"labels"`
	StaticLabels map[string]string `yaml:"static_labels"`
}

type Label struct {
	Name  string `yaml:"name"`
	Path  string `yaml:"path"`
	Value string `yaml:"value"`
}

func Load(path string) (Config, error) {
	cfg, err := loadEmbeddedDefault()
	if err != nil {
		return Config{}, err
	}

	if path != "" {
		if err := mergeFile(&cfg, path); err != nil {
			return Config{}, err
		}
	}

	if overridePath := strings.TrimSpace(os.Getenv("MOS_EXPORTER_OVERRIDE_CONFIG")); overridePath != "" && overridePath != path {
		if err := mergeFile(&cfg, overridePath); err != nil {
			return Config{}, err
		}
	}

	applyEnvOverrides(&cfg)
	applyDefaults(&cfg)
	if err := validate(cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func loadEmbeddedDefault() (Config, error) {
	data, err := embeddedFiles.ReadFile("default.mos.yaml")
	if err != nil {
		return Config{}, fmt.Errorf("read embedded default config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal([]byte(os.ExpandEnv(string(data))), &cfg); err != nil {
		return Config{}, fmt.Errorf("parse embedded default config: %w", err)
	}
	return cfg, nil
}

func mergeFile(cfg *Config, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config override %q: %w", path, err)
	}
	if err := yaml.Unmarshal([]byte(os.ExpandEnv(string(data))), cfg); err != nil {
		return fmt.Errorf("parse config override %q: %w", path, err)
	}
	return nil
}

func applyEnvOverrides(cfg *Config) {
	applyStringEnv("MOS_API_BASE_URL", &cfg.BaseURL)
	applyDurationEnv("MOS_POLL_INTERVAL", &cfg.PollInterval)
	applyStringEnv("MOS_LISTEN_ADDR", &cfg.ListenAddr)
	applyDurationEnv("MOS_HTTP_TIMEOUT", &cfg.HTTPTimeout)
	applyStringEnv("MOS_AUTH_TYPE", &cfg.Auth.Type)
	applyStringEnv("MOS_AUTH_HEADER", &cfg.Auth.Header)
	applyStringEnv("MOS_API_TOKEN", &cfg.Auth.Token)
	applyStringEnv("MOS_AUTH_USER", &cfg.Auth.User)
	applyStringEnv("MOS_AUTH_PASS", &cfg.Auth.Pass)
	applyStringEnv("MOS_METRICS_AUTH_TYPE", &cfg.MetricsAuth.Type)
	applyStringEnv("MOS_METRICS_AUTH_HEADER", &cfg.MetricsAuth.Header)
	applyStringEnv("MOS_METRICS_AUTH_TOKEN", &cfg.MetricsAuth.Token)
	applyStringEnv("MOS_METRICS_AUTH_USER", &cfg.MetricsAuth.User)
	applyStringEnv("MOS_METRICS_AUTH_PASS", &cfg.MetricsAuth.Pass)
	applyBoolEnv("MOS_TLS_INSECURE_SKIP_VERIFY", &cfg.TLS.InsecureSkipVerify)
	applyStringMapEnv("MOS_STATIC_LABELS", cfg.StaticLabels)

	if cfg.StaticLabels == nil {
		cfg.StaticLabels = map[string]string{}
	}
	applyStringEnvIntoMap("MOS_INSTANCE", "instance", cfg.StaticLabels)
	applyStringEnvIntoMap("MOS_SITE", "site", cfg.StaticLabels)

	if raw := strings.TrimSpace(os.Getenv("MOS_ENABLED_TARGETS")); raw != "" {
		cfg.EnabledTargets = splitCSV(raw)
	}
}

func applyDefaults(cfg *Config) {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 15 * time.Second
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = ":9108"
	}
	if cfg.HTTPTimeout <= 0 {
		cfg.HTTPTimeout = 10 * time.Second
	}
	if cfg.Auth.Header == "" {
		cfg.Auth.Header = "Authorization"
	}
	if cfg.Auth.Type == "" {
		cfg.Auth.Type = "bearer"
	}
	if cfg.MetricsAuth.Header == "" {
		cfg.MetricsAuth.Header = "Authorization"
	}
	if cfg.StaticLabels == nil {
		cfg.StaticLabels = map[string]string{}
	}
	if cfg.StaticLabels["instance"] == "" {
		cfg.StaticLabels["instance"] = "mos"
	}
	if cfg.StaticLabels["site"] == "" {
		cfg.StaticLabels["site"] = "default"
	}

	for i := range cfg.Targets {
		if cfg.Targets[i].Method == "" {
			cfg.Targets[i].Method = "GET"
		}
		if cfg.Targets[i].Timeout <= 0 {
			cfg.Targets[i].Timeout = cfg.HTTPTimeout
		}
		for j := range cfg.Targets[i].Metrics {
			if cfg.Targets[i].Metrics[j].ValueType == "" {
				cfg.Targets[i].Metrics[j].ValueType = "gauge"
			}
		}
	}
}

func validate(cfg Config) error {
	if cfg.BaseURL == "" {
		return errors.New("base_url is required (set MOS_API_BASE_URL or override config)")
	}
	if len(cfg.Targets) == 0 {
		return errors.New("at least one target is required")
	}
	if err := validateAuthConfig("metrics_auth", cfg.MetricsAuth); err != nil {
		return err
	}

	enabled := map[string]bool{}
	for _, name := range cfg.EnabledTargets {
		enabled[name] = true
	}

	for _, target := range cfg.Targets {
		if target.Name == "" {
			return errors.New("target.name is required")
		}
		if target.Path == "" {
			return fmt.Errorf("target %q: path is required", target.Name)
		}
		if len(target.PathParams) > 0 && target.DiscoveryPath == "" {
			return fmt.Errorf("target %q: discovery_path is required when path_params are used", target.Name)
		}
		if len(enabled) > 0 && !enabled[target.Name] {
			continue
		}
		if len(target.Metrics) == 0 {
			return fmt.Errorf("target %q: at least one metric is required", target.Name)
		}
		for _, metric := range target.Metrics {
			if metric.Name == "" {
				return fmt.Errorf("target %q: metric.name is required", target.Name)
			}
			if metric.ValuePath == "" {
				return fmt.Errorf("target %q metric %q: value_path is required", target.Name, metric.Name)
			}
			vt := strings.ToLower(metric.ValueType)
			if vt != "gauge" && vt != "counter" {
				return fmt.Errorf("target %q metric %q: unsupported value_type %q", target.Name, metric.Name, metric.ValueType)
			}
			agg := strings.ToLower(strings.TrimSpace(metric.Aggregate))
			if agg != "" && agg != "sum" && agg != "count" {
				return fmt.Errorf("target %q metric %q: unsupported aggregate %q", target.Name, metric.Name, metric.Aggregate)
			}
			if metric.FilterPath != "" && agg != "count" {
				return fmt.Errorf("target %q metric %q: filter_path requires aggregate=count", target.Name, metric.Name)
			}
			if metric.FilterEquals != "" && metric.FilterPath == "" {
				return fmt.Errorf("target %q metric %q: filter_equals requires filter_path", target.Name, metric.Name)
			}
		}
	}
	return nil
}

func applyStringEnv(key string, dest *string) {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		*dest = value
	}
}

func applyStringEnvIntoMap(envKey, mapKey string, dest map[string]string) {
	if value := strings.TrimSpace(os.Getenv(envKey)); value != "" {
		dest[mapKey] = value
	}
}

func applyDurationEnv(key string, dest *time.Duration) {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil {
			*dest = parsed
		}
	}
}

func applyBoolEnv(key string, dest *bool) {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		switch strings.ToLower(value) {
		case "1", "true", "yes", "on":
			*dest = true
		case "0", "false", "no", "off":
			*dest = false
		}
	}
}

func applyStringMapEnv(key string, dest map[string]string) {
	if dest == nil {
		return
	}
	for _, item := range splitCSV(os.Getenv(key)) {
		parts := strings.SplitN(item, "=", 2)
		if len(parts) != 2 {
			continue
		}
		mapKey := strings.TrimSpace(parts[0])
		if mapKey == "" {
			continue
		}
		dest[mapKey] = strings.TrimSpace(parts[1])
	}
}

func validateAuthConfig(prefix string, auth AuthConfig) error {
	switch strings.ToLower(strings.TrimSpace(auth.Type)) {
	case "", "none":
		return nil
	case "bearer", "header":
		if strings.TrimSpace(auth.Token) == "" {
			return fmt.Errorf("%s.token is required for auth type %q", prefix, auth.Type)
		}
		return nil
	case "basic":
		if strings.TrimSpace(auth.User) == "" || strings.TrimSpace(auth.Pass) == "" {
			return fmt.Errorf("%s.user and %s.pass are required for auth type %q", prefix, prefix, auth.Type)
		}
		return nil
	default:
		return fmt.Errorf("%s.type has unsupported auth type %q", prefix, auth.Type)
	}
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
