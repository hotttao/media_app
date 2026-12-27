# Media App

- 目录布局对齐 media_infra。仓库根通过 go.work 组织服务与共享模块。Go 后端在 app，应用入口为 app/main.go。前端在 web，独立维护 npm 锁文件和构建。
- 遵循 [Harness 架构约束](harness/contributing/architecture.md) 与 [仓库规范](harness/contributing/repository.md)。领域职责见 [边界](docs/ddd/media_app/BOUNDARY.md)。跨处理器的组装与集成测试放在服务入口层。
- 使用同级 media_infra 提供的公开 Go SDK。业务服务不导入 Infra 内部实现或直接访问 Workflow 数据库。
- 在根目录执行 make check 和 make web-build。提交前运行 harness/pre-commit。首次克隆运行 git config --local core.hooksPath harness。私有凭据、测试账号及运行数据留在仓库外。
