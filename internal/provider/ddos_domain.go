package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

type forwardingProtocol struct {
	ProxyType  string        `json:"ProxyType"`
	ProxyPorts []json.Number `json:"ProxyPorts"`
}

type domainDetails struct {
	Domain      string
	Cname       string
	RsType      int
	InstanceIds []string
	RealServers originServers
	ProxyTypes  []forwardingProtocol
}

type originServers []string

func (servers *originServers) UnmarshalJSON(data []byte) error {
	// DescribeDomainResource can return a single origin as a JSON string.
	if len(data) > 0 && data[0] == '"' {
		var address string
		if err := json.Unmarshal(data, &address); err != nil {
			return err
		}
		*servers = nil
		if address != "" {
			*servers = originServers{address}
		}
		return nil
	}
	return json.Unmarshal(data, (*[]string)(servers))
}

func ddosDomain() *schema.Resource {
	return &schema.Resource{
		Description:   "Manages a China mainland Anti-DDoS Proxy website forwarding rule.",
		CreateContext: createDomain,
		ReadContext:   readDomain,
		UpdateContext: updateDomain,
		DeleteContext: deleteDomain,
		Importer:      &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(5 * time.Minute),
			Update: schema.DefaultTimeout(5 * time.Minute),
			Delete: schema.DefaultTimeout(5 * time.Minute),
		},
		Schema: map[string]*schema.Schema{
			"domain": domainAttribute(),
			"cname":  {Type: schema.TypeString, Computed: true, Description: "DDoS Proxy CNAME for DNS configuration."},
			"origin_type": {
				Type: schema.TypeString, Required: true, ValidateFunc: validation.StringInSlice([]string{"ip", "domain"}, false),
				Description: "Whether origin_servers contains IP addresses or domain names.",
			},
			"origin_servers": {
				Type: schema.TypeSet, Required: true, MinItems: 1,
				Elem: &schema.Schema{Type: schema.TypeString, ValidateFunc: validation.StringIsNotEmpty},
			},
			"instance_ids": {
				Type: schema.TypeSet, Required: true, MinItems: 1,
				Elem: &schema.Schema{Type: schema.TypeString, ValidateFunc: validation.StringIsNotEmpty},
			},
			"forwarding": {
				Type: schema.TypeSet, Required: true, MinItems: 1, MaxItems: 4,
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"protocol": {
						Type: schema.TypeString, Required: true,
						ValidateFunc: validation.StringInSlice([]string{"http", "https", "websocket", "websockets"}, false),
					},
					"ports": {
						Type: schema.TypeSet, Required: true, MinItems: 1,
						Elem: &schema.Schema{Type: schema.TypeInt, ValidateFunc: validation.IsPortNumber},
					},
				}},
			},
		},
	}
}

func findDomain(ctx context.Context, call rpc, domain string) (*domainDetails, error) {
	var result struct{ WebRules []domainDetails }
	err := call(ctx, "DescribeDomainResource", map[string]interface{}{
		"Domain": domain, "QueryDomainPattern": "exact", "PageSize": 10, "PageNumber": 1,
	}, &result)
	if err != nil {
		return nil, err
	}
	for _, rule := range result.WebRules {
		if rule.Domain == domain {
			return &rule, nil
		}
	}
	return nil, nil
}

func createDomain(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	call := meta.(*cloud).ddos
	domain := d.Get("domain").(string)
	existing, err := findDomain(ctx, call, domain)
	if err != nil {
		return diag.FromErr(err)
	}
	if existing != nil {
		return diag.Errorf("DDoS domain %q already exists. Import it using the domain name.", domain)
	}
	return writeDomain(ctx, d, call, "CreateDomainResource", schema.TimeoutCreate)
}

func updateDomain(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return writeDomain(ctx, d, meta.(*cloud).ddos, "ModifyDomainResource", schema.TimeoutUpdate)
}

