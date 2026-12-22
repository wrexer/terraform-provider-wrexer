package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var (
	_ resource.Resource                = &DatabaseResource{}
	_ resource.ResourceWithImportState = &DatabaseResource{}
)

type DatabaseResource struct {
	client *client.Client
}

type DatabaseResourceModel struct {
	ID            types.String `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	Engine        types.String `tfsdk:"engine"`
	PlanID        types.String `tfsdk:"plan_id"`
	Status        types.String `tfsdk:"status"`
	Host          types.String `tfsdk:"host"`
	Port          types.Int64  `tfsdk:"port"`
	ConsolePort   types.Int64  `tfsdk:"console_port"`
	DBUser        types.String `tfsdk:"db_user"`
	DBPassword    types.String `tfsdk:"db_password"`
	DBName        types.String `tfsdk:"db_name"`
	ConnectionURL types.String `tfsdk:"connection_url"`
}

type apiDatabase struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	DBEngine string `json:"db_engine"`
	PlanID   string `json:"plan_id"`
	Status   string `json:"status"`
}

type apiDatabaseCreds struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DBEngine    string `json:"db_engine"`
	Host        string `json:"host"`
	Port        int64  `json:"port"`
	ConsolePort *int64 `json:"console_port"`
	DBUser      string `json:"db_user"`
	DBPassword  string `json:"db_password"`
	DBName      string `json:"db_name"`
	URL         string `json:"url"`
}

func NewDatabaseResource() resource.Resource {
	return &DatabaseResource{}
}

func (r *DatabaseResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database"
}

func (r *DatabaseResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a private Kata-isolated Wrexer database or MinIO S3 instance (PostgreSQL 16, MySQL 8.4, SQLite/libSQL, MinIO S3).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Database UUID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:      true,
				Description:   "Database name.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"engine": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("postgres"),
				Description:   "Engine: 'postgres', 'mysql', 'sqlite', or 'minio'.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"plan_id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("db-small"),
				Description: "Database plan ID (e.g., 'db-small', 'db-medium', 'db-large'). Resized in-place via POST /api/databases/:id/resize.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "Current live status.",
			},
			"host": schema.StringAttribute{
				Computed:    true,
				Description: "Private internal Kubernetes DNS hostname.",
			},
			"port": schema.Int64Attribute{
				Computed:    true,
				Description: "Service port (5432, 3306, 8080, or 9000).",
			},
			"console_port": schema.Int64Attribute{
				Computed:    true,
				Description: "MinIO console port (9001) when engine is 'minio'.",
			},
			"db_user": schema.StringAttribute{
				Computed:    true,
				Description: "Database username or MinIO access key.",
			},
			"db_password": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "Database password or MinIO secret key.",
			},
			"db_name": schema.StringAttribute{
				Computed:    true,
				Description: "Default database name.",
			},
			"connection_url": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "Full private connection URI.",
			},
		},
	}
}

func (r *DatabaseResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (r *DatabaseResource) fetchDatabase(ctx context.Context, id string, data *DatabaseResourceModel) error {
	var db apiDatabase
	if err := r.client.Do(ctx, http.MethodGet, "/databases/"+id, nil, &db); err != nil {
		return err
	}
	if db.Status == "deleted" {
		return client.ErrNotFound
	}

	var creds apiDatabaseCreds
	if err := r.client.Do(ctx, http.MethodGet, "/databases/"+id+"/credentials", nil, &creds); err != nil {
		return err
	}

	data.ID = types.StringValue(db.ID)
	data.Name = types.StringValue(db.Name)
	data.Engine = types.StringValue(creds.DBEngine)
	if db.PlanID != "" {
		data.PlanID = types.StringValue(db.PlanID)
	}
	data.Status = types.StringValue(db.Status)
	data.Host = types.StringValue(creds.Host)
	data.Port = types.Int64Value(creds.Port)
	if creds.ConsolePort != nil {
		data.ConsolePort = types.Int64Value(*creds.ConsolePort)
	} else {
		data.ConsolePort = types.Int64Null()
	}
	data.DBUser = types.StringValue(creds.DBUser)
	data.DBPassword = types.StringValue(creds.DBPassword)
	data.DBName = types.StringValue(creds.DBName)
	data.ConnectionURL = types.StringValue(creds.URL)
	return nil
}

func (r *DatabaseResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data DatabaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload := map[string]string{
		"name":   data.Name.ValueString(),
		"engine": data.Engine.ValueString(),
		"planId": data.PlanID.ValueString(),
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := r.client.Do(ctx, http.MethodPost, "/databases", payload, &created); err != nil {
		resp.Diagnostics.AddError("Failed to create database", err.Error())
		return
	}

	if err := r.fetchDatabase(ctx, created.ID, &data); err != nil {
		resp.Diagnostics.AddError("Failed to fetch database details/credentials", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DatabaseResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DatabaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.fetchDatabase(ctx, data.ID.ValueString(), &data); err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read database", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DatabaseResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state DatabaseResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if !plan.PlanID.Equal(state.PlanID) {
		if err := r.client.Do(ctx, http.MethodPost, "/databases/"+id+"/resize", map[string]string{"planId": plan.PlanID.ValueString()}, nil); err != nil {
			resp.Diagnostics.AddError("Failed to resize database", err.Error())
			return
		}
	}

	if err := r.fetchDatabase(ctx, id, &plan); err != nil {
		resp.Diagnostics.AddError("Failed to refresh database after update", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DatabaseResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DatabaseResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.Do(ctx, http.MethodDelete, "/databases/"+data.ID.ValueString(), nil, nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete database", err.Error())
	}
}

func (r *DatabaseResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
