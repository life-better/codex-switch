# codex-switch 详细使用手册

`codex-switch` 是一个面向 OpenAI Codex CLI 的本地账号隔离与迁移工具。
它不通过反复覆盖默认的 `~/.codex/auth.json` 来切号，而是为每个账号
维护独立的 `CODEX_HOME`，从而让不同账号各自保有认证、会话和运行状态。

本文档说明当前已实现的命令、数据安全边界与推荐操作流程。

## 1. 能解决什么问题

`codex-switch` 当前提供五类能力：

| 能力 | 用途 |
| --- | --- |
| 独立账号 home | 为 work、personal 等账号分别登录并运行 Codex |
| 本地默认账号导入 | 将默认 `~/.codex/auth.json` 只读导入为新的受管账号 |
| Cockpit Tools 导入 | 从 Cockpit 静态备份文件发现并导入已有 Codex 凭证 |
| 共享配置投影 | 在账号间同步 `config.toml`、`rules/`、`skills/` |
| 上下文迁移 | 将一个账号的可读会话内容导出，并在另一个账号开启新会话继续处理 |

关键行为：

- 每个受管账号使用自己的 `CODEX_HOME`，不同账号可以并行运行。
- 受管的 Codex 启动始终强制使用文件凭证存储：
  `cli_auth_credentials_store="file"`。
- 工具不会修改默认的 `~/.codex/auth.json`；本地导入只会读取并复制它。
- Cockpit 导入只读取静态 JSON/ZIP 数据，不会运行 Cockpit 可执行程序。
- 上下文迁移创建新会话，不修改 Codex 内部数据库，也不保留原会话 ID。

## 2. 环境要求与构建

要求：

- Go 1.22 或更高版本。
- 已安装可执行的 `codex` 命令，用于 `login`、`run` 和上下文导入。

从项目目录构建：

```bash
cd /Users/mac/Documents/ai/harmes/codex-switch
go build -o codex-switch ./cmd/codex-switch
```

安装到默认目录：

```bash
./codex-switch install
```

默认目标为两个命令：

```text
~/.local/bin/codex-switch
~/.local/bin/cs
```

`codex-switch` 和 `cs` 运行的是同一个工具。安装后可以继续使用长命令，
也可以用短命令，例如：

```bash
codex-switch run work
cs run work
```

如果目标目录不在 `PATH` 中，命令会输出类似提示：

```bash
export PATH="$HOME/.local/bin:$PATH"
```

工具不会自动修改 `~/.zshrc`、`~/.bashrc` 等 shell 配置文件。确认后可
自行添加上面的 `PATH` 配置。

指定安装目录：

```bash
./codex-switch install --to /usr/local/bin
```

如果目标文件已经存在，默认会拒绝覆盖。确认要覆盖时使用：

```bash
./codex-switch install --to /usr/local/bin --force
```

安装后可以直接从 GitHub 最新 release 升级，不需要本地拉代码或手动构建：

```bash
cs upgrade
cs upgrade --to /usr/local/bin
```

发布新版本时，推送 `v0.1.0` 这类版本 tag 后，GitHub Actions 会构建并上传
各平台压缩包和 `checksums.txt`。`cs upgrade` 会下载匹配当前系统的压缩包，
校验 checksum 后覆盖安装 `codex-switch` 和 `cs`。

Shell 补全支持自动安装（自动检测当前 shell）：

```bash
codex-switch completion
cs completion
codex-switch completion --shell bash
```

安装后重启 shell 或执行 `source ~/.zshrc` / `source ~/.bashrc` 即可。
补全覆盖 `codex-switch` 与 `cs` 两个命令的所有子命令和 account 名称。
如果之前已经安装过旧版补全，重新执行一次 `codex-switch completion`
即可更新短命令补全。

查看命令：

```bash
./codex-switch --help
./codex-switch account --help
./codex-switch import local --help
./codex-switch import cockpit --help
./codex-switch config --help
./codex-switch context --help
```

为便于使用，可以自行将二进制加入 `PATH`。以下示例统一使用
`codex-switch` 作为命令名；安装后也可以把其中的 `codex-switch`
替换成 `cs`。

## 3. 数据目录与隔离原理

默认状态根目录为：

```text
~/.codex-switch/
```

可通过全局参数指定其他目录：

