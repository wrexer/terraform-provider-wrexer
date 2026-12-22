package provider

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var (
	_ resource.Resource                = &ClusterResource{}
	_ resource.ResourceWithImportState = &ClusterResource{}
)

type ClusterResource struct {
	client *client.Client
}

type ClusterResourceModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	PlanID          types.String `tfsdk:"plan_id"`
	WorkerCount     types.Int64  `tfsdk:"worker_count"`
	WaitForReady    types.Bool   `tfsdk:"wait_for_ready"`
	Runtime         types.String `tfsdk:"runtime"`
	Status          types.String `tfsdk:"status"`
	APIEndpoint     types.String `tfsdk:"api_endpoint"`
	SSHHost         types.String `tfsdk:"ssh_host"`
	SSHPort         types.Int64  `tfsdk:"ssh_port"`
	Kubeconfig      types.String `tfsdk:"kubeconfig"`
}

type apiClusterNode struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Suffix string `json:"suffix"`
}

type apiCluster struct {
	ID                string           `json:"id"`
	Name              string           `json:"name"`
	PlanID            string           `json:"plan_id"`
	Runtime           string           `json:"runtime"`
	Status            string           `json:"status"`
	ControlPlaneReady bool             `json:"controlPlaneReady"`
	APIEndpoint       string           `json:"apiEndpoint"`
	SSHHost           *string          `json:"ssh_host"`
	SSHPort           *int64           `json:"ssh_port"`
	Nodes             []apiClusterNode `json:"nodes"`
}

func NewClusterResource() resource.Resource {
	return &ClusterResource{}
}

func (r *ClusterResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cluster"
}

func (r *ClusterResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Wrexer Kubernetes cluster (Tier-1 vCluster or Tier-2 Firecracker K3s). Exports kubeconfig so you can chain directly into the official kubernetes and helm providers.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Cluster UUID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:      true,
				Description:   "Cluster name (2-24 lowercase letters, digits, hyphens).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"plan_id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("vc-starter"),
				Description: "Cluster plan ID (e.g., 'vc-starter', 'vc-pro', 'fc-k8s-starter'). vCluster plans resize in-place.",
			},
			"worker_count": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Description: "Desired worker node count for Tier-2 Firecracker K3s clusters. Managed via POST/DELETE /api/clusters/:id/nodes.",
			},
			"wait_for_ready": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Wait for the cluster kubeconfig to become ready during create (up to 3 minutes).",
			},
			"runtime":      schema.StringAttribute{Computed: true, Description: "Runtime ('runc', 'kata', or 'firecracker-k8s')."},
			"status":       schema.StringAttribute{Computed: true, Description: "Live cluster status."},
			"api_endpoint": schema.StringAttribute{Computed: true, Description: "Kubernetes API endpoint URL."},
			"ssh_host":     schema.StringAttribute{Computed: true, Description: "Control-plane SSH host (Firecracker K3s only)."},
			"ssh_port":     schema.Int64Attribute{Computed: true, Description: "Control-plane SSH port (Firecracker K3s only)."},
			"kubeconfig":   schema.StringAttribute{Computed: true, Sensitive: true, Description: "Raw YAML kubeconfig for chaining into kubernetes/helm providers."},
		},
	}
}

