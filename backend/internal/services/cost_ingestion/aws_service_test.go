package cost_ingestion

import (
	"testing"

	"github.com/google/uuid"
	"github.com/oseghalep/cloud-cost-optimization-hub/backend/internal/models"
	"github.com/rs/zerolog"
)

func TestNewAWSService(t *testing.T) {
	l := zerolog.Nop()
	svc := NewAWSService(nil, nil, &l)
	if svc == nil {
		t.Fatal("expected non-nil AWSService")
	}
}

func TestFetchAndStoreCosts_MissingCredentials(t *testing.T) {
	l := zerolog.Nop()
	svc := NewAWSService(nil, nil, &l)

	cases := []struct {
		name  string
		creds models.JSON
	}{
		{"empty credentials", models.JSON{}},
		{"missing secret key", models.JSON{"access_key_id": "AKIA123"}},
		{"missing access key", models.JSON{"secret_access_key": "secret"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			acc := &models.CloudAccount{
				ID:          uuid.New(),
				Credentials: tc.creds,
			}
			err := svc.FetchAndStoreCosts(acc)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
