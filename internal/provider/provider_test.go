package provider

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	apiutil "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestProviderSchema(t *testing.T) {
	if err := New().InternalValidate(); err != nil {
		t.Fatal(err)
	}
}

func TestDDoSForwardingPayloadAndState(t *testing.T) {
	r := ddosDomain()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"domain": "www.example.com", "origin_type": "ip",
		"instance_ids":   []interface{}{"ddoscoo-cn-example"},
		"origin_servers": []interface{}{"192.0.2.1"},
		"forwarding": []interface{}{
			map[string]interface{}{"protocol": "http", "ports": []interface{}{80}},
		},
	})
	call := func(_ context.Context, action string, params map[string]interface{}, result interface{}) error {
		switch action {
		case "CreateDomainResource":
			query := apiutil.Query(params)
			for key, want := range map[string]string{
				"Domain": "www.example.com", "InstanceIds.1": "ddoscoo-cn-example",
				"RealServers.1": "192.0.2.1", "RsType": "0",
				"ProxyTypes.1.ProxyType": "http", "ProxyTypes.1.ProxyPorts.1": "80",
			} {
				if query[key] == nil || *query[key] != want {
					t.Errorf("expected %s=%s in CreateDomainResource", key, want)
				}
			}
			return nil
		case "DescribeDomainResource":
			return json.Unmarshal([]byte(`{"WebRules":[{
				"Domain":"www.example.com","Cname":"ddos.example.com","RsType":0,
				"InstanceIds":["ddoscoo-cn-example"],"RealServers":["192.0.2.1"],
				"ProxyTypes":[{"ProxyType":"http","ProxyPorts":["80"]}]
			}]}`), result)
		default:
			t.Fatalf("unexpected DDoS action: %s", action)
			return nil
		}
	}
	if got := writeDomain(context.Background(), d, call, "CreateDomainResource", schema.TimeoutCreate); got.HasError() {
		t.Fatal(got)
	}
	if d.Id() != "www.example.com" || d.Get("cname") != "ddos.example.com" {
		t.Fatalf("unexpected state: %s / %s", d.Id(), d.Get("cname"))
	}
}

func TestDDoSDomainReadWithSingleOriginServer(t *testing.T) {
	r := ddosDomain()
	d := schema.TestResourceDataRaw(t, r.Schema, nil)
	d.SetId("www.example.com")
	client := &cloud{ddos: func(_ context.Context, action string, _ map[string]interface{}, result interface{}) error {
		if action != "DescribeDomainResource" {
			t.Fatalf("unexpected DDoS action: %s", action)
		}
		return json.Unmarshal([]byte(`{"WebRules":[{
			"Domain":"www.example.com","RsType":1,"RealServers":"origin.example.com",
			"InstanceIds":["ddoscoo-cn-example"],
			"ProxyTypes":[{"ProxyType":"https","ProxyPorts":[443]}]
		}]}`), result)
	}}
	if got := r.ReadContext(context.Background(), d, client); got.HasError() {
		t.Fatal(got)
	}
	servers := d.Get("origin_servers").(*schema.Set)
	if servers.Len() != 1 || !servers.Contains("origin.example.com") {
		t.Fatalf("unexpected origin servers in state: %v", servers.List())
	}
}

func TestWAFAttachmentLifecycle(t *testing.T) {
	for _, rejectDelete := range []bool{false, true} {
		name := "detached"
		if rejectDelete {
			name = "rejected"
		}
		t.Run(name, func(t *testing.T) {
			r := wafAttachment()
			d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
				"domain": "www.example.com", "waf_instance_id": "waf-id",
			})
			attached := false
			api := &cloud{waf: func(_ context.Context, action string, params map[string]interface{}, result interface{}) error {
				if params["InstanceId"] != "waf-id" || params["RegionId"] != region {
					t.Fatalf("incorrect WAF instance or region: %v", params)
				}
				switch action {
				case "DescribeCloudResourceList":
					if params["ResourceDomain"] != "www.example.com" || params["ResourceProduct"] != "ddos" {
						t.Fatalf("incorrect WAF list filters: %v", params)
					}
					if attached {
						return json.Unmarshal([]byte(`{"CloudResourceList":[{"CloudResourceId":"ddos-resource","ResourceDomain":"www.example.com","ResourceProduct":"ddos"}]}`), result)
					}
					return json.Unmarshal([]byte(`{"CloudResourceList":[]}`), result)
				case "CreateCloudResource":
					var listen map[string]string
					err := json.Unmarshal([]byte(params["Listen"].(string)), &listen)
					if err != nil || listen["Domain"] != "www.example.com" || listen["ResourceProduct"] != "ddos" {
						t.Fatalf("incorrect WAF Listen settings: %v (%v)", listen, err)
					}
					attached = true
					return json.Unmarshal([]byte(`{"CloudResourceId":"ddos-resource"}`), result)
				case "DeleteCloudResource":
					if params["CloudResourceId"] != "ddos-resource" {
						t.Fatalf("unexpected delete target: %v", params)
					}
					if rejectDelete {
						return errors.New("cloud product unsupported")
					}
					attached = false
					return nil
				default:
					t.Fatalf("unexpected WAF action: %s", action)
					return nil
				}
			}}
			ctx := context.Background()
			if got := r.CreateContext(ctx, d, api); got.HasError() {
				t.Fatal(got)
			}
			// Read from just the import ID, with no prior CloudResourceId.
			imported := schema.TestResourceDataRaw(t, r.Schema, nil)
			imported.SetId(d.Id())
			if got := r.ReadContext(ctx, imported, api); got.HasError() {
				t.Fatal(got)
			}
			if imported.Get("cloud_resource_id") != "ddos-resource" {
				t.Fatal("missing attachment ID after import")
			}
			got := r.DeleteContext(ctx, imported, api)
			if got.HasError() != rejectDelete || attached != rejectDelete {
				t.Fatalf("unexpected delete outcome: attached=%t diagnostics=%v", attached, got)
			}
		})
	}
}
