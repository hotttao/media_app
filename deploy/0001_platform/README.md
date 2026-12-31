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

2. 平台管理员在 Infra 的 `identity` 和 `control_plane` 启动环境中设置相同的 `PRIVATE_APP_MCPS` JSON 数组，格式见[私有 MCP 样例](0001_private_mcp.example.json)。应用侧只发布 [AppSpec](0002_app.yaml)，由角色的 `mcp` 绑定私有工具。不要将 `media-app` 作为 ServiceSpec 发布到公共目录。

   ```sh
   export PRIVATE_APP_MCPS='[{"client_id":"media-app","server":"media-app","url":"https://media.example.com/mcp"}]'
   ```

   - `client_id` 对应[平台连接样例](0003_platform.example.json)里的应用 ID。示例为 `media-app`，本机已注册的应用 ID 为 `media-agent`。部署时使用实际 ID，`server` 始终匹配 AppSpec 的 `media-app`。
   - `url` 必须与发布后的 `MEDIA_APP_ORIGIN/mcp` 完全一致。该应用独占整个来源，包括协议、主机名和端口。Workflow 使用独立来源。私有端点通过平台签名认证，用户无需连接 OAuth。
   - 内网或 HTTP 联调时，另将规范化的完整来源加入 Agent Gateway 的 `MCP_PROXY_PRIVATE_ORIGINS`。多个来源用逗号分隔。不要为此扩大 OAuth 探测的内网名单。容器内的回环地址指向容器自身。

3. 配置 `CATALOG_PLATFORM_FILE` 后，App 后端用上面同一份 owner 和 external_id 映射，通过 [Infra SDK](../../../media_infra/pkg/server-sdk/saas.go) 换取托管用户令牌并请求 `POST /_saas/media-workflow/catalog`。首次管理资产可早于第一次对话。此模式不读取 `CATALOG_WORKFLOW_FILE`，授权失败也不会回退直连。未配置平台连接时，独立模式仍可用静态配置。
4. Workflow 提供者按 [ServiceSpec v2](../../../media_infra/docs/interface/service_spec.md) 独立发布。以发布状态中的 `current.digest` 确认生效，待审候选不能用于绑定。管理员为对应 App 的 `client_id` 批准实际 API 命令，给 Agent 单独批准查询操作，制片建稿另行审批。工作区当前所有者是同一个托管账号时，Agent 与 App 访问同一份 Workflow 资源。Infra Web 面板按当前 Infra 登录用户授权，Media App 面板始终使用产品会话映射的托管用户。

## 在产品内启用工作流

先按 [ServiceSpec 接入标准](../../../media_infra/docs/interface/service_spec.md)发布 Workflow 面板。产品用户只登录 Media App，使用平台托管身份。两端不要求存在同名个人账号或建立个人绑定。

1. App 使用 `-web` 指向独立构建的 `web/dist`，配置 `CATALOG_AUTH_FILE`、`CATALOG_PLATFORM_FILE` 和 `PANEL_TRUST_FILE`。把[只读面板许可样例](0004_panel_trust.example.json)复制到部署目录。将版本和全零占位值替换为已审核版本及该份脚本的 SHA-256 小写十六进制值。文件只允许运维人员修改，可设 0600。每次打开重新核验，未批准或上游停用时不可加载。
2. 对于 `POST /api/catalog`，管理员以 `app` 来源和本应用实际的 `client_id` 批准所需查询。完整只读示例包括 `list_workflow_drafts`、`get_workflow_draft`、`list_definitions`、`describe_definition`、`list_workflow_capabilities`、`list_workflow_releases`、`get_workflow_release`、`list_jobs`、`get_job`、`list_resources`、`get_resource`、`trace_resource`。保留已有资产服务所需的独立批准项。
3. 启用人工新建时，分别在许可文件和 Infra 应用策略中追加 `draft.create` 和 `create_workflow_draft`。允许保存已有图时，分别追加 `draft.save` 和 `save_workflow_draft`。产品或平台映射只读时两种写操作都拒绝。制片权限按下文的 AppSpec 绑定和独立角色策略审核。
4. 登录后访问 `/#workflows` 查看列表或新建。用 `/#workflows/drafts/{workflow_id}` 打开已有草稿。用户进入制片对话前无需供给工作区。卡片按原 ID 重新读取，不能依据历史消息授予读取权限。

