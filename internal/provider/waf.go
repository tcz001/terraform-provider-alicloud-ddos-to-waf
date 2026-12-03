package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

type wafResource struct {
	CloudResourceId string
	ResourceDomain  string
	ResourceProduct string
}

func wafAttachment() *schema.Resource {
	return &schema.Resource{
		Description:   "Enables WAF 3.0 cloud-product access for an existing DDoS Proxy website domain.",
		CreateContext: createAttachment,
		ReadContext:   readAttachment,
		DeleteContext: deleteAttachment,
		Importer:      &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(5 * time.Minute),
			Delete: schema.DefaultTimeout(5 * time.Minute),
		},
		Schema: map[string]*schema.Schema{
			"domain": domainAttribute(),
			"waf_instance_id": {
				Type: schema.TypeString, Required: true, ForceNew: true,
				ValidateFunc: validation.StringDoesNotContainAny("/ \t\r\n"),
				Description:  "ID of the WAF 3.0 instance in the China mainland region.",
			},
			"cloud_resource_id": {
				Type: schema.TypeString, Computed: true,
				Description: "Cloud resource ID assigned by WAF.",
			},
		},
	}
}

func findAttachment(ctx context.Context, call rpc, instance, domain, resourceID string) (*wafResource, error) {
	query := map[string]interface{}{
		"InstanceId": instance, "RegionId": region,
		"ResourceProduct": "ddos", "ResourceDomain": domain,
	}
	seen := make(map[string]bool)
	var match *wafResource
	for {
		var result struct {
			CloudResourceList []wafResource
			NextToken         string
		}
		if err := call(ctx, "DescribeCloudResourceList", query, &result); err != nil {
			return nil, err
		}
		for _, resource := range result.CloudResourceList {
			if resource.ResourceDomain != domain || resource.ResourceProduct != "ddos" {
				continue
			}
			if resource.CloudResourceId == "" {
				return nil, fmt.Errorf("WAF returned an attachment for %q without a cloud resource ID", domain)
			}
			if resourceID != "" {
				if resource.CloudResourceId == resourceID {
					return &resource, nil
				}
				continue
			}
			if match != nil && match.CloudResourceId != resource.CloudResourceId {
				return nil, fmt.Errorf("WAF returned multiple DDoS attachments for %q in instance %q", domain, instance)
			}
			match = &resource
		}
		if result.NextToken == "" {
			return match, nil
		}
		if seen[result.NextToken] {
			return nil, fmt.Errorf("DescribeCloudResourceList repeated a pagination token")
		}
		seen[result.NextToken] = true
		query["NextToken"] = result.NextToken
	}
}

func createAttachment(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	call := meta.(*cloud).waf
	domain := d.Get("domain").(string)
	instance := d.Get("waf_instance_id").(string)
	id := instance + "/" + domain
	existing, err := findAttachment(ctx, call, instance, domain, "")
	if err != nil {
		return diag.FromErr(err)
	}
	if existing != nil {
		return diag.Errorf("WAF attachment %q already exists. Import it using %q.", domain, id)
	}
	listen, err := json.Marshal(struct {
		ResourceProduct string
		Domain          string
	}{"ddos", domain})
	if err != nil {
		return diag.FromErr(err)
	}
	var result struct{ CloudResourceId string }
	err = call(ctx, "CreateCloudResource", map[string]interface{}{
		"InstanceId": instance, "RegionId": region, "Listen": string(listen),
	}, &result)
	if err != nil {
		return diag.FromErr(fmt.Errorf("%w; if the attachment was created, import it using %q", err, id))
	}
	d.SetId(id)
	if err := d.Set("cloud_resource_id", result.CloudResourceId); err != nil {
		return diag.FromErr(err)
	}
	err = waitFor(ctx, d.Timeout(schema.TimeoutCreate), func(ctx context.Context) (bool, error) {
		resource, err := findAttachment(ctx, call, instance, domain, result.CloudResourceId)
		if err != nil || resource == nil {
			return false, err
		}
		return true, d.Set("cloud_resource_id", resource.CloudResourceId)
	})
	if err != nil {
		return diag.FromErr(fmt.Errorf("verify WAF attachment %q: %w", id, err))
	}
	return nil
}

func readAttachment(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	instance, domain, err := attachmentIdentity(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	resource, err := findAttachment(ctx, meta.(*cloud).waf, instance, domain, d.Get("cloud_resource_id").(string))
	if err != nil {
		return diag.FromErr(err)
	}
	if resource == nil {
		d.SetId("")
		return nil
	}
	return setFields(d, map[string]interface{}{
		"domain": domain, "waf_instance_id": instance, "cloud_resource_id": resource.CloudResourceId,
	})
}

func deleteAttachment(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	instance, domain, err := attachmentIdentity(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	call := meta.(*cloud).waf
	resource, err := findAttachment(ctx, call, instance, domain, d.Get("cloud_resource_id").(string))
	if err != nil {
		return diag.FromErr(err)
	}
	if resource == nil {
		return nil
	}
	deleteErr := call(ctx, "DeleteCloudResource", map[string]interface{}{
		"InstanceId": instance, "RegionId": region, "CloudResourceId": resource.CloudResourceId,
	}, nil)
	err = waitFor(ctx, d.Timeout(schema.TimeoutDelete), func(ctx context.Context) (bool, error) {
		current, err := findAttachment(ctx, call, instance, domain, resource.CloudResourceId)
		if err != nil {
			return false, err
		}
		if current == nil {
			return true, nil
		}
		return false, deleteErr
	})
	if err != nil {
		return diag.FromErr(fmt.Errorf("could not verify WAF detachment for %q: %w; if the API rejects DDoS detachment, detach the domain in the WAF console and rerun Terraform", d.Id(), err))
	}
	return nil
}

func attachmentIdentity(id string) (string, string, error) {
	instance, domain, ok := strings.Cut(id, "/")
	if !ok || instance == "" || domain == "" || strings.Contains(domain, "/") {
		return "", "", fmt.Errorf("invalid attachment ID %q; use WAF_INSTANCE_ID/DOMAIN", id)
	}
	return instance, domain, nil
}

func wafInstance() *schema.Resource {
	return &schema.Resource{
		Description: "Finds the existing WAF 3.0 instance for the China mainland region.",
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			query := map[string]interface{}{"RegionId": region}
			if group, ok := d.GetOk("resource_group_id"); ok {
				query["ResourceManagerResourceGroupId"] = group
			}
			var result struct {
				InstanceId string
				Edition    string
			}
			if err := meta.(*cloud).waf(ctx, "DescribeInstance", query, &result); err != nil {
				return diag.FromErr(err)
			}
			if result.InstanceId == "" {
				return diag.Errorf("No WAF 3.0 instance was found in %s.", region)
			}
			d.SetId(result.InstanceId)
			return setFields(d, map[string]interface{}{"edition": result.Edition, "region": region})
		},
		Schema: map[string]*schema.Schema{
			"resource_group_id": {
				Type: schema.TypeString, Optional: true,
				Description: "Alibaba Cloud resource group to query.",
			},
			"edition": {Type: schema.TypeString, Computed: true},
			"region":  {Type: schema.TypeString, Computed: true},
		},
	}
}
