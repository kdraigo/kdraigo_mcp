package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const (
	// DefaultEndpoint and DefaultBacktesterEndpoint are the platform's
	// addresses when config.yaml names none.
	DefaultEndpoint           = "https://kdraigo.com"
	DefaultBacktesterEndpoint = "https://api.kdraigo.com"
)

// Why Load found no usable key. Their messages name the file and never quote
// its contents: they can reach the user's AI (the local server without a key).
var (
	ErrNoFile        = errors.New("no config file")
	ErrBadYAML       = errors.New("not valid YAML")
	ErrIncomplete    = errors.New("auth.key_id and auth.private_key are required")
	ErrIncompleteEnv = errors.New("both KDRAIGO_KEY_ID and KDRAIGO_PRIVATE_KEY are required; only one is set")
)

// EnvSource is Config.Source for a key from the environment.
const EnvSource = "the KDRAIGO_KEY_ID and KDRAIGO_PRIVATE_KEY environment variables"

type Config struct {
	// Source is where the key came from: the config file's path, or EnvSource.
	Source string `yaml:"-"`

	Auth AuthConfig `yaml:"auth"`
	// Endpoint is the gateway base for data/analytics/frontend-api services.
	Endpoint string `yaml:"endpoint"`
	// BacktesterEndpoint is the backtester_engine base. It is a separate host
	// because the kdraigo.com gateway does not proxy the backtester (session POST
	// 405s); api.kdraigo.com forwards /api/v1/dev/* directly to the engine.
	BacktesterEndpoint string `yaml:"backtester_endpoint"`
}

type AuthConfig struct {
	KeyID      string `yaml:"key_id"`
	PrivateKey string `yaml:"private_key"`
}

// Path is the config file: KDRAIGO_CONFIG, else ~/.kdraigo/config.yaml.
func Path() (string, error) {
	if path := os.Getenv("KDRAIGO_CONFIG"); path != "" {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".kdraigo", "config.yaml"), nil
}

// Load reads the config file; without one, the key from KDRAIGO_KEY_ID and
// KDRAIGO_PRIVATE_KEY (how a container is given it, as in Docker's MCP
// catalog). The file wins when both exist, so a shell that exports a
// strategy's key never changes which key this server uses.
func Load() (*Config, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fromEnv(path)
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	cfg := &Config{Endpoint: DefaultEndpoint, BacktesterEndpoint: DefaultBacktesterEndpoint}
	// yaml's own error can quote a value from the file (the key, when it sits
	// in the wrong place), so it is not passed on.
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("%s is %w", path, ErrBadYAML)
	}

	if cfg.Auth.KeyID == "" || cfg.Auth.PrivateKey == "" {
		return nil, fmt.Errorf("%s: %w", path, ErrIncomplete)
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = DefaultEndpoint
	}
	if cfg.BacktesterEndpoint == "" {
		cfg.BacktesterEndpoint = DefaultBacktesterEndpoint
	}
	cfg.Source = path
	return cfg, nil
}

// fromEnv is the key from the environment, when there is no config file at path.
func fromEnv(path string) (*Config, error) {
	id, key := os.Getenv("KDRAIGO_KEY_ID"), os.Getenv("KDRAIGO_PRIVATE_KEY")
	switch {
	case id == "" && key == "":
		return nil, fmt.Errorf("%w at %s and no KDRAIGO_KEY_ID / KDRAIGO_PRIVATE_KEY in the environment", ErrNoFile, path)
	case id == "" || key == "":
		return nil, ErrIncompleteEnv
	}
	return &Config{
		Source:             EnvSource,
		Auth:               AuthConfig{KeyID: id, PrivateKey: key},
		Endpoint:           DefaultEndpoint,
		BacktesterEndpoint: DefaultBacktesterEndpoint,
	}, nil
}
