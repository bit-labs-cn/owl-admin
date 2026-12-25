# Owl Admin 回归测试

## 日常使用

在 Owl Launcher 中启动后台管理的前端和后端。用 PowerShell 在 owl-admin 仓库根目录执行以下任意一条命令。

| 命令 | 用途 |
|---|---|
| `npm --prefix tests/regression run api` | 运行 Go 隔离测试及本机 HTTP API，不启动浏览器 |
| `npm --prefix tests/regression test` | 重新运行 API 阶段，全部通过后启动 Playwright，录制 Edge 浏览器操作 |
| `npm --prefix tests/regression run mfa` | 完整 API 通过后用模拟登录响应检查双因素验证页，保存 mfa.webm 和各尺寸截图 |
| `npm --prefix tests/regression run github` | 重新执行 API 和 GitHub 前置检查，通过后运行 GitHub 专项，需本人操作 |

也可切换到 `tests/regression` 后运行 `npm run api` 或 `npm test`。不要并发运行。退出码 0 表示全部所选检查通过。任一 API 用例失败、清理失败或异常中止均禁止进入浏览器阶段。修复后重新运行完整命令，不能复用上次的通过结果。

## 首次安装

需要 Windows、Go 1.26、项目 go.mod 指向的本地依赖、Node.js 20 以上、npm、PowerShell 7、Edge、Python 3。确认 `go`、`node`、`npm`、`pwsh` 和 `python` 在 PATH 中。从仓库根目录执行。

```powershell
Set-Location tests/regression
npm ci
$env:PLAYWRIGHT_SKIP_BROWSER_GC = '1'
npx playwright install ffmpeg
python -m pip install openpyxl==3.1.5
npm test
```

脚本使用本机后端 http://127.0.0.1:8000/api/v1/ 和前端 http://localhost:8848/ 。只在允许真实写入的开发库运行。默认账号为仓库 README 所述本地种子管理员，可通过进程环境变量 OWL_USER、OWL_PASSWORD 指定专用测试账号。要求平台管理权限、可切入平台租户、启用滑块验证。不要把真实口令写入仓库。

API 和浏览器分别使用专用设备标识。新设备或验证到期时，手动完成 API 的本机滑块窗口和浏览器登录页验证，分别等待最多 180 秒、150 秒。验证完成后无需再点击。已有可信设备可用 `$env:OWL_HEADLESS='1'` 无头录制，出现验证要求时执行 `Remove-Item Env:OWL_HEADLESS` 恢复可见模式。

## 双因素验证

若真实 API 登录需要 MFA，请在本机回归窗口输入验证器生成的 6 位动态码。窗口等待 4 分钟，不保存动态码。浏览器专项使用虚构数据测试动态码输入与错误反馈、恢复码、返回登录和进入租户选择。不会在浏览器中提交真实验证码或消耗恢复码。常规浏览器回归仍需在登录页手动完成账号要求的二次验证，注意录像隐私。

## GitHub 真实登录专项

在本机启用 GitHub 提供方，确保 http://admin.bitlabs.test 和 http://admin-api.bitlabs.test 指向当前 Launcher 实例。GitHub 回调为后者的 /oauth2/github/callback。先启动前后端，再从仓库根目录执行 `npm --prefix tests/regression run github`。常规 npm test 不会要求外部授权。

1. 先完成同一套 API 门禁，并检查域名入口的提供方列表、授权跳转、回调地址和取消授权。/oauth2 由独立的提供方注册，未纳入 coverage.md 的三文件统计。
2. 新 Edge 窗口先用虚构资料检查关联表单的前端校验和新建确认，完毕后移除模拟。此步骤不创建账号。
3. 真实跳转后由本人在 GitHub 标签页完成登录、二次验证与授权。如果回到 Owl 关联页，确认目标后自行绑定。绑定会保留，不会自动解绑。已有关联的账号可直接进入后台。
   如需自动验证指定账号的密码绑定，在启动命令前设置 `$env:OWL_GITHUB_BIND=$env:OWL_USER`，并事先通过本机环境配置专用 OWL_USER、OWL_PASSWORD。只有目标用户名完全相同才会自动提交。执行后用 `Remove-Item Env:OWL_GITHUB_BIND` 取消。仅在明确同意持久关联的开发账号上启用。若已有绑定，则直接校验当前账号，不会重新绑定。
