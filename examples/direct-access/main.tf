terraform {
  required_version = ">= 1.0"

  required_providers {
    alicloud-ddos-to-waf = {
      source  = "github.com/tcz001/alicloud-ddos-to-waf"
      version = "0.2.0"
    }
  }
}

variable "domain" {
  type = string
}

variable "ddos_instance_ids" {
  type = set(string)
}

variable "origin_ips" {
  type = set(string)
}

resource "alicloud-ddos-to-waf_ddos_domain" "site" {
  domain         = var.domain
  instance_ids   = var.ddos_instance_ids
  origin_type    = "ip"
  origin_servers = var.origin_ips

  forwarding {
    protocol = "http"
    ports    = [80]
  }
}

data "alicloud-ddos-to-waf_waf_instance" "existing" {}

resource "alicloud-ddos-to-waf_ddos_domain_waf_attachment" "site" {
  domain          = alicloud-ddos-to-waf_ddos_domain.site.domain
  waf_instance_id = data.alicloud-ddos-to-waf_waf_instance.existing.id
}

output "ddos_cname" {
  value = alicloud-ddos-to-waf_ddos_domain.site.cname
}

output "waf_cloud_resource_id" {
  value = alicloud-ddos-to-waf_ddos_domain_waf_attachment.site.cloud_resource_id
}
