package config

import (
	"os"
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"
	"go.yaml.in/yaml/v3"
)

type LoggingConfig struct {
	// Level is the logging level to use
	Level string `yaml:"level"`

	// Colorize is a flag to enable colorized output
	Colorize bool `yaml:"colorize"`
}

type RateLimitingConfig struct {
	// Enable is a flag to enable rate limiting
	Enable bool `yaml:"enable"`

	// Limit is the maximum number of requests
	Limit int `yaml:"limit"`

	// Window is the time window to limit requests
	Window int `yaml:"window"`

	// TrustedProxyCount is the number of trusted proxies appended to X-Forwarded-For.
	// Zero means use the direct TCP peer address and ignore forwarding headers.
	TrustedProxyCount int `yaml:"trusted_proxy_count"`
}

type DeleteAfterConfig struct {
	Enable bool `yaml:"enable"`
}

type StorageConfig struct {
	// Type is the storage backend to use
	// Available storage backends are: "redis", "file", "memcached", "mongodb", "s3", "postgres"
	Type string `yaml:"type"`

	// Host is the hostname or IP address of the storage backend
	Host string `yaml:"host"`

	// Port is the port of the storage backend
	Port int `yaml:"port"`

	// Username is the username to use for the storage backend
	Username string `yaml:"username"`

	// Password is the password to use for the storage backend
	Password string `yaml:"password"`

	// Database is the database to use for the storage backend
	Database string `yaml:"database"`

	// Bucket is the bucket to use for the storage backend
	Bucket string `yaml:"bucket"`

	// AWSRegion is the AWS region to use for the storage backend
	// This property is only used for the "s3" storage backend
	AWSRegion string `yaml:"aws_region"`

	// FilePath is the file path to use for the "file" storage backend
	// This property is only used for the "file" storage backend
	FilePath string `yaml:"file_path"`

	// Compression specifies the compression method to use for file storage
	// Available options are: "none", "gzip", "zstd"
	Compression string `yaml:"compression"`
}

type DocumentConfig struct {
	// Key is the key of the document
	Key string `yaml:"key"`

	// Path is the path of the document which is going to be read
	Path string `yaml:"path"`
}

type Config struct {
	// Host is the hostname or IP address to bind to
	Host string `yaml:"host"`

	// Port is the port to bind to
	Port int `yaml:"port"`

	// KeyLength is the length of the key to generate which is used for storage key
	KeyLength int `yaml:"key_length"`

	// KeySpace is the key space to use for the key generator
	// This property is only used for the "random" key generator
	KeySpace string `yaml:"key_space"`

	// MaxLength is the maximum length of the paste
	MaxLength int `yaml:"max_length"`

	// StaticMaxAge is the maximum age of static assets
	StaticMaxAge int `yaml:"static_max_age"`

	// Expiration is the maximum lifetime of paste entry
	// 0 means there will be no expiration.
	// "file" and "s3" storages don't support expiration control.
	Expiration int `yaml:"expiration"`

	// RecompressStaticAssets is a flag to recompress static assets by default
	RecompressStaticAssets bool `yaml:"recompress_static_assets"`

	// KeyGenerator is the key generator to use
	// Available key generators are: "random", "phonetic"
	KeyGenerator string `yaml:"key_generator"`

	// Theme is the frontend theme to use
	// Available themes are: "classic" (default), "solarized"
	Theme string `yaml:"theme"`

	// Storage is the storage backend to use
	// Available storage backends are: "redis", "file", "memcached", "mongodb", "s3", "postgres"
	Storage StorageConfig `yaml:"storage"`

	// Logging is the logging configuration
	Logging LoggingConfig `yaml:"logging"`

	// RateLimiting is the rate limiting configuration
	RateLimiting RateLimitingConfig `yaml:"rate_limiting"`
	DeleteAfter  DeleteAfterConfig  `yaml:"delete_after"`

	// Documents is the list of documents to load statically
	Documents []DocumentConfig `yaml:"documents"`
}

