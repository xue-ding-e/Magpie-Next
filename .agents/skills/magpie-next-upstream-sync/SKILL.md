---
name: magpie-next-upstream-sync
description: 在 xue-ding-e/Magpie-Next 跟踪 yetone/magpie 源码。用户说“只查版本”“检查上游”“同步上游”“跟进官方”“处理上游冲突”“接手更新”“修复发包”时使用。也适用于判断单项修复应从上游移植还是保留 Next 差异。客户端检查更新和单独安装使用发布手册的对应章节。
---

# Magpie Next 上游维护

从[发布手册](../../../docs/upstream-tracking.md)和[项目约定](../../../AGENTS.md)开始。以本仓 `origin/main` 上的脚本为准。上游提供源码，Next 管理自己的产品行为、安装更新、工作流和这份项目技能。

## 根据用户用语选择范围

- “只查版本”“检查上游”“预演上游”核对官方最新标签、已吸收的基线、待处理批次、工作流和冲突清单。可以获取本地 Git 对象，不推送、不触发工作流。
- “同步上游”“跟进官方”“接手更新”沿用已有批次，按请求范围执行预演、集成、验证和交付。“处理上游冲突”直接接手阻塞批次，处理可判断的冲突，完成本地验证。涉及远端发布、安装或清理时遵循用户指定的交付范围。明确说“仅方案”“先本地修好”“不要发布”“免测”时服从这次的限制。
- “修复发包”从失败的候选或主线运行接手，核对 SHA 和 attempt。已经进入 main 的批次先处理缺失的验证、派发和制品。
- 单项 Bug 先对比已发布 Next、固定官方批次和官方新实现。用真实输入写本地失败用例，验证官方实现是否覆盖故障，再决定移植或单独修复。部分移植不推进完整基线。

## 锁定三方输入

1. 核对 `git status --short --branch`、`git worktree list`、`git remote -v` 及完整克隆状态。确认 `origin` 为 `xue-ding-e/Magpie-Next`，`upstream` 为 `yetone/magpie`。获取 `origin/main` 和官方引用，保留其他会话的改动和工作树。
2. `git show origin/main:build/next-upstream.json` 给出**上次完整官方基线**。以当前社区父提交和本批官方 SHA 配对。查询 `git ls-remote --refs origin 'refs/heads/sync/*'`。优先使用唯一的 `sync/pin-<tag>-<sha>`，起点可以早于当前 main。多个 pin、标签移动、历史分叉先核对来源。没有 pin 才按指定版本或最高数字标签选目标。不要跳过待处理的批次。`git ls-remote --refs --tags` 可能返回附注标签对象。抓取后用 `git rev-parse --verify 'FETCH_HEAD^{commit}'` 解析真实提交，再核对 tree 和 pin。记录本次请求的最新截止标签。若已有 pin 落后，先完成并回收它，再单独处理截止标签。
3. 在最新社区父提交的干净独立工作树运行 `python -I -B -X utf8 build/next-upstream.py preview`。显式版本追加 `--tag v0.1.N`。检查输出中的状态和原因。`manual review` 即使退出码为零也表示有阻塞。只查时到此为止。GitHub 定时预演、集成和验证回调使用[已有工作流](../../../.github/workflows/next-upstream.yml)，不另建本机定时任务。

## 接手和解冲突

1. 按发布手册第 2 节使用 `prepare` 恢复。若已有交接记录，先核对父提交、基线、目标、工作树和未解索引。沿用同批已解决结果，不重复铺入补丁。需要交接时在 Git 公共目录的 `next-maintenance/<parent>-<target>/` 留下工作树路径、三个 SHA、运行编号、已完成组件、待决项和下一步检查。不要提交本机路径、请求正文或凭据。
2. `git ls-files -u` 查看待解路径。逐项比较 `:1:` 上次官方、`:2:` 当前 Next、`:3:` 本批官方，结合 `git diff <base> <target> -- <path>` 判断改名、删除和新增。官方新接口承接 Next 仍在用的行为。官方等价实现通过 Next 回归后才撤掉重复实现。依赖和生成物从已审查的输入重建。逐路径暂存，保留其他功能的注释和测试。
3. 重点核对固定 Next 更新源与完整性验证、脱敏开关及本地词库、账号编辑器、重置及额度优先、Codex 529 等待、原生思考模式与会话保护。结合[子系统索引](../../../docs/subsystems/README.md)检查调用链。检查全部工作流、构建、代理规则和技能变更，不能让候选自行替换验证规则。反复冲突的 Next 行为优先放到独立文件，只保留必要调用点。
4. 按功能找新调用点。上游把 `app.js` 拆成惰性模块后，检查旧逻辑是否仍在实际加载的文件里。预览路由不得推进重置优先队列，过载重试须兼顾服务端等待和模型退避。导入要分别验证可用凭据的工作区与刷新后返回的身份。
5. 根据源码、历史和行为测试能判断的冲突直接解决。仅对确实互斥的产品取舍、不可逆操作或缺少权限留下具体问题、证据与恢复位置。复核 `git ls-files -u` 为空、`git diff --cached --check`、缺失的上游文件和最终 UI 清单。整批完成才记录官方标签、提交和树。