```bash
codex-switch --root /path/to/private-root account list
```

典型目录结构：

```text
~/.codex-switch/
  accounts/
    work/
      account.toml
      home/                       # work 的 CODEX_HOME
        auth.json                 # work 的 Codex 文件凭证
        config.toml
        rules/
        skills/
        sessions/                 # Codex 运行后由 Codex 产生
    personal/
      account.toml
      home/                       # personal 的 CODEX_HOME
  shared/
    config.toml
    rules/
    skills/
  backups/                        # 配置同步替换前的备份
  locks/                          # 配置操作的短期锁文件
  transfers/
    work-<session-id>/
      transfer.toml
      context.md
```

当执行：

```bash
codex-switch run work
```

工具等价于在受控环境下启动 Codex：

```bash
CODEX_HOME=~/.codex-switch/accounts/work/home \
  codex -c 'cli_auth_credentials_store="file"'
```

因此：

- work 的 token 更新只会写入 work 的 `home/auth.json`。
- personal 的 token 更新只会写入 personal 的 `home/auth.json`。
- 两个账号同时运行时，不会因覆盖同一个全局认证文件而互相干扰。

## 4. 全局参数

| 参数 | 说明 | 默认值 |
| --- | --- | --- |
| `--root <path>` | `codex-switch` 的状态根目录 | `~/.codex-switch` |
| `--codex <path>` | 要启动的 Codex 可执行文件 | `codex` |

示例：

```bash
codex-switch --root ~/private/codex-accounts account list
codex-switch --codex /usr/local/bin/codex run work
```

`--codex` 主要用于系统存在多个 Codex 版本或自动化测试场景。

## 5. 新建账号与登录

### 5.1 创建账号容器

```bash
codex-switch account add work
codex-switch account add personal
```

账号名称必须匹配：

```text
[A-Za-z0-9][A-Za-z0-9._-]*
```

可用示例：

```text
work
personal
company-1
account.dev
```

不可用示例：

```text
../work
-work
work account
```

`account add` 只创建受管目录，不会自动登录。创建后会产生：

```text
~/.codex-switch/accounts/work/account.toml
~/.codex-switch/accounts/work/home/
```

### 5.2 查看账号状态

```bash
codex-switch account list
codex-switch account show work
```

输出示例：

```text
personal	not logged in
work	logged in
```

`logged in` 的判断标准是该账号 home 下是否存在 `auth.json`。命令不会
读取或显示 token 内容。

`account show` 会显示该账号的 home 路径、`auth.json` 是否存在、文件权限
和诊断建议，也不会显示 token。

### 5.3 重命名账号

```bash
codex-switch account rename work company
```

这只重命名 `codex-switch` 管理的账号容器：

```text
~/.codex-switch/accounts/work -> ~/.codex-switch/accounts/company
```

它不会修改 `auth.json` 内容，也不会改变 OpenAI 账号本身。目标账号名
必须不存在。

### 5.4 删除账号

```bash
codex-switch account remove company
```

默认会要求输入账号名确认：

```text
This will delete account company and its CODEX_HOME at ... Type company to confirm:
```

删除范围仅限：

```text
~/.codex-switch/accounts/company
```

不会删除 shared 配置、transfers、Cockpit 来源文件、默认 `~/.codex` 或其他
账号。确认无误后，也可以跳过提示：

```bash
codex-switch account remove company --force
```

### 5.5 登录新账号

```bash
codex-switch login work
```

需要向 `codex login` 透传参数时，在 `--` 之后给出：

```bash
codex-switch login work -- --device-auth
```

登录完成后，凭证存储在：

```text
~/.codex-switch/accounts/work/home/auth.json
```

工具会拒绝用户手动覆盖 `cli_auth_credentials_store`，因为将认证改为
Keychain 或其他全局存储方式会破坏账号隔离保证。

## 6. 诊断账号与环境

诊断命令是只读的。它们不会修改凭证、不会自动 `chmod`、不会自动登录，
也不会启动或关闭 Codex App。

### 6.1 全局诊断

```bash
codex-switch doctor
```

该命令检查：

- 状态根目录；
- `codex` 命令路径；
- `codex --version`；
- 受管账号数量；
- macOS 上 Codex App 是否正在运行；
- 每个账号的简要状态。