var DefaultConfig = &Config{
	Host:                   "0.0.0.0",
	Port:                   7777,
	KeyLength:              10,
	MaxLength:              4000000,
	StaticMaxAge:           3,
	RecompressStaticAssets: false,
	KeyGenerator:           "phonetic",
	Theme:                  "classic",
	Storage: StorageConfig{
		Type:        "file",
		FilePath:    "data",
		Compression: "none",
	},
	Logging: LoggingConfig{
		Level: "info",
	},
	Documents: []DocumentConfig{
		{
			Key:  "about",
			Path: "about.md",
		},
	},
}

// NewConfig creates a new Config instance
func NewConfig(configFile string) *Config {
	cfg := &Config{}

	// Read the configuration file
	data, err := os.ReadFile(configFile)
	if err != nil && !os.IsNotExist(err) {
		log.Fatal().Err(err).Msg("Failed to read configuration file")
	}

	// Unmarshal the configuration file
	if err := yaml.Unmarshal(data, cfg); err != nil {
		log.Fatal().Err(err).Msg("Failed to unmarshal configuration file")
	}

	// Override with environment variables
	if host := os.Getenv("HOST"); host != "" {
		cfg.Host = host
	}

	if port := os.Getenv("PORT"); port != "" {
		portInt, err := strconv.Atoi(port)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse PORT environment variable")
		}
		cfg.Port = portInt
	}

	if keyLength := os.Getenv("KEY_LENGTH"); keyLength != "" {
		keyLengthInt, err := strconv.Atoi(keyLength)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse KEY_LENGTH environment variable")
		}
		cfg.KeyLength = keyLengthInt
	}

	if maxLength := os.Getenv("MAX_LENGTH"); maxLength != "" {
		maxLengthInt, err := strconv.Atoi(maxLength)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse MAX_LENGTH environment variable")
		}
		cfg.MaxLength = maxLengthInt
	}

	if staticMaxAge := os.Getenv("STATIC_MAX_AGE"); staticMaxAge != "" {
		staticMaxAgeInt, err := strconv.Atoi(staticMaxAge)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse STATIC_MAX_AGE environment variable")
		}
		cfg.StaticMaxAge = staticMaxAgeInt
	}

	if recompressStaticAssets := os.Getenv("RECOMPRESS_STATIC_ASSETS"); recompressStaticAssets != "" {
		recompressStaticAssetsBool, err := strconv.ParseBool(recompressStaticAssets)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse RECOMPRESS_STATIC_ASSETS environment variable")
		}
		cfg.RecompressStaticAssets = recompressStaticAssetsBool
	}

	if keyGenerator := os.Getenv("KEY_GENERATOR"); keyGenerator != "" {
		cfg.KeyGenerator = keyGenerator
	}

	if theme := os.Getenv("THEME"); theme != "" {
		cfg.Theme = theme
	}

	if storageType := os.Getenv("STORAGE_TYPE"); storageType != "" {
		cfg.Storage.Type = storageType
	}

	if storageHost := os.Getenv("STORAGE_HOST"); storageHost != "" {
		cfg.Storage.Host = storageHost
	}

	if storagePort := os.Getenv("STORAGE_PORT"); storagePort != "" {
		storagePortInt, err := strconv.Atoi(storagePort)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse STORAGE_PORT environment variable")
		}
		cfg.Storage.Port = storagePortInt
	}

	if storageUsername := os.Getenv("STORAGE_USERNAME"); storageUsername != "" {
		cfg.Storage.Username = storageUsername
	}

	if storagePassword := os.Getenv("STORAGE_PASSWORD"); storagePassword != "" {
		cfg.Storage.Password = storagePassword
	}

	if storageDatabase := os.Getenv("STORAGE_DATABASE"); storageDatabase != "" {
		cfg.Storage.Database = storageDatabase
	}

	if storageBucket := os.Getenv("STORAGE_BUCKET"); storageBucket != "" {
		cfg.Storage.Bucket = storageBucket
	}

	if storageAWSRegion := os.Getenv("STORAGE_AWS_REGION"); storageAWSRegion != "" {
		cfg.Storage.AWSRegion = storageAWSRegion
	}

	if storageFilePath := os.Getenv("STORAGE_FILE_PATH"); storageFilePath != "" {
		cfg.Storage.FilePath = storageFilePath
	}

	if storageCompression := os.Getenv("STORAGE_COMPRESSION"); storageCompression != "" {
		cfg.Storage.Compression = storageCompression
	}

	if loggingLevel := os.Getenv("LOGGING_LEVEL"); loggingLevel != "" {
		cfg.Logging.Level = loggingLevel
	}

	if loggingColorize := os.Getenv("LOGGING_COLORIZE"); loggingColorize != "" {
		loggingColorizeBool, err := strconv.ParseBool(loggingColorize)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse LOGGING_COLORIZE environment variable")
		}
		cfg.Logging.Colorize = loggingColorizeBool
	}

	if rateLimitingEnable := os.Getenv("RATE_LIMITING_ENABLE"); rateLimitingEnable != "" {
		rateLimitingEnableBool, err := strconv.ParseBool(rateLimitingEnable)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse RATE_LIMITING_ENABLE environment variable")
		}

		cfg.RateLimiting.Enable = rateLimitingEnableBool
	}

	if rateLimitingLimit := os.Getenv("RATE_LIMITING_LIMIT"); rateLimitingLimit != "" {
		rateLimitingLimitInt, err := strconv.Atoi(rateLimitingLimit)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse RATE_LIMITING_LIMIT environment variable")
		}

		cfg.RateLimiting.Limit = rateLimitingLimitInt
	}

	if rateLimitingWindow := os.Getenv("RATE_LIMITING_WINDOW"); rateLimitingWindow != "" {
		rateLimitingWindowInt, err := strconv.Atoi(rateLimitingWindow)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse RATE_LIMITING_WINDOW environment variable")
		}

		cfg.RateLimiting.Window = rateLimitingWindowInt
	}

	if trustedProxyCount := os.Getenv("RATE_LIMITING_TRUSTED_PROXY_COUNT"); trustedProxyCount != "" {
		trustedProxyCountInt, err := strconv.Atoi(trustedProxyCount)
		if err != nil || trustedProxyCountInt < 0 {
			log.Fatal().Msg("RATE_LIMITING_TRUSTED_PROXY_COUNT must be a non-negative integer")
		}
		cfg.RateLimiting.TrustedProxyCount = trustedProxyCountInt
	}

	if deleteAfterEnable := os.Getenv("DELETE_AFTER_ENABLE"); deleteAfterEnable != "" {
		deleteAfterEnableBool, err := strconv.ParseBool(deleteAfterEnable)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to parse DELETE_AFTER_ENABLE environment variable")
		}
		cfg.DeleteAfter.Enable = deleteAfterEnableBool
	}

	// Split only at the first '=' so document paths may contain it too.
	for _, env := range os.Environ() {
		if document, ok := strings.CutPrefix(env, "DOCUMENTS_"); ok {
			if key, path, ok := strings.Cut(document, "="); ok {
				cfg.Documents = append(cfg.Documents, DocumentConfig{Key: key, Path: path})
			}
		}
	}

	// Apply default values to the configuration
	if cfg.Host == "" {
		cfg.Host = DefaultConfig.Host
	}

	if cfg.Port == 0 {
		cfg.Port = DefaultConfig.Port
	}

	if cfg.KeyLength == 0 {
		cfg.KeyLength = DefaultConfig.KeyLength
	}

	if cfg.MaxLength == 0 {
		cfg.MaxLength = DefaultConfig.MaxLength
	}

	if cfg.StaticMaxAge == 0 {
		cfg.StaticMaxAge = DefaultConfig.StaticMaxAge
	}

	if cfg.KeyGenerator == "" {
		cfg.KeyGenerator = DefaultConfig.KeyGenerator
	}

	if cfg.Theme == "" {
		cfg.Theme = DefaultConfig.Theme
	}

	if cfg.Storage.Type == "" {
		cfg.Storage.Type = DefaultConfig.Storage.Type
	}

	if cfg.Storage.FilePath == "" {
		cfg.Storage.FilePath = DefaultConfig.Storage.FilePath
	}

	if cfg.Storage.Compression == "" {
		cfg.Storage.Compression = DefaultConfig.Storage.Compression
	}

	if cfg.Logging.Level == "" {
		cfg.Logging.Level = DefaultConfig.Logging.Level
	}

	return cfg
}