func writeDomain(ctx context.Context, d *schema.ResourceData, call rpc, action, timeout string) diag.Diagnostics {
	domain := d.Get("domain").(string)
	rsType := 0
	if d.Get("origin_type") == "domain" {
		rsType = 1
	}
	proxyTypes := make([]map[string]interface{}, 0)
	protocols := make(map[string]bool)
	for _, value := range d.Get("forwarding").(*schema.Set).List() {
		entry := value.(map[string]interface{})
		protocol := entry["protocol"].(string)
		if protocols[protocol] {
			return diag.Errorf("Configure %q in a single forwarding block.", protocol)
		}
		protocols[protocol] = true
		proxyTypes = append(proxyTypes, map[string]interface{}{
			"ProxyType": protocol, "ProxyPorts": entry["ports"].(*schema.Set).List(),
		})
	}
	err := call(ctx, action, map[string]interface{}{
		"Domain": domain, "RsType": rsType, "RealServers": d.Get("origin_servers").(*schema.Set).List(),
		"InstanceIds": d.Get("instance_ids").(*schema.Set).List(), "ProxyTypes": proxyTypes,
	}, nil)
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(domain)
	err = waitFor(ctx, d.Timeout(timeout), func(ctx context.Context) (bool, error) {
		rule, err := findDomain(ctx, call, domain)
		if err != nil || rule == nil {
			return false, err
		}
		actual, err := ddosFields(rule)
		if err != nil {
			return false, err
		}
		for _, key := range []string{"instance_ids", "origin_servers", "forwarding"} {
			configured := d.Get(key).(*schema.Set)
			if !configured.HashEqual(schema.NewSet(configured.F, actual[key].([]interface{}))) {
				return false, nil
			}
		}
		if d.Get("origin_type") != actual["origin_type"] {
			return false, nil
		}
		return true, d.Set("cname", rule.Cname)
	})
	if err != nil {
		return diag.FromErr(fmt.Errorf("verify DDoS domain %q after %s: %w", domain, action, err))
	}
	return nil
}

func readDomain(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	rule, err := findDomain(ctx, meta.(*cloud).ddos, d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	if rule == nil {
		d.SetId("")
		return nil
	}
	fields, err := ddosFields(rule)
	if err != nil {
		return diag.FromErr(err)
	}
	return setFields(d, fields)
}

func ddosFields(rule *domainDetails) (map[string]interface{}, error) {
	originType := "ip"
	if rule.RsType == 1 {
		originType = "domain"
	}
	forwarding := make([]interface{}, 0, len(rule.ProxyTypes))
	for _, protocol := range rule.ProxyTypes {
		ports := make([]interface{}, 0, len(protocol.ProxyPorts))
		for _, port := range protocol.ProxyPorts {
			// json.Number accepts both JSON numbers and numeric strings.
			number, err := strconv.Atoi(port.String())
			if err != nil || number < 1 || number > 65535 {
				return nil, fmt.Errorf("invalid %s port %q returned for DDoS domain %q", protocol.ProxyType, port, rule.Domain)
			}
			ports = append(ports, number)
		}
		forwarding = append(forwarding, map[string]interface{}{
			"protocol": protocol.ProxyType, "ports": schema.NewSet(schema.HashInt, ports),
		})
	}
	return map[string]interface{}{
		"domain": rule.Domain, "cname": rule.Cname, "origin_type": originType,
		"instance_ids": stringsToList(rule.InstanceIds), "origin_servers": stringsToList(rule.RealServers),
		"forwarding": forwarding,
	}, nil
}

func stringsToList(values []string) []interface{} {
	list := make([]interface{}, 0, len(values))
	for _, value := range values {
		list = append(list, value)
	}
	return list
}

func deleteDomain(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	call := meta.(*cloud).ddos
	domain := d.Id()
	rule, err := findDomain(ctx, call, domain)
	if err != nil {
		return diag.FromErr(err)
	}
	if rule == nil {
		return nil
	}
	deleteErr := call(ctx, "DeleteDomainResource", map[string]interface{}{"Domain": domain}, nil)
	err = waitFor(ctx, d.Timeout(schema.TimeoutDelete), func(ctx context.Context) (bool, error) {
		rule, err := findDomain(ctx, call, domain)
		if err != nil || rule == nil {
			return rule == nil && err == nil, err
		}
		return false, deleteErr
	})
	if err != nil {
		return diag.FromErr(fmt.Errorf("verify removal of DDoS domain %q: %w", domain, err))
	}
	return nil
}
