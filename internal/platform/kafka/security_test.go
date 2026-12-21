package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	awsv2 "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

func TestSecurityOpts(t *testing.T) {
	cases := []struct {
		mode    string
		want    int
		wantErr string
	}{
		{"", 0, ""},
		{"plaintext", 0, ""},
		{"tls", 1, ""},
		{"IAM", 2, ""},
		{"kerberos", 0, "unknown KAFKA_SECURITY"},
	}
	for _, c := range cases {
		t.Run(c.mode, func(t *testing.T) {
			t.Setenv("KAFKA_SECURITY", c.mode)
			t.Setenv("AWS_REGION", "ap-south-1")
			t.Setenv("AWS_ACCESS_KEY_ID", "AKIDEXAMPLE")
			t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
			opts, err := SecurityOpts(context.Background())
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(opts) != c.want {
				t.Fatalf("got %d options, want %d", len(opts), c.want)
			}
		})
	}
}

func TestSecurityOptsIAMNeedsRegion(t *testing.T) {
	t.Setenv("KAFKA_SECURITY", "iam")
	t.Setenv("AWS_REGION", "")
	t.Setenv("AWS_DEFAULT_REGION", "")
	t.Setenv("AWS_CONFIG_FILE", "/nonexistent")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "/nonexistent")
	if _, err := SecurityOpts(context.Background()); err == nil || !strings.Contains(err.Error(), "AWS_REGION") {
		t.Fatalf("err = %v, want region error", err)
	}
}

func TestIAMMechanismSignsWithProvidedCredentials(t *testing.T) {
	m := iamMechanism(credentials.NewStaticCredentialsProvider("AKIDEXAMPLE", "very-secret", "session-token"))
	if m.Name() != "AWS_MSK_IAM" {
		t.Fatalf("mechanism = %s", m.Name())
	}
	_, payload, err := m.Authenticate(context.Background(), "b-1.crevane.abc123.c2.kafka.ap-south-1.amazonaws.com:9098")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatal(err)
	}
	if got["action"] != "kafka-cluster:Connect" || got["x-amz-security-token"] != "session-token" || got["x-amz-signature"] == "" {
		t.Errorf("unexpected payload: %v", got)
	}
	if !strings.HasPrefix(got["x-amz-credential"], "AKIDEXAMPLE/") || !strings.HasSuffix(got["x-amz-credential"], "/ap-south-1/kafka-cluster/aws4_request") {
		t.Errorf("credential scope = %q", got["x-amz-credential"])
	}
	if strings.Contains(string(payload), "very-secret") {
		t.Error("the secret key must never appear in the payload")
	}
}

func TestIAMMechanismSurfacesCredentialErrors(t *testing.T) {
	failing := awsv2.CredentialsProviderFunc(func(context.Context) (awsv2.Credentials, error) {
		return awsv2.Credentials{}, errors.New("no credentials")
	})
	_, _, err := iamMechanism(failing).Authenticate(context.Background(), "b-1.x.kafka.ap-south-1.amazonaws.com:9098")
	if err == nil || !strings.Contains(err.Error(), "no credentials") {
		t.Fatalf("err = %v", err)
	}
}
