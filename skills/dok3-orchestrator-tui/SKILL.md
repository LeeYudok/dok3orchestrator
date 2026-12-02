---
name: dok3-orchestrator-tui
description: Launch, operate, and extend the Bubble Tea real-time ecosystem TUI (`dok3orchestrator tui` / `console`) with 3-box role separation (Orchestrator, Workers, Infra/Aux), a tall isolated Live Session terminal box, direct real-agent TTY attach (`a`), and open Go/env extension seams. 실시간 에이전트 생태계 관제 TUI(`dok3orchestrator tui`) 실행·격리 라이브 세션 뷰·실제 에이전트 TTY 연결·확장 인터페이스 가이드. 启动、操作和扩展 `dok3orchestrator tui` 实时多智能体监控 TUI（独立实时会话框、真实代理 TTY 直连、开放扩展接口）指南。
---

# dok3orchestrator Ecosystem TUI (`tui` / `console`)

> **Languages / 언어 / 语言**: English · 한국어 · 中文 (Single-file trilingual reference)

---

## English

### Overview

`dok3orchestrator tui` (alias: `dok3orchestrator console`) is a Bubble Tea real-time monitoring console for multi-agent orchestration. It runs purely locally with zero LLM overhead and zero hardcoded host/vendor dependencies.

- **Left Pane — 3 Role Boxes**:
  1. `ORCHESTRATOR`: Active coordinator lease (`leader`, `term`, remaining `TTL`), workspace summary, and latest worker activity.
  2. `WORKERS`: Animated status dots (`⠋` working, `◌` queued, `✓` done, `✗` failed), task subtitle, and real-time session status line. Defaults to `ACTIVE` batch filter (current active batch + recent completions) and auto-scopes to the current git workspace (`w` toggles `ALL`).
  3. `INFRA / AUX`: Dynamically detected `dok3-mcp` / configured API endpoint / user-watched processes (`DOK3_TUI_WATCH_PROCS`).
- **Right Pane — Isolated Live Session Box & 5 Inspector Tabs**:
  - `1:Live`: Compact 2-line worker metadata bar + horizontal divider + **tall isolated bordered session box** streaming the real agent session transcript verbatim (`▶ USER`, `💭 THINKING`, `● tool(args)`, `⎿ output`, `◀ ASSISTANT`, `✗ ERROR`, or raw ANSI TTY logs) with auto-follow (`FOLLOW` / `PAUSED`).
  - `2:Diff`: Live `git branch`, `git status --short`, `git diff --stat`, and colored `git diff`.
  - `3:LLM`: Optional configured LLM endpoint/upstream health, model list, and recent gateway logs (only when configured).
  - `4:Msg`: Full board delegate/reply message history.
  - `5:Infra`: Coordinator lease, board pool counters, OS process probe (cross-OS safe), and named sessions.
- **Direct Real-Agent TTY Attach (`a`)**:
  - Press `a` on any worker card to suspend the TUI alt-screen (`tea.ExecProcess`) and attach your real terminal directly to the worker's interactive CLI session (`pi --session ...`, `codex resume ...`, `claude --resume ...`, or any custom command via `DOK3_TUI_ATTACH_CMD`). Exiting the agent CLI immediately returns to the TUI.

### CLI Usage & Flags

```bash
dok3orchestrator tui [flags]
dok3orchestrator console [flags]
```

| Flag | Env Var | Default | Description |
| :--- | :--- | :--- | :--- |
| `--workspace` | — | current dir | Default workspace filter root |
| `--endpoint` (`--gateway`) | `DOK3_TUI_ENDPOINT` / `DOK3_TUI_GATEWAY` / `OPENAI_BASE_URL` / `OLLAMA_HOST` | auto / empty | Optional LLM API endpoint for health/model display |
| `--upstream` (`--llama`) | `DOK3_TUI_UPSTREAM` / `DOK3_TUI_LLAMA` / `LLAMA_SERVER_URL` | empty | Optional upstream model server URL |
| `--gateway-log-dir` | `DOK3_TUI_GATEWAY_LOG_DIR` | empty | Optional directory of `YYYY-MM-DD.jsonl` gateway call logs |
| `--gateway-log-file` | `DOK3_TUI_GATEWAY_LOG_FILE` | empty | Optional plain-text gateway log file |
| `--tty-log-dir` | `DOK3_TUI_TTY_LOG_DIR` | empty | Optional directory of raw live `<task_id>.tty`/`.log` streams |
| `--dark` | — | `false` | Start in Dark theme (toggle anytime with `t`) |
| `--interval` | — | `750ms` | Board & live session polling cadence |

