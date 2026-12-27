# 从后端向制片 Agent 提交简报

只在可信后端运行，使用 Python 3.10 以上标准库。先按[平台接入](../../deploy/0001_platform/README.md)部署[八角色 AppSpec](../../deploy/0001_platform/0002_app.yaml)，配置可用的模型、环境、角色调用能力和两个 MCP 服务的用户授权。此工具不会创建应用、发布模板、绑定服务或代替用户同意 OAuth。

应用凭据有管理托管用户的能力。按已认证的产品用户确定 external_id，禁止从前端透传应用凭据、用户名或工作区。为每个托管用户在仓库外准备一个当前后端系统用户拥有的普通 JSON 文件，权限设为 0600。以下均为占位值。

```json
{
  "platform_url": "https://platform.example.com",
  "client_id": "media-app",
  "client_secret": "replace-with-private-application-secret",
  "external_id": "customer-42",
  "display_name": "示例用户"
}
```

platform_url 为可信平台统一入口，必须是 HTTPS 来源，本机可用 http://127.0.0.1 加端口。禁止携带路径、查询、片段或认证信息。请求不使用代理、不跟随重定向。应用密钥只用于 /apps/v1/ 下的 Basic 认证。短期 Bearer 只发送到同一来源下当前用户的 producer 工作区，不写入磁盘。

## 使用

从 media_app 根目录运行。简报从标准输入读取，最多 32 KiB，交互输入时按 Ctrl+D 结束。请勿将密钥写入简报。输出为 JSON，请妥善保管可能含有业务信息的回复。

```sh
cfg="$HOME/.config/media-app/producer.json"
python3 -IB tools/producer/producer.py --config "$cfg" < brief.txt
```

默认只在本机检查配置和简报，不访问网络。以下命令分别对应独立授权范围，按需执行。

- `python3 -IB tools/producer/producer.py --config "$cfg" --status` 只读查询该用户的八个工作区。
- `python3 -IB tools/producer/producer.py --config "$cfg" --ensure` 允许开通或更新托管用户的显示名，以及创建或更新八个工作区。不会发送聊天。重复确保工作区也可能触发模板更新。
- `python3 -IB tools/producer/producer.py --config "$cfg" --send < brief.txt` 在工作区齐备、无阻塞且模板最新时，换取短期用户令牌，向 producer 提交一次同步聊天。模型及角色调用可能产生费用。需要同一次操作开通工作区时，可显式组合 --ensure 与 --send。
- `python3 -IB tools/producer/producer.py --config "$cfg" --check-session --session-id SESSION_ID` 获取用户令牌并查询当前会话。若仍在等待，稍后再次查询即可。会话空闲时读取最新助手回复，最多检查 2000 条消息。
- `python3 -IB tools/producer/producer.py --config "$cfg" --send --session-id SESSION_ID < follow-up.txt` 核对同一用户、工作区和会话状态后，发送新的追问。已停止的工作区可能被平台的聊天接口自动启动。

同步结果包含 session_id、final_message、pending_agent_calls 和 interim。若 interim 为 true，已有回复只是阶段性结果。不要当成最终交付或重复提交原简报。网络异常、非预期状态、超时和回合失败都不会自动重试。可用 --timeout 指定聊天网络超时秒数，默认 150。开通失败先用 --status 核对，聊天失败先按原会话核对消息。没有拿到会话 ID 时从平台查看该用户的原工作区记录。

## 权限与测试

--send 仅表示用户允许本次模型回合及可能产生的推理费用。命令会要求制片只做方案预览，不批准发布、额外收费、任务执行、采集或删除。提示不能代替鉴权。只读场景必须在 MCP 与平台侧配置只读主体、最小权限和费用限制。没有模型或工具授权时，请停在离线预检或工作区核对。八个工作区就绪不代表各角色实际参与了推理。

`python3 -IB tools/producer/test_producer.py` 使用进程内 HTTP 替身，不连接网络。覆盖默认预检、文件权限、角色供给、同步回复、会话续接、等待状态、异常与凭据保护。未验证真实供应商和租户授权。

协议依据见[应用接入](../../../media_infra/docs/interface/app.md)、[工作区](../../../media_infra/idl/control_plane/app_workspace.openapi.json)、[同步聊天](../../../media_infra/idl/runtime_plane/turn.openapi.json)和[会话状态](../../../media_infra/idl/runtime_plane/session.openapi.json)。
