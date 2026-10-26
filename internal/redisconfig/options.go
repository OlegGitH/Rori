// Package redisconfig provides the same verified TLS configuration to request
// limiting and provider admission. No caller may opt out of certificate checks.
package redisconfig

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"os"

	"github.com/redis/go-redis/v9"
)

func FromEnvironment(raw string) (*redis.Options, error) {
	return Load(raw, os.Getenv("REDIS_CA_CERT_FILE"), os.Getenv("REDIS_TLS_SERVER_NAME"))
}

func Load(raw, caFile, serverName string) (*redis.Options, error) {
	options, err := redis.ParseURL(raw)
	if err != nil {
		return nil, errors.New("invalid Redis connection settings")
	}
	if options.TLSConfig == nil {
		if caFile != "" || serverName != "" {
			return nil, errors.New("Redis TLS settings require a rediss URL")
		}
		return options, nil
	}
	if options.TLSConfig.InsecureSkipVerify {
		return nil, errors.New("Redis certificate verification cannot be disabled")
	}
	options.TLSConfig.MinVersion = tls.VersionTLS12
	if serverName != "" {
		options.TLSConfig.ServerName = serverName
	}
	if caFile != "" {
		file, err := os.Open(caFile)
		if err != nil {
			return nil, errors.New("Redis CA certificate file is unreadable")
		}
		defer file.Close()
		pem, err := io.ReadAll(io.LimitReader(file, 1024*1024+1))
		if err != nil || len(pem) > 1024*1024 {
			return nil, errors.New("Redis CA certificate file is unreadable or oversized")
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("Redis CA certificate file contains no valid certificate")
		}
		options.TLSConfig.RootCAs = pool
	}
	return options, nil
}
