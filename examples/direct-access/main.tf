terraform {
  required_version = ">= 1.0"

  required_providers {
    alicloud-ddos-waf = {
      source  = "github.com/tcz001/alicloud-ddos-waf"
      version = "0.1.0"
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

resource "alicloud-ddos-waf_ddos_domain" "site" {
  domain         = var.domain
  instance_ids   = var.ddos_instance_ids
  origin_type    = "ip"
  origin_servers = var.origin_ips

  forwarding {
    protocol = "http"
    ports    = [80]
  }
}

data "alicloud-ddos-waf_waf_instance" "existing" {}

resource "alicloud-ddos-waf_waf_ddos_attachment" "site" {
  domain          = alicloud-ddos-waf_ddos_domain.site.domain
  waf_instance_id = data.alicloud-ddos-waf_waf_instance.existing.id
}

output "ddos_cname" {
  value = alicloud-ddos-waf_ddos_domain.site.cname
}

output "waf_cloud_resource_id" {
  value = alicloud-ddos-waf_waf_ddos_attachment.site.cloud_resource_id
}
