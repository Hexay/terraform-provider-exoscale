package utils

import (
	"context"
	"fmt"

	exoscale "github.com/exoscale/egoscale/v3"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Wait returns a function waiting for the success of an operation, to be
// wrapped around the API call starting it:
//
//	err := utils.Wait(ctx, client)(client.DeleteSSHKey(ctx, name))
func Wait(ctx context.Context, client *exoscale.Client) func(*exoscale.Operation, error) error {
	return func(op *exoscale.Operation, err error) error {
		_, err = WaitOperation(ctx, client)(op, err)
		return err
	}
}

// WaitOperation is Wait for callers needing the finished operation, e.g. for
// the ID of the resource it created (op.Reference.ID).
func WaitOperation(ctx context.Context, client *exoscale.Client) func(*exoscale.Operation, error) (*exoscale.Operation, error) {
	return func(op *exoscale.Operation, err error) (*exoscale.Operation, error) {
		if err != nil {
			return nil, err
		}

		return client.Wait(ctx, op, exoscale.OperationStateSuccess)
	}
}

// WaitCreate is WaitOperation for the Create of a resource with an "id"
// attribute, and returns that ID. It saves the planned values and the ID in the
// state before the wait: the resource may exist even if the operation fails or
// outlasts the timeout, and Terraform would lose track of it.
func WaitCreate(ctx context.Context, client *exoscale.Client, req resource.CreateRequest, resp *resource.CreateResponse) func(*exoscale.Operation, error) (exoscale.UUID, error) {
	return func(op *exoscale.Operation, err error) (exoscale.UUID, error) {
		if err != nil {
			return "", err
		}
		saveCreated(ctx, op, req, resp)

		op, err = client.Wait(ctx, op, exoscale.OperationStateSuccess)
		if err != nil {
			return "", err
		}
		if op.Reference == nil || op.Reference.ID == "" {
			return "", fmt.Errorf("operation %q returned no resource ID", op.ID)
		}
		// Again, in case the pending operation had no reference yet.
		saveCreated(ctx, op, req, resp)

		return op.Reference.ID, nil
	}
}

func saveCreated(ctx context.Context, op *exoscale.Operation, req resource.CreateRequest, resp *resource.CreateResponse) {
	if op.Reference == nil || op.Reference.ID == "" {
		return
	}

	// The state can't hold unknown values.
	raw, err := tftypes.Transform(req.Plan.Raw, func(_ *tftypes.AttributePath, v tftypes.Value) (tftypes.Value, error) {
		if !v.IsKnown() {
			return tftypes.NewValue(v.Type(), nil), nil
		}
		return v, nil
	})
	if err != nil {
		resp.Diagnostics.AddError("unable to save the created resource in the state", err.Error())
		return
	}

	resp.State.Raw = raw
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), op.Reference.ID.String())...)
}
