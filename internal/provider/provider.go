package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/darabonba-openapi/v2/models"
	apiutil "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	"github.com/alibabacloud-go/tea/dara"
	"github.com/aliyun/credentials-go/credentials"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const region = "cn-hangzhou"

type cloud struct {
	ddos rpc
	waf  rpc
}

type rpc func(ctx context.Context, action string, params map[string]interface{}, result interface{}) error

func New() *schema.Provider {
	return &schema.Provider{
		ResourcesMap: map[string]*schema.Resource{
			"alicloud-ddos-to-waf_ddos_domain":                ddosDomain(),
			"alicloud-ddos-to-waf_ddos_domain_waf_attachment": wafAttachment(),
		},
		DataSourcesMap: map[string]*schema.Resource{
			"alicloud-ddos-to-waf_waf_instance": wafInstance(),
		},
		ConfigureContextFunc: configure,
	}
}

func configure(_ context.Context, _ *schema.ResourceData) (interface{}, diag.Diagnostics) {
	credential, err := credentials.NewCredential(nil)
	if err != nil {
		return nil, diag.FromErr(fmt.Errorf("initialize Alibaba Cloud credentials: %w", err))
	}
	ddos, err := newRPC(credential, "ddoscoo."+region+".aliyuncs.com", "2020-01-01")
	if err != nil {
		return nil, diag.FromErr(err)
	}
	waf, err := newRPC(credential, "wafopenapi."+region+".aliyuncs.com", "2021-10-01")
	if err != nil {
		return nil, diag.FromErr(err)
	}
	return &cloud{ddos: ddos, waf: waf}, nil
}

func newRPC(credential credentials.Credential, endpoint, version string) (rpc, error) {
	client, err := openapi.NewClient(&models.Config{
		Credential: credential,
		Endpoint:   dara.String(endpoint),
		RegionId:   dara.String(region),
	})
	if err != nil {
		return nil, fmt.Errorf("initialize client for %s: %w", endpoint, err)
	}
	return func(ctx context.Context, action string, params map[string]interface{}, result interface{}) error {
		response, err := client.CallApiWithCtx(ctx, &models.Params{
			Action: dara.String(action), Version: dara.String(version),
			Protocol: dara.String("HTTPS"), Pathname: dara.String("/"), Method: dara.String("POST"),
			AuthType: dara.String("AK"), Style: dara.String("RPC"),
			ReqBodyType: dara.String("formData"), BodyType: dara.String("json"),
		}, &models.OpenApiRequest{Query: apiutil.Query(params)}, &dara.RuntimeOptions{
			ConnectTimeout: dara.Int(10000), ReadTimeout: dara.Int(30000),
		})
		if err != nil {
			return fmt.Errorf("%s: %w", action, err)
		}
		if result == nil {
			return nil
		}
		body, err := json.Marshal(response["body"])
		if err != nil {
			return fmt.Errorf("%s: encode response: %w", action, err)
		}
		if string(body) == "null" {
			return fmt.Errorf("%s: response body is missing", action)
		}
		if err := json.Unmarshal(body, result); err != nil {
			return fmt.Errorf("%s: decode response: %w", action, err)
		}
		return nil
	}, nil
}

func domainAttribute() *schema.Schema {
	return &schema.Schema{
		Type: schema.TypeString, Required: true, ForceNew: true,
		Description: "Lowercase DDoS Proxy website domain. Use Punycode for internationalized names.",
		ValidateFunc: validation.All(
			validation.StringLenBetween(1, 253),
			validation.StringMatch(regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`), "must be a lowercase domain name"),
		),
	}
}

func waitFor(ctx context.Context, timeout time.Duration, check func(context.Context) (bool, error)) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		done, err := check(ctx)
		if err != nil || done {
			return err
		}
		timer := time.NewTimer(3 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func setFields(d *schema.ResourceData, fields map[string]interface{}) diag.Diagnostics {
	for name, value := range fields {
		if err := d.Set(name, value); err != nil {
			return diag.FromErr(fmt.Errorf("set %s: %w", name, err))
		}
	}
	return nil
}