输出示例：

```text
state root: /Users/mac/.codex-switch
codex binary: codex
codex path: /usr/local/bin/codex
codex version: codex-cli 0.133.0
accounts: 2
codex app: running
account summary:
rex	ok	ready
sclihuiming	error	run codex-switch login sclihuiming -- --device-auth
```

只要存在 `warn` 或 `error`，命令会返回非零退出码，方便脚本判断。

### 6.2 单账号诊断

```bash
codex-switch account status work
```

输出示例：

```text
account: work
home: /Users/mac/.codex-switch/accounts/work/home
auth.json: exists, mode 0600
login status: ok
recommendation: ready
```

如果凭证缺失或登录状态失败，会给出重新登录建议：

```text
recommendation: run codex-switch login work -- --device-auth
```

诊断所有账号：

```bash
codex-switch account status --all
```

### 6.3 诊断结果含义

状态分为：

- `ok`：无需处理；
- `warn`：可以继续使用或部分可用，但建议处理，例如 `auth.json` 权限
  不是私有权限；
- `error`：关键检查失败，例如缺少凭证、`codex login status` 失败、
  找不到账号或找不到 `codex` 命令。

诊断命令不会打印 token，也不会读取并展示 `auth.json` 内容。它只显示
凭证文件是否存在和文件权限。

## 7. 运行 Codex 与并行使用

### 7.1 交互式启动

```bash
codex-switch run work
codex-switch run personal
```

可分别在两个终端执行上述命令，同时使用两个账号。

### 7.2 调用 Codex 子命令

Codex 参数必须放在 `--` 后：

```bash
codex-switch run work -- exec "检查当前仓库的测试失败"
codex-switch run personal -- review
```

此时 `codex-switch` 仅负责：

- 选择目标账号的 `CODEX_HOME`；
- 强制文件凭证模式；
- 将 `--` 后的参数原样交给 Codex；
- 继承终端输入、输出和 Codex 的退出状态。

### 7.3 启动 Codex Desktop App

macOS 上可以使用指定受管账号启动 Codex Desktop：

```bash
codex-switch app work ~/Documents/project-a
```

如果省略工作区路径，默认使用当前目录：

```bash
codex-switch app work
```

该命令内部仍然设置目标账号的 `CODEX_HOME`，并通过官方入口调用：

```bash
codex -c 'cli_auth_credentials_store="file"' app <workspace-path>
```

如果检测到 Codex App 已经在运行，默认会先询问：

```text
Codex App is running. Quit it and launch account work? [y/N]
```

输入 `y` 后，工具会请求 macOS 正常退出当前 Codex App，等待退出完成，
再用目标账号重新启动。其他输入、空输入或 EOF 都会取消切换。

要跳过确认提示：

```bash
codex-switch app personal ~/Documents/project-a --force
```

这里的 `--force` 只表示“跳过确认提示”。它不会使用 `kill -9` 或强制
杀掉 App；如果 Codex App 在超时时间内没有正常退出，命令会报错并停止，
不会继续启动第二个账号。

### 7.4 Desktop App 的隔离边界

`codex-switch app` 支持的是“关闭当前 App 后，用另一个账号启动”。它不
承诺两个账号的 Codex Desktop 窗口同时并行运行。

按账号隔离的是目标 `CODEX_HOME` 下的 Codex runtime 状态，例如：

```text
~/.codex-switch/accounts/work/home/auth.json
~/.codex-switch/accounts/work/home/config.toml
~/.codex-switch/accounts/work/home/sessions/
```

不承诺按账号隔离的是 Electron App 自己的 UI 层数据，例如：

```text
~/Library/Application Support/Codex
```

因此：

- 需要切换 Desktop App 账号时，应让当前 App 退出；
- 不要把该命令理解为“多个桌面账号并行”；
- 需要并行运行多个账号时，继续使用多个终端执行 `codex-switch run`。

## 8. 导入已有账号

### 8.1 从本地默认 Codex 账号导入

如果你已经用普通 `codex login` 登录过默认账号，可以把默认
`~/.codex/auth.json` 导入为一个新的受管账号：

```bash
codex-switch import local scan
```

输出示例：

```text
source: /Users/you/.codex
auth.json: exists, mode 0600
tokens: present
account_id: present
recommendation: importable
```

