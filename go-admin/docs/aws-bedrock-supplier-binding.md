# AWS Bedrock 供应商连接授权

已在 New API 上线的渠道可以直接在「渠道管理 → 列表视图 → 测试」中选择模型，也可以测试全部模型。请求使用该渠道在 New API 中保存的凭据和签名区域，无需为这项测试另配 Bedrock 连接或 IAM 绑定。下方的归属配置用于上传密钥和重新探测区域。

### 签名区域和模型

在「模型配置 → AWS 区域」按尝试顺序填写区域代码，用逗号或换行分隔。北美归入 `us`，欧洲归入 `eu`，亚太及其他区域归入 `global`。账号已开通的 opt-in 区域也可以填入对应组，例如欧洲的 `eu-south-1`。[AWS 区域列表](https://docs.aws.amazon.com/global-infrastructure/latest/regions/aws-regions.html)

提交 `AK|SK` 后，后台依次尝试每个启用组中的区域。在一处区域有模型调用成功时，后台选定该签名区域，只向匹配的 New API 站点发送在此区域通过的模型及映射。同名配置优先使用「AWS 模型重定向」中的区域映射。New API 的签名凭据格式为 `AK|SK|区域`。

上传页的 Bedrock 批量提交按行处理已授权的 Key。同一批中的两条 Key 可以命中不同区域和模型。每条 Key 只进入它验证通过的渠道，某条 Key 没有可用模型时，其余通过检测的 Key 仍可上传。历史批次重试沿用原提交模式。

保存分组设置后，新上传使用最新的区域配置。已上线的渠道沿用原签名区域。

### 运维预置连接

运维可以从已获授权的来源取得 Bedrock 专用凭据，按本地供应商用户 ID 写入一个独立的 JSON 文件。每个供应商对应一个字符串数组。每条内容填写完整的 `AK|SK` 或完整的 `ABSK` 密钥，区域由后台处理。每条凭据只登记给一个供应商。下面是空库存的结构示例，`42` 代表本地供应商用户 ID。

```json
{
  "42": []
}
```

将文件保存在仓库和 Docker 构建上下文之外，限制运维写入权限，并只授予 API 进程读权限。上传时按当前渠道归属和完整凭据逐条匹配。每条 Key 匹配成功后，后台使用对应的预置凭据连接 Bedrock，无需为这些连接另行设置供应商 IAM 绑定。文件内容在每次匹配时重新读取。若使用单文件绑定挂载，宿主机原子替换文件后，应重新创建 API 容器以加载新的文件。

- 本地 Compose 可将宿主机文件的绝对路径设置为 `NASUB_BEDROCK_CONNECTIONS_HOST_FILE`，然后在原部署命令的 Compose 文件列表末尾加上 `-f nasub-test/compose.bedrock.yml` 并重新创建 `api` 服务。该配置将指定文件只读挂载到 API 容器。默认 Compose 可直接启动。
- 其他容器部署可将同一文件只读挂载为 Secret，并将 API 环境变量 `NASUB_BEDROCK_CONNECTIONS_FILE` 指向容器内的绝对路径。直接运行 API 时，使用 API 进程可读的绝对路径。此变量仅保存路径。

如需在新的本地环境中创建 `nasub-test/compose.bedrock.yml`，可使用下列配置。

```yaml
services:
  api:
    environment:
      NASUB_BEDROCK_CONNECTIONS_FILE: /run/secrets/nasub-bedrock-connections.json
    volumes:
      - type: bind
        source: ${NASUB_BEDROCK_CONNECTIONS_HOST_FILE:?Set the absolute host file path}
        target: /run/secrets/nasub-bedrock-connections.json
        read_only: true
        bind:
          create_host_path: false
```

已配置的文件若无法读取、格式有误或包含重复归属，后台会返回授权配置错误。调整供应商授权时，在服务端更新库存并执行上述挂载更新步骤。

### IAM 归属授权

对于未匹配预置连接的 AK/SK，后台使用自己的 AWS 运行身份核对密钥 ID 的归属。管理员在 API 进程的环境变量 `NASUB_AWS_SUPPLIER_IAM_BINDINGS` 中配置本地供应商用户 ID、供应商账户授权的角色、上传密钥所属的 IAM 用户，以及该角色信任策略使用的外部 ID。以下 ARN 和 ID 为示例。

```json
{
  "42": {
    "roleArn": "arn:aws:iam::123456789012:role/nasub-key-ownership",
    "userArn": "arn:aws:iam::123456789012:user/team/bedrock-supplier",
    "externalId": "replace-with-unique-supplier-external-id"
  }
}
```

- API 进程通过 AWS SDK 默认凭证链获取运行身份，例如实例角色或工作负载角色。为它授予对上述角色 ARN 的 `sts:AssumeRole` 权限。
- 供应商账户的角色信任策略应将主体限定为 API 的运行身份，对 `sts:ExternalId` 设置与此供应商配置相同的 `StringEquals` 条件。为不同供应商分配独立的外部 ID。
- 该角色的权限策略仅需对指定 IAM 用户 ARN 授予 `iam:GetUser` 和 `iam:ListAccessKeys`。后台核对用户完整 ARN，并检查本次上传的每个访问密钥 ID 均属于此用户且处于 Active 状态。

### 运行配置

将 IAM 登记 JSON 的完整内容作为 `NASUB_AWS_SUPPLIER_IAM_BINDINGS` 的值传给 API。对象键使用供应商在本系统中的用户 ID。使用 IAM 授权的访问密钥在区域检测前进行归属校验。

| 运行方式 | 配置位置 | 让修改生效 |
| --- | --- | --- |
| 本地 Compose | `nasub-test/compose.yml` 的 `api` 服务 | 使用启动本地环境时的项目、环境文件和 Compose 参数重新创建 `api` |
| 部署 Compose | `deploy/docker-compose.yml` 的 `goadmin` 服务 | 使用原部署参数重新创建 `goadmin` |
| 独立后端 Compose | `go-admin/docker-compose.yml` 的 `go-admin-api` 服务 | 使用原部署参数重新创建 `go-admin-api` |
| Kubernetes | 在 API 所在命名空间的可选 Secret `nasub-aws-supplier-iam` 中设置同名键 | 更新 Secret 后滚动重启 API Deployment |
| 直接运行 | 为启动 API 的进程配置环境变量 | 重新启动该进程 |

例如，在 PowerShell 中可以从部署者保管的 JSON 文件载入登记表，再使用该终端执行原有的 Compose 部署命令。环境变量的值是 JSON 内容。

```powershell
$env:NASUB_AWS_SUPPLIER_IAM_BINDINGS = Get-Content -Raw -LiteralPath 'C:\ops\supplier-iam-bindings.json'
```

API 的 AWS 身份可由实例角色或工作负载角色提供。Compose 也支持以下可选方式。

- **临时服务凭证**。向部署进程注入服务身份的 `AWS_ACCESS_KEY_ID`、`AWS_SECRET_ACCESS_KEY` 和 `AWS_SESSION_TOKEN`，更新凭证后重新创建 API 容器。供应商上传的访问密钥仅用于其渠道。
- **Web Identity**。传入服务角色 `AWS_ROLE_ARN` 和 `AWS_WEB_IDENTITY_TOKEN_FILE`，按需指定 `AWS_ROLE_SESSION_NAME`。令牌文件应只读挂载到 API 容器，变量填写令牌在容器内的路径。在 Kubernetes 上可由工作负载身份集成注入角色和令牌。

归属校验按登记角色 ARN 的分区选择 STS/IAM 区域。模型配置页面的 AWS 区域开关单独控制 Bedrock 检测区域。

[AWS 跨账户角色与外部 ID 文档](https://docs.aws.amazon.com/IAM/latest/UserGuide/id_roles_common-scenarios_third-party.html)