### Keybindings

| Key | Action |
| :--- | :--- |
| `↑`/`↓` or `k`/`j` | Move card selection (or scroll right pane when focused) |
| `←`/`→` or `h`/`l` | Switch focus between Left Ecosystem and Right Inspector / cycle tabs |
| `a` | Attach real interactive agent TTY for selected worker (`tea.ExecProcess`) |
| `v` | Toggle verbose session mode (expand full thinking & tool outputs) |
| `F` | Toggle live session auto-follow (`FOLLOW` / `PAUSED`) |
| `1`–`5` / `Tab` | Switch Inspector tabs (`Live`, `Diff`, `LLM`, `Msg`, `Infra`) |
| `PgUp`/`PgDn` (`u`/`d`), `g`/`G` | Page scroll / top / bottom (`G` resumes `FOLLOW` on Live tab) |
| `z` or `Enter` | Toggle fullscreen zoom for Right Inspector |
| `f` | Cycle worker filter: `ACTIVE` → `WORKING` → `FAILED` → `ALL` |
| `w` | Toggle workspace scope (current repo ↔ `ALL`) |
| `x` | Cancel selected running worker task (`[y/N]` confirmation) |
| `r` / `t` / `?` / `q` | Force refresh / Light-Dark theme toggle / Help / Quit |

### Open Extension Seams (Go & Env)

No vendor or machine assumptions are hardcoded. Extend the TUI via environment variables or Go interfaces (`internal/tui/interfaces.go` + `RunWithDeps`):

- **`BoardSource`**: Plug in remote HTTP/A2A board clients or mocks instead of local `*dispatch.Dispatcher`.
- **`SessionSource` + `SessionRegistry`**: Built-in adapters for `tty-log`, `pi`, `codex`, `claude`, and `generic-jsonl` (`DOK3_TUI_SESSION_DIRS`). Override roots with `DOK3_TUI_{PI,CODEX,CLAUDE}_SESSION_DIR` or register custom Go adapters.
- **`TTYAttacher` + `TTYAttachRegistry`**: Built-in attachers for `pi`, `codex`, `claude`, plus open env templates `DOK3_TUI_ATTACH_CMD_<AGENT>` / `DOK3_TUI_ATTACH_CMD` supporting `{agent}`, `{session}`, `{session_file}`, `{cwd}`, `{task_id}`.
- **`InfraProbe` / `GatewayLogSource` / `ProcessProbe` / `DiffProvider`**: Swap health probes, log readers, process monitors (`DOK3_TUI_WATCH_PROCS`), or VCS diff providers freely.
- **CJK Width Override**: Set `DOK3_TUI_EAST_ASIAN_WIDTH=1` for terminals rendering East Asian Ambiguous symbols at width 2.

---

## 한국어

### 개요

`dok3orchestrator tui` (별칭: `dok3orchestrator console`)는 멀티 에이전트 오케스트레이션을 위한 Bubble Tea 실시간 관제 콘솔입니다. 별도의 LLM 호출·하드코딩된 호스트/벤더 종속성 없이 순수 로컬에서 즉시 동작합니다.

- **좌측 생태계 3-박스 역할 분리**:
  1. `ORCHESTRATOR`: 활성 코디네이터 리스(`leader`, `term`, 남은 `TTL`), 워크스페이스 집계, 최신 워커 상태.
  2. `WORKERS`: 애니메이션 상태 점(`⠋` 작업 중, `◌` 대기, `✓` 완료, `✗` 실패), 태스크 요약 제목, 실시간 세션 최신 행동. 기본 진입 시 `ACTIVE` 배치 필터와 현재 Git 워크스페이스 범위(`w` 키로 `ALL` 전환)가 자동 적용됩니다.
  3. `INFRA / AUX`: 동적 감지된 `dok3-mcp`, 설정된 API 엔드포인트, 사용자 감시 프로세스(`DOK3_TUI_WATCH_PROCS`)만 표시합니다.