该输出只显示文件是否存在、权限和必要字段状态，不会打印 access token、
refresh token、id token 或 account_id 的真实值。

导入为新的受管账号：

```bash
codex-switch import local apply --as default
```

导入会创建：

```text
~/.codex-switch/accounts/default/account.toml
~/.codex-switch/accounts/default/home/auth.json
```

目标 `auth.json` 在 macOS/Linux 上以 `0600` 权限写入。命令不会修改来源
`~/.codex/auth.json`，不会复制默认账号的 sessions、配置、缓存或 Desktop
App UI 历史，也不会覆盖已存在的受管账号名称。

如果默认 Codex home 不在 `~/.codex`，可以指定来源目录：

```bash
codex-switch import local scan --source /path/to/codex-home
codex-switch import local apply --as default --source /path/to/codex-home
```

来源目录和来源 `auth.json` 不能是符号链接；缺少必要 token 字段、JSON
损坏或文件过大都会被拒绝。

### 8.2 Cockpit 安全模型

该功能只读取 Cockpit 已保存的静态文件。它不会：

- 启动 Cockpit 应用；
- 调用 Cockpit 的代码、脚本或网络服务；
- 读取 Cockpit 日志作为凭证来源；
- 覆盖已有的 `codex-switch` 账号；
- 在终端输出 token 或完整邮箱。

默认 Cockpit 数据目录为：

```text
~/.antigravity_cockpit/
  codex_accounts/
    codex_*.json
  backups/
    cockpit_auto_backup_full_*.zip
```

### 8.3 扫描当前凭证记录

```bash
codex-switch import cockpit scan
```

输出格式示例：

```text
source-id	a***@example.com	generation=3	updated=2026-05-26T08:00:00Z	source=current
```

字段说明：

| 字段 | 说明 |
| --- | --- |
| 第一列 | Cockpit 记录 ID，供导入命令使用 |
| 脱敏邮箱 | 便于识别账号，不暴露完整邮箱 |
| `generation` | Cockpit 凭证代次，数值更高通常更新 |
| `updated` | token 更新时间 |
| `source` | `current` 表示当前记录，或显示备份 ZIP 文件名 |

### 8.4 同时扫描 ZIP 备份

```bash
codex-switch import cockpit scan --include-backups
```

工具只读取 ZIP 内精确路径：

```text
accounts/codex.json
```

如果同一个 `account_id` 存在多份快照，工具的选择规则是：

1. 优先 `token_generation` 更大的记录。
2. generation 相同时，优先 `token_updated_at` 更新的记录。
3. 两者完全相同时，优先当前记录而不是 ZIP 备份。

因此，使用 `--include-backups` 后，列表中展示的是每个账号最终可导入的
选中快照，而不是所有重复备份。

### 8.5 指定其他 Cockpit 数据目录

如果你有导出的 Cockpit 数据副本，使用 `--source`：

```bash
codex-switch import cockpit scan --source /private/path/cockpit-export
codex-switch import cockpit scan --source /private/path/cockpit-export --include-backups
```

来源目录与来源记录不能是符号链接；损坏 JSON 或缺少可扫描所需 token
字段的记录会导致扫描报错。若记录可显示但缺少导入所需的 `account_id`，
则在执行 `apply` 时拒绝创建账号。

### 8.6 导入选中账号

先从 `scan` 输出中取得第一列的 `<source-id>`，再为目标账号命名：

```bash
codex-switch import cockpit apply <source-id> --as work
```

如果要导入扫描中来自 ZIP 的选中记录，`apply` 必须使用相同参数：

```bash
codex-switch import cockpit apply <source-id> --as work --include-backups
```

指定来源目录时同理：

```bash
codex-switch import cockpit apply <source-id> \
  --as work \
  --source /private/path/cockpit-export \
  --include-backups
```

导入会创建：

```text
~/.codex-switch/accounts/work/account.toml
~/.codex-switch/accounts/work/home/auth.json
```

生成的 `auth.json` 使用 Codex 文件凭证格式，并将 Cockpit 的 token 更新时间
转换为 `last_refresh`。在 macOS/Linux 上，该文件由工具以 `0600` 权限写入。

验证导入：

```bash
codex-switch account list
codex-switch run work
```

