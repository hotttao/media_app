# 类型登记、短片制片与人物研究

2026-12-27 · [业务评审](../0001_media-agent.md) · [资产连接与鉴权](0001_assets.md) · [工具实现](../../../app/biz/handler/production/) · [联调场景](../../../../media_infra/deploy/scripts/0003_tests/0038_media_production.py)

## 建议与取舍

保留资产、发现、制片和研究四个领域。登记、制片和研究共用项目列表与修订存储，各自有命令和转换规则。每次决定记录完整快照，适合回看镜头选择和证据。大批量媒体留在设备和工作流，分页与项目容量限制能控制快照开销。若改为事件驱动，需要处理消息乱序、重复投递和通知丢失。当前由应用轮询原 Job，人选择入库位置。

沿用资产服务的逐项 MCP 契约。`list_projects` 传 kind 为 admission、production 或 research。`get_project` 使用 project_id，省略 revision 读取最新修订。项目按业务主体隔离，读者不允许修改。`catalog_projects` 保存当前修订和领取时间，`catalog_project_history` 固定历史。[项目仓储](../../../app/biz/dal/repo/production/store.go)按预期修订更新，后台短时领取后释放数据库锁，调用远端时不持有项目行锁。

## 登记与制片

1. `register_asset_definition` 记录 key、root_message 和 fields 或已编译的 descriptor_set。工作流按稳定请求键登记。应用回读 ID、key、根消息和摘要一致后标记 registered。失败可按同一修订 `retry_asset_registration`。一个声明维护一份现行结构。改字段和依赖处置归工作流。
2. `discover_candidates` 提供有范围和用途的候选。选中具体已发布版本前检查声明和状态，缺权或截断时不能断言不存在。`plan_production` 传 name、brief 和 1 至 6 个 shots。每镜选一个有主图的 asset_id、字幕及 1 至 5 秒时长。可传 version_id 或内置能力。服务固定资产修订与资源。单机预览按标点拆句，识别特写、黑白，六个角色的说明用于审核。真实多角色协作通过[平台配置](../../../deploy/0001_platform/README.md)和[制片入口](../../../tools/producer/README.md)发起。
3. `review_production` 要求 project_id、expected_revision、action、confirm=true。approve 复核未完成镜头的主图。自选版本可能触发设备与费用，本机内置镜头需要时自动创建并发布独立图。已撤下的发布不能启动。项目、镜头与尝试编号共同构成提交键。未知结果沿用原键。已知失败经 retry 才重试。cancel 取消未结束的 Job，已完成资源仍可查。
4. Workflow 用 FFmpeg 将有序镜头、时长和字幕合成 540 × 960、24 fps 静音 MP4。`preview_project_resource` 仅访问项目指定修订的原图、镜头或成片，trace=true 查看来源。rework 指定从 1 开始的镜号和新字幕，清空该镜结果和整片验收，保留其他镜头。重新批准后形成新成片。accept 完成验收，特写需另选入库。项目不改变当前主图。

## 人物研究

`start_research` 需 authorized=true、设备名和不含身份、查询参数或片段的 HTTPS 主页。`append_research_page` 校验设备、修订、检查点及每页 1 至 50 个观测，按视频 ID 去重，循环游标暂停。每项目最多 500 条且单个快照不超过 512 KiB。设备名用于路由，账户权限由服务核验。见[采集器与清单协议](../../../tools/research/README.md)。

`review_research` 支持 pause、resume、freeze、accept、reject 与 cancel。收到终页后才可冻结。对性格、背景、穿着、开头、品类逐项按同值累加点赞数加一，同分保留首次出现值。每个结论只引用支持它的视频。用户选择字段后校验声明，接受的字段写入新资产。上游样本不证明真实平台的完整覆盖。

## 验证依据与待确认项

- [项目单测](../../../app/biz/workflow/production/service_test.go)覆盖批准边界、过期决定、返工、恢复、设备和证据。双进程场景验证组合交付、旧来源、更换主图、重复回执及跨主体拒绝。
- 授权可配置 `CATALOG_OAUTH_ORIGIN` 和 `CATALOG_OAUTH_CALLBACK`。单实例支持授权码与 S256、令牌轮换和撤权。重启需重新授权，正式多副本部署需要持久化授权和设备身份。
- 真实模型、平台托管工作区、供应商账户和微信或抖音授权采集器由实际部署提供。未自动配置登录、访问外部主页或启用收费操作。
