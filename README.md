# Terraform Provider for Alibaba Cloud DDoS Proxy and WAF 3.0

使用 Terraform 配置阿里云中国内地 DDoS 高防网站转发规则，并通过 WAF 3.0 的云产品接入为域名启用 WAF 防护。这个独立 Provider 可以与官方 `aliyun/alicloud` Provider 在同一配置中使用。许可证为 MPL-2.0。

## 支持范围

| Terraform 类型 | 功能 |
| --- | --- |
| `alicloud-ddos-waf_ddos_domain` | 创建、更新、导入和删除 DDoS 高防网站转发规则，管理高防实例绑定、源站地址及协议端口，并读取高防 CNAME |
| `alicloud-ddos-waf_waf_ddos_attachment` | 为高防域名接入 WAF，支持读取、导入及请求解除接入 |
| `alicloud-ddos-waf_waf_instance`（数据源） | 查找已有的中国内地 WAF 3.0 实例 |

需要已有的 DDoS 高防和 WAF 3.0 实例。请按阿里云的要求完成 WAF 云产品授权（`AliyunServiceRoleForWAF`），并在需要时同步高防域名资产。HTTPS 站点的证书在高防侧配置。WAF 接入采用账号现有的引流策略。需要调整引流策略或防护规则时，请使用相应的控制台功能或官方 Alicloud Provider 已支持的 WAF 资源。[阿里云接入指南](https://help.aliyun.com/zh/waf/web-application-firewall-3-0/add-a-ddos-domain-to-waf)

**解除接入。** Provider 用 WAF 返回的 `cloud_resource_id` 请求 `DeleteCloudResource`，并通过查询确认接入记录已消失。阿里云的公开删除接口文档目前只列出 ECS 和 CLB，DDoS 解除接入尚待云端验证。如果阿里云拒绝请求，Terraform 会报错并保留状态。可在 WAF 控制台取消目标域名接入，再重跑 Terraform。[阿里云删除接口](https://help.aliyun.com/zh/waf/web-application-firewall-3-0/developer-reference/api-waf-openapi-2021-10-01-deletecloudresource)

## 下载和安装

从 [GitHub Releases](https://github.com/tcz001/terraform-provider-alicloud-ddos-waf/releases) 下载与 **Terraform CLI** 所用平台匹配的 ZIP 和 SHA256SUMS。Release 提供 Linux 与 macOS 的 amd64/arm64，以及 Windows amd64。下面以 macOS arm64 和 `0.1.2` 为例，在存放 Terraform 配置的目录执行。

```bash
version=0.1.2
platform=darwin_arm64
provider=terraform-provider-alicloud-ddos-waf
archive="${provider}_${version}_${platform}.zip"
checksums="${provider}_${version}_SHA256SUMS"
gh release download "v${version}" -R tcz001/terraform-provider-alicloud-ddos-waf \
  -p "$archive" -p "$checksums"
awk -v file="$archive" '$2 == file { print; found=1 } END { if (!found) exit 1 }' "$checksums" > "$archive.sha256"
shasum -a 256 -c "$archive.sha256"
mirror=terraform.d/plugins/github.com/tcz001/alicloud-ddos-waf
mkdir -p "$mirror"
mv "$archive" "$mirror/"
terraform init
```

配置使用 `source = "github.com/tcz001/alicloud-ddos-waf"`。示例依赖 Terraform 的[本地文件系统镜像](https://developer.hashicorp.com/terraform/cli/config/config-file)。已配置自定义 `provider_installation` 的环境需为这个地址添加相应的 `filesystem_mirror`。

## 配置

使用阿里云 Go SDK 默认凭证链。可在运行环境中提供 `ALIBABA_CLOUD_ACCESS_KEY_ID`、`ALIBABA_CLOUD_ACCESS_KEY_SECRET`，并为 STS 凭证设置 `ALIBABA_CLOUD_SECURITY_TOKEN`。只管理接入时，凭证需要 WAF 的 `CreateCloudResource`、`DescribeCloudResourceList` 和 `DeleteCloudResource` 权限。查找 WAF 实例还需 `DescribeInstance`。管理高防转发规则还需对应的 DDoS 高防 `CreateDomainResource`、`DescribeDomainResource`、`ModifyDomainResource` 和 `DeleteDomainResource` 权限。

[完整示例](examples/direct-access/main.tf) 创建 DDoS 网站转发规则，查找 WAF 实例，再接入域名。使用已有的高防域名时，可以直接配置接入资源。

```hcl
terraform {
  required_providers {
    alicloud-ddos-waf = {
      source  = "github.com/tcz001/alicloud-ddos-waf"
      version = "0.1.2"
    }
  }
}

resource "alicloud-ddos-waf_waf_ddos_attachment" "site" {
  domain          = "www.example.com"
  waf_instance_id = "waf_v3prepaid_public_cn-EXAMPLE"
}
```

导入前，请在同一 Terraform 配置中定义对应的资源块。

```bash
terraform import alicloud-ddos-waf_ddos_domain.site www.example.com
terraform import alicloud-ddos-waf_waf_ddos_attachment.site waf_v3prepaid_public_cn-EXAMPLE/www.example.com
```

## 构建和发布

需要 Go 1.26 或更新版本，以及 `zip` 和 `shasum`。

```bash
go test ./...
./scripts/build-release.sh 0.1.2
```

[GitHub Actions](https://github.com/tcz001/terraform-provider-alicloud-ddos-waf/actions) 运行测试、检查代码并提供可下载的构建产物。推送版本标签（例如 `v0.1.2`）会把各平台 ZIP 和校验清单发布到 GitHub Releases。
