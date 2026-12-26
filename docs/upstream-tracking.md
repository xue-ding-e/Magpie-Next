# Magpie Next 上游同步与 Windows 发版手册

Magpie Next 的发布仓库是 [xue-ding-e/Magpie-Next](https://github.com/xue-ding-e/Magpie-Next)，上游是 [yetone/magpie](https://github.com/yetone/magpie)。本手册以 Windows x64 稳定版为发版目标，也可以直接交给维护代理执行。仓库的 [AGENTS.md](../AGENTS.md) 和 [代码标准](code-standards.md) 仍适用于源码修改。

## 维护代理的工作范围

- 每批固定一个官方标签、完整 commit 和 tree。同一时间只处理一个目标。已有批次时，定时运行和手动重试都沿用它。
- 本机只验证当前操作系统。Windows 跑 Windows 编译和原生检查，Linux 跑 Linux 检查，macOS 跑 macOS 检查。运行代理无需模拟、跨编译或手工复测另外两个平台。Windows 发布包由 GitHub 的 Windows runner 产出。
- GitHub Actions 的 [Windows 发布工作流](../.github/workflows/next-windows-package.yml) 要求同一提交的 Windows 原生验证、关键界面的 Chromium 和 WebKit 用例、更新安装验证及产物校验全部通过。[Go 平台验证](../.github/workflows/test.yml) 的 Linux、macOS 和 CLI 作业与 [完整 UI 分片](../.github/workflows/test-ui.yml) 在 main 上各自运行并报告结果。调整门禁时同步更新本手册。
- 在独立 worktree 操作，保留别人的分支、暂存区和测试记录。Git 历史保持线性，禁止 git merge、会隐式合并的 git pull、改写远端历史和强推。

## 仓库与分支的归属

`origin` 指向我们自行开发和发布的 `xue-ding-e/Magpie-Next`，长期开发分支为 `main`。`upstream` 跟踪 `yetone/magpie` 的上游引用，后续持续从中选择更新并按本手册接入 Next。上游引用由 fetch 更新。每批先固定审查截止的 SHA，再保留 Next 的自有功能和修复。清理我们的开发分支时，删除范围限于 origin 和本地的临时分支。

临时分支和 worktree 在完成交付后清理。删除前检查提交、暂存区、未暂存修改、未跟踪文件和需要保留的忽略文件。改动曾被重放或移植时，比较实际内容和调用点，核实已经交付或被更新实现取代。尚未完成的内容先找到该工作目录下的相关对话，通知原作者完成并 commit，取得交接后再清理。仍有价值的工作先线性接入 main，已由后续实现取代的草稿确认替代关系后删除。工作交付后关闭过时 PR，移除其远端分支、本地分支和 worktree，最后 fetch --prune 并回读剩余引用。主工作目录继续承载 main。

本手册中的验证步骤适用于相应的发布验收。每批同时遵循用户指定的交付范围。用户明确要求免测、push 触发 CI 后直接构建并替换本地程序时，按该范围执行，记录实际完成的构建和安装核对。需要确认正式 Release 时，再跟踪相应运行及制品。

## 1. 固定上游和 Next 主线

在本项目说“预演上游”“同步上游”“处理上游冲突”或“接手更新”，代理从[项目技能](../.agents/skills/magpie-next-upstream-sync/SKILL.md)选择相应步骤。本机按需接手，定时任务由 GitHub Actions 运行。预演的 `manual review` 即使显示运行成功，仍需处理冲突或控制文件。

Next 在 `main` 上按下表调度上游同步。Actions 的 cron 使用 UTC。[上游跟踪工作流](../.github/workflows/next-upstream.yml)

| 北京时间（UTC+8） | cron（UTC） | 动作 |
| --- | --- | --- |
| 每天 02:17、08:17、14:17、20:17 | `17 */6 * * *` | `preview` 计算候选，在运行摘要列出已同步、干净候选或需要人工审查的路径。只读远端。 |
| 每周一 11:47 | `47 3 * * 1` | `integrate` 固定一个批次并尝试集成。已有批次时从它继续。 |

在 Actions 的 **Track official Magpie releases → Run workflow** 选择 `main`，可手动运行 `mode=preview`（默认）或 `mode=integrate`。没有待处理批次时，`tag` 可指定官方 `v0.1.N`，留空则按整数 `N` 取最大标签。

脚本从当前 Next main 的 `build/next-upstream.json` 读取上次完整同步的 `tag`、`commit`、`tree`，重新从官方取该标签并比对两个对象。目标等于已记录的官方 commit 或是其祖先时，摘要显示 `current`。向前集成要求已记录的 commit 是目标的祖先，标签改指或历史分叉时停止。[基线记录](../build/next-upstream.json) · [同步脚本](../build/next-upstream.py)

首次集成新目标时，脚本在 origin 创建 `sync/pin-<官方标签>-<完整官方commit>`。分支名固定官方目标，分支尖端记录启动批次时的 Next main。后续运行优先读取这个 pin，核对其尖端仍是 main 的祖先，并重新解析官方标签。多个 pin、输入标签与 pin 不符、或官方 SHA 变化都需要人工核对。

人工开批或接手时，在仓库根目录核对 remote 和待处理的 pin，缺少 upstream 时再添加。

~~~sh
if ! git remote get-url upstream > /dev/null 2>&1; then
  git remote add upstream https://github.com/yetone/magpie
fi
git remote -v
git fetch --no-tags origin refs/heads/main:refs/remotes/origin/main
git ls-remote --refs origin 'refs/heads/sync/pin-*'
git ls-remote --refs --tags upstream 'refs/tags/v0.1.*'
~~~

已有 pin 时从分支名解析固定输入。没有 pin 时，先用 `preview` 确认要接手的官方标签和提交，填入环境变量。附注标签的引用值可以是标签对象，须用 `^{commit}` 解引用。整个批次都使用这份输入。

~~~bash
set -euo pipefail
MAIN_SHA=$(git rev-parse --verify 'origin/main^{commit}')
pins=$(git ls-remote --refs origin 'refs/heads/sync/pin-*')
if [[ -n "$pins" ]]; then
  [[ "$pins" != *$'\n'* ]]
  read -r pin_main pin_ref <<< "$pins"
  [[ "$pin_ref" =~ ^refs/heads/sync/pin-(v0\.1\.[0-9]+)-([0-9a-f]{40})$ ]]
  UPSTREAM_TAG=${BASH_REMATCH[1]}
  UPSTREAM_SHA=${BASH_REMATCH[2]}
  git merge-base --is-ancestor "$pin_main" "$MAIN_SHA"
fi
[[ "${UPSTREAM_TAG:?set the reviewed official tag}" =~ ^v0\.1\.[0-9]+$ ]]
[[ "${UPSTREAM_SHA:?set the peeled commit}" =~ ^[0-9a-f]{40}$ ]]
git fetch --no-tags upstream "refs/tags/$UPSTREAM_TAG"
test "$(git rev-parse --verify 'FETCH_HEAD^{commit}')" = "$UPSTREAM_SHA"
UPSTREAM_TREE=$(git rev-parse --verify "$UPSTREAM_SHA^{tree}")
printf '%s\n' "$UPSTREAM_TAG" "$UPSTREAM_SHA" "$UPSTREAM_TREE" "$MAIN_SHA"
~~~

预演会在同一份摘要里报告冲突路径和需要审查的控制文件。Actions 的 `manual review` 警告意味着有人需要接手。有 pin 时，预演另报最新官方标签。记录本次要求的截止标签，完成并回收旧批次后再开新批次。若预演、构建和发布期间又有新提交，下一批使用新的固定输入。

从 `git show "$MAIN_SHA:build/next-upstream.json"` 取上一轮完整基线。首次引入该文件的批次可从前一份完整快照提交说明取 `Upstream-Commit` 和 `Upstream-Tree`。比较两次官方 commit，检查改动路径、调用点和已有测试。用 `git diff --diff-filter=D --name-only <官方SHA> <候选SHA>` 列出候选中缺失的上游文件，逐项说明原因。

先检查更新是否已被 Next 或上游其他实现覆盖。保留 Next 的本地词库及屏蔽优先级、账号编辑器、更新源和完整性校验、发布工作流，以及 main 上尚无上游等价实现的修复。曾有整树替换丢失 pii.FindContext 和脱敏 15 秒上限的事故。继续保留 [上游能力检查](../.github/workflows/upstream-alignment.yml)，并用实际回归确认行为。

推送前还要比较本机和远端主线。另一个会话可能已将新功能交付到本机 `main`，远端暂时不变。核对这些提交的归属和发布范围。需要保留时，按它们在本机的原顺序作为前置提交，用新的独立工作树重放同步提交。用 `git range-diff` 或稳定补丁 ID 核对重放结果，复核两组改动触及的同一文件。旧候选不能证明新组合通过验证。为新 SHA 重新派发验证，再普通快进。

## 2. 生成单父候选

**自动集成**使用 `git merge-tree --write-tree`，显式以上一次官方 commit 作共同基线，把当前 Next main 和固定的官方目标做三方合并。干净时，脚本在结果树写入新的基线记录，创建只以当前 Next main 为父的候选提交，提交说明含 `Official-Commit` 和 `Official-Tree`。候选分支为 `sync/upstream-<官方标签>-<本次Next父提交前12位>`。

**人工接手**从运行摘要的 `manual review` 和第 1 节的固定目标开始。文本或树冲突、UI 测试清单为空或存在嵌套测试文件，都会转人工。若合成结果相对 Next main 改动 `.github/`、`build/` 下的文件，或改动根目录的 `.gitmodules`、`.gitattributes`、`Makefile`、`Dockerfile`，也需人工审查。`integrate` 在此处以失败结束，保留 pin 和原 main，可能尚无候选分支。按摘要逐项审查三方差异，沿用同一标签、commit 和 tree。

下面的 Git Bash 命令沿用第 1 节的变量。为人工候选选一个空的 worktree 路径和新分支。

~~~bash
set -euo pipefail
CANDIDATE_DIR=../magpie-next-candidate
CANDIDATE_BRANCH="codex/next-$UPSTREAM_TAG"
~~~

**接手已有 pin**时，从最新的 Next main 创建独立干净工作树。先核实当前 main 和 pin 起点的关系。用 main 上的脚本重建预演使用的同一棵三方树。以下命令只改本地工作树和索引，不推送、发包或移动远端 pin。未固定批次时要显式传入已核实的官方标签。

~~~bash
BASE_SHA=$(git show "$MAIN_SHA:build/next-upstream.json" | jq -er .commit)
git merge-base --is-ancestor "$BASE_SHA" "$UPSTREAM_SHA"
git worktree add -b "$CANDIDATE_BRANCH" "$CANDIDATE_DIR" "$MAIN_SHA"
git diff --name-status "$BASE_SHA" "$UPSTREAM_SHA"
(cd "$CANDIDATE_DIR" && python -I -B -X utf8 build/next-upstream.py prepare --tag "$UPSTREAM_TAG")
git -C "$CANDIDATE_DIR" ls-files -u
git -C "$CANDIDATE_DIR" diff --cached --stat
~~~

`prepare` 仅接受独立、干净且 HEAD 与远端 main 一致的工作树。非冲突改动已暂存。冲突文件在工作区保留 Git 的冲突标记，索引的 1、2、3 阶段依次是上次完整官方基线、当前社区父提交和本批官方版本。增删冲突可能缺少其中一侧。恢复后直接从 `git ls-files -u` 续做，保留已解路径。对比完整差异，审查控制文件后再执行候选脚本。除发布控制外，`.agents/`、`.codex/` 和各层的 `AGENTS.md`、`CLAUDE.md` 变更也会转人工确认。工具不会替维护者推进基线，解决后按下方步骤记录最终树的清单和官方来源。

**人工首次引入完整基线**时，可以先从第 1 节固定的官方树制作快照。以下命令在独立工作树中把 Next main 设为快照的唯一父提交，提交说明记录官方仓库、commit 和 tree。

~~~bash
git worktree add --detach "$CANDIDATE_DIR" "$MAIN_SHA"
SNAPSHOT_SHA=$(git -C "$CANDIDATE_DIR" commit-tree "$UPSTREAM_TREE" -p "$MAIN_SHA" \
  -m "chore(upstream): 同步原版至 $UPSTREAM_TAG" \
  -m "Upstream-Repository: https://github.com/yetone/magpie
Upstream-Commit: $UPSTREAM_SHA
Upstream-Tree: $UPSTREAM_TREE")
git -C "$CANDIDATE_DIR" switch -c "$CANDIDATE_BRANCH" "$SNAPSHOT_SHA"
test "$(git -C "$CANDIDATE_DIR" rev-parse 'HEAD^{tree}')" = "$UPSTREAM_TREE"
test "$(git -C "$CANDIDATE_DIR" rev-parse HEAD^)" = "$MAIN_SHA"
~~~

使用纯上游快照时，比较上一轮官方基线和本次固定的 Next main，把仍需保留的下游改动移植到快照上。Next 改动作为快照的直接子提交，浏览器工作流据此识别独立的桌面截图基准。

两种人工候选都要核对最终的调用路径、可执行文件模式、嵌入资源和完整测试清单。在 `build/next-upstream.json` 填入已验证的官方 `tag`、`commit`、`tree`，按最终 Next 树中 `internal/gui/tests/*.test.cjs` 的实际文件数填写 `ui_tests`，再检查此次提交的文件清单。

~~~bash
cd "$CANDIDATE_DIR"
git status --short
# 把下面的文件名换成本轮审查过的实际路径
git add -- build/next-upstream.json path/to/reviewed-file
git diff --cached --check
git diff --cached --stat
git commit -m 'chore(next): 保留 Next 改动并更新发版基线'
~~~

**只同步部分上游改动**时，从已核对的 Next 基线开始，只应用选中的提交或文件级补丁。记录选入和待审查的提交。`tag`、`commit`、`tree` 继续指向最近一次完整同步，增删 UI 测试文件时单独更新 `ui_tests`。

推送前确认每条新增提交只有一个父提交，且远端 main 仍是祖先。git merge-base 仅用于查询祖先关系。

~~~bash
set -euo pipefail
CANDIDATE_SHA=$(git rev-parse --verify 'HEAD^{commit}')
python -I -B -X utf8 build/next-upstream.py audit --tag "$UPSTREAM_TAG"
git diff --check "$UPSTREAM_SHA" "$CANDIDATE_SHA"
git log --format='%H %P %s' "$MAIN_SHA..$CANDIDATE_SHA"
git merge-base --is-ancestor "$MAIN_SHA" "$CANDIDATE_SHA"
test -z "$(git rev-list --merges "$MAIN_SHA..$CANDIDATE_SHA")"
test "$(git ls-remote origin refs/heads/main | cut -f1)" = "$MAIN_SHA"
~~~

祖先查询需退出 0，新增合并提交列表应为空。远端 main 已变化时，用同一官方目标和新的 Next 父提交重建候选，按新 SHA 验证。

### 提交后核对来源和实际发包差异

`audit` 只读已提交的 HEAD，解析并比对官方标签、commit、tree，核对平铺和递归测试清单及官方文件缺失。Next 不接入会更换宿主机系统 Go、安装系统依赖及修改 Shell 配置的 Amp 环境入口 `.agents/setup` 和 `.agents/resume`。这两项仅允许已审查的原始 blob，任何变动都需重新审查。保留官方样本与生成物的字节。父提交上的 `git diff --check` 若只报官方自带的格式，逐项比对其完整文件与官方 blob，另查相对官方的所有 Next 变动，不全局关闭空白检查。

人工派发验证跳过公开版差异分类。快进前在已审查且已提交的候选上另外执行下列只读预检。它从 GitHub 的 Latest 取实际比较基准。若遇未识别路径，检查嵌入声明、生成器、文件模式和脚本职责，收窄到已检查的文件，并给 `build/next-package-impact_test.py` 增加正例与拒绝相邻路径的反例。

~~~sh
python -I -B -X utf8 -c "import runpy; m=runpy.run_path('build/next-upstream.py'); print(m['impact'](m['oid']('rev-parse','HEAD')))"
~~~

## 3. 本机验证

Go 版本以候选 `go.mod` 为准，完整 UI 工作流固定 Node 26.13.0，浏览器依赖清单固定 Playwright 1.65.0。[Go 模块](../go.mod) · [UI 工作流](../.github/workflows/test-ui.yml) · [浏览器依赖](../.github/ui-preview/package.json)

用户指定内网打包机时，可按 `lan-cicd` 与 `xenterm` 核实直连目标，准备已固定的工具链、公开模块和镜像，再由禁网、限额的隔离环境进行 Linux 验证。只传已审查的提交和构建输入。核对归档、产物及传输后的哈希。Windows 原生验证与发布仍走 GitHub Actions。

测试前记录源码 SHA 和树，使用临时 HOME、配置和状态目录。Windows 同时隔离 USERPROFILE、APPDATA、LOCALAPPDATA 和 TEMP。Go 缓存路径先通过 `go env` 取得再注入测试进程。Windows 上用同一个私有目录设置 `TEMP`、`TMP` 和 `GOTMPDIR`，否则 `t.TempDir` 可能落在更新测试认可的临时目录之外。需要切换 Go 小版本时，核对 `go env GOROOT GOVERSION` 及实际编译器，避免从旧环境继承 `GOROOT`。带真实桌面焦点、遮挡或 WebView2 重启的测试需要对应环境，记录它实际执行的子用例及结果。

更新出现新构建规则、网络限制或样式清单时，在候选上运行 `TestEveryBuildIsLean`、`TestInitLeavesLazyTables`、`TestClaudeRunSettingVariants`、`TestEveryDialAsksHold`、`TestEveryPackageStaysOffTheNetwork`、`TestGitHubMetadataDialHonorsHold`、`TestDownloadSlowSite` 和 `TestWallFixture`。新增独立包用仓库的 `testenv.Main`，自建传输用 `netguard.Dial`。更改壁纸覆盖层后，仅用 `UPDATE=1` 执行 `TestWallFixture` 重建样本，清除该变量，检查差异后复跑。模拟旧站点下载用隔离的 `http://*.invalid`，不改公开源规则。

启动分配检查沿用根包 `TestInitLeavesLazyTables` 的原始上限。遇到接近上限的偶发失败，按不同并行配置重复启动独立测试进程，记录峰值并定位包初始化时生成的固定数据。调整后验证 Claude 各入口的设置、Windows 和 WSL 的路径保护，以及应用名与人名的脱敏区别。Windows 的 `run_exact` 也执行这几组检查。

候选的 Windows `run_exact` 会核对用例名称和顶层 PASS 记录。被跳过、目标更名和缺少运行时都需要处理。插件登录回调测试用 Node.js 和内存存储运行生产回调及 `settle`，全程只用合成凭据。界面用例在模型设置子页面完成后再保存外层账号，按页面布局从手机顶部或平板侧栏操作。

Windows 下同步涉及 DSH 时，运行 `go test -count=1 -run '^Test(Dsh|KeepDsh|Dsbot)' ./internal/agent ./internal/library ./internal/sessions`，检查未安装时的分配上限、自定义目录、DS Bot 独立目录和位置变化。构建目录过深时，在任务副本检查长路径是否完整。Go 的工作树构建可能没有 `vcs.revision`，核对发布身份要检查包含 `.git` 目录的源码副本或正式制品。

| 代理当前环境 | 本机做的事 |
| --- | --- |
| Windows | 本机 go vet、受影响 Go 测试、Windows 包编译和对应原生检查。UI 改动跑受影响的 Chromium 与 WebKit 用例。需要图形会话的重启绘制用例在受控的交互桌面运行。 |
| Linux | 验证受影响的 Linux 包和功能。涉及原生 GUI 时按工作流安装 GTK 3 和 WebKitGTK 4.1，使用 gtk3 标签。无图形环境可跑 nogui 范围，记录原生 GUI 尚待哪项检查。 |
| macOS | 验证受影响的 macOS 包和功能。涉及原生 GUI 时使用本机工具链和 WebKit。需要真实桌面时使用受控的交互会话。 |

完整 UI 清单按最终候选的文件计数。分片器从 `build/next-upstream.json` 的 `ui_tests` 读取预期总数，核对平铺清单和递归清单一致，再按文件名排序、按序号取模分到 24 片。工作流最多同时跑 4 片，每片文件并发数为 2。每片的测试步骤仍限 165 分钟。`coverage` 汇总同一源码和截图基准的报告，核对各片成功、互不重叠且覆盖全部文件。[分片器](../build/ui-test-shard.mjs) · [完整 UI 工作流](../.github/workflows/test-ui.yml)

当长分片频繁接近运行上限时，先检查每个文件的事件耗时和中断位置。7746 的第 0、2 片在 165 分钟被中断，分别缺少 24 和 4 份文件摘要。分片总数从 12 翻倍后，原第 `i` 片分为 `i` 和 `i + 12` 两片，仍由同一套断言核验。修改分片数量时同时维护工作流矩阵和分片器的 `SHARDS`，运行 `node --test --test-concurrency=1 build/ui-test-shard.test.mjs`。Windows 上临时 Git 仓库需要能核对文件所有权的目录，优先使用本机 NTFS 临时目录。

以 UI 和词库改动为例，在已隔离的当前平台执行以下用例。首条 Node 命令可单独核对文件总数，无需浏览器。Windows 的更新安装和回滚用例使用临时二进制与合成服务。

~~~sh
go test -count=1 ./internal/gui -run 'TestCoreScriptBudget|TestLocalDictionary'
go test -count=1 ./internal/localdictionary ./internal/redact
go test -count=1 ./internal/gateway ./internal/backup -run 'TestLocalDictionary'
node --input-type=module -e "import { discoverInventory } from './build/ui-test-shard.mjs'; console.log((await discoverInventory('.')).length)"
node --test --test-concurrency=1 build/ui-test-shard.test.mjs
~~~

~~~powershell
# Windows x64 原生发布管道夹具。在隔离的 PowerShell 子进程内执行。
go test -mod=readonly -tags 'nogui,next' -count=1 -list '^TestNextNativeUpdatePipeline$' ./internal/update
go test -mod=readonly -tags 'nogui,next' -count=1 -run '^TestNext' ./internal/update
go test -mod=readonly -tags 'nogui,next' -count=1 ./internal/update/nextrelease
~~~

Windows 本机浏览器示例。安装前读仓库声明的版本，将 `BASE_REF` 设为已核对的独立提交。源码等于抓取的 main，或其父提交带有匹配树对象的上游快照说明时，CI 选源码的第一父提交。其他候选使用该次抓取的 main SHA。命令使用 Chromium 和 WebKit 两个引擎，保留真实点击、拖动和原始布局断言。

~~~powershell
npm install --prefix .github/ui-preview --ignore-scripts --no-audit --no-fund --package-lock=false
& .github/ui-preview/node_modules/.bin/playwright.cmd install chromium webkit
$env:NODE_PATH = (Resolve-Path .github/ui-preview/node_modules).Path
$env:BASE_REF = '填入独立截图基准的完整SHA'
node --test --test-concurrency=2 internal/gui/tests/local-dictionary.test.cjs internal/gui/tests/surface-resize.test.cjs internal/gui/tests/account-models.test.cjs internal/gui/tests/mobile-web.test.cjs
~~~

本地试构建从同一份基线记录取版本前缀，加 `-next.local` 后缀。

~~~powershell
$upstreamTag = (Get-Content -LiteralPath build/next-upstream.json -Raw | ConvertFrom-Json).tag
if ($upstreamTag -cnotmatch '^v0\.1\.(0|[1-9][0-9]*)$') { throw 'Invalid upstream tag' }
$localVersion = "$($upstreamTag.Substring(1))-next.local"
$taskBuild = Join-Path ([System.IO.Path]::GetTempPath()) ('magpie-next-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path $taskBuild | Out-Null
go build -mod=readonly -trimpath -tags 'production,next,grpcnotrace' -ldflags "-s -w -X main.version=$localVersion -H windowsgui" -o (Join-Path $taskBuild 'Magpie-Next.exe') .
if ($LASTEXITCODE -ne 0) { throw 'Desktop build failed' }
go build -mod=readonly -trimpath -tags 'nogui,next,grpcnotrace' -ldflags "-s -w -X main.version=$localVersion" -o (Join-Path $taskBuild 'magpie-next-cli.exe') .
if ($LASTEXITCODE -ne 0) { throw 'CLI build failed' }
& (Join-Path $taskBuild 'magpie-next-cli.exe') --version
~~~

正式 Windows 工作流另用 `go-winres` 写入版本资源，运行 `build/conpty` 并以 `conptypair` 标签编入配套文件。涉及词库和账号编辑器的界面验收包括白名单与屏蔽词重叠时只保留白名单片段、保存后重启仍可读回、两种编辑器均可拖动和键盘缩放，以及中文账号三项限额在 420px 下同排。任何平台跳过、异常或合成测试的边界都应写入批次记录。

## 4. 推候选并触发 CI/CD

### 自动批次的快进与发布

干净候选先与最近一次公开 Next Release 的源码比较。脚本核对 `next-<SHA前12位>` 标签、对应 commit 及其与 main 的祖先关系，按实际文件差异判断是否需要公开发版。遇到未识别的路径或文件模式，集成作业报错，保留 pin 供审查。[打包影响分类](../build/next-package-impact.py)

1. `integrate` 推送候选到 `sync/upstream-…`，显式派发 `next-windows-package.yml`，传 `publish=false` 和 `expected_sha=<候选完整SHA>`。同一候选已有匹配运行时可复用。
2. 候选打包成功后，`workflow_run` 回调从最新 main 进入 `finish`，依原 pin 重算候选。脚本回读 Actions，核对运行 ID、本仓库的 Windows 包工作流 ID 和路径、候选分支及完整 SHA。运行标题须为 `Next Windows validate <候选完整SHA>`，事件须为 `workflow_dispatch`、状态为 `completed/success`，并且该运行有未过期的 `magpie-next-windows-<候选完整SHA>` 制品。重试 `integrate` 也能接续已成功的验证。
3. 推送前再次回读 origin 候选和 main。两者仍分别指向已验证候选及其唯一父提交，才普通快进 main。若验证期间 main 前进，旧回调会失效。重新对同一 pin 运行 `integrate`，在新的 main 上生成并验证候选。
4. 机器人用 `GITHUB_TOKEN` 推 main 后，脚本显式派发 main 的 `next-windows-package.yml`、`test.yml`、`test-ui.yml`、`upstream-alignment.yml`，逐项回读分支和 SHA 对应的运行。Windows 包带新的 main SHA 作 `expected_sha`。`publish` 取快进前按当时公开版本重新计算的分类结果。有产品输入差异时传 `true`，其他已识别改动传 `false`，只验证打包。后三项在 main 独立运行。

若派发中断，pin 留到能查齐四条运行。对同一标签重跑 `integrate`，脚本从 main 的第一父历史找出实际快进的 SHA，再验原候选打包。main 仍在该 SHA 时复用已有运行、补派缺项。若 main 已前进，每一项须能查到原 SHA 的运行或当前后继 main 普通 `push` 触发的运行，缺项时保留 pin。正式发布结果按第 5 节另行核对。

### 人工候选验证与发布

有仓库写入权限和本批次发布授权的维护者，使用新候选分支进行普通推送。执行前检查有效的 pre-push 钩子及 remote，执行后用 ls-remote 核对远端的完整 SHA。

~~~bash
set -euo pipefail
NEXT_REPO=xue-ding-e/Magpie-Next
git push origin "$CANDIDATE_SHA:refs/heads/$CANDIDATE_BRANCH"
test "$(git ls-remote origin "refs/heads/$CANDIDATE_BRANCH" | cut -f1)" = "$CANDIDATE_SHA"
gh workflow run next-windows-package.yml -R "$NEXT_REPO" --ref "$CANDIDATE_BRANCH" -f publish=false -f expected_sha="$CANDIDATE_SHA"
gh run list -R "$NEXT_REPO" --workflow next-windows-package.yml --branch "$CANDIDATE_BRANCH" --commit "$CANDIDATE_SHA"
# 从列表取本次 workflow_dispatch 的 ID，再跟踪该运行
read -r RUN_ID
gh run watch "$RUN_ID" -R "$NEXT_REPO" --exit-status
~~~

也可以在 GitHub Actions 选择 **Next Windows portable package → Run workflow**，选择人工候选分支，填写完整 `expected_sha` 并保持 Publish 关闭。普通候选分支由手动派发启动打包，正式发布仅发生在 main。首次引入工作流时须先核对默认分支是否已注册该工作流的手动入口。

记录候选打包的 run ID 和 head SHA，完整 UI 运行另记截图基准 SHA。按同一个 run ID 核对当前 SHA 的作业结论和产物。

- `impact` 核对输入的 `expected_sha` 与运行的源码 SHA，从该提交的 `build/next-upstream.json` 读取官方标签，去掉 `v` 得到打包版本前缀。手动派发总会进入验证打包。
- `windows-validation` 调用 `test.yml` 的 Windows 原生 Go 检查，`windows-ui` 运行覆盖账号设置、路由、词库和更新界面的 8 个文件，使用 Chromium 和 WebKit。完整 UI 清单由独立的 `test-ui.yml` 核验。
- `package` 校验 Next 原生更新和发布契约，构建 Windows x64 桌面程序及 CLI，上传同一 SHA 的制品。
- Linux、macOS 与主线全量 UI 分片独立报告。先取失败 job 的具体日志，检查同一原因是否也影响候选。升级拆分后的脚本时，对照 `docs/translating.md` 补齐各语言词典和占位符，执行 `test.yml` 的无浏览器检查。新版本保留本机暂停脱敏、重置优先及账号编辑器，专用测试验证读回和取消。
- 对照本批官方 commit 复验两份清单。`Next-only UI tests` 是 Next 新增的文件，`Next-modified UI tests` 是双方共有而 Next 改过的文件。两者都可能跨多个批次保留。记录源码 SHA、实际对照基线、运行文件和每个文件的结果。复验期间如有新提交，逐项核对测试文件和输入差异，在最终候选复跑受影响的检查。
- 列表刷新可能替换 DOM 节点。鼠标命中和实际移动应使用同一份实时坐标，保留原位置和显隐断言。个人 Windows 机器上保持系统路径可用，将测试的用户目录和临时目录隔离。对不依赖仓库工作目录的用例，使用私有工作目录和绝对路径。检查输入法或系统写入的临时文件，确认来源后单独处理。
- 失败时取对应运行的日志。即使测试文件没有改动，`audit` 列出的 Next 独有 UI 用例也可能沿用已删除的上游页面。通过 `git log --diff-filter=D <官方提交> -- <路径>` 查明删除和迁移记录，按真实入口重放。路由组已独立成页，隐藏的路由页只会收到尚未结束的读取。使用真实额度刷新验证卡片位置、编辑焦点与草稿。会话筛选要检查菜单首尾能否用鼠标选中。
- 完整 UI 失败先取该次 `test-ui.yml` 汇总制品的 `diagnostics.json` 查缺失分片、失败文件（`files`）和未产出单文件报告的测试（`noSummary`）。后者可能在载入脚本时就中断。若整片未写出最终报告，`missingShards` 保留该编号。`interrupted` 按相同的源码、截图基准和取模清单，从 `inventory.json` 与 `events.jsonl` 列出已观察到的失败和未出摘要的文件。缺少最终校验的分片不能用于认定覆盖率。再取各分片的 `spec.log` 和 `shard-result.json`，保留原断言、文件清单、SHA-256 和来源检查，在修复后的 SHA 上重验。

候选通过且远端 main 仍是其祖先时，获授权的发布者可做普通快进推送。推之前再确认 main 和候选 SHA。不要用 GitHub 的合并按钮、强推或重置替代快进。

~~~bash
set -euo pipefail
CURRENT_MAIN_SHA=$(git ls-remote origin refs/heads/main | cut -f1)
test "$CURRENT_MAIN_SHA" = "$MAIN_SHA"
test "$(git ls-remote --refs origin "refs/heads/$CANDIDATE_BRANCH" | cut -f1)" = "$CANDIDATE_SHA"
git merge-base --is-ancestor "$CURRENT_MAIN_SHA" "$CANDIDATE_SHA"
git push origin "$CANDIDATE_SHA:refs/heads/main"
test "$(git ls-remote origin refs/heads/main | cut -f1)" = "$CANDIDATE_SHA"
gh run list -R "$NEXT_REPO" --workflow next-windows-package.yml --branch main --commit "$CANDIDATE_SHA"
~~~

维护者普通推送 main 会触发 Windows 包工作流。`impact` 与最近一次公开 Next Release 的源码比较，因此上次打包失败后仍待发布的产品差异也计入。产品输入有变更时验证、打包并发布。仅有已归类的发布控制或 Go 测试等改动时只打包，只有已归类的文档或 UI 测试文件时跳过打包。需要显式发布时，选择 main，传入 `publish=true` 并绑定已核对的 main SHA，仍需通过相同的 Windows 验证和制品检查。

~~~sh
gh workflow run next-windows-package.yml -R "$NEXT_REPO" --ref main -f publish=true -f expected_sha="$CANDIDATE_SHA"
~~~

### 回收已交付的批次

自动快进并确认四条运行后，脚本回收该批引用。人工接手有 pin 的批次时，先完成普通快进，回读 main 的基线记录，确认它已包含固定的官方目标。再在 main 以同一 `tag` 重跑 `integrate`。人工交付后由这次集成运行识别 `current` 并收尾。

脚本从 pin 起点与现 main 之间的父提交和同一官方目标重建自动候选。分支名的 12 位父 SHA 后缀和重建出的完整候选 SHA 都吻合，才将它与 pin 一起按预期尖端原子删除。清理过程中引用若被改动，整次删除失败，pin 仍在。

~~~bash
set -euo pipefail
git fetch --no-tags origin refs/heads/main:refs/remotes/origin/main
git show origin/main:build/next-upstream.json |
  jq -e --arg tag "$UPSTREAM_TAG" --arg commit "$UPSTREAM_SHA" --arg tree "$UPSTREAM_TREE" \
    '.tag == $tag and .commit == $commit and .tree == $tree'
gh workflow run next-upstream.yml -R "$NEXT_REPO" --ref main -f mode=integrate -f tag="$UPSTREAM_TAG"
# 等上述运行完成，回读本批引用
git ls-remote --refs origin "refs/heads/sync/pin-$UPSTREAM_TAG-$UPSTREAM_SHA" "refs/heads/sync/upstream-$UPSTREAM_TAG-*"
~~~

回读仍列出的分支逐一检查内容和归属。人工创建的分支与 worktree 按「仓库与分支的归属」交接清理。

## 5. 核对 Windows 发布产物

候选制品可用于试用。正式发版完成时，验证 main 上对应 SHA 的 publish 作业成功，以及 GitHub Releases 上的发布条目已经公开且标签解析到同一个 commit。工作流会在发布前回读 main，main 已前进时可能保留上一版或留下草稿，应以 Release 的真实状态为准。

~~~bash
NEXT_TAG="next-${CANDIDATE_SHA:0:12}"
# 填入 main 的正式发布运行 ID
read -r RELEASE_RUN_ID
gh run view "$RELEASE_RUN_ID" -R "$NEXT_REPO" --json headSha,status,conclusion,jobs,url
gh release view "$NEXT_TAG" -R "$NEXT_REPO" --json tagName,isDraft,assets,url
git ls-remote origin "refs/tags/$NEXT_TAG" "refs/tags/$NEXT_TAG^{}"
RELEASE_DIR=$(mktemp -d)
gh release download "$NEXT_TAG" -R "$NEXT_REPO" --dir "$RELEASE_DIR"
~~~

核对 Windows x64 ZIP、Magpie-Next.exe、magpie-next-cli.exe、manifest.json 和 SHA256SUMS。用 Get-FileHash 或 `sha256sum -c SHA256SUMS` 复算，校对压缩包内外的两个可执行文件及 manifest。`source_sha`、`repository` 和 `platform` 应对应发布提交、Next 仓库和 `windows-amd64`。`sequence` 取 Windows 打包工作流自身的 `GITHUB_RUN_NUMBER`，`version` 为基线标签去掉 `v` 再接 `-next.<sequence>`。发布标签为 `next-<Next源码SHA前12位>`。当前 Windows 制品以清单 SHA-256 校验，manifest 标注 `sha256-unsigned`。Windows 上的真实打开、升级和重启如果需要验收，使用隔离的 Windows 环境并记录结果。

Next 更新源由 [distribution_next.go](../internal/update/distribution_next.go) 固定为本仓库。更新顺序使用发布 sequence，源码试构建的 -next.local 版本不参与自动替换。

## 6. 交接记录

每批保留下列字段即可交给下一位代理。记录可附在变更说明中，详细日志和截图使用 CI 制品或本批测试目录。

~~~text
上游完整标签 / commit / tree
已审查的上游截止 SHA / 已选入的变更 / 待审查的变更
固定批次的 pin 引用和尖端 / Next 父提交 / 人工快照 SHA（如有）/ 候选 SHA / 截图基准 SHA
本机平台 / 执行的检查 / 失败、跳过和对应日志
候选和 main 各工作流的运行 ID / 对应 SHA / 批次引用回收结果
正式发布后填写 Windows Release 链接 / manifest 版本及 sequence / 两个可执行文件 SHA-256
~~~

已交付的 SHA 后面有新上游版本时，沿用本手册开下一批，当前批次的发布记录和源码身份可以独立复核。
