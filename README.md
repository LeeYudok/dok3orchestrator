<div align="center">

# dok3orchestrator-private

**멀티 AI 코딩 에이전트(AGY · Codex · Claude · Pi · Hermes)를 MCP · A2A HTTP · ACP · 실시간 TUI로 통합 오케스트레이션하는 단일 Go 바이너리**

[![Go Version](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Protocols](https://img.shields.io/badge/Protocols-MCP%20%7C%20A2A%20%7C%20ACP-1f6feb?logo=json&logoColor=white)](#architecture)
[![TUI](https://img.shields.io/badge/TUI-Bubble%20Tea%20v1.3-8957e5?logo=gnubash&logoColor=white)](#ecosystem-tui)
[![Build](https://img.shields.io/badge/Build-Single%20Binary-0969da?logo=go&logoColor=white)](#download--installation)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](./LICENSE)

<br/>

<p>
  <a href="#quick-start">
    <img src="https://img.shields.io/badge/Quick%20Start-5%20Min%20Guide-1f6feb?style=for-the-badge&logo=rocket&logoColor=white" alt="Quick Start"/>
  </a>
  <a href="#architecture">
    <img src="https://img.shields.io/badge/Architecture-System%20Map-8957e5?style=for-the-badge&logo=diagramsdotnet&logoColor=white" alt="Architecture"/>
  </a>
</p>

[Demo](#demo) · [Tech Stack](#tech-stack) · [Architecture](#architecture) · [Key Features](#key-features) · [Download & Installation](#download--installation) · [Quick Start](#quick-start) · [MCP Tools](#mcp-tools) · [Ecosystem TUI](#ecosystem-tui) · [Project Structure](#project-structure) · [References](#references--inspirations)

<br/>

**English Docs**: [README.ko.md](./README.ko.md) · [README.zh.md](./README.zh.md) · [README.ja.md](./README.ja.md)

</div>

---

## Demo

<div align="center">
  <img src="./docs/demo.gif" alt="dok3orchestrator-private demo" width="100%"/>
</div>

`dok3orchestrator`는 `agy`(ACP 상주 세션 풀), `codex`(`codex exec --json`), `claude`(`claude -p --output-format json`), `pi`(`pi -p --mode json`), `hermes`(`hermes acp`) 및 `agents.json`에 등록한 사용자 정의 CLI 에이전트들이 **단일 공유 보드(`a2a_board.json`)**와 **단일 지휘권 리스(`coord.json`)** 위에서 작업을 위임·검증·복구·관제하는 **단일 실행파일 Go 오케스트레이터**입니다.

---

## Tech Stack

<div align="center">

![Go](https://img.shields.io/badge/Go%201.24-00ADD8?style=for-the-badge&logo=go&logoColor=white)
![Bubble Tea](https://img.shields.io/badge/Bubble%20Tea%20v1.3-FF6F91?style=for-the-badge&logo=gnubash&logoColor=white)
![MCP](https://img.shields.io/badge/MCP%20stdio-2ea44f?style=for-the-badge&logo=modelcontextprotocol&logoColor=white)
![JSON-RPC 2.0](https://img.shields.io/badge/JSON--RPC%202.0-0969da?style=for-the-badge&logo=json&logoColor=white)
![Git Worktree](https://img.shields.io/badge/Git%20Worktree-F05032?style=for-the-badge&logo=git&logoColor=white)
![GitHub Actions](https://img.shields.io/badge/GitHub%20Actions-2088FF?style=for-the-badge&logo=githubactions&logoColor=white)
![POSIX flock](https://img.shields.io/badge/POSIX%20flock-2f363d?style=for-the-badge&logo=linux&logoColor=white)

</div>

---

## Architecture

<div align="center">
  <img src="./docs/architecture.svg" alt="dok3orchestrator-private architecture" width="100%"/>
</div>

> **단방향 패키지 아키텍처**: `cmd/dok3orchestrator` → `internal/cli` → `internal/mcp` · `internal/a2a` → `internal/dispatch` → `internal/acp` · `internal/codex` · `internal/claude` · `internal/pi` · `internal/board` · `internal/agents` · `internal/monitor` · `internal/tui` 순서로만 의존하며 하위 패키지는 상위를 역참조하지 않습니다.

---

## Key Features

| 기존 멀티 에이전트 협업의 문제 | `dok3orchestrator`의 해결 방식 |
| :--- | :--- |
| 에이전트마다 호출 규약·세션 재개 방식이 다름 | 단일 `Dispatcher`가 `acp` · `codex` · `claude` · `pi` · `command` 실행기를 17개 MCP 도구 및 CLI로 통합 라우팅 |
| 여러 에이전트가 동시에 수정해 작업 트리가 충돌함 | `coord.json` + 파일별 `flock` + `expected_term` CAS 단일 지휘 리스, `-worktree` 태스크별 전용 체크아웃, `ask-group` 병렬 그룹 위임 |
| 중간 오류·할당량 소진·서버 재시작 시 작업이 유실됨 | `until_done`(`DOK3_DONE`) 완료 계약, `verify` 셸 검증 루프, `judge=auto`(`EVIDENCE:` 필수), 30분 쿨다운·`fallback` 승계, `settling` 정리 기록 및 `serve-a2a`/`recover` 자동 복구 |
| 계열별 동시 실행 수·백그라운드 진행 현황 파악이 어려움 | `pool.json` 계열별 상·하한 풀 관리, `GET /monitor/snapshot` 경량 스냅샷, `dok3orchestrator tui` 실시간 3-박스 관제 콘솔 및 `a` 키 직접 TTY 연결 |

- **동적 N-에이전트 레지스트리 (`agents.json`)**: 기본 내장 카드(`agy`, `codex`, `claude`) 외에도 `~/.local/share/dok3orchestrator/agents.json` (`A2A_AGENTS_FILE`)에 `pi`, `hermes` 또는 일반 CLI 에이전트를 추가해 무수정 확장할 수 있습니다.
- **Git 체크포인트 & 안전 정리**: 완료된 태스크의 변경 사항을 로컬 ref(`refs/dok3/checkpoints/`)에 스냅샷(`checkpoint` / `restore`)하고, `origin/main` 반영 검증을 통과한 깨끗한 체크아웃만 `cleanup-worktree --merged`로 안전하게 정리합니다.
- **파일 잠금 & 원자적 저장**: 보드(`a2a_board.json`), 지휘 리스(`coord.json`), 역할(`roles.json`), 풀 설정(`pool.json`)은 각각 전용 `flock`과 임시 파일 rename으로 동시 쓰기 충돌을 방지합니다.

---

## Download & Installation

```bash
# 1. 저장소 복제 및 빌드 (Go 1.24+)
git clone https://github.com/wooring12/dok3orchestrator-private.git
cd dok3orchestrator-private
go build -o ~/.local/bin/dok3orchestrator ./cmd/dok3orchestrator

# 2. 각 AI 코딩 에이전트에 MCP 서버 등록
agy mcp add --env A2A_AGENT_ID=agy dok3orchestrator -- ~/.local/bin/dok3orchestrator mcp
codex mcp add --env A2A_AGENT_ID=codex dok3orchestrator -- ~/.local/bin/dok3orchestrator mcp
claude mcp add dok3orchestrator -e A2A_AGENT_ID=claude -- ~/.local/bin/dok3orchestrator mcp

# 3. (선택) macOS 상주 A2A HTTP 서버 등록 (127.0.0.1:8765, GET /healthz)
./scripts/launchd-serve-a2a.sh install
```

> 데이터 디렉터리 기본 경로는 `~/.local/share/dok3orchestrator`이며 `A2A_AGENTS_FILE`, `A2A_JOBS_FILE`, `A2A_POOL_FILE`, `A2A_PRIVILEGED_WRITE_TOKEN`, `A2A_ALLOW_YOLO` 등으로 동작을 세밀하게 제어할 수 있습니다.

---

## Quick Start

### 1. 에이전트 탐색 & 지휘권 리스(CAS) 획득

```bash
dok3orchestrator cards
dok3orchestrator coord status
dok3orchestrator coord claim -agent codex -expected-term 0
dok3orchestrator role set claude "Cross-reviewer"
```

### 2. 단일 위임 · 명명 세션 · 전용 Git Worktree

```bash
# Pi에 명명 세션(-s)으로 다중 턴 개발 위임
dok3orchestrator ask-agent -agent pi -s feat-auth -sandbox workspace-write -from codex "Add unit tests for auth middleware"
dok3orchestrator ask-agent -agent pi -s feat-auth -sandbox workspace-write -from codex "Run go test and verify coverage"

# AGY · Codex · Claude 직접 위임 및 태스크 전용 worktree 격리
dok3orchestrator ask-agy -s backend -mode auto "Review error handling in internal/dispatch"
dok3orchestrator ask-codex -worktree HEAD -sandbox workspace-write -verify "go test ./..." "Fix edge case and verify"
dok3orchestrator ask-claude -s review -permission-mode plan "Audit recent commits for missing error wrapping"
```

### 3. 병렬 그룹 위임 · 체크포인트 · 머지 후 정리

```bash
dok3orchestrator ask-group -agents codex,claude -worktree HEAD "Review this error handling"
dok3orchestrator group <group-id>
dok3orchestrator checkpoint <task-id>
dok3orchestrator restore <task-id> <checkpoint-commit>
dok3orchestrator cleanup-worktree --merged
```

### 4. 보드 메시지 · 감시 · 자동 복구 · A2A HTTP 서버

```bash
dok3orchestrator send -from codex -to claude -intent review "Please inspect task-101"
dok3orchestrator inbox -peek claude
dok3orchestrator watch -interval 1s -all
dok3orchestrator recover
dok3orchestrator serve-a2a -addr 127.0.0.1:8765 -recover-interval 30s
```

---

## MCP Tools

`dok3orchestrator mcp`는 총 17개의 표준 MCP 도구를 제공합니다.

| 도구 이름 | 역할 | 주요 인자 |
| :--- | :--- | :--- |
| `a2a_discover_agents` | 등록된 Agent Card(`executable`, `executor`), 명명 세션, 최근 태스크, 리스·풀 상태 조회 | — |
| `a2a_coordinator_lease` | 단일 지휘권 리스 관리(`status` \| `claim` \| `renew` \| `handoff`) 및 `expected_term` CAS | `action`, `agent_id`, `expected_term` |
| `a2a_pool` | 계열별 위임 동시성 상·하한 조회 및 설정(`status` \| `set`) | `action`, `family`, `min`, `max`, `max_total` |
| `a2a_agent_role` | 에이전트 역할 라벨 조회·설정·삭제(`list` \| `set` \| `clear`) | `action`, `agent`, `role` |
| `a2a_delegate_to_agent` | 등록된 모든 에이전트(`pi`, `hermes`, `agy`, `codex`, `claude`, `command`)에 통합 위임 | `agent_id`, `prompt`, `session_name`, `worktree_base`, `verify`, `fallback` |
| `acp_delegate_to_agy` | ACP 상주 세션 풀을 통해 AGY에 작업 위임 | `prompt`, `session_name`, `mode`, `model`, `async` |
| `a2a_delegate_to_codex` | `codex exec --json` 브리지 위임 | `prompt`, `agent`, `session_name`, `sandbox`, `thread_id` |
| `a2a_delegate_to_claude` | `claude -p --output-format json` 브리지 위임 | `prompt`, `session_name`, `permission_mode`, `session_id` |
| `acp_session_control` | 실행 중 ACP 세션 제어(`status` \| `cancel` \| `set_mode` \| `set_model` \| `close`) | `action`, `session`, `mode`, `model` |
| `a2a_send_message` | 공유 보드에 메시지 전송(`delegate` \| `review` \| `reply` \| `chat` \| `sync`) | `to_agent`, `content`, `from_agent`, `intent` |
| `a2a_receive_messages` | 에이전트 수신함 조회(최대 20건, `newest` \| `oldest`, `unread_only`, `mark_read`) | `agent_id`, `unread_only`, `mark_read`, `order` |
| `a2a_task_status` | 태스크 상세·`job` 상태 조회 및 상태 갱신 | `task_id`, `state` |
| `a2a_delegate_group` | 단일 커밋 기준 2~16개 워커 병렬 워크트리 그룹 위임 | `agents`, `prompt`, `worktree_base`, `sandbox` |
| `a2a_group_status` | 그룹 위임 배치 및 각 워커 태스크 결과 조회 | `group_id` |
| `a2a_task_checkpoint` | 완료된 태스크 체크아웃의 추적·비무시 파일 상태를 로컬 Git ref로 저장 | `task_id` |
| `a2a_restore_checkpoint` | 저장된 체크포인트 커밋을 새 워크트리와 태스크로 복원 | `task_id`, `commit` |
| `a2a_cleanup_worktree` | `origin/main` 반영 검증 후 완료된 태스크 워크트리 안전 제거 | `task_id`, `published_commit` |

---

## Ecosystem TUI

`dok3orchestrator tui` (별칭: `dok3orchestrator console`)는 LLM 추가 호출 없이 로컬 보드·세션 스트림·Git 상태를 실시간으로 관제하는 Bubble Tea 콘솔입니다.

```bash
dok3orchestrator tui --workspace /path/to/repo --dark --interval 750ms
```

- **좌측 3-박스 역할 분리**: `ORCHESTRATOR`(지휘 리스·TTL) · `WORKERS`(진행 상태·현재 액션) · `INFRA / AUX`(동적 감지 프로세스 및 `DOK3_TUI_WATCH_PROCS`)
- **우측 격리 세션 뷰 & 5개 탭**: `1:Live`(실제 에이전트 세션 트랜스크립트 실시간 팔로우) · `2:Diff`(Git diff) · `3:LLM`(선택적 엔드포인트 헬스) · `4:Msg`(보드 메시지) · `5:Infra`(풀·프로세스·명명 세션)
- **실제 에이전트 TTY 즉시 연결 (`a` 키)**: 선택한 워커의 `pi`/`codex`/`claude` 인터랙티브 CLI에 `tea.ExecProcess`로 직접 진입하고 종료 시 TUI로 복귀합니다. 상세 확장 인터페이스는 [skills/dok3-orchestrator-tui/SKILL.md](./skills/dok3-orchestrator-tui/SKILL.md)를 참고하세요.

---

## Project Structure

```text
dok3orchestrator-private/
├── cmd/dok3orchestrator/          # CLI 진입점 (main.go)
├── docs/                          # 데모 GIF · Excalidraw 아키텍처 다이어그램
├── internal/
│   ├── a2a/                       # A2A HTTP 서버 (/.well-known/agent.json, /monitor/snapshot, /a2a)
│   ├── acp/                       # ACP stdio JSON-RPC 상주 세션 풀 · 취소 · 재개 (+ acptest)
│   ├── agents/                    # 내장 및 동적(agents.json) Agent Card 레지스트리
│   ├── board/                     # 공유 보드 · coord.json 리스 · roles · pool · flock 원자 저장
│   ├── claude/                    # Claude Code (-p --output-format json) 러너
│   ├── cli/                       # 서브커맨드 파서 · watch · coord · role · pool · tui
│   ├── codex/                     # Codex CLI (codex exec --json) 러너 및 진행률 파서
│   ├── datadir/                   # 데이터 디렉터리 (~/.local/share/dok3orchestrator) 해석
│   ├── dispatch/                  # 17개 도구 스키마 · 라우팅 · 작업 루프 · 검증/판정/폴백/체크포인트
│   ├── gate/                      # 개인 게이트 감지
│   ├── jsonrpc/                   # 공용 JSON-RPC 요청/응답 타입
│   ├── mcp/                       # MCP stdio 서버
│   ├── monitor/                   # 민감 경로 제외 읽기 전용 모니터링 스냅샷
│   ├── pi/                        # Pi Coding Agent (-p --mode json) 러너
│   ├── tui/                       # Bubble Tea 3-박스 생태계 TUI 및 TTY 연결·확장 인터페이스
│   └── turnwatch/                 # 에이전트 턴 진행 감시 및 실행 중 JSONL 관찰
├── scripts/                       # AGENTS.yaml 검증 · commit-msg · macOS launchd 등록 스크립트
├── skills/dok3-orchestrator-tui/  # TUI 운영·확장 가이드 스킬 (EN/KO/ZH)
├── .github/workflows/go.yml       # CI (gofmt, go vet, go test -race, AGENTS.yaml)
├── AGENTS.md / AGENTS.yaml        # 에이전트 협업 규칙 및 기계 판독용 아키텍처 명세
├── go.mod / go.sum                # Go 1.24 모듈 정의 (Bubble Tea, Lip Gloss)
├── LICENSE                        # Apache License 2.0
└── NOTICE                         # 원작자 고지 (Copyright (c) 2026 LeeYudok)
```

---

## Development & Verification

```bash
gofmt -l .
go vet ./...
go test -race ./...
./scripts/check-agents-yaml.sh
```

---

## References & Inspirations

| 분류 | 레퍼런스 | 반영된 핵심 설계 패턴 |
| :--- | :--- | :--- |
| **MCP** | [Model Context Protocol](https://modelcontextprotocol.io/) | `internal/mcp` stdio 서버 및 17개 표준 도구 스키마 노출 |
| **A2A** | [Agent2Agent (A2A) Protocol](https://a2a-protocol.org/) | Agent Card 디스커버리(`/.well-known/agent.json`) 및 HTTP 태스크/메시지 브리지 |
| **ACP** | [Agent Client Protocol](https://agentclientprotocol.com/) | `internal/acp` 상주 워커 세션 풀, `session/resume`, 협조적 취소, 모드·모델 제어 |
| **TUI** | [Bubble Tea](https://github.com/charmbracelet/bubbletea) · [Lip Gloss](https://github.com/charmbracelet/lipgloss) | `internal/tui` Elm 아키텍처 기반 3-박스 관제 콘솔 및 `tea.ExecProcess` TTY 연결 |
| **RPC** | [JSON-RPC 2.0 Specification](https://www.jsonrpc.org/specification) | MCP · A2A · ACP 전송 계층 공통 메시지 포맷 |
| **Git Isolation** | [git-worktree](https://git-scm.com/docs/git-worktree) | 태스크/그룹별 격리 체크아웃, 로컬 ref 체크포인트(`refs/dok3/checkpoints/`), 병합 검증 정리 |

---

## License

Distributed under the **Apache License 2.0**. See [LICENSE](./LICENSE) and [NOTICE](./NOTICE) for details.
