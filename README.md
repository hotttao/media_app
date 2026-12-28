# media-agent

独立的短视频制作应用。仓库名为 `media_app`。提供业务资产与范围检索、类型登记、制片、人物研究和独立的站点与 MCP。

1. [先看两项服务如何配合](docs/spec/0001_media-agent.md)　用一条汽水广告检验职责、授权与来源追溯。
2. [服务地图](docs/ddd/CONTEXT-MAP.md)　核对制片、资产与外部平台的决定权。
3. [领域对象和设计索引](docs/ddd/media_app/BOUNDARY.md)　逐项评审业务规则、逻辑数据和跨领域协作。
4. [资产工具、数据与启动配置](docs/spec/0002_media_app/0001_assets.md) · [实施计划](docs/plan/0001_media_app/0001_assets.md)

## 仓库结构

| 目录 | 职责 |
|---|---|
| [app](app/) | 后端 Go 模块，包含入口、业务分层、测试与数据库迁移 |
| [web](web/) | 独立前端工程，使用自己的构建配置和 npm 锁文件 |
| [internal](internal/) | 手写的共享组件与项目模板 |
| [harness](harness/) | 架构检查、提交检查和开发规范 |
| [deploy](deploy/) | 平台发布配置与脚本 |

仓库根通过 [go.work](go.work) 组织 Go 模块。新克隆执行 `git config --local core.hooksPath harness`。运行 `make web-install` 安装前端依赖，`make check` 运行架构检查、Go 测试、前端测试和类型检查。后端与前端分别构建，部署时可通过 `-web` 指定静态文件目录。

使用 Go 1.26.3 和独立 PostgreSQL 16。构建时按 `app/go.mod` 的本地替换规则将 `media_infra` 放在同级目录，仅链接其[公开 Go SDK](../media_infra/pkg/server-sdk/README.md)。按规格设置 `CATALOG_DSN` 和 `CATALOG_AUTH_FILE` 后运行 `go -C app run . -migrate`。默认监听 `127.0.0.1:18094`，提供 `GET /health` 和 `POST /mcp`。执行 `make test` 可验证应用规则和协议。当前入口用于本地联调。

## 制片 Agent 与独立站

登录后默认打开[制片 Agent](http://127.0.0.1:18094/#agent)。按[部署说明](deploy/0001_platform/README.md)配置 `CATALOG_PLATFORM_FILE`，先发布服务目录、角色提示词与 AppSpec，再用编辑账号登录。用户可直接输入简报、跟进同一对话，在近期短片中打开可回读的草稿。聊天不会替用户批准制作。只读账号不能进入私人会话。未配置平台时，站点提示缺少连接，业务页面仍可独立使用。

```sh
(cd web && npm ci && npm run build)
go -C app run . -migrate -web ../web/dist
```

登录页默认填写 `tao`。在仓库外的 `CATALOG_AUTH_FILE` 中，给 `owner` 为 `tao` 的编辑令牌记录增加 `password_hash`（bcrypt，成本 10–14，密码最多 72 字节），文件权限设为 0600，重启后生效。每个 owner 仅允许一条记录设置密码，登录继承该条记录的只读权限。未配置密码时可选「使用访问令牌登录」。不提供通用默认密码。平台用户由服务端映射决定，本机注册的应用 ID 为 `media-agent`，对应托管用户 `media-agent:tao`。

使用本应用自己的数据库和访问令牌。按[前端说明](web/README.md)可单独开发与测试页面。打开 [资产库](http://127.0.0.1:18094/#assets) 即可创建范围、查找资产、查看和修改资料。配置 `CATALOG_WORKFLOW_FILE` 后，编辑器会通过服务端 MCP 读取工作流声明，保存前核实声明可读性。配置方法见[两服务连接](docs/spec/0002_media_app/0001_assets.md#两服务连接)。[制片与人物研究](docs/spec/0002_media_app/0002_production.md)需要此连接。应用不直接访问工作流数据库。

[平台八角色配置](deploy/0001_platform/README.md) · [后端制片命令](tools/producer/README.md) · [授权设备采集](tools/research/README.md) · [本机试用](../media_infra/docs/plan/0010_media-agent-workflow.md#本机人工验收)
