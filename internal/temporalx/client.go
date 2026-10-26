package temporalx

import (
	"crypto/tls"
	"errors"
	"strings"

	"go.temporal.io/sdk/client"
)

type Config struct {
	Address    string
	Namespace  string
	APIKey     string
	ServerName string
}

func Dial(config Config) (client.Client, error) {
	options, err := dialOptions(config)
	if err != nil {
		return nil, err
	}
	return client.Dial(options)
}

func dialOptions(config Config) (client.Options, error) {
	if strings.TrimSpace(config.Address) == "" || strings.TrimSpace(config.Namespace) == "" {
		return client.Options{}, errors.New("Temporal address and namespace are required")
	}
	options := client.Options{HostPort: config.Address, Namespace: config.Namespace}
	if config.APIKey != "" {
		options.Credentials = client.NewAPIKeyStaticCredentials(config.APIKey)
		options.ConnectionOptions.TLS = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: config.ServerName}
	} else if config.ServerName != "" {
		options.ConnectionOptions.TLS = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: config.ServerName}
	}
	return options, nil
}
