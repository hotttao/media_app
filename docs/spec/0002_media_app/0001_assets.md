# 业务资产与多范围检索

2026-12-26 · [业务评审](../0001_media-agent.md) · [资产](../../ddd/media_app/domain/0001-assets/assets.md) · [范围](../../ddd/media_app/domain/0002-discovery/discovery.md)

独立 `app/main.go` 默认监听 127.0.0.1:18094。`app/migrations` 从空库建表。业务对象始终由应用管理。Agent 获得工作流登记返回的 definition_id 后可将其作为外部引用传给应用。外部 ID 是逻辑引用，结构和实际资源需在提交执行前单独验证。应用不连工作流数据库。资产 MCP 依据自身业务主体授权，知识库另按共享策略授权。下列工具由应用独立提供，平台网关只转发调用。

## 两个入口共用的调用约定

运行环境为 Go 1.26.3、Hertz、官方 MCP Go SDK 和独立 PostgreSQL 数据库。进程读取 `CATALOG_DSN` 和 `CATALOG_AUTH_FILE`，后者是仅服务端可读的 JSON 数组。每项为 `{"token":"至少32个字节的随机值","owner":"标识","read_only":false}`。配置缺失、令牌重复、空主体时拒绝启动。首期在回环地址联调，服务各有自己的凭据与主体映射。调用方通过 Authorization Bearer 传令牌。工作区请求头、Agent 指令和 Scope 不能指定归属。只读身份的清单不列写工具，直接调用也拒绝。接入平台时由同一鉴权入口替换本地令牌解析。

`GET /health` 检查数据库。`POST /mcp` 支持 initialize、tools/list 与 tools/call，使用无状态 JSON 响应，拒绝未知 Origin 和未认证调用。工具输入的 JSON Schema 与 Go 入参同源。单次 `{"items":[{"request_key":"客户端稳定键","input":{}}]}`，1 至 16 项，写入必填 request_key，查询省略。按请求顺序逐项处理，各项独立提交。响应的 structuredContent.results 按原序返回 `{"data":{...}}` 或 `{"code":"...","details":...}`，带同值 text。部分失败保留成功项。协议或工具不可见返回 JSON-RPC 错误，业务失败返回安全错误码，服务端记录错误类型但不记录凭据、输入正文或 DSN。

每项写入先按 owner 在事务内串行化，随后查询 `catalog_receipts(owner,tool,request_key,digest,result)`。前三列联合主键。摘要绑定工具和规范化输入，同键同内容返回原成功结果，同键异内容返回 `request_conflict`。业务变更和成功回执同一事务提交。冲突、取消及失败整体回滚该项。只读预检不持锁等待人确认。首期每个 owner 是一个独立授权边界，回执保留至该边界销毁。生产共享前须细分主体、撤权和保留期。

实现中 `biz/handler` 绑定工具，`biz/workflow` 协调事务，`biz/service` 执行用例，`biz/domain` 和 `biz/policy` 表达规则，`biz/dal/repo` 使用事务上下文。单服务内保存业务事实，不跨库写表。主键使用服务生成的 UUID。私有对象无权与不存在统一返回 `not_found`。请求异常为 `invalid_input`，并发覆盖为 `revision_conflict`。

## 持久化与契约

`catalog_assets(owner,asset_id uuid,definition_id uuid,name,profile jsonb,revision bigint)`、`catalog_scopes(owner,scope_id uuid,name)`、`catalog_memberships(owner,scope_id,asset_id)`。owner 与对象 ID 联合唯一，范围名在各自归属下唯一，成员三列联合主键。按资产建反向索引。资产资料为 JSON 对象，名称去首尾空白后限 1 至 150 个字符，资料限 64 KiB。revision 只用于并发检测。

| 工具 | input | 返回与不变量 |
|---|---|---|
| save_asset | definition_id、name、profile。更新须额外给 asset_id 和 expected_revision | 首次创建返回 asset_id、definition_id、name、profile、revision。仅可修改归属内的当前资料。不得换声明，旧修订写入失败 |
| list_asset_definitions | 可选 after、limit | 通过工作流 MCP 获取有权使用的声明摘要。只返回标识、名称、根消息和摘要 |
| describe_asset_definition | definition_id | 只读。按当前主体调用工作流 MCP 的 describe_definition，返回 `{definition_id,key,root_message,digest,fields:[{name,type,path,repeated}],truncated}`。name 是点分字段名，path 是 1 至 16 个 Protobuf 字段编号组成的数组。fields 允许空数组，最多 512 项，名称和类型合计最多 128 KiB。truncated 为真时不能推断其余字段不存在。无连接返回 workflow_unconfigured，缺少主体映射或授权失败返回 workflow_unauthorized，不可读或不存在返回 not_found，服务异常、声明 ID 不匹配或字段格式异常返回 workflow_unavailable。不返回凭据或描述符 |
| list_assets | 可选 query、definition_id、scope_ids、unassigned、after、limit、page、by_name | 按名称子串、声明和范围过滤，返回授权资产摘要和全部直接归属。有关联主图时附 cover_id |
| list_scopes | 可选 after、limit | 按 ID 返回授权范围，含无资产的范围。三个列表均默认 20，最大 50 |
| get_asset | asset_id | 返回获授权的当前资料 |
| create_scope | name | 返回 scope_id 和 name。同一归属重名不得生成两个对象 |
| attach_asset_scope、detach_asset_scope | asset_id、scope_id | 核验双方归属，仅改一条成员关系。重复挂入或移除不扩大影响 |
| search_assets | scope_ids、可选 after 和 limit | 至少一个范围。按输入范围并集返回 `{items:[{asset_id,name,definition_id,scope_ids}],next_after}`。命中多个范围的商品只出现一次，显示获准命中理由。按资产 ID 稳定分页，默认 20、最大 50，不暴露完整 profile 或未授权对象 |