应用升级 SDK 时，在 `media_infra/pkg/panel-sdk` 运行 `npm ci` 和 `npm pack`，把对应版本的 tar 包复制到 `media_app/web/vendor`，更新依赖和锁文件后重新构建。仅更新兼容的 Workflow 插件时发布新版本并核准新摘要即可。回退也要以新版本号发布留存脚本，重新批准并刷新页面。

## 启用桌面生图

桌面生图使用 App 自己的页面和已有 SaaS 代理。完整流程可查阅[桌面交付时序](../../../media_infra/docs/ddd/workflow/0004-desktop-image/desktop-image.md)。本地单机操作与桌面设备接单独立。默认由用户在 ChatGPT 网页自行发送、保存并在桌面端选图。自动方式需用户在每次下单时明确确认，Worker 才会通过 image-use 把提示词和参考图发送到 ChatGPT，可能使用设备当前登录账号的额度。

1. 按 [Workflow 设备说明](../../../media_workflow/workflow/biz/workflow/runtime/README.md)在同一托管用户下发布所需能力。两种能力都使用 `ports=["images"]`，输出类型为图片。分别配置队列凭据并留在设备上。App 不能指定浏览器、接收设备凭据或借用同名 Infra 普通用户。

   | 生成方式 | 能力 | 队列 | 声明 | 交付证据 |
   |---|---|---|---|---|
   | 手动选图（默认） | `chatgpt.image` | `pull:chatgpt` | `interactive_image=true` | `user_selection` |
   | 自动生成 | `chatgpt.image.auto` | `pull:chatgpt-auto` | `automatic_image=true` | `worker_generated` |

2. 在 Infra 的 `media-workflow` 服务策略中，按 `app` 来源、实际 `client_id` 和 `POST /api/catalog` 单独批准下列操作。部署时合并原批准项，不要覆盖资产和面板的授权。保持 Agent、私有 MCP 和插件操作清单原状。

   | 用途 | 所需动作 |
   |---|---|
   | 识别设备能力、读取参考图和预览 | `list_workflow_capabilities`、`list_resources`、`get_resource` |
   | 任务记录与结果 | `list_jobs`、`get_job` |
   | 经本人确认提交与取消 | `invoke_workflow_capability`、`cancel_job` |
   | 从结果打开工作流来源页 | 另按上节配置插件和 `trace_resource` |

3. 使用应用账号登录后访问 `/#desktop-images`。填写 1 到 7500 字的提示词，可选择 0 至 4 个同声明的 PNG 或 JPEG 资源。每张最大 1 MiB、1200 万像素。按图号核对预览，手动模式点“确认并提交任务”，自动模式点“确认发送并自动生成”。更换模式后重新选择参考图并核对。服务端只保留当前产品会话最近一次核对内容，重新核对或登出会让旧的确认失效。提交未收到回执时留在原页面重试以复用请求键。页面刷新后应先看任务记录。
4. 桌面未接单时任务保持等待。任务交付后用结果页的资源 ID 在同声明资产中选择“关联生成结果”。“本人选图”只表示本次任务收到了用户选定的图片。无法据此证明具体网站、账号或模型生成了它。“自动生成”表示 Worker 回传了该任务的生成结果。取消任务不会撤回已交给网页的操作。

产品 API 默认使用 `manual`。要自动生成，先用 `GET /api/app/desktop-images?mode=auto` 查询可用能力及参考图，再向同一路径的 `/review` 提交 `mode: "auto"`、`prompt`、`images` 和 UUID 格式的 `request_key`。用户核对并确认后，向 `/jobs` 提交 `{"mode":"auto","confirmation":"<核对回执>","confirmed":true}`。两次请求的方式必须一致。未配置相应能力时停止下单，不会切换到其他方式。任务列表和详情均返回 `mode`。

