# Media App 资产库

本工程独立管理资产与范围。开发与构建只依赖本目录的源码和锁文件。业务主体、资产读写和声明查询都通过 Media App 服务完成。

## 本地启动

使用 Node 24，在 ui 内按[服务配置](../docs/spec/0002_media_app/0001_assets.md)设置 CATALOG_DSN 和 CATALOG_AUTH_FILE。需要选择已登记的资源类型时，在 Go 进程设置 CATALOG_WORKFLOW_FILE，向相应主体授予只读 MCP 凭据。

```sh
npm ci
npm run build
(cd .. && go run ./cmd/media_app -migrate -web ui/dist)
```

用本应用令牌登录[资产库](http://127.0.0.1:18094/)。开发时保持 Go 服务运行，另开终端执行 `npm run dev` 即可访问[开发站点](http://127.0.0.1:5174/)。`npm test` 检查字段筛选、嵌套资料、数字精度和扩展字段的保留。

## 页面行为

- 在[列表和详情](src/pages/assets/)中切换范围、分类、卡片和列表。一个资产可同时属于多个范围。有主图时显示授权图片，未上传时显示本地图案。
- [声明映射](src/profile.ts)根据声明键选择[商品](src/domains/products/components/product-form.tsx)和[虚拟人物](src/domains/virtual-ips/components/virtual-ip-form.tsx)的表单。未知类型展示通用字段。表单只编辑结构和现值都匹配的字段。JSON 可维护其余资料。
- 仅未配置 Workflow 连接时可以手动输入声明 ID。已配置但未获授权或查询失败时，保留服务错误，不降级到手动写入。声明 ID 在创建后固定。

## 制片和研究

`#production` 选择已上传主图的资产，按范围查找可用版本。先看方案，再逐次批准制作或返工。`#research` 从授权样本生成带证据的提案，审核后仅入库选中字段。`#admission` 发起类型登记并核实工作流回执。详见[服务用例](../docs/spec/0002_media_app/0002_production.md)。