候选检索先限定授权集合，按实例、直接归属、明确借用及标为通用的祖先补足，排除优先。制片选定后另存具体资源和用途。资料编辑不能改写历史 Job。只有结构验证、资源就绪和保留引用都满足时才可标为可制作。


## 本地联调

启动前为此进程准备独立的空 PostgreSQL 16 数据库与权限为 0600 的 JSON 凭据文件。只允许回环监听。凭据按进程加载，撤销后重启进程。单次请求上限 2 MiB，单次 MCP 调用最多 25 秒，超时写入按原键确认。`-migrate` 显式启用磁盘 SQL 升级，使用专用库的 `schema_migrations`。缺表时拒绝启动。仅在空的验收库或备份后才执行降级，按编号逆序回退。生产认证、公开端点与正式发布未启用。

从仓库根目录运行 `go -C app run . -migrate`。`internal/mcpprotocol` 沿用现有 Hertz 与 MCP SDK 适配方式，服务可在无同级源码的情况下构建。归属键来自业务服务凭据。未配置工作流连接时，独立登记资料只需格式合法的声明 ID。

```json
{"name":"save_asset","arguments":{"items":[{"request_key":"new-product-01","input":{"definition_id":"00000000-0000-4000-8000-000000000001","name":"无糖汽水","profile":{"scene":"夏日"}}}]}}
```

使用工作流登记结果替换示例 ID。获准读取资产不授予供应商连接、原始样本和存储权限。重复创建同名范围返回原 scope_id。查询中任一范围无法访问时该项整体返回 not_found。

## 两服务连接

资产库使用独立域名或端口。`-web ../web/dist` 在回环 HTTP 上启用静态站与本机登录。`POST /api/session` 以应用访问令牌换取 15 分钟 HttpOnly、SameSite=Strict 会话，`GET` 读取当前会话，`DELETE` 注销。Cookie 写操作检查 Origin。`POST /api/catalog` 提交一项 `{name,input,request_key?}`，复用 MCP 校验、主体授权和事务回执。

服务端可将 `CATALOG_WORKFLOW_FILE` 指向本地权限 0600 的 JSON 文件。`tokens` 的键是应用主体，值是为其单独配置的工作流令牌。只读凭据能查询声明和已授权资源。上传图片、关联结果以及制片需要具备对应写权限的凭据。下例只示意结构，需使用真实随机凭据。不要放入前端构建或提交到 Git。

```json
{"url":"http://127.0.0.1:18093/mcp","tokens":{"owner":"<工作流服务为对应主体配置的令牌>"}}
```

连接只允许 HTTPS 或回环 HTTP。未指定文件时允许手填声明 ID。配置后缺少映射、授权失败、服务离线或声明不可读均拒绝新写入。`save_asset` 优先核对已提交的请求回执。无回执时在事务外经 `get_definition` 验证可读性，再在本地写锁下复查回执并提交。各自的令牌只由相应服务解释，不透传浏览器凭据。本次检查无法证明 profile 已符合全部 Protobuf 约束或资产已可执行。

[独立资产库](../../../web/README.md)每页请求 20 项，服务端先筛选再分页。按可见声明键适配商品、虚拟人物与通用表单。输入类型不匹配的字段和其他扩展资料保留在 JSON 中。资料和多个范围成员关系分项写入。部分失败时保留已保存的资产标识和归属，重试剩余项。

## 分类映射、借用与适用规则

`list_assets` 默认按 ID 升序，传 `next_after` 作为下次的 `after`。资产库首页传从 1 起的 `page`，不可同时传 `after`，页大小默认 20、上限 50。页码模式可指定 `by_name=true` 按 PostgreSQL 中文 ICU 排序，再用 ID 稳定排序。此时 `next_after` 为空，通过 `counts.matched` 判断总页数。侧栏使用该主体全库的 `counts.all`、`counts.unassigned` 和 `counts.scopes`，无归属项的范围计数按零显示。多范围取并集，不能同时查询未分类。打开「范围与发现」后，规则编辑器独立读取完整候选目录，避免把首页当前页当作全部资产。

在资产库侧栏打开「范围与发现」。先在「分类目录」创建体系中的上级和下级，例如电商 → 饮料 → 碳酸饮料。再用「范围规则」把目标范围映射到分类，按用途添加借用。进入「适用规则」，选择资产或已发布的工作流版本，添加并保存规则。最后在「候选检索」勾选范围，按相同用途及可选的目标实例查询。资产库首页的范围复选框仍然只筛选直接归属。

