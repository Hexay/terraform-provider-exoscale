package utils

import (
	"context"
	"errors"
	"testing"

	exoscale "github.com/exoscale/egoscale/v3"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestWaitReturnsAPIError(t *testing.T) {
	apiErr := errors.New("API error")

	// The client is never reached when the API call failed.
	if err := Wait(context.Background(), nil)(nil, apiErr); !errors.Is(err, apiErr) {
		t.Errorf("Wait() = %v, want %v", err, apiErr)
	}

	op, err := WaitOperation(context.Background(), nil)(&exoscale.Operation{}, apiErr)
	if !errors.Is(err, apiErr) || op != nil {
		t.Errorf("WaitOperation() = %v, %v, want nil, %v", op, err, apiErr)
	}
}

func TestWaitCreate(t *testing.T) {
	const id = exoscale.UUID("5a4bd3bd-6a2f-4a2c-9a3e-0f3a5f6f7a10")

	ref := &exoscale.OperationReference{ID: id}

	// The wait for a pending operation ends at once, without reaching the API.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	s := schema.Schema{Attributes: map[string]schema.Attribute{
		"id":    schema.StringAttribute{Computed: true},
		"name":  schema.StringAttribute{Required: true},
		"state": schema.StringAttribute{Computed: true},
	}}
	objectType := s.Type().TerraformType(ctx)
	object := func(id, state any) tftypes.Value {
		return tftypes.NewValue(objectType, map[string]tftypes.Value{
			"id":    tftypes.NewValue(tftypes.String, id),
			"name":  tftypes.NewValue(tftypes.String, "test"),
			"state": tftypes.NewValue(tftypes.String, state),
		})
	}
	notSaved := tftypes.NewValue(objectType, nil)
	saved := object(id.String(), nil)

	tests := map[string]struct {
		op      *exoscale.Operation
		err     error
		want    tftypes.Value
		wantErr bool
	}{
		"success":                 {op: &exoscale.Operation{State: exoscale.OperationStateSuccess, Reference: ref}, want: saved},
		"success without ID":      {op: &exoscale.Operation{State: exoscale.OperationStateSuccess}, want: notSaved, wantErr: true},
		"wait aborted":            {op: &exoscale.Operation{State: exoscale.OperationStatePending, Reference: ref}, want: saved, wantErr: true},
		"wait aborted without ID": {op: &exoscale.Operation{State: exoscale.OperationStatePending}, want: notSaved, wantErr: true},
		"API error":               {err: errors.New("API error"), want: notSaved, wantErr: true},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			req := resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: object(tftypes.UnknownValue, tftypes.UnknownValue)}}
			resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: notSaved}}

			got, err := WaitCreate(ctx, &exoscale.Client{}, req, resp)(tt.op, tt.err)
			if (err != nil) != tt.wantErr {
				t.Errorf("WaitCreate() error = %v, want error: %v", err, tt.wantErr)
			}
			if err == nil && got != id {
				t.Errorf("WaitCreate() = %q, want %q", got, id)
			}
			if resp.Diagnostics.HasError() {
				t.Errorf("diagnostics: %v", resp.Diagnostics)
			}
			if !resp.State.Raw.Equal(tt.want) {
				t.Errorf("state = %v, want %v", resp.State.Raw, tt.want)
			}
		})
	}
}
