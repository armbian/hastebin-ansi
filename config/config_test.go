package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewConfig_DefaultValues(t *testing.T) {
	cfg := NewConfig("nonexistent.yaml") // Should use defaults since file doesn't exist

	require.Equal(t, "0.0.0.0", cfg.Host)
	require.Equal(t, 7777, cfg.Port)
	require.Equal(t, 10, cfg.KeyLength)
	require.Equal(t, "phonetic", cfg.KeyGenerator)
	require.Equal(t, "file", cfg.Storage.Type)
	require.Equal(t, "data", cfg.Storage.FilePath)
	require.Equal(t, "info", cfg.Logging.Level)
	require.Equal(t, "solarized", cfg.Theme)
}

func TestNewConfig_ThemeFromEnv(t *testing.T) {
	t.Setenv("THEME", "classic")

	cfg := NewConfig("nonexistent.yaml")

	require.Equal(t, "classic", cfg.Theme)
}

func TestNewConfig_OverrideWithEnvVars(t *testing.T) {
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("PORT", "8080")
	t.Setenv("KEY_LENGTH", "15")
	t.Setenv("MAX_LENGTH", "5000000")
	t.Setenv("STORAGE_TYPE", "redis")
	t.Setenv("STORAGE_HOST", "localhost")
	t.Setenv("STORAGE_PORT", "6379")
	t.Setenv("LOGGING_LEVEL", "debug")
	t.Setenv("RATE_LIMITING_ENABLE", "true")
	t.Setenv("RATE_LIMITING_LIMIT", "100")

	cfg := NewConfig("nonexistent.yaml") // Load with environment variables

	require.Equal(t, "127.0.0.1", cfg.Host)
	require.Equal(t, 8080, cfg.Port)
	require.Equal(t, 15, cfg.KeyLength)
	require.Equal(t, 5000000, cfg.MaxLength)
	require.Equal(t, "redis", cfg.Storage.Type)
	require.Equal(t, "localhost", cfg.Storage.Host)
	require.Equal(t, 6379, cfg.Storage.Port)
	require.Equal(t, "debug", cfg.Logging.Level)
	require.Equal(t, true, cfg.RateLimiting.Enable)
	require.Equal(t, 100, cfg.RateLimiting.Limit)
}

func TestNewConfig_LoadFromYAML(t *testing.T) {
	yamlContent := `
host: "192.168.1.1"
port: 9090
key_length: 20
storage:
  type: "mongodb"
  host: "mongo.example.com"
  port: 27017
logging:
  level: "warn"
  type: "json"
`

	// Write to a temporary file
	tmpFile, err := os.CreateTemp("", "config_test_*.yaml")
	require.NoError(t, err)
	defer os.Remove(tmpFile.Name())

	_, err = tmpFile.Write([]byte(yamlContent))
	require.NoError(t, err)
	tmpFile.Close()

	cfg := NewConfig(tmpFile.Name()) // Load config from YAML file

	require.Equal(t, "192.168.1.1", cfg.Host)
	require.Equal(t, 9090, cfg.Port)
	require.Equal(t, 20, cfg.KeyLength)
	require.Equal(t, "mongodb", cfg.Storage.Type)
	require.Equal(t, "mongo.example.com", cfg.Storage.Host)
	require.Equal(t, 27017, cfg.Storage.Port)
	require.Equal(t, "warn", cfg.Logging.Level)
}

func TestDocumentEnvironmentPathContainsEquals(t *testing.T) {
	t.Setenv("DOCUMENTS_custom", "/tmp/paste=name.txt")
	cfg := NewConfig(filepath.Join(t.TempDir(), "missing.yaml"))
	require.Contains(t, cfg.Documents, DocumentConfig{Key: "custom", Path: "/tmp/paste=name.txt"})
}

func TestEnvironmentOverridesYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("port: 9000\ndelete_after:\n  enable: false\nrate_limiting:\n  trusted_proxy_count: 0\nstorage:\n  compression: none\n"), 0600))
	for key, value := range map[string]string{
		"PORT": "9001", "STATIC_MAX_AGE": "60", "RECOMPRESS_STATIC_ASSETS": "true",
		"STORAGE_USERNAME": "user", "STORAGE_PASSWORD": "password", "STORAGE_DATABASE": "pastes",
		"STORAGE_BUCKET": "bucket", "STORAGE_AWS_REGION": "eu-west-1", "STORAGE_FILE_PATH": "/tmp/data", "STORAGE_COMPRESSION": "zstd",
		"LOGGING_COLORIZE": "true", "RATE_LIMITING_WINDOW": "120", "RATE_LIMITING_TRUSTED_PROXY_COUNT": "2", "DELETE_AFTER_ENABLE": "true",
	} {
		t.Setenv(key, value)
	}
	cfg := NewConfig(path)
	require.Equal(t, 9001, cfg.Port)
	require.Equal(t, 60, cfg.StaticMaxAge)
	require.True(t, cfg.RecompressStaticAssets)
	require.Equal(t, "user", cfg.Storage.Username)
	require.Equal(t, "password", cfg.Storage.Password)
	require.Equal(t, "pastes", cfg.Storage.Database)
	require.Equal(t, "bucket", cfg.Storage.Bucket)
	require.Equal(t, "eu-west-1", cfg.Storage.AWSRegion)
	require.Equal(t, "/tmp/data", cfg.Storage.FilePath)
	require.Equal(t, "zstd", cfg.Storage.Compression)
	require.True(t, cfg.Logging.Colorize)
	require.Equal(t, 120, cfg.RateLimiting.Window)
	require.Equal(t, 2, cfg.RateLimiting.TrustedProxyCount)
	require.True(t, cfg.DeleteAfter.Enable)
}
