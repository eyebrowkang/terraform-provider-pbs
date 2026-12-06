// Package crud creates, reads, updates and deletes resources that are one object of a
// pbs.Section, such as a prune job.
package crud

import (
	"context"
	"errors"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

// Object describes a resource: M is its Terraform model, T the client's type.
type Object[M, T any] struct {
	// Kind names the object in messages, such as "prune job".
	Kind    string
	Section func(*pbs.Client) pbs.Section[T]
	ID      func(M) string
	ToAPI   func(M) T
	FromAPI func(T) M
	// Keep, if set, copies the attributes that aren't API properties, such as
	// password_wo_version, from the plan or the prior state to a model that FromAPI returned.
	Keep func(to *M, from M)
}

// Create creates the object from the plan, then reads it back into the state.
func (o Object[M, T]) Create(ctx context.Context, c *pbs.Client, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := o.Section(c).Create(ctx, o.ToAPI(plan)); err != nil {
		resp.Diagnostics.AddError("Unable to create "+o.Kind, err.Error())
		return
	}
	o.ReadBack(ctx, c, plan, &resp.State, &resp.Diagnostics, "Unable to read "+o.Kind+" after creating it")
}

// Read reads the object into the state, or removes it from the state if it's gone.
func (o Object[M, T]) Read(ctx context.Context, c *pbs.Client, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := o.Section(c).Get(ctx, o.ID(state))
	if errors.Is(err, pbs.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read "+o.Kind, err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, o.fromAPI(v, state))...)
}

// Update replaces the object's properties with the plan's, then reads it back into the
// state.
func (o Object[M, T]) Update(ctx context.Context, c *pbs.Client, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := o.Section(c).Update(ctx, o.ID(plan), o.ToAPI(plan)); err != nil {
		resp.Diagnostics.AddError("Unable to update "+o.Kind, err.Error())
		return
	}
	o.ReadBack(ctx, c, plan, &resp.State, &resp.Diagnostics, "Unable to read "+o.Kind+" after updating it")
}

// Delete deletes the object.
func (o Object[M, T]) Delete(ctx context.Context, c *pbs.Client, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := o.Section(c).Delete(ctx, o.ID(state)); err != nil {
		resp.Diagnostics.AddError("Unable to delete "+o.Kind, err.Error())
	}
}

// ReadBack reads the object of the plan into the state after a write. The state is what PBS
// has, not what was sent.
func (o Object[M, T]) ReadBack(ctx context.Context, c *pbs.Client, plan M, state *tfsdk.State, diags *diag.Diagnostics, summary string) {
	v, err := o.Section(c).Get(ctx, o.ID(plan))
	if err != nil {
		diags.AddError(summary, err.Error())
		return
	}
	diags.Append(state.Set(ctx, o.fromAPI(v, plan))...)
}

func (o Object[M, T]) fromAPI(v T, from M) M {
	m := o.FromAPI(v)
	if o.Keep != nil {
		o.Keep(&m, from)
	}
	return m
}