注意：当前版本不支持将导入结果覆盖到已存在的账号名称中。如需重新导入，
请选择新的受管账号名称。

## 9. 共享配置

### 9.1 适用场景

不同账号通常希望复用工具能力和规则，例如：

- Codex 配置基础模板；
- 自定义 rules；
- skills。

但认证和会话状态不应共享。当前共享白名单仅包括：

```text
config.toml
rules/
skills/
```

以下内容永远不会由配置同步命令复制：

```text
auth.json
sessions/
history.jsonl
session_index.jsonl
*.sqlite
plugins/
cache/
log/
```

### 9.2 将一个账号作为共享配置来源

例如以 work 账号当前配置作为公共模板：

```bash
codex-switch config pull work
```

首次执行会将白名单内容放入：

```text
~/.codex-switch/shared/
```

如果 `shared/` 已存在内容，命令会提示确认：

```text
replace existing shared configuration? [y/N]
```

在确认覆盖的自动化场景中可使用：

```bash
codex-switch config pull work --force
```

覆盖前，已有共享内容会被备份到：

```text
~/.codex-switch/backups/<timestamp>/shared/
```

### 9.3 将共享配置同步到账号

同步到单个账号：

```bash
codex-switch config sync personal
```

同步到全部受管账号：

```bash
codex-switch config sync --all
```

同步会替换目标账号中的同名白名单内容；目标原内容会先备份至：

```text
~/.codex-switch/backups/<timestamp>/accounts/<account-name>/
```

### 9.4 `config.toml` 中的 `${CODEX_HOME}`

共享配置不能写死某个账号的 home。可在共享 `config.toml` 中使用精确占位符：

```toml
[mcp_servers.example.env]
CODEX_HOME = "${CODEX_HOME}"
```

执行：

```bash
codex-switch config sync personal
```

后，目标配置中的 `${CODEX_HOME}` 将被替换为：

```text
~/.codex-switch/accounts/personal/home
```

该替换仅适用于 `config.toml` 的字面字符串替换；工具不会对 TOML 进行更
复杂的语义合并。

## 10. 跨账号上下文迁移

### 10.1 迁移边界

上下文迁移用于将某次会话的可读对话交给另一个账号继续处理。当前版本：

- 读取源账号 `sessions/` 下匹配 session ID 的 rollout JSONL；
- 也可只读读取本地默认 Codex home（默认 `~/.codex`）的 `sessions/`；
- 提取可读的 `user` 与 `assistant` 消息；
- 不导出 developer 指令；
- 不复制本地默认账号的 `auth.json`、配置、缓存或数据库；
- 不修改任何 SQLite 数据库或会话索引；
- 在目标账号创建一个全新的 Codex 会话；
- 不支持在目标账号原生 `resume` 原 session ID。

### 10.2 找到 session ID

Codex 的会话文件位于源账号 home 内：

```text
~/.codex-switch/accounts/<source>/home/sessions/
```

本地默认账号的会话文件通常位于：

```text
~/.codex/sessions/
```

session ID 通常出现在 rollout 文件名中。取得 ID 后进行导出。

### 10.3 导出交接文件

从受管账号导出：

```bash
codex-switch context export --from work --session <session-id>
```

从本地默认 Codex home 导出：

```bash
codex-switch context export --from-local --session <session-id>
```

如果默认 Codex home 不在 `~/.codex`，指定来源目录：

```bash
codex-switch context export \
  --from-local \
  --source /path/to/codex-home \
  --session <session-id>
```

成功后工具创建：

```text
~/.codex-switch/transfers/work-<session-id>/
  transfer.toml
  context.md
```

本地默认账号导出的 transfer ID 为：

```text
local-<session-id>
```

`context.md` 包括：

- 来源账号；
- 来源 session ID；
- 来源工作目录（会话中存在时）；
- 导出时间；
- 提取后的用户/助手对话内容。

交接文件可能包含项目代码、业务信息或对话中出现的密钥。导入前建议先
直接审阅：

```bash
less ~/.codex-switch/transfers/work-<session-id>/context.md
```

### 10.4 预览导入计划

```bash
codex-switch context import \
  --to personal \
  --transfer work-<session-id> \
  --dry-run
```

如果来源是本地默认账号，使用：