- **우측 격리 라이브 세션 박스 & 5개 인스펙터 탭**:
  - `1:Live`: 상단 2줄 워커 메타 바 + 가로 구분선 + **길게 펼쳐진 격리 세션 박스**에 실제 에이전트 세션 출력(`▶ USER`, `💭 THINKING`, `● 툴(인자)`, `⎿ 결과`, `◀ ASSISTANT`, `✗ ERROR`, 또는 원시 ANSI TTY 로그)을 그대로 실시간 표시(`FOLLOW` 자동 추적).
  - `2:Diff`: 실시간 `git branch`, `git status --short`, `git diff --stat`, 컬러 `git diff`.
  - `3:LLM`: 선택적으로 설정된 LLM 엔드포인트/업스트림 헬스, 모델 목록, 게이트웨이 호출 기록.
  - `4:Msg`: 보드 `delegate` / `reply` 메시지 전문.
  - `5:Infra`: 코디네이터 리스, 보드 풀 상태, 크로스-OS 안전 프로세스 프로브, 명명 세션 목록.
- **실제 에이전트 TTY 즉시 연결 (`a` 키)**:
  - 워커 카드를 선택하고 `a` 키를 누르면 TUI 화면을 잠시 양보(`tea.ExecProcess`)하고 실제 에이전트 인터랙티브 TTY(`pi --session ...`, `codex resume ...`, `claude --resume ...` 또는 `DOK3_TUI_ATTACH_CMD` 사용자 지정 명령)에 바로 붙습니다. 에이전트 TTY를 종료하면 TUI로 즉시 복귀합니다.

### 실행 및 주요 옵션

```bash
dok3orchestrator tui
dok3orchestrator tui --workspace /path/to/repo --dark --interval 500ms
```

- `--workspace`: 기본 워크스페이스 필터 경로 (기본: 현재 디렉터리)
- `--endpoint` (`--gateway`): 상태 표시용 LLM API URL (미지정 시 `DOK3_TUI_ENDPOINT` / `OPENAI_BASE_URL` / `OLLAMA_HOST` 확인, 없으면 생략)
- `--upstream` (`--llama`): 업스트림 모델 서버 URL (`DOK3_TUI_UPSTREAM` / `LLAMA_SERVER_URL`)
- `--gateway-log-dir` / `--gateway-log-file`: 선택적 게이트웨이 호출 로그 경로 (`DOK3_TUI_GATEWAY_LOG_DIR` / `DOK3_TUI_GATEWAY_LOG_FILE`)
- `--tty-log-dir`: 원시 실시간 TTY 스트림 디렉터리 (`DOK3_TUI_TTY_LOG_DIR`)
- `--dark`: 다크 테마로 시작 (`t` 키로 실행 중 전환)
- `--interval`: 보드·세션 폴링 주기 (기본 `750ms`)

### 핵심 단축키

- `↑`/`↓` (`k`/`j`): 카드 이동 또는 우측 세션 스크롤
- `←`/`→` (`h`/`l`): 좌측 ↔ 우측 포커스 이동 / 탭 전환
- `a`: 선택한 워커의 **실제 에이전트 TTY 연결**
- `v`: 격리 세션 박스 상세 펼침 토글 (Thinking·툴 결과 전체 보기)
- `F`: 라이브 세션 자동 팔로우(`FOLLOW`/`PAUSED`) 토글
- `z` / `Enter`: 우측 격리 세션 인스펙터 전체화면 줌
- `1`~`5` / `Tab`: 탭 전환 (`Live`, `Diff`, `LLM`, `Msg`, `Infra`)
- `f` / `w`: 워커 필터(`ACTIVE`→`WORKING`→`FAILED`→`ALL`) / 워크스페이스 범위 전환
- `x` / `r` / `t` / `?` / `q`: 실행 중 태스크 취소 / 새로고침 / 테마 전환 / 도움말 / 종료

### 확장 인터페이스 (서비스 추상화)

코어 TUI 코드를 수정하지 않고 Go 인터페이스(`RunWithDeps`) 또는 환경 변수로 모든 구성 요소를 교체·확장할 수 있습니다.

- `BoardSource`: 로컬 디스패처 외 원격 A2A/HTTP 보드 어댑터 주입 가능
- `SessionSource` + `SessionRegistry`: `tty-log`, `pi`, `codex`, `claude`, `generic-jsonl`(`DOK3_TUI_SESSION_DIRS`) 기본 내장 + 임의 에이전트 플러그인 등록 가능
- `TTYAttacher` + `TTYAttachRegistry`: `DOK3_TUI_ATTACH_CMD_<AGENT>` 또는 `DOK3_TUI_ATTACH_CMD` 템플릿(`{agent}`, `{session}`, `{session_file}`, `{cwd}`, `{task_id}`)으로 임의 CLI/tmux/docker TTY 연결 지원
- `InfraProbe` / `GatewayLogSource` / `ProcessProbe` / `DiffProvider`: 환경·OS별 프로브 및 diff 공급자 자유 교체 (`DOK3_TUI_WATCH_PROCS`, `DOK3_TUI_EAST_ASIAN_WIDTH=1` 지원)

