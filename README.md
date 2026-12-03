# Terraform Provider for Alibaba Cloud DDoS Proxy to WAF 3.0

使用 Terraform 配置阿里云中国内地 DDoS 高防网站转发规则，并通过 WAF 3.0 的云产品接入为域名启用 WAF 防护。这个独立 Provider 可以与官方 `aliyun/alicloud` Provider 在同一配置中使用。许可证为 MPL-2.0。

## 支持范围

| Terraform 类型 | 功能 |
| --- | --- |
| `alicloud-ddos-to-waf_ddos_domain` | 创建、更新、导入和删除 DDoS 高防网站转发规则，管理高防实例绑定、源站地址及协议端口，并读取高防 CNAME |
| `alicloud-ddos-to-waf_ddos_domain_waf_attachment` | 为高防域名接入 WAF，支持读取、导入及请求解除接入 |
| `alicloud-ddos-to-waf_waf_instance`（数据源） | 查找已有的中国内地 WAF 3.0 实例 |

需要已有的 DDoS 高防和 WAF 3.0 实例。请按阿里云的要求完成 WAF 云产品授权（`AliyunServiceRoleForWAF`），并在需要时同步高防域名资产。HTTPS 站点的证书在高防侧配置。WAF 接入采用账号现有的引流策略。需要调整引流策略或防护规则时，请使用相应的控制台功能或官方 Alicloud Provider 已支持的 WAF 资源。[阿里云接入指南](https://help.aliyun.com/zh/waf/web-application-firewall-3-0/add-a-ddos-domain-to-waf)

**解除接入。** Provider 用 WAF 返回的 `cloud_resource_id` 请求 `DeleteCloudResource`，并通过查询确认接入记录已消失。阿里云的公开删除接口文档目前只列出 ECS 和 CLB，DDoS 解除接入尚待云端验证。如果阿里云拒绝请求，Terraform 会报错并保留状态。可在 WAF 控制台取消目标域名接入，再重跑 Terraform。[阿里云删除接口](https://help.aliyun.com/zh/waf/web-application-firewall-3-0/developer-reference/api-waf-openapi-2021-10-01-deletecloudresource)

## 下载和安装

从 [GitHub Releases](https://github.com/tcz001/terraform-provider-alicloud-ddos-to-waf/releases) 下载与 **Terraform CLI** 所用平台匹配的 ZIP 和 SHA256SUMS。Release 提供 Linux 与 macOS 的 amd64/arm64，以及 Windows amd64。下面以 macOS arm64 和 `0.2.0` 为例，在存放 Terraform 配置的目录执行。

```bash
version=0.2.0
platform=darwin_arm64
provider=terraform-provider-alicloud-ddos-to-waf
archive="${provider}_${version}_${platform}.zip"
checksums="${provider}_${version}_SHA256SUMS"
gh release download "v${version}" -R tcz001/terraform-provider-alicloud-ddos-to-waf \
  -p "$archive" -p "$checksums"
awk -v file="$archive" '$2 == file { print; found=1 } END { if (!found) exit 1 }' "$checksums" > "$archive.sha256"
shasum -a 256 -c "$archive.sha256"
mirror=terraform.d/plugins/github.com/tcz001/alicloud-ddos-to-waf
mkdir -p "$mirror"
mv "$archive" "$mirror/"
terraform init
```

配置使用 `source = "github.com/tcz001/alicloud-ddos-to-waf"`。示例依赖 Terraform 的[本地文件系统镜像](https://developer.hashicorp.com/terraform/cli/config/config-file)。已配置自定义 `provider_installation` 的环境需为这个地址添加相应的 `filesystem_mirror`。

## 配置

使用阿里云 Go SDK 默认凭证链。可在运行环境中提供 `ALIBABA_CLOUD_ACCESS_KEY_ID`、`ALIBABA_CLOUD_ACCESS_KEY_SECRET`，并为 STS 凭证设置 `ALIBABA_CLOUD_SECURITY_TOKEN`。只管理接入时，凭证需要 WAF 的 `CreateCloudResource`、`DescribeCloudResourceList` 和 `DeleteCloudResource` 权限。查找 WAF 实例还需 `DescribeInstance`。管理高防转发规则还需对应的 DDoS 高防 `CreateDomainResource`、`DescribeDomainResource`、`ModifyDomainResource` 和 `DeleteDomainResource` 权限。

[完整示例](examples/direct-access/main.tf) 创建 DDoS 网站转发规则，查找 WAF 实例，再接入域名。使用已有的高防域名时，可以直接配置接入资源。

```hcl
terraform {
  required_providers {
    alicloud-ddos-to-waf = {
      source  = "github.com/tcz001/alicloud-ddos-to-waf"
      version = "0.2.0"
    }
  }
}

resource "alicloud-ddos-to-waf_ddos_domain_waf_attachment" "site" {
  domain          = "www.example.com"
  waf_instance_id = "waf_v3prepaid_public_cn-EXAMPLE"
}
```

导入前，请在同一 Terraform 配置中定义对应的资源块。

```bash
terraform import alicloud-ddos-to-waf_ddos_domain.site www.example.com
terraform import alicloud-ddos-to-waf_ddos_domain_waf_attachment.site waf_v3prepaid_public_cn-EXAMPLE/www.example.com
```

## 从旧 Provider 名称升级到 0.2.0

`v0.2.0` 使用新的 Provider 源地址和资源类型。已有云资源可以通过 Terraform 重新绑定到新地址，继续使用原来的 backend 和 workspace。[旧版 v0.1.2 下载](https://github.com/tcz001/terraform-provider-alicloud-ddos-to-waf/releases/tag/v0.1.2)

| 项目 | 旧名称 | 新名称 |
| --- | --- | --- |
| Provider 源地址 | `github.com/tcz001/alicloud-ddos-waf` | `github.com/tcz001/alicloud-ddos-to-waf` |
| 高防域名接入 WAF | `alicloud-ddos-waf_waf_ddos_attachment` | `alicloud-ddos-to-waf_ddos_domain_waf_attachment` |
| 高防域名转发规则 | `alicloud-ddos-waf_ddos_domain` | `alicloud-ddos-to-waf_ddos_domain` |
| WAF 实例数据源 | `alicloud-ddos-waf_waf_instance` | `alicloud-ddos-to-waf_waf_instance` |

1. 暂停该 workspace 的自动应用，在原配置目录查看已有资源和导入 ID，再备份 state。以下示例中的 `.site` 请替换为实际实例地址，使用子模块或 `for_each` 时使用完整地址。

   ```bash
   terraform workspace show
   terraform state list
   terraform state show 'alicloud-ddos-waf_waf_ddos_attachment.site'
   upgrade_backup_dir="$(mktemp -d)"
   terraform state pull > "$upgrade_backup_dir/before-provider-rename.tfstate"
   ```

2. 在 `required_providers` 中改用本 README 的新 Provider 名称和源地址。按表修改资源块、数据源和引用，保留原来的域名、实例 ID 及源站参数。将新 ZIP 放到新镜像路径，迁移期间保留旧 ZIP。

   ```bash
   terraform init
   terraform validate
   ```

3. 对已有 WAF 接入，确认下面的旧地址只匹配目标实例，再移除旧 state 绑定并导入原来的接入。导入 ID 为 `WAF实例ID/域名`。这两个命令之间暂停 `terraform apply`。[Terraform state rm 文档](https://developer.hashicorp.com/terraform/cli/commands/state/rm)

   ```bash
   old='alicloud-ddos-waf_waf_ddos_attachment.site'
   new='alicloud-ddos-to-waf_ddos_domain_waf_attachment.site'
   terraform state rm -dry-run "$old"
   ```

   ```bash
   terraform state rm "$old" &&
     terraform import "$new" 'waf_v3prepaid_public_cn-EXAMPLE/www.example.com'
   ```

4. 如果高防域名转发规则也由旧版独立 Provider 管理，按同样方式迁移该资源。它的导入 ID 为域名。若原本使用官方 `alicloud_ddoscoo_domain_resource`，继续沿用现有地址。

   ```bash
   old='alicloud-ddos-waf_ddos_domain.site'
   new='alicloud-ddos-to-waf_ddos_domain.site'
   terraform state rm -dry-run "$old"
   ```

   ```bash
   terraform state rm "$old" &&
     terraform import "$new" 'www.example.com'
   ```

5. 对照 `terraform state list` 检查新地址，再运行 `terraform plan`。数据源在新地址重新读取即可。若 plan 要新建或删除已有高防域名或 WAF 接入，或导入失败，先修正配置或导入 ID。确认计划符合预期后再恢复自动应用。

## 迁移现有 DDoS 高防和 WAF 配置

以下示例迁移一个中国内地高防域名，沿用原来的 Terraform 根模块、backend 和 workspace。官方 `aliyun/alicloud` 继续管理高防域名转发规则、WAF 实例及防护规则。独立 Provider 管理 WAF 云产品接入，两个 Provider 共用一份 state。

### 1. 检查当前资源并备份 state

在**已有的 Terraform 配置目录**运行，后续步骤沿用同一终端会话中的变量。将 `ddos_resource` 改为现有高防域名资源的完整地址。如果资源在子模块或使用了 `for_each`，先用 `terraform state list` 查出地址。

```bash
ddos_resource='alicloud_ddoscoo_domain_resource.site'
migration_workdir="$(mktemp -d)"

terraform workspace show
terraform state list
terraform state show "$ddos_resource"
terraform state pull > "$migration_workdir/before-ddos-waf.tfstate"
terraform plan
```

确认 workspace 正确、state 备份已生成并处理计划中的已有变更，再继续迁移。记录高防当前的 `rs_type`、`real_servers`、协议、端口和 HTTPS 设置。如果正在使用 WAF CNAME 串联，也记录旧 WAF CNAME、它的真实源站以及当前绑定的 WAF 防护策略。保留这个临时目录供后续步骤使用，state 快照和计划文件可能包含敏感值。

在 **WAF 控制台 → 接入管理 → 云产品接入 → DDoS 高防** 确认域名已与高防实例关联并可见。若缺少授权或域名资产，先完成云产品授权和资产同步。[阿里云接入指南](https://help.aliyun.com/zh/waf/web-application-firewall-3-0/add-a-ddos-domain-to-waf)

### 2. 添加 Provider 和接入模板

在根模块**已有的** `required_providers` 中追加以下条目，保留其中的 `alicloud` 及其版本约束。

```hcl
alicloud-ddos-to-waf = {
  source  = "github.com/tcz001/alicloud-ddos-to-waf"
  version = "0.2.0"
}
```

将 `migration_templates` 改为本仓库 [examples/migration](examples/migration) 的本地绝对路径。先把接入模板放在第 1 步的临时目录，等到导入或创建接入时再复制到 Terraform 根模块。

```bash
migration_templates=/path/to/terraform-provider-alicloud-ddos-to-waf/examples/migration
cp "$migration_templates/waf-attachment.tf.example" "$migration_workdir/ddos-waf-attachment.tf"
cp "$migration_templates/waf-attachment.tfvars.example" "$migration_workdir/ddos-waf-attachment.auto.tfvars"
```

在临时目录的 `ddos-waf-attachment.auto.tfvars` 填入实际域名和已有的 WAF 3.0 实例 ID。

```hcl
ddos_waf_domain      = "www.example.com"
ddos_waf_instance_id = "waf_v3prepaid_public_cn-EXAMPLE"
```

把二进制 ZIP 按[下载和安装](#下载和安装)一节放入本地镜像，然后初始化并验证。后续命令使用模板定义的资源地址。

```bash
terraform init
terraform validate
attachment_resource='alicloud-ddos-to-waf_ddos_domain_waf_attachment.migration'
```

### 3A. 已有云产品接入时，导入到同一份 state

如果 WAF 控制台显示该域名已通过 **DDoS 高防** 接入，使用 `WAF实例ID/域名` 导入实际接入记录。这里的实例 ID 和域名须与变量文件一致。

```bash
cp "$migration_workdir/ddos-waf-attachment.tf" .
cp "$migration_workdir/ddos-waf-attachment.auto.tfvars" .
terraform import "$attachment_resource" 'waf_v3prepaid_public_cn-EXAMPLE/www.example.com'
terraform state show "$attachment_resource"
terraform plan
```

确认 state 里有 `cloud_resource_id`，且 plan 不会重新创建接入或改动现有高防回源。已有直连的迁移到此完成。[Terraform 导入文档](https://developer.hashicorp.com/terraform/cli/import/usage)

### 3B. 现有链路经过 WAF CNAME 时，安排切换窗口

本路径适用于业务 DNS 已指向高防入口，且高防把 WAF CNAME 作为源站的情况。对照 DNS 记录和高防当前的 `real_servers` 确认链路为 `客户端 → 高防 → WAF CNAME → 源站`。如果业务 DNS 直接指向旧 WAF CNAME，请先按阿里云接入指南制定 DNS 切换方案，再删除旧接入。[阿里云 WAF 接入概述](https://help.aliyun.com/zh/waf/web-application-firewall-3-0/access-management)

阿里云要求同一域名先退出 CNAME 接入，再启用云产品接入。对于上述串联链路，本文采用的顺序是先让高防直接回源，再删除旧 WAF CNAME 接入，最后创建新接入。**从高防切到真实源站到新接入和策略生效之间，存在 WAF 防护空窗。** 安排维护窗口。若业务要求 WAF 防护连续，先向阿里云确认该域名可用的迁移方案。[阿里云接入常见问题](https://help.aliyun.com/zh/waf/web-application-firewall-3-0/faq-about-the-cloud-native-mode)

保存旧 WAF 域名资源配置和策略绑定。保留 WAF 实例、共享规则及模板，并记录哪些绑定需要在新防护对象上重新配置。[阿里云防护对象说明](https://help.aliyun.com/zh/waf/web-application-firewall-3-0/protected-objects-and-protected-object-groups)

### 4. 接入回源模板，验证旧链路配置

这一步只用于从 WAF CNAME 串联切换的域名。复制回源模板。

```bash
cp "$migration_templates/ddos-origin-cutover.tf.example" ./ddos-waf-origin.tf
cp "$migration_templates/ddos-origin-cutover.tfvars.example" ./ddos-waf-origin.auto.tfvars
```

用实际 WAF CNAME 和真实源站替换变量文件中的示例值，先保持 `false`。

```hcl
ddos_waf_use_direct_origin     = false
ddos_waf_legacy_cname          = "legacy-waf.example.net"
ddos_waf_direct_origin_rs_type = 0
ddos_waf_direct_origin_servers = [
  "192.0.2.10",
  "192.0.2.11",
]
```

真实源站为 IP 时用 `0`，为域名时用 `1`。在**现有** `alicloud_ddoscoo_domain_resource` 块中，只把下面两个参数改为引用模板的局部值。

```hcl
rs_type      = local.ddos_waf_rs_type
real_servers = local.ddos_waf_real_servers
```

如果高防资源位于子模块，从根模块的 `module` 块把这两个值传给该模块对应的回源输入。

```bash
terraform validate
terraform plan
```

**预期回源无变化。** 如果这里计划更改源站，先把变量中的旧 CNAME 和 state 中的现有值对齐。确认真实源站允许高防回源，且协议、端口、Host 与 HTTPS 设置可用，再进入切换步骤。

### 5. 切换到真实源站

在 `ddos-waf-origin.auto.tfvars` 中把开关改为 `true`，并保留这个值供后续运行使用。

```hcl
ddos_waf_use_direct_origin = true
```

```bash
terraform plan -out="$migration_workdir/01-switch-origin.tfplan"
terraform show -no-color "$migration_workdir/01-switch-origin.tfplan"
```

**预期只有现有高防域名原地更新**，`real_servers` 指向真实源站，`rs_type` 随地址类型设置。此阶段保留业务 DNS 和旧 WAF CNAME 接入，便于在回源异常时立即恢复旧链路。核对后应用。

```bash
terraform apply "$migration_workdir/01-switch-origin.tfplan"
terraform state show "$ddos_resource"
```

用域名和实际业务路径替换下面的示例值。核对 DNS 仍到高防入口，并验证正常业务请求。若回源异常，按第 8 步回滚。

```bash
site_domain=www.example.com
health_path=/healthz
dig +short CNAME "$site_domain"
curl --fail --silent --show-error --max-time 15 \
  --output /dev/null --write-out 'HTTP %{http_code}\n' "https://$site_domain$health_path"
```

### 6. 删除该域名的旧 WAF CNAME 接入

确认业务 DNS、高防回源和其他入口均已停止使用这个 WAF CNAME。在 Terraform 中移除该域名的旧接入声明（例如 `alicloud_wafv3_domain.legacy`），并处理仍引用这个地址的配置。单独生成计划，确认删除范围限于旧接入及明确要清理的旧绑定。

```bash
terraform plan -out="$migration_workdir/02-remove-cname.tfplan"
terraform show -no-color "$migration_workdir/02-remove-cname.tfplan"
```

核对后应用。

```bash
terraform apply "$migration_workdir/02-remove-cname.tfplan"
```

如果旧接入由控制台管理，在 WAF 控制台删除该域名的 CNAME 接入。确认旧记录已消失后继续。[阿里云 DeleteDomain 文档](https://help.aliyun.com/zh/waf/web-application-firewall-3-0/developer-reference/api-waf-openapi-2021-10-01-deletedomain)

### 7. 创建云产品接入并验证防护

将第 2 步准备的配置复制进根模块，生成计划。

```bash
cp "$migration_workdir/ddos-waf-attachment.tf" .
cp "$migration_workdir/ddos-waf-attachment.auto.tfvars" .
terraform plan -out="$migration_workdir/03-create-attachment.tfplan"
terraform show -no-color "$migration_workdir/03-create-attachment.tfplan"
```

确认 plan 中只有新增的接入资源，再应用。

```bash
terraform apply "$migration_workdir/03-create-attachment.tfplan"
terraform state show "$attachment_resource"
```

重复第 5 步的业务请求检查。在 WAF 控制台确认新防护对象收到流量、引流范围符合预期，并关联所需的防护规则或模板。[阿里云 DDoS 高防接入指南](https://help.aliyun.com/zh/waf/web-application-firewall-3-0/add-a-ddos-domain-to-waf)

### 8. 必要时恢复旧链路

如果第 6 步尚未执行，旧 CNAME 仍可用，可以直接恢复旧回源。如果已执行第 7 步的复制命令，先从根模块移除 `ddos-waf-attachment.tf` 和对应的 `ddos-waf-attachment.auto.tfvars`，核对并应用解除接入计划。若 API 拒绝解除接入，或新接入已创建但未写入 state，在 WAF 控制台取消接入，再运行 Terraform 核对状态。确认云产品接入已解除后，恢复旧域名的 CNAME 接入配置和策略绑定。

确认旧接入恢复后，使用 WAF 当前分配的 CNAME 更新 `ddos_waf_legacy_cname`，再把 `ddos_waf_use_direct_origin` 改回 `false`。如果切换时另外调整了 HTTPS 或其他回源配置，也恢复当时记录的值。

```hcl
ddos_waf_use_direct_origin = false
```

```bash
terraform plan -out="$migration_workdir/04-rollback-origin.tfplan"
terraform show -no-color "$migration_workdir/04-rollback-origin.tfplan"
```

确认高防将原地恢复到可用的 WAF CNAME，再应用并重复第 5 步的业务检查。

```bash
terraform apply "$migration_workdir/04-rollback-origin.tfplan"
terraform state show "$ddos_resource"
```

## 构建和发布

需要 Go 1.26 或更新版本，以及 `zip` 和 `shasum`。

```bash
go test ./...
./scripts/build-release.sh 0.2.0
```

[GitHub Actions](https://github.com/tcz001/terraform-provider-alicloud-ddos-to-waf/actions) 运行测试、检查代码并提供可下载的构建产物。推送版本标签（例如 `v0.2.0`）会把各平台 ZIP 和校验清单发布到 GitHub Releases。