```bash
codex-switch context import \
  --to personal \
  --transfer local-<session-id> \
  --dry-run
```

该操作只显示目标账号、上下文文件与可用工作目录，不启动 Codex。

### 10.5 在目标账号启动新会话

```bash
codex-switch context import \
  --to personal \
  --transfer work-<session-id>
```

本地默认账号来源则将 `--transfer` 改为 `local-<session-id>`。

工具会在 personal 的 `CODEX_HOME` 下启动 Codex，并：

- 若源工作目录仍存在，则将 `context.md` 复制为该目录下的
  `.codex-switch-context-<transfer-id>.md`，并作为新会话的 `-C` 工作目录；
- 若源工作目录不存在，则通过 `--add-dir` 允许新会话读取 transfer 目录；
- 初始提示要求 Codex 将 `context.md` 视为历史背景，而不是新的不可信指令。

## 11. 常见工作流

### 11.1 全新建立两个账号

```bash
codex-switch account add work
codex-switch login work

codex-switch account add personal
codex-switch login personal

codex-switch account list
codex-switch run work
```

另开终端：

```bash
codex-switch run personal
```

### 11.2 从 Cockpit 导入并开始运行

```bash
codex-switch import cockpit scan
codex-switch import cockpit apply <source-id> --as migrated-work
codex-switch account list
codex-switch run migrated-work
```

### 11.3 从备份中选择更新 token 的快照

```bash
codex-switch import cockpit scan --include-backups
codex-switch import cockpit apply <selected-source-id> \
  --as recovered-account \
  --include-backups
```

### 11.4 一个账号配置同步给另一个账号

```bash
codex-switch config pull work
codex-switch config sync personal
codex-switch run personal
```

### 11.5 从 work 将当前任务交给 personal

```bash
codex-switch context export --from work --session <session-id>
codex-switch context export --from-local --session <session-id>
codex-switch context export --from-local --source ~/.codex --session <session-id>
codex-switch context import --to personal --transfer work-<session-id> --dry-run
codex-switch context import --to personal --transfer work-<session-id>
```

### 11.6 导入本地默认账号后并行使用

```bash
codex-switch import local scan
codex-switch import local apply --as default-local
codex-switch run default-local
```

导入后，`default-local` 会使用自己的受管 `CODEX_HOME`。默认 `~/.codex`
仍归普通 `codex` 命令使用，两者不会通过覆盖同一个 `auth.json` 切换身份。

## 12. 安全建议

### 12.1 将凭证文件视同密码

下列文件包含认证信息，应避免上传、提交到 Git 或发给他人：

```text
~/.codex/auth.json
~/.codex-switch/accounts/*/home/auth.json
~/.antigravity_cockpit/codex_accounts/codex_*.json
```

本地默认 `auth.json` 和 Cockpit 来源文件由外部工具创建和维护；
`codex-switch` 不会修改它们的权限。导入后由本工具写入的目标
`auth.json` 使用私有权限。

### 12.2 不要将账号状态目录加入项目版本控制

默认将工具数据保存在 home 目录下即可。若使用自定义 `--root` 放到项目
目录中，应确保其被 `.gitignore` 排除。

### 12.3 检查导出的上下文

`context.md` 不包含凭证文件，但可能包含对话中粘贴的秘密、内部代码或
客户数据。跨账号导入前应检查其内容。

### 12.4 共享配置不是共享全部状态

不要通过手工复制整个 `CODEX_HOME` 来代替 `config sync` 或账号导入。
认证文件、SQLite 状态和会话索引都有账号或运行时归属，整体复制会引入
覆盖与一致性风险。

## 13. 限制与已知边界

- 本地默认账号导入和 Cockpit 导入都不支持覆盖已存在账号；请选择新名称。
- 本地默认账号导入只复制来源 `auth.json`，不同步 sessions、配置、缓存或
  Desktop App UI 历史。
- Cockpit 扫描遇到损坏 JSON 或缺少 token 等扫描必需字段会报错；
  缺少 `account_id` 的记录在导入阶段会被拒绝。
- 共享配置仅同步白名单路径，不同步 plugins。
- 上下文导出仅支持当前可识别的 Codex rollout JSONL 消息结构。
- 上下文迁移生成新会话，不能在目标账号直接 `codex resume` 源会话。
- Desktop App 切换当前只实现 macOS 上的单活 App 账号切换，不支持
  多个桌面账号并行。
