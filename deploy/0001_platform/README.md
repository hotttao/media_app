# 发布 Media App 的八个 Agent

用户从 Media App 进入制片会话。应用后端按登录会话确定业务主体，为它开通平台托管用户和工作区。制片可以核对资产、调用协作角色和创建草稿。**正式执行、费用确认和审核由用户在 Media App 中完成。** 模型对话和跨角色推理本身仍可能产生模型费用。

## 角色和权限

| Agent | 职责 | 可用工具举例 |
|---|---|---|
| producer 制片协调 | 接收简报、核对主图、分派和回读草稿 | list_assets、plan_production、get_project |
| writer 编剧 | 根据已证实的卖点编排字幕与分镜 | get_asset、get_project |
| director 导演 | 检查时长、顺序及衔接 | get_project、get_asset |
| visual 摄影美术 | 根据主图提出构图与色调建议 | preview_asset_resource、list_asset_resources |
| librarian 资产 | 核实使用范围、声明和主图修订 | discover_candidates、get_asset |
| editor 剪辑调色 | 核实预览、来源及返工影响 | preview_project_resource、get_project |
| closeup 特写 | 按品类建议构图与有效版本 | list_asset_releases、list_asset_resources |
| researcher 人物研究 | 查阅已登记的授权样本，列出证据与缺失项 | list_projects、get_project |

[角色提示词](prompts/)描述分工。[AppSpec](0002_app.yaml) 的 `calls` 把七个目标标记为用户范围可调用。平台是否支持 `call_agent` 和 `get_agent_result` 需按实际环境验收。工作区已创建或草稿里有角色说明都不足以证明各角色已执行。

自有 `media-app` 开启 `identify_caller`。平台 identity 必须配置 `PLATFORM_SIGNING_KEY`。应用后端从配置的可信平台读取 `/.well-known/jwks.json`，核验 `X-Platform-Caller` 的 ES256 签名、受众、签发时间、有效期及用户和工作区字段。仅按已配置的 `ext` 查找业务主体，普通请求头、工具参数不能指定主体。有声明但无效、重复、过期、未映射或未启用验签时返回 401，同时携带的 Bearer 不能绕过校验。独立 MCP 客户端没有调用者声明时沿用原有 Bearer 或 OAuth。

各角色共享同一业务主体的 MCP 范围。签名调用只开放该主体可读的查询，允许写入时仅额外开放 `plan_production`。服务端同时限制工具发现与直接调用，隐藏审批、取消、重试、删除、采纳等操作。提示词不提供角色级访问控制。

## 部署准备

1. 平台管理员注册应用，将运行环境和模型供应商共享给应用团队。服务端的 `CATALOG_PLATFORM_FILE` 指向仓库外权限为 0600 的普通 JSON 文件。示例值须替换。每条 `owner` 必须匹配本应用的业务主体，用唯一稳定的 `external_id` 标识该用户。不要复用已分配给其他主体的外部 ID。`read_only` 必须显式填写。外部 ID 使用 1 至 128 位 ASCII 字母、数字或 `._@+-`，不能取 `.` 或 `..`。平台地址要求 HTTPS，本机允许 `http://127.0.0.1:18000` 等回环地址。

   ```json
   {
     "platform_url": "https://platform.example.com",
     "client_id": "media-app",
     "client_secret": "replace-with-application-secret",
     "mode": "platform",
     "users": [
       {"owner": "studio-42", "external_id": "customer-42", "display_name": "示例用户", "read_only": false}
     ]
   }
   ```

2. 服务提供者将[目录样例](0001_service.yaml)中的地址改为对平台网关可达的真实 `/mcp`。按[服务目录发布](../../../media_infra/docs/interface/service.md)用专属注册令牌提交，核对 `GET /api/mcp-catalog` 的 ID 和完整 URL。服务目录没有预览模式，下面的应用发布工具不会提交目录。AppSpec 中仅有地址仍不足以挂载工具。控制面按目录中的服务 ID、来源和路径匹配成功后才生成运行时代理地址。若先建了工作区，补发目录后需要重新加载 Agent 配置。内网或 HTTP 联调时，将规范化的完整来源加入网关的 `MCP_PROXY_PRIVATE_ORIGINS`。多个来源用逗号分隔。容器内的回环地址指向容器自身。
3. 配置 `CATALOG_PLATFORM_FILE` 后，App 后端用上面同一份 owner 和 external_id 映射，通过 [Infra SDK](../../../media_infra/pkg/server-sdk/saas.go) 换取托管用户令牌并请求 `POST /_saas/media-workflow/catalog`。首次管理资产可早于第一次对话。此模式不读取 `CATALOG_WORKFLOW_FILE`，授权失败也不会回退直连。未配置平台连接时，独立模式仍可用静态配置。
4. Workflow 提供者经 [ServiceSpec](../../../media_infra/docs/interface/service_spec.md) 独立登记。管理员为对应 App 的 `client_id` 批准实际 API 命令，给 Agent 单独批准只读操作。工作区当前所有者是同一个托管账号时，Agent 与 App 访问同一份 Workflow 资源。浏览器面板按当前 Infra 登录用户授权。