func (r *ClusterResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func countWorkers(nodes []apiClusterNode) int64 {
	var n int64
	for _, node := range nodes {
		if node.Role == "worker" {
			n++
		}
	}
	return n
}

func nodeSuffix(node apiClusterNode) string {
	if node.Suffix != "" {
		return node.Suffix
	}
	parts := strings.Split(node.Name, "-")
	return parts[len(parts)-1]
}

func (r *ClusterResource) fetchKubeconfig(ctx context.Context, id string) (string, bool, error) {
	var kc struct {
		Ready      bool   `json:"ready"`
		Kubeconfig string `json:"kubeconfig"`
	}
	err := r.client.Do(ctx, http.MethodGet, "/clusters/"+id+"/kubeconfig", nil, &kc)
	if err != nil {
		if apiErr, ok := err.(*client.APIError); ok && apiErr.StatusCode == http.StatusConflict {
			return "", false, nil
		}
		return "", false, err
	}
	if kc.Kubeconfig != "" {
		return kc.Kubeconfig, true, nil
	}
	return "", kc.Ready, nil
}

func applyClusterToState(c apiCluster, data *ClusterResourceModel) {
	data.ID = types.StringValue(c.ID)
	data.Name = types.StringValue(c.Name)
	data.PlanID = types.StringValue(c.PlanID)
	data.Runtime = types.StringValue(c.Runtime)
	data.Status = types.StringValue(c.Status)
	data.APIEndpoint = types.StringValue(c.APIEndpoint)
	if c.Runtime == "firecracker-k8s" {
		data.WorkerCount = types.Int64Value(countWorkers(c.Nodes))
	} else {
		data.WorkerCount = types.Int64Value(0)
	}
	if c.SSHHost != nil && *c.SSHHost != "" {
		data.SSHHost = types.StringValue(*c.SSHHost)
	} else {
		data.SSHHost = types.StringNull()
	}
	if c.SSHPort != nil {
		data.SSHPort = types.Int64Value(*c.SSHPort)
	} else {
		data.SSHPort = types.Int64Null()
	}
}

func (r *ClusterResource) scaleWorkers(ctx context.Context, id string, desired int64) error {
	var c apiCluster
	if err := r.client.Do(ctx, http.MethodGet, "/clusters/"+id, nil, &c); err != nil {
		return err
	}
	if c.Runtime != "firecracker-k8s" {
		return nil
	}

	var workers []apiClusterNode
	for _, n := range c.Nodes {
		if n.Role == "worker" {
			workers = append(workers, n)
		}
	}

	current := int64(len(workers))
	for current < desired {
		if err := r.client.Do(ctx, http.MethodPost, "/clusters/"+id+"/nodes", map[string]any{}, nil); err != nil {
			return err
		}
		current++
	}
	for current > desired && len(workers) > 0 {
		last := workers[len(workers)-1]
		workers = workers[:len(workers)-1]
		if err := r.client.Do(ctx, http.MethodDelete, "/clusters/"+id+"/nodes/"+nodeSuffix(last), nil, nil); err != nil {
			return err
		}
		current--
	}
	return nil
}

func (r *ClusterResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ClusterResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload := map[string]string{
		"name":   data.Name.ValueString(),
		"planId": data.PlanID.ValueString(),
	}
	var created apiCluster
	if err := r.client.Do(ctx, http.MethodPost, "/clusters", payload, &created); err != nil {
		resp.Diagnostics.AddError("Failed to create Kubernetes cluster", err.Error())
		return
	}

	desiredWorkers := int64(-1)
	if !data.WorkerCount.IsNull() && !data.WorkerCount.IsUnknown() {
		desiredWorkers = data.WorkerCount.ValueInt64()
	}
	applyClusterToState(created, &data)

	if created.Runtime == "firecracker-k8s" && desiredWorkers >= 0 && desiredWorkers != countWorkers(created.Nodes) {
		if err := r.scaleWorkers(ctx, created.ID, desiredWorkers); err != nil {
			resp.Diagnostics.AddError("Failed to scale Firecracker K3s workers", err.Error())
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}

	data.Kubeconfig = types.StringNull()
	if data.WaitForReady.ValueBool() {
		var kcYAML string
		err := client.Poll(ctx, 5*time.Second, 3*time.Minute, func(pctx context.Context) (bool, error) {
			kc, ready, err := r.fetchKubeconfig(pctx, created.ID)
			if err != nil {
				return false, err
			}
			if ready {
				kcYAML = kc
				return true, nil
			}
			return false, nil
		})
		if err != nil {
			resp.Diagnostics.AddWarning("Cluster created, kubeconfig not ready yet", err.Error())
		} else {
			data.Kubeconfig = types.StringValue(kcYAML)
		}
	}

	var live apiCluster
	if err := r.client.Do(ctx, http.MethodGet, "/clusters/"+created.ID, nil, &live); err == nil {
		applyClusterToState(live, &data)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ClusterResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ClusterResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var c apiCluster
	if err := r.client.Do(ctx, http.MethodGet, "/clusters/"+data.ID.ValueString(), nil, &c); err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read cluster", err.Error())
		return
	}
	if c.Status == "deleted" {
		resp.State.RemoveResource(ctx)
		return
	}

	applyClusterToState(c, &data)
	if kc, ready, err := r.fetchKubeconfig(ctx, c.ID); err == nil && ready {
		data.Kubeconfig = types.StringValue(kc)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ClusterResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state ClusterResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if !plan.PlanID.Equal(state.PlanID) {
		if err := r.client.Do(ctx, http.MethodPatch, "/clusters/"+id+"/resize", map[string]string{"planId": plan.PlanID.ValueString()}, nil); err != nil {
			resp.Diagnostics.AddError("Failed to resize cluster", err.Error())
			return
		}
	}

	if !plan.WorkerCount.IsNull() && !plan.WorkerCount.IsUnknown() && !plan.WorkerCount.Equal(state.WorkerCount) {
		if err := r.scaleWorkers(ctx, id, plan.WorkerCount.ValueInt64()); err != nil {
			resp.Diagnostics.AddError("Failed to scale cluster worker nodes", err.Error())
			return
		}
	}

	var live apiCluster
	if err := r.client.Do(ctx, http.MethodGet, "/clusters/"+id, nil, &live); err != nil {
		resp.Diagnostics.AddError("Failed to refresh cluster after update", err.Error())
		return
	}
	plan.Kubeconfig = state.Kubeconfig
	applyClusterToState(live, &plan)
	if kc, ready, err := r.fetchKubeconfig(ctx, id); err == nil && ready {
		plan.Kubeconfig = types.StringValue(kc)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ClusterResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ClusterResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.Do(ctx, http.MethodDelete, "/clusters/"+data.ID.ValueString(), nil, nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete cluster", err.Error())
	}
}

func (r *ClusterResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
