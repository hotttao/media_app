# 从授权设备导入人物研究清单

适用于已经获准采集和分析的本地 JSON 或 CSV 导出文件。使用 Python 3.10 以上标准库，在导出清单的设备上运行。程序只访问指定的 Media App MCP。主页和视频地址作为证据字段提交，不会打开这些网址、读取浏览器登录态或下载视频。研究结论的冻结、选择和入库由使用者在「人物研究」页面决定。

## 准备清单

使用 UTF-8 编码。JSON 顶层为数组，示例如下。

```json
[
  {
    "video_id": "v1",
    "url": "https://example.org/video/1",
    "likes": 100,
    "signals": {"opening": "先展示商品", "background": "厨房"}
  }
]
```

CSV 对应如下。

```csv
video_id,url,likes,opening,background
v1,https://example.org/video/1,100,先展示商品,厨房
```

每项都要有 video_id、url、likes 和至少一个明确观察。可选观察列为 personality、background、clothing、opening、categories，分别表示表达特征、背景、穿着、开头和商品品类。只保留必要字段。主页与视频地址必须为不带用户名、查询或片段的 HTTPS 地址。不要把 Cookie、令牌、临时签名或其他凭据写入清单。

工具最多读取 4 MiB 的文件。相同视频 ID 的内容相同时仅保留第一项，内容冲突则整份清单在本地校验失败。每个项目去重后最多 500 项，服务端完整项目快照还受 512 KiB 限制。清单较大时应分成不同名称的项目。

## 校验和提交

从 media_app 根目录运行。将示例参数替换为获准使用的主页和设备标识。先离线校验，此步不需要令牌。

```sh
python3 -IB tools/research/import_samples.py ~/exports/videos.csv \
  --name '饮品研究 01' --device studio-a \
  --profile-url https://example.org/creator/1 --check-only
```

令牌文件只包含当前 Media App 主体的一枚可写访问令牌。使用当前用户拥有的普通文件，权限 0600，放在仓库外。确认授权后提交。

```sh
python3 -IB tools/research/import_samples.py ~/exports/videos.csv \
  --name '饮品研究 01' --device studio-a \
  --profile-url https://example.org/creator/1 \
  --token-file ~/.config/media-app/research.token --authorized
```

默认请求 `http://127.0.0.1:18094/mcp`。使用 `--endpoint` 指向受信任的 Media App HTTPS MCP 服务。工具不使用系统代理，不跟随重定向。令牌只从私有文件读取，命令行和输出均不包含令牌内容。

## 中断与恢复

- 每次用 `start_research` 的原键取回同一项目，随后用 `get_project` 读取最新修订、设备、检查点和样本。单个业务主体内，名称和主页确定一次导入。另一次研究请更换名称。已有的空项目可加 `--project-id`，名称、设备和主页仍须一致。
- 每次 `append_research_page` 默认最多提交 50 项，`--page-size` 可设置 1 至 50。用 `--max-pages 1` 验证首批后停止，移除此参数重新运行可继续提交。最后一页省略 next，进入 collected 状态。项目进度由服务器保存，本地无需另存凭据或断点。
- 回执丢失、令牌失效或服务中断后，恢复同主体授权，用原清单和参数再次执行。工具核对已保存的样本前缀与整个清单的检查点摘要。中途更换清单、设备或使用其他来源的检查点都会停止。暂停后须先在人物研究页面确认恢复。已经完成的相同清单再次运行只读取现有结果。
- 设备标识用于匹配研究项目。当前服务依据业务令牌鉴权，设备名称本身不能证明硬件身份。

## 测试

```sh
python3 -IB -m unittest discover -s tools/research -v
```

单元测试覆盖 CSV、JSON、重复与冲突行、禁止携带凭据的地址、令牌文件权限、错误设备、清单变化、暂停、丢失回执和完成重放。联调可在空的本机测试库运行 65 条不同 ID 的清单，额外重复一条。第一轮限定一页应显示 50/65，第二轮应显示 65/65，重复执行项目 ID、修订和样本数保持不变。

## 从已授权主页开始采集

`collect_profile.py` 运行在已授权设备上，使用两个**外置的本机可信程序**。采集器负责读取平台允许的官方导出或授权接口，并按标识提供获准的视频。分析器逐个处理本地媒体，返回有证据支持的观察。仓库未提供任何真实平台连接器或视频理解模型。没有这两个程序时，已有观察清单可直接走上面的 `import_samples.py`。