---

## 中文

### 概述

`dok3orchestrator tui`（别名：`dok3orchestrator console`）是基于 Bubble Tea 的多智能体实时监控控制台。纯本地运行，零额外 LLM 调用开销，无任何硬编码主机或特定厂商依赖。

- **左侧三栏角色分离**：
  1. `ORCHESTRATOR`：协调者租约（`leader`、`term`、剩余 `TTL`）、工作区汇总及最新任务动态。
  2. `WORKERS`：动态状态点（`⠋` 运行中、`◌` 排队、`✓` 完成、`✗` 失败）、任务标题与实时会话当前动作。默认启用 `ACTIVE` 批次过滤并自动限定当前 Git 工作区（按 `w` 切换 `ALL`）。
  3. `INFRA / AUX`：动态检测 `dok3-mcp`、可选配置的 API 端点及用户自定义监控进程（`DOK3_TUI_WATCH_PROCS`）。
- **右侧独立实时会话框 & 5 个检查标签页**：
  - `1:Live`：顶部 2 行精简元信息 + 水平分隔线 + **高屏独立边框会话框**，原样实时呈现智能体会话输出（`▶ USER`、`💭 THINKING`、`● 工具(参数)`、`⎿ 输出`、`◀ ASSISTANT`、`✗ ERROR` 或原始 ANSI TTY 日志），默认开启 `FOLLOW` 自动滚动跟踪。
  - `2:Diff`：实时 `git branch`、`git status --short`、`git diff --stat` 与彩色 `git diff`。
  - `3:LLM`：可选配置的 LLM 端点/上游健康状态、模型列表与网关调用日志。
  - `4:Msg`：完整协作板 `delegate` / `reply` 消息记录。
  - `5:Infra`：协调者租约、任务池状态、跨平台进程探测与命名会话列表。
- **真实智能体 TTY 直连（`a` 键）**：
  - 选中任意 Worker 后按 `a`，通过 `tea.ExecProcess` 临时交出终端并直接进入真实智能体交互式 TTY（`pi --session ...`、`codex resume ...`、`claude --resume ...` 或通过 `DOK3_TUI_ATTACH_CMD` 自定义的任意命令）；退出后无缝返回 TUI。

### 常用命令与快捷键

```bash
dok3orchestrator tui --workspace /path/to/repo --interval 750ms
```

- `↑`/`↓`（`k`/`j`）：切换卡片 / 滚动右侧会话
- `←`/`→`（`h`/`l`）：切换左右焦点 / 切换标签页
- `a`：直连所选 Worker 的**真实智能体 TTY**
- `v` / `F` / `z`：展开完整思考与工具输出 / 切换自动跟踪 / 右侧全屏缩放
- `1`–`5` / `Tab`：切换标签页（`Live` / `Diff` / `LLM` / `Msg` / `Infra`）
- `f` / `w` / `x` / `r` / `t` / `?` / `q`：过滤状态 / 工作区范围 / 取消任务 / 刷新 / 亮暗主题 / 帮助 / 退出

### 开放扩展点

通过 `internal/tui/interfaces.go`（`RunWithDeps`）或环境变量即可无侵入接入任意外部智能体与后端：

- `BoardSource` / `InfraProbe` / `GatewayLogSource` / `ProcessProbe` / `DiffProvider`
- `SessionSource` + `SessionRegistry`（内置 `tty-log`、`pi`、`codex`、`claude`、`DOK3_TUI_SESSION_DIRS`）
- `TTYAttacher` + `TTYAttachRegistry`（支持 `DOK3_TUI_ATTACH_CMD_<AGENT>` / `DOK3_TUI_ATTACH_CMD` 模板变量 `{agent}`、`{session}`、`{session_file}`、`{cwd}`、`{task_id}`）
- `DOK3_TUI_EAST_ASIAN_WIDTH=1`：适配宽字符模糊符号宽度为 2 的终端环境
