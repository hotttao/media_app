# Media App 制片工作台

本工程独立管理资产与范围。开发与构建只依赖本目录的源码和锁文件。业务主体、资产读写和声明查询都通过 Media App 服务完成。

## 本地启动

使用 Node 24，在 web 内按[服务配置](../docs/spec/0002_media_app/0001_assets.md)设置 CATALOG_DSN 和 CATALOG_AUTH_FILE。需要选择已登记的资源类型时，在 Go 进程设置 CATALOG_WORKFLOW_FILE，向相应主体授予只读 MCP 凭据。

```sh
npm ci
npm run build
(cd .. && go -C app run . -migrate -web ../web/dist)
```

用 Media App 用户名和密码或访问令牌登录[制片工作台](http://127.0.0.1:18094/)。开发时保持 Go 服务运行，另开终端执行 `npm run dev` 即可访问[开发站点](http://127.0.0.1:5174/)。`npm test` 检查字段筛选、嵌套资料、数字精度和扩展字段的保留。

## 页面行为

- 在[列表和详情](src/pages/assets/)中切换范围、分类、卡片和列表。一个资产可同时属于多个范围。有主图时显示授权图片，未上传时显示本地图案。
- [声明映射](src/profile.ts)根据声明键选择[商品](src/domains/products/components/product-form.tsx)和[虚拟人物](src/domains/virtual-ips/components/virtual-ip-form.tsx)的表单。未知类型展示通用字段。表单只编辑结构和现值都匹配的字段。JSON 可维护其余资料。
- 仅未配置 Workflow 连接时可以手动输入声明 ID。已配置但未获授权或查询失败时，保留服务错误，不降级到手动写入。声明 ID 在创建后固定。

## 制片和研究

`#production` 选择已上传主图的资产，按范围查找可用版本。先看方案，再逐次批准制作或返工。`#research` 从授权样本生成带证据的提案，审核后仅入库选中字段。`#admission` 发起类型登记并核实工作流回执。详见[服务用例](../docs/spec/0002_media_app/0002_production.md)。

## 制片 Agent

默认页和 `#agent` 使用 `@neutree-ai/ui-sdk@0.4.0`。浏览器持有 Media App 登录会话，服务端根据登录主体和 `CATALOG_PLATFORM_FILE` 提供的映射访问工作区。只读账号、未配置连接或未映射的账号均不会请求开通工作区。原资产页可从 `#assets` 直达。

- 选择示例会填入输入框，编辑后点击「发送」。回复期间可以排队、撤回待发内容或停止当前轮次。制片 Agent 发出问题时，选择答案后点击「确认」。
- 一轮结束后，页面会重新读取最近三条短片，点击项目可核对分镜和批准制作。刷新页面或从项目返回时，当前标签页会从已有历史中恢复同一主体的上次对话。
- 「本机演示 · 未调用模型」表示本地演示模式。只有接入真实平台且未配置为演示模式时才使用正式对话路径。

运行以下命令可用模拟接口验证登录后的页面状态、对话、排队、提问、停止、续接和子角色回传。测试不需要平台凭据，不调用模型。

```sh
npx playwright install chromium
npm run build
node tests/agent.browser.mjs
```