下面使用示例程序路径。替换为设备上已审核的真实可执行文件。每次研究使用单独的空目录，首次运行可由工具创建。

```sh
python3 -IB tools/research/collect_profile.py \
  --name '饮品研究 01' --device studio-a \
  --profile-url https://example.org/creator/1 \
  --collector /opt/team/bin/authorized-export \
  --analyzer /opt/team/bin/local-observe \
  --directory ~/.local/share/research/drinks-01 \
  --authorized
```

默认只生成本地的 `samples.json`。核对内容和使用权限后，可用原命令追加 `--submit --token-file ~/.config/media-app/research.token`，通过上述导入器向 Media App 提交。也可以用前面的独立导入命令提交经人工审核的清单。采集未完成时不会提交部分清单。可用 `--max-pages 1` 分次运行。完成后重复运行使用已确认结果，重新采集请使用新的私有目录和研究名称。

### 本机程序接口

每次调用启动一个独立进程，标准输入接收一份 UTF-8 JSON，标准输出只提供约定的 JSON 或原始媒体字节。命令固定为用户指定的绝对路径，不使用 shell 或清单中的命令。程序应由当前用户或系统拥有，且其他用户不能改写。工作目录是本次研究的私有目录。子进程仅继承最小 PATH、HOME 和 LANG，不接收 Media App 令牌。工具不读取浏览器 Cookie，不打开主页、视频或清单中的地址，不解析私有平台接口。授权采集器应自行核验用户权限和平台来源，凭据只保存在设备授权程序中。

**第 1 步　采集器列出一页。** 首次 cursor 为空，后续回传上一页 next。每页最多 50 个视频，结束时省略 next 或返回空字符串。游标应为设备端非敏感检查点，不能是带签名的媒体链接、会话或密钥。

```json
{"op":"list","device":"studio-a","profile_url":"https://example.org/creator/1","cursor":"","limit":50}
```

```json
{"items":[{"video_id":"v1","url":"https://example.org/video/1","likes":100}],"next":"p2"}
```

video_id 仅允许 1 至 128 个英文字母、数字、下划线或连字符。url 是可公开引用的 HTTPS 证据页，禁止填入媒体下载地址、带凭据地址或私有分享链接。相同标识和证据页跨页重复时沿用首次采集结果，证据页不一致时停止。

**第 2 步　采集器提供获准媒体。** 输入只有主页、设备和视频标识。采集器依据登录许可从授权接口下载或读取官方导出，直接向标准输出写入该视频的二进制内容，单文件最多 256 MiB。程序需要自行验证媒体类型与授权，禁止输出下载链接或登录信息。

```json
{"op":"download","device":"studio-a","profile_url":"https://example.org/creator/1","video_id":"v1"}
```

**第 3 步　分析器处理单个文件。** 输入的 media_file 是已经原子写入本地的绝对路径。返回上述五类观察中的至少一项。不要在观察文本中包含链接、令牌或登录信息。

```json
{"op":"analyze","video_id":"v1","media_file":"/private/research/01/example.media"}
```

```json
{"signals":{"opening":"先展示商品","background":"厨房"}}
```

### 暂停、续传和数据边界

- 成功退出码为 0。采集器遇到登录失效应退出 75，本机工具也会返回 75，并保留当前页和待处理视频。请在同一设备原授权程序中重新登录，重新运行原命令。其他失败、单次调用超过 300 秒或返回无效内容也会停止。失败时不打印子程序的原始输出。
- 采集过程只在本机更新 `checkpoint.json`。分页、媒体文件与分析完成后分别确认进度。分析失败重试会复用已下载文件。中断的单个视频从头下载。重复游标、超过 500 页、超过 500 个不同视频、切换设备或更改适配器路径都会停止。提交后的续传由 Media App 项目修订和检查点单独控制。
- 目录权限为 0700，媒体、检查点和清单为 0600。媒体使用标识摘要作为文件名，只有公开证据页、视频标识、点赞数和观察进入样本。媒体文件、本地路径和采集游标均不提交。媒体和本地样本会保留在该目录，请按本次授权期限管理。适配器为用户信任的本机代码，进程权限仍属于当前用户。
- 离线测试 `python3 -IB -m unittest discover -s tools/research -v` 会临时生成采集器和分析器，以合成字节模拟两页、重复视频、中途登录失效、分析重试、续传、凭据隔离、敏感字段拒绝及提交重放。测试不访问外部平台。