4. 脚本核对当前用户和后台界面，退出 Owl，再走一次 GitHub 授权，验证直接返回同一账号并退出。每次等待最多 10 分钟。若需再次确认，请在窗口内操作。
5. 查看该轮 report.md、github.log 和 github.webm。首次关联和随后直接登录的结果见 github.log。主页面录制可能包含账号、邮箱及绑定表单，请使用测试身份，勿展示口令。GitHub 独立标签页不录制。关闭独立浏览器后不会保存登录配置供下次使用。

## 查看证据

在项目根目录执行以下命令查看最近一轮的 Markdown 报告。

```powershell
$run = Get-ChildItem tests/regression/runs -Directory | Sort-Object Name -Descending | Select-Object -First 1
Get-Content (Join-Path $run.FullName 'report.md') -Encoding utf8
```

每次单独创建 `runs/<UTC 时间>/`。API 没有通过时不会生成新录像。浏览器运行期间出现的临时 WebM 需要等上下文关闭后才能正常播放。

| 文件 | 内容 |
|---|---|
| report.md、results.json | 分阶段用例、耗时及错误。用例数量包含清理与收尾 |
| api-calls.json | 本机请求方法、路径、HTTP 状态。JSON 另记成功标志、业务码和请求字段名，省略原始口令及令牌 |
| isolated.json | Go 测试包、通过和失败的测试名、内存处理器调用 |
| coverage.md | 三份业务路由文件的静态声明，按方法及路径分为本机已请求、仅隔离、未测。异常请求也计入命中 |
| environment.json、browser-version.txt | Git 基线与运行环境 |
| workflow.webm、PNG | 主页面 1440 × 900 录像、重点截图与失败现场 |

本机测试创建 qa、ui 前缀随机记录，按精确名称或创建返回的标识操作和清理。包括临时用户、角色、组织、租户与代管授权、OAuth 客户端、短信草稿、条款、调度任务等。发布的是随机标识的独立测试条款，仅供测试阅读场景使用。调度只触发新建任务，请求本地公开配置。不要仅凭前缀批量删除。软删除记录、审计、任务执行历史和设备信任可能保留。中断或清理失败应按该轮报告核查。

## 失败排查

1. 如果只看到 API 结果或报告中注明禁止启动，先查看 report.md 第一条失败用例。Go 阶段检查 isolated.json 的 failed，编译或依赖问题在仓库根目录按下方命令复现。
2. 如果提示 HTTP 返回非 JSON，检查本机服务、请求路径与租户上下文。注册需要明确的租户编码。不要关闭验证或权限检查。
3. 如果登录页停在滑块处，请在窗口中完成验证。超时后重新执行原命令。录制组件缺失时在 tests/regression 再次执行 `npx playwright install ffmpeg`。
4. 若浏览器用例失败，核对同一轮的失败截图、录像与 report.md。目录中可能还有弹出页的小型 WebM，主录像固定为 workflow.webm。
5. 按项已读必须提交非空正整数列表，全部已读走 read-all。空列表及混合非法输入的写入保护在内存库中用已有未读消息验证。

## 分层与维护

- run.mjs 负责阶段门禁和报告。isolated.mjs 运行 Go 隔离回归，包含身份、租户、OAuth、通知和短信测试。Go 测试失败时可在仓库根目录用 `go test -v -count=1 -run "TestPendingAccountHandlers|TestDeliveredNotificationCannotRetry|TestInboxExplicitSelection|TestSMSLocalLifecycle" ./app/handle/v1 ./app/notification/handle/v1 ./app-sms/handle/v1` 复现指定的处理器测试。
- api.mjs、extended.mjs 和 client.mjs 负责本机接口、业务断言及数据清理。sheet.py 生成混合导入工作簿，slide.ps1 提供人工验证窗口。
- browser.mjs 逐一检查平台租户菜单的目标控件和页面错误，另测增删改查、文件导入导出、工具、租户、任务时间预览及退出。新增菜单时一起增加页面断言。
- 第三方账号匹配、绑定与新建、广播、全部已读、待办、短信服务商与通道等使用 Go 处理器和内存 SQLite。它们验证业务状态变化，不证明部署环境的鉴权和网络链路。不会向真实号码发送短信、向真实成员广播、批量下线或清理已有任务。
- coverage.mjs 对照 app/route/api.go、app/notification/route/api.go、app-sms/route/api.go 的直接路由声明。框架路由、部分 OAuth 协议端点和回调不在这个分母中。页面可打开和路径命中都不等于覆盖全部业务分支。

测试设备标识、node_modules 和 runs 已由本目录的 .gitignore 忽略。录像、截图及运行记录可能包含内部数据，只在授权范围内保存和使用。