| 工具 | 输入与行为 |
|---|---|
| `list_categories`、`list_scope_rules`、`list_applicability`、`list_asset_releases` | 传可选的 after、limit 分页读取分类、范围、适用规则与获准工作流版本 |
| `save_category` | taxonomy、name、expected_revision。新体系传 0，后续使用体系当前修订。可指定 parent_id，修改时包含 category_id。禁止跨体系移动、指向自身或下级 |
| `save_scope_rules` | scope_id、expected_revision、enabled、categories、borrows。按当前范围整体替换。分类映射含 category_id 和 coverage，self 仅本级，subtree 含下级。借用含 scope_id 和 purpose。两组总计不超过 64 条，空数组清空对应规则 |
| `save_applicability` | subject_kind、subject_id、expected_revision、rules。asset 使用资产 ID，workflow 使用流程 ID 并另传发布版本 ID 到 version。新建修订为 0。整体替换最多 64 条规则。每条指定 target_kind（asset、category、scope）、target_id、purpose、effect，可用 within_scope 限定查询来源 |
| `discover_candidates` | scope_ids、purpose，可选 asset_id、max_depth、max_nodes、limit、after。返回 items、next_after、truncated、unverified |

`include` 直接适用，`exclusive` 仅限指定资产实例，`general` 允许祖先分类补足，`exclude` 排除优先。对当前主体最多合并 16 个启用范围。按用途单向借用，忽略停用目标，遇到循环不重复访问。按实例、直接关联、借用、明确通用的祖先排序，资产按 ID 去重，工作流按 ID 和发布版本去重。每项包含命中理由 reasons 和 verification。资产显示 asset，工作流重新读取发布状态。已发布也需要在执行时验证绑定与授权。

默认展开 4 层、访问 64 个节点、每页 20 项，上限分别为 8、128、50。超过展开预算时返回 truncated，可能遗漏的排除条件按保守方式处理。外部版本无法核实时返回 unverified，权限拒绝的版本不作为候选展示。两种状态都不能推断业务定义缺失。分页续传 next_after 和相同查询，主体、参数、资料或规则改变会返回 stale_cursor，需要重新检索。

## 图片入库与来源查询

先保存资产资料，再从「资产详情」选择「上传图片」或「关联生成结果」。主图用于制片。替换后勾选「显示历史」即可查看旧版，使用「追溯来源」和「查看下游」核对当时的输入、输出及 Job。

| 工具 | 输入与行为 |
|---|---|
| `upload_asset_image` | asset_id、expected_revision、mime_type 和 data_base64。PNG、JPEG 或 GIF 原始字节使用标准 Base64，省略 data URL 前缀。最多 1 MiB 和 1200 万像素。默认主图 main，序号 0 |
| `admit_asset_resource` | asset_id、expected_revision、resource_id。只接受同声明的工作流生成图片，默认特写 closeup，序号 0 |
| `list_asset_outputs` | asset_id，按 after、limit 从工作流读取同声明、可选用的生成图片摘要。可能本页没有生成图但仍有 next_after |
| `list_asset_resources` | asset_id，按资产修订倒序分页。history=true 同时返回旧版，current 表示是否仍占有该用途和序号 |
| `preview_asset_resource` | asset_id、resource_id。核实本地关联和工作流权限，返回 mime_type、data_base64 |
| `trace_asset_resource` | asset_id、resource_id。direction 可传 upstream、downstream 或 both，depth 默认 4 层，最大 32 层。返回 resources、edges 和 truncated |

两项入库都可指定 role 与 ordinal。main 只允许 0，packaging、closeup 和 reference 支持 0 至 99。同一位置的新版本保留旧版。提交前保存入库意图，按稳定键在事务外核验工作流声明、资源和保留引用。工作流超时后用原请求键提交相同内容。资料修订、资源引用和成功回执在本地事务一并提交。其他编辑先提交时，后台重新核对并仅释放竞争失败请求的保留引用。当前采用用户主动选择结果入库，尚未接入工作流通知订阅。

## 资产回归验证

- 在测试 PostgreSQL 16 库设置 `ASSET_TEST_DSN` 后运行 `go -C app test -count=1 . ./biz/handler/assets`。测试独立建临时 schema，检查迁移 1 至 4 的升级、降级、分类防环、借用去重、排除优先、实例限定、跨主体拒绝、换图历史与竞争失败释放。
- 在新建的两套回环测试服务上运行 `node web/tests/assets.browser.mjs`。环境变量 APP_URL、WORKFLOW_URL 指向各自服务，APP_WRITE、APP_READ 分别提供同主体可写和只读凭据，WORKFLOW_WRITE 与服务端映射必须允许同一工作流主体写入。WORKFLOW_UI 指向安装了 Playwright 的工作流前端目录。脚本新建测试数据，验证 Chromium 界面、实际入库后的回执丢失重试、大图预览、工作流版本适用、两次本机特写、历史图片追溯与只读入口。