[产品接口契约](../../idl/app/service_panel.proto)由现有脚本 `python3 tools/service_panel_contract.py` 生成 [OpenAPI](../../app/swagger/openapi.yaml)。可在 web 目录运行 `npm run build && node tests/desktop-images.browser.mjs`，使用本机替身和临时浏览器验证页面，不连接真实网站。

## 离线校验

在 `media_app` 根目录运行。校验程序比对私有 MCP 示例、平台连接示例和 AppSpec 的应用 ID、服务名、完整地址，再用控制面的实际解析器、占位模型和模拟的 Prompt 第 1 版解析八个角色。离线检查只使用应用样例，不读取 Workflow 仓库。发布测试只使用本机临时 HTTP 服务。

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

### 可选的 Workflow 绑定

默认只绑定 `media-app`，不查公共目录。若要选用 Workflow，在预览和提交时都把所需开关放在目录参数之前。

- `--workflow-read-only` 绑定 visual、editor 和 closeup。
- `--workflow-producer` 单独绑定 producer。两个开关可以组合。

设置 `MEDIA_WORKFLOW_ORIGIN` 为 Workflow 的独立来源。按[绑定工作区并验收](../../../media_infra/docs/interface/service_spec.md#绑定工作区并验收)，通过发布进程的环境变量 `USER_TOKEN` 传入目标平台用户的短期令牌。不要把令牌写入模板、配置文件或命令参数。发布器只将该令牌用于同一平台的 `GET /api/mcp-catalog`。应用 Basic 凭据只用于 `/apps/v1/`。预览和提交每次均先确认目录中唯一的 `media-workflow` 记录的 URL 与 `$MEDIA_WORKFLOW_ORIGIN/mcp` 完全一致。目录不可读、重定向、登记缺失、重复或地址不符时停止，不上传 Prompt 或提交 AppSpec。

开关只选择入口。`media-workflow` 不声明 `identify_caller`。管理员按 [v2 运行授权](../../../media_infra/docs/interface/service_spec.md#上线后调整运行授权)给 `agent` 批准通用查询，仅给指定的实际 `(client_id, producer, Infra 托管用户 ID)` 批准 `create_workflow_draft`。不要将新建、覆盖、发布或执行放入通用列表。撤权后平台停止签发对应权限，已发的短期凭据可持续至到期。最终以工具发现和实际调用为准。

## 验收

- 发布 Workflow 后，确认 `GET /api/mcp-catalog` 中存在 `media-workflow`，无 `media-app`。重新加载已绑定的托管工作区，使用 `tools/list` 和 `list_assets` 验证签名通路。普通工作区手填同址不能获得应用私有工具权限。
- 仅登录产品测试账号。先创建一张 Workflow 草稿，让制片读取该 `workflow_id`。再要求获准的制片新建工作流，打开对话卡，修改并保存。制片应读回相同 ID 的最新修订。以下短片方案验收使用 `project_id`，与工作流草稿分开。

- 登录有主图的用户，要求制片核对商品并创建两镜草稿。核对返回的项目 ID、修订和主图，确认没有新 Job。MCP 的 `arguments.items` 每批 1 至 16 项，每项含 `input`。草稿写入还需稳定的 `request_key`。超时后先核对项目，相同请求才复用原键。
- 检查 `tools/list` 没有 `review_production`，直接调用也必须失败。切换用户确认另一主体不能看到原有资产和项目。授权只读的主体不得创建草稿。
- 用托管用户通过 App 上传测试图，验证已绑定角色可读回，其他用户不可读。撤掉角色的 Workflow 绑定后再次查询应失败。独立的 App API 授权和自有 Media App 签名调用应继续有效。

协议详见[应用接入](../../../media_infra/docs/interface/app.md)、[组合发布与回退](../../../media_infra/docs/interface/integration.md)和[MCP 身份与绑定](../../../media_infra/docs/interface/mcp.md)。
