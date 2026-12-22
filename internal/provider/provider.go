package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/wrexer/terraform-provider-wrexer/internal/client"
)

var _ provider.Provider = &WrexerProvider{}

// WrexerProvider defines the provider implementation.
type WrexerProvider struct {
	version string
}

// WrexerProviderModel describes the provider configuration block.
type WrexerProviderModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	APIKey   types.String `tfsdk:"api_key"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &WrexerProvider{version: version}
	}
}

func (p *WrexerProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "wrexer"
	resp.Version = p.version
}

func (p *WrexerProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage Wrexer Cloud infrastructure (apps, databases, Firecracker MicroVMs, LVM volumes, Kubernetes clusters, custom domains, SSH keys, and container registries).",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Optional:    true,
				Description: "Wrexer API base URL. Resolution order: this attribute, WREXER_API_URL env var, ~/.wrexer/config.json, then https://wrexer.com/api.",
			},
			"api_key": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Wrexer API key (wx_...). Resolution order: this attribute, WREXER_API_KEY env var, then ~/.wrexer/config.json created by 'wrexer login'.",
			},
		},
	}
}

func (p *WrexerProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data WrexerProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	cliCfg := client.LoadCLIConfig()

	endpoint := client.DefaultEndpoint
	if cliCfg.APIURL != "" {
		endpoint = cliCfg.APIURL
	}
	if envURL := os.Getenv("WREXER_API_URL"); envURL != "" {
		endpoint = envURL
	}
	if !data.Endpoint.IsNull() && !data.Endpoint.IsUnknown() && data.Endpoint.ValueString() != "" {
		endpoint = data.Endpoint.ValueString()
	}

	apiKey := cliCfg.APIKey
	if envKey := os.Getenv("WREXER_API_KEY"); envKey != "" {
		apiKey = envKey
	}
	if !data.APIKey.IsNull() && !data.APIKey.IsUnknown() && data.APIKey.ValueString() != "" {
		apiKey = data.APIKey.ValueString()
	}

	if apiKey == "" {
		resp.Diagnostics.AddError(
			"Missing Wrexer API Key",
			"No API key was found. Provide 'api_key' in the provider block, set WREXER_API_KEY, or run 'wrexer login' to populate ~/.wrexer/config.json.",
		)
		return
	}

	c := client.New(endpoint, apiKey)
	resp.DataSourceData = c
	resp.ResourceData = c
}

func (p *WrexerProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewPlansDataSource,
		NewBalanceDataSource,
	}
}

func (p *WrexerProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewSSHKeyResource,
		NewRegistryResource,
		NewAppResource,
		NewDatabaseResource,
		NewDomainResource,
		NewVMResource,
		NewVMVolumeResource,
		NewVMVolumeAttachmentResource,
		NewClusterResource,
	}
}
