package kafka

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"strings"

	awsv2 "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl"
	"github.com/twmb/franz-go/pkg/sasl/aws"
)

// Security modes, selected with KAFKA_SECURITY. The default keeps the local Redpanda working unchanged.
const (
	SecurityPlaintext = "plaintext"
	SecurityTLS       = "tls" // encrypted, no authentication (not accepted by MSK in this repo)
	SecurityIAM       = "iam" // TLS + SASL AWS_MSK_IAM, the only mode the Terraform MSK cluster accepts
)

// tlsConfig trusts the system roots (MSK uses a public CA) plus, optionally, the PEM bundle in KAFKA_TLS_CA_FILE for
// brokers behind a private CA.
func tlsConfig() (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	path := os.Getenv("KAFKA_TLS_CA_FILE")
	if path == "" {
		return cfg, nil
	}
	pem, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read KAFKA_TLS_CA_FILE: %w", err)
	}
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("KAFKA_TLS_CA_FILE %s has no valid certificates", path)
	}
	cfg.RootCAs = pool
	return cfg, nil
}

// iamMechanism signs each broker connection with whatever the credential provider returns at that moment.
func iamMechanism(creds awsv2.CredentialsProvider) sasl.Mechanism {
	return aws.ManagedStreamingIAM(func(ctx context.Context) (aws.Auth, error) {
		c, err := creds.Retrieve(ctx)
		if err != nil {
			return aws.Auth{}, fmt.Errorf("retrieve aws credentials: %w", err)
		}
		return aws.Auth{AccessKey: c.AccessKeyID, SecretKey: c.SecretAccessKey, SessionToken: c.SessionToken}, nil
	})
}

// SecurityOpts returns the franz-go options for the mode in KAFKA_SECURITY. IAM credentials come from the default
// AWS chain (on EKS: the pod's IRSA web identity token). The callback runs on every new broker connection and the SDK
// credential cache refreshes before expiry, so rotation needs no restart.
func SecurityOpts(ctx context.Context) ([]kgo.Opt, error) {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("KAFKA_SECURITY")))
	switch mode {
	case "", SecurityPlaintext:
		return nil, nil
	case SecurityTLS:
		tc, err := tlsConfig()
		if err != nil {
			return nil, err
		}
		return []kgo.Opt{kgo.DialTLSConfig(tc)}, nil
	case SecurityIAM:
		tc, err := tlsConfig()
		if err != nil {
			return nil, err
		}
		cfg, err := config.LoadDefaultConfig(ctx)
		if err != nil {
			return nil, fmt.Errorf("load aws config: %w", err)
		}
		if cfg.Region == "" {
			return nil, fmt.Errorf("KAFKA_SECURITY=iam needs AWS_REGION")
		}
		mech := iamMechanism(cfg.Credentials)
		return []kgo.Opt{kgo.DialTLSConfig(tc), kgo.SASL(mech)}, nil
	default:
		return nil, fmt.Errorf("unknown KAFKA_SECURITY %q (want plaintext, tls or iam)", mode)
	}
}
