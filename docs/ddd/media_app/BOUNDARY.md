# media_app 服务边界

[全局地图](../CONTEXT-MAP.md) · [术语](CONTEXT.md) · [评审依据](../../spec/0001_media-agent.md)

独立应用负责制作与资产使用。以下四组能力是待评审的领域划分，共用应用身份与部署边界。所有外部 ID 都是逻辑引用。

| 领域 | 对象与拥有的事实 | 外部决定 |
|---|---|---|
| [资产](domain/0001-assets/assets.md) | 资产定义 AssetDefinition、资产 Asset、商品资料 ProductProfile、人物档案 PersonaProfile、资源用途 ResourceUse 和入库请求 Admission | workflow 决定当前 Protobuf 声明、物理内容、可读性和生成来源 |
| [范围与适用性](domain/0002-discovery/discovery.md) | 分类树 Taxonomy、检索范围 Scope、范围成员 ScopeMembership、适用规则 Applicability、候选摘要 CandidateSummary | workflow 决定流程版本是否可见、端口是否匹配与绑定是否有效 |
| [制片](domain/0003-production/production.md) | 制作项目 Production、制作方案 Plan、角色交付物 Deliverable、执行委托 RunRequest、选用记录 Selection | 平台提供角色调用和回送，workflow 处理图和作业，worker 执行供应商动作 |
| [人物研究](domain/0004-research/research.md) | 研究任务 Study、样本清单 SampleSet、证据 Evidence、人物档案提案 ProfileProposal | 采集和推理交给获准的 Worker。入库后当前档案由资产领域维护 |

## 协作

- [类型登记与入库](workflow/0001-admission/admission.md)决定应用怎样接受外部资源。接收通知不自动选用内容。
- [从简报到交付](workflow/0002-production_run/production_run.md)决定何时需要人确认、何时可以执行及中断后如何核实。
- [从主页到档案](workflow/0003-profile/profile.md)固定采集范围和证据，把分析结论作为待审核的业务提案。
- 检索与追溯是只读组合，分别见范围领域和资产领域。按候选 ID 批取权威状态，禁止按名称、内容摘要或同一用户自动合并归属。

## Agent、工具与授权

- 由发起任务的 Agent 理解描述、查找资产和能力、决定要新建资产定义还是实例，以及是否创建或修改工作流。应用提供业务工具，workflow 提供登记、校验和执行工具。
- 资产 MCP 按已核验的业务主体、共享策略和目标操作决定具体资产能否读写。知识库内容遵循知识库自己的共享权限。知识库引用、Scope 命中和工作区 ID 均不自动授权读取原始资产。仅用知识库允许读取的信息即可完成的任务不必再取原始资产。
- 平台负责代理身份和凭据传递。两个 Agent 只要对同一资产都有权即可共享，无需复制资产或额外授予平台工作区资产权限。workflow 对实际交给它的资源和执行绑定独立授权。
