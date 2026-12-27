package tenant

import (
	"context"
	"reflect"
	"testing"
)

type recordingControl struct {
	calls []string
	key   CreatedKey
}

func (r *recordingControl) StorageBucketCreate(_ context.Context, name string) error {
	r.calls = append(r.calls, "bucket.create:"+name)
	return nil
}
func (r *recordingControl) StorageBucketDelete(_ context.Context, name string) error {
	r.calls = append(r.calls, "bucket.delete:"+name)
	return nil
}
func (r *recordingControl) AccountKeyCreate(_ context.Context, name, idempotencyKey string) (CreatedKey, error) {
	r.calls = append(r.calls, "keys.create:"+name+":"+idempotencyKey)
	return r.key, nil
}
func (r *recordingControl) AccountKeyRevoke(_ context.Context, id string) error {
	r.calls = append(r.calls, "keys.revoke:"+id)
	return nil
}

func TestTenantLifecycleDecision(t *testing.T) {
	tests := []struct {
		name      string
		run       func(*Lifecycle) error
		wantCalls []string
	}{
		{
			name: "provision creates bucket before issuing credential",
			run: func(l *Lifecycle) error {
				_, err := l.Provision(context.Background(), "violet-studio")
				return err
			},
			wantCalls: []string{"bucket.create:creator-violet-studio", "keys.create:creator-violet-studio:provision-violet-studio"},
		},
		{
			name: "offboard deletes assets before revoking credential",
			run: func(l *Lifecycle) error {
				return l.Offboard(context.Background(), "violet-studio", "key-record-42")
			},
			wantCalls: []string{"bucket.delete:creator-violet-studio", "keys.revoke:key-record-42"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			control := &recordingControl{key: CreatedKey{ID: "key-record-42", Key: "one-time-secret"}}
			if err := tt.run(NewLifecycle(control)); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(control.calls, tt.wantCalls) {
				t.Fatalf("calls = %v, want %v", control.calls, tt.wantCalls)
			}
		})
	}
}
