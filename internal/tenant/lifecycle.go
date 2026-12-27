package tenant

import (
	"context"
	"errors"
	"fmt"
	"regexp"
)

var tenantIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,40}$`)

type ControlPlane interface {
	StorageBucketCreate(context.Context, string) error
	StorageBucketDelete(context.Context, string) error
	AccountKeyCreate(context.Context, string, string) (CreatedKey, error)
	AccountKeyRevoke(context.Context, string) error
}

type CreatedKey struct {
	ID  string
	Key string
}

type Lifecycle struct {
	control ControlPlane
}

func NewLifecycle(control ControlPlane) *Lifecycle { return &Lifecycle{control: control} }

type ProvisionedTenant struct {
	TenantID         string `json:"tenant_id"`
	Bucket           string `json:"bucket"`
	CredentialID     string `json:"credential_id"`
	Credential       string `json:"credential"`
	DeliveryPrefix   string `json:"delivery_prefix"`
	UpdatesPrefix    string `json:"updates_prefix"`
	ProcessingPrefix string `json:"processing_prefix"`
}

func (l *Lifecycle) Provision(ctx context.Context, tenantID string) (ProvisionedTenant, error) {
	if !tenantIDPattern.MatchString(tenantID) {
		return ProvisionedTenant{}, errors.New("tenant_id must be 3-41 lowercase letters, digits, or hyphens")
	}
	bucket := "creator-" + tenantID
	if err := l.control.StorageBucketCreate(ctx, bucket); err != nil {
		return ProvisionedTenant{}, fmt.Errorf("create tenant bucket: %w", err)
	}
	created, err := l.control.AccountKeyCreate(ctx, "creator-"+tenantID, "provision-"+tenantID)
	if err != nil {
		return ProvisionedTenant{}, fmt.Errorf("create tenant credential: %w", err)
	}
	return ProvisionedTenant{
		TenantID: tenantID, Bucket: bucket, CredentialID: created.ID, Credential: created.Key,
		DeliveryPrefix: "delivery/", UpdatesPrefix: "subscriber-updates/", ProcessingPrefix: "processing/",
	}, nil
}

func (l *Lifecycle) Offboard(ctx context.Context, tenantID, credentialID string) error {
	if !tenantIDPattern.MatchString(tenantID) || credentialID == "" {
		return errors.New("valid tenant_id and credential_id are required")
	}
	if err := l.control.StorageBucketDelete(ctx, "creator-"+tenantID); err != nil {
		return fmt.Errorf("delete tenant bucket: %w", err)
	}
	if err := l.control.AccountKeyRevoke(ctx, credentialID); err != nil {
		return fmt.Errorf("revoke tenant credential: %w", err)
	}
	return nil
}