## 验证和交付

- 在候选提交上执行 `python -I -B -X utf8 build/next-upstream.py audit --tag v0.1.N`。它核对 Git 中的官方来源、递归 UI 清单、意外缺失文件和 Next 引入的空白错误。检查上游样本自身的空白时，先用 blob 验明来源，保留完整 SSE 分隔行和生成物。只有已复核的两个 Amp 启动脚本允许缺失，内容变化需重审。对 `Next-only UI tests` 逐项复验。用 `git log --diff-filter=D <官方提交> -- <路径>` 检查曾被官方删除的旧文件，核对替代页面、接口和覆盖范围后移植仍有价值的断言。
- 人工候选也要按最近公开 Release 运行手册中的打包影响预检。识别所有新增路径和模式，补准入测试。`publish=false` 的验证不能证明主线的自动发布分类会通过。遇到 UI 分片失败，取同一 SHA 的 `diagnostics.json` 和各片 `spec.log`。分别看 `files` 中的断言失败和 `noSummary` 中的加载失败，文件缺报或分片不全时保持失败。先核对测试使用的模块、函数签名、状态接口和桌面事件注册是否与发布程序一致，保留所有断言。
- 先对齐候选要求的 Go 工具链和缓存，Windows 令 `TEMP`、`TMP`、`GOTMPDIR` 指向同一个私有临时目录。重放更新夹具时，出现真实发布版本或公网请求就检查隔离配置并修正。检查上游拆出的页面模块及新增语言，运行词典完整性、导航超时和双浏览器用例。Windows 包验证与独立平台、全量 UI 分片分别报告。
- 同步涉及客户端目录探测时，重放 Windows 的 `^Test(Dsh|KeepDsh)` 整组、会话和库的目录测试。先查未安装状态、长目录、设置变化和多根目录并发，再优化分配，保留上游性能上限。长路径检出失败要核对缺失清单；在任务副本开启 `core.longpaths`。Go 工作树构建可能没有版本戳，核对发布身份时用含 `.git` 目录的干净副本和 `go version -m`。
- 对照固定官方提交用 `git diff --no-renames --diff-filter=A --name-only <官方提交> HEAD -- '*_test.go'` 盘点独有 Go 测试。核对当前系统和标签下的 `go list` 结果，用 `go test -json -count=1` 按包和测试名区分通过、跳过与缺报。排除 `TestMain(m *testing.M)` 这类包初始化入口。Node.js 或浏览器用例应走真实的登录归并、弹层确认、手机和侧栏操作，使用合成凭据与本地接口。
- 主线的 Linux、macOS 和竞态检查可能比 Windows 晚结束。按失败用例核对本仓与新上游，尤其是独有包的 `testenv.Main`、独立 HTTP 传输的 `netguard.Dial`、Makefile 的桌面与 CLI 标签、样式生成样本。先复现，再修正并用原断言复验。换页或重载时核对控件是否搬到了侧栏或新标签页，等待请求完成后再回收页面。
- 用户指定的内网机可按本机 `lan-cicd` 与 `xenterm` 技能补充 Linux 验证，联网准备工具和公开依赖后用隔离作业验证。仓库不记录私人连接配置。正式 Windows 验证和发布仍交给 Actions。

按手册第 3 至 5 节隔离本机验证。同步工具改动跑 `python -I -B -X utf8 build/next-upstream_test.py` 和 `python -I -B -X utf8 build/next-package-impact_test.py`。候选保持单父历史。获授权的自动集成走 GitHub 的 `integrate`，人工候选走 `codex/` 分支的 Windows 验证，绑定 `publish=false` 和完整 `expected_sha`。验证后回读远端 main，父提交变化时保留已解结果，在新父上重建并复验。只普通快进。保留已发布的本地提交顺序，上一批正式版验收后再发布下一批。报告固定范围、冲突及处理、验证、交付状态和未完成项。需要正式发布时核对版本、指向、两份程序与校验值、更新源和实际发布状态。