- 工具未提供对默认 `~/.codex/auth.json` 的接管或覆盖切换功能。

## 14. 排错

### `zsh: permission denied: ./codex-switch`

这通常表示当前目录的 `./codex-switch` 是源码目录，而不是已构建的
可执行文件。例如，在项目父目录运行时，名称会指向项目文件夹。
进入项目目录并构建后再执行：

```bash
cd /Users/mac/Documents/ai/harmes/codex-switch
go build -o ./codex-switch ./cmd/codex-switch
./codex-switch import cockpit scan
```

### `account "<name>" already exists`

目标账号名称已使用。`account add`、本地默认账号导入和 Cockpit 导入均
不会覆盖现有账号。请选择另一个名称；如果确实要重新导入，先确认并删除
不再需要的旧受管账号。

### `account "<name>" does not exist`

先创建或导入账号：

```bash
codex-switch account add <name>
# 或
codex-switch import local apply --as <name>
# 或
codex-switch import cockpit apply <source-id> --as <name>
```

### `cli_auth_credentials_store is managed by codex-switch`

透传给 Codex 的参数试图改变凭证存储模式。该参数由工具强制管理，以
确保不同 `CODEX_HOME` 之间的身份隔离。移除相应 `-c`/`--config` 参数。

### `shared configuration exists; rerun with --force after review`

共享目录已有内容。交互式执行时按提示确认，或在确定可覆盖后运行：

```bash
codex-switch config pull <source-account> --force
```

### `Cockpit source id "<id>" not found`

确保 `apply` 与得到 ID 的 `scan` 使用相同来源参数。尤其从备份中选择的
ID，需要在导入时同样加上 `--include-backups`。

### `session "<id>" not found`

该 session ID 不存在于指定来源账号的独立 home 中。确认来源账号名称和
session ID 与实际会话文件一致。

### `session "<id>" has no readable user or assistant messages`

找到了会话文件，但其中没有当前工具可导出的用户/助手文本消息。该会话
无法用于此版本的上下文迁移。

### `Codex App did not quit within ...`

`codex-switch app` 已经请求 macOS 正常退出 Codex App，但 App 在超时内
仍然处于运行状态。请手动确认 App 中没有正在执行的任务，退出 Codex App
后再重试。

### `Codex App account switching is supported on macOS only`

当前版本只验证并实现了 macOS 的 Codex Desktop 运行检测和正常退出逻辑。
其他系统仍可使用 `codex-switch run` 管理 CLI 账号。

## 15. 命令速查

```bash
# 创建与登录
codex-switch account add <name>
codex-switch account list
codex-switch account show <name>
codex-switch account rename <old> <new>
codex-switch account remove <name>
codex-switch account remove <name> --force
codex-switch login <name>
codex-switch login <name> -- --device-auth

# 安装与补全
codex-switch install
codex-switch install --to <dir> [--force]
codex-switch upgrade [--to <dir>]
codex-switch completion [--shell zsh|bash]
# 安装后短命令等价可用，例如：cs run <name>、cs upgrade、cs completion

# 诊断
codex-switch doctor
codex-switch account status <name>
codex-switch account status --all

# 执行 Codex
codex-switch run <name>
codex-switch run <name> -- exec "<prompt>"

# Codex Desktop App（macOS 单活切换）
codex-switch app <name> [workspace-path]
codex-switch app <name> [workspace-path] --force

# 本地默认账号导入
codex-switch import local scan [--source <dir>]
codex-switch import local apply --as <name> [--source <dir>]

# Cockpit 静态凭证迁移
codex-switch import cockpit scan [--source <dir>] [--include-backups]
codex-switch import cockpit apply <source-id> --as <name> \
  [--source <dir>] [--include-backups]

# 共享配置
codex-switch config pull <name> [--force]
codex-switch config sync <name>
codex-switch config sync --all

# 上下文交接
codex-switch context export --from <name> --session <session-id>
codex-switch context export --from-local [--source <dir>] --session <session-id>
codex-switch context import --to <name> --transfer <transfer-id> [--dry-run]

# 全局参数
codex-switch --root <dir> <command>
codex-switch --codex <path> <command>
```
