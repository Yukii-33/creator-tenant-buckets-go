package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"

	"github.com/infrai-examples/creator-tenant-buckets/internal/infrai"
	"github.com/infrai-examples/creator-tenant-buckets/internal/tenant"
)

func main() {
	client, err := infrai.New(os.Getenv("INFRAI_BASE_URL"), os.Getenv("INFRAI_API_KEY"), nil)
	if err != nil {
		log.Fatal(err)
	}
	lifecycle := tenant.NewLifecycle(controlAdapter{client})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /tenants/provision", provisionHandler(lifecycle))
	mux.HandleFunc("POST /tenants/offboard", offboardHandler(lifecycle))
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("tenant asset service listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

type controlAdapter struct{ client *infrai.Client }

func (a controlAdapter) StorageBucketCreate(ctx context.Context, name string) error {
	return a.client.StorageBucketCreate(ctx, name)
}
func (a controlAdapter) StorageBucketDelete(ctx context.Context, name string) error {
	return a.client.StorageBucketDelete(ctx, name)
}
func (a controlAdapter) AccountKeyCreate(ctx context.Context, name, idempotencyKey string) (tenant.CreatedKey, error) {
	key, err := a.client.AccountKeyCreate(ctx, name, idempotencyKey)
	return tenant.CreatedKey{ID: key.ID, Key: key.Key}, err
}
func (a controlAdapter) AccountKeyRevoke(ctx context.Context, id string) error {
	return a.client.AccountKeyRevoke(ctx, id)
}

type provisionRequest struct {
	TenantID string `json:"tenant_id"`
}
type offboardRequest struct {
	TenantID     string `json:"tenant_id"`
	CredentialID string `json:"credential_id"`
}

func provisionHandler(lifecycle *tenant.Lifecycle) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input provisionRequest
		if err := decodeJSON(r, &input); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		result, err := lifecycle.Provision(r.Context(), input.TenantID)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, result)
	}
}

func offboardHandler(lifecycle *tenant.Lifecycle) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input offboardRequest
		if err := decodeJSON(r, &input); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := lifecycle.Offboard(r.Context(), input.TenantID, input.CredentialID); err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "offboarded"})
	}
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return errors.New("invalid JSON request")
	}
	return nil
}

func writeServiceError(w http.ResponseWriter, err error) {
	var apiErr *infrai.APIError
	if errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500 {
		writeJSON(w, apiErr.Status, map[string]string{"error": apiErr.Code})
		return
	}
	writeJSON(w, http.StatusBadGateway, map[string]string{"error": "upstream request failed"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