## 离线校验

在 `media_app` 根目录运行，旁边需要 `media_infra` 仓库。校验程序用控制面的实际解析器、占位模型和模拟的 Prompt 第 1 版解析八个角色。如需核对独立 Workflow 地址，在第一条 go 命令末尾追加对应 ServiceSpec 的绝对路径。发布测试只使用本机临时 HTTP 服务。

```sh
export SAMPLE_DIR="$PWD/deploy/0001_platform"
GOPROXY=off go -C ../media_infra/control_plane run -mod=readonly "$SAMPLE_DIR/verify.go" "$SAMPLE_DIR"
GOPROXY=off go -C ../media_infra/control_plane test -mod=readonly "$SAMPLE_DIR/publish.go" "$SAMPLE_DIR/publish_test.go"
```

## 预览和提交

[发布程序](publish.go)从配置文件读取应用密钥，不把密钥写入模板。来源不带路径或尾斜杠，使用小写主机名，省略默认端口。HTTP 联调时发布进程也要设置与网关一致的 `MCP_PROXY_PRIVATE_ORIGINS`。下列命令默认仅向指定平台发送 `PUT /apps/v1/spec?dry_run=true`，不会上传 Prompt 或写入模板。

```sh
export CATALOG_PLATFORM_FILE="$HOME/.config/media-app/platform.json"
export MEDIA_APP_ORIGIN=https://media.example.com
export MEDIA_PROVIDER=main-provider MEDIA_MODEL=main-model MEDIA_AGENT_TYPE=codex
export SAMPLE_DIR="$PWD/deploy/0001_platform"
go -C ../media_infra/control_plane run -mod=readonly "$SAMPLE_DIR/publish.go" "$SAMPLE_DIR"
```

首次部署前平台可能因缺少 Prompt 返回 400。后续预览使用平台当前的 Prompt 版本。核对输出中的平台、应用、地址、角色、模型和本地 Prompt，获得发布授权后才运行以下命令。

```sh
go -C ../media_infra/control_plane run -mod=readonly "$SAMPLE_DIR/publish.go" --apply "$SAMPLE_DIR"
```

`--apply` 依次上传八份 Prompt，重新预览完整声明，成功后提交 AppSpec 并查询 `/apps/v1/spec/status`。不会启用 `prune`。若预览失败，已经上传的 Prompt 会保留，修正后可按相同内容重试。提交成功后检查各角色的 `blocked`、`up_to_date` 和工作区数量。

默认发布只绑定 `media-app`。批准 Workflow 只读访问后设置 `MEDIA_WORKFLOW_ORIGIN`，并在预览和提交命令的目录参数前均加入 `--workflow-read-only`。该开关只给 visual、editor 和 closeup 增加 MCP 绑定。Infra 运行策略与 Workflow 后端负责实际限权。`media-workflow` 不声明 `identify_caller`，必须与 Media App 自有 MCP 使用不同来源。

## 验收

- 登录有主图的用户，要求制片核对商品并创建两镜草稿。核对返回的项目 ID、修订和主图，确认没有新 Job。MCP 的 `arguments.items` 每批 1 至 16 项，每项含 `input`。草稿写入还需稳定的 `request_key`。超时后先核对项目，相同请求才复用原键。
- 检查 `tools/list` 没有 `review_production`，直接调用也必须失败。切换用户确认另一主体不能看到原有资产和项目。授权只读的主体不得创建草稿。
- 用托管用户通过 App 上传测试图，验证已绑定角色可读回，其他用户不可读。撤掉角色的 Workflow 绑定后再次查询应失败。独立的 App API 授权和自有 Media App 签名调用应继续有效。

协议详见[应用接入](../../../media_infra/docs/interface/app.md)、[组合发布与回退](../../../media_infra/docs/interface/integration.md)和[MCP 身份与绑定](../../../media_infra/docs/interface/mcp.md)。
