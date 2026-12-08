package a2a

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/LeeYudok/dok3orchestrator/internal/board"
)

// enrichTaskLiveSession 은 실행 중(working)이거나 최근 실행된 서브워커 태스크에
// 실제 로컬 에이전트 세션 JSONL(pi 등)의 최신 툴 콜·행동 스트림을 실시간 주입하고,
// 세션 진행에 따라 To-do 단계를 하나씩 순차 전진시킨다.
func enrichTaskLiveSession(res any) any {
	switch v := res.(type) {
	case board.Task:
		enrichOneTask(&v)
		return v
	case *board.Task:
		if v != nil {
			enrichOneTask(v)
		}
		return v
	default:
		return res
	}
}

func enrichOneTask(t *board.Task) {
	if t == nil || (t.State != "working" && t.State != "submitted") {
		return
	}
	if !strings.EqualFold(t.Assignee, "pi") {
		return
	}
	path := findPiSessionFile(t.SessionRef, t.CreatedAt)
	if path == "" {
		return
	}
	allEvents := tailPiSessionEvents(path, 64)
	if len(allEvents) == 0 {
		return
	}
	stream := allEvents
	if len(stream) > 8 {
		stream = stream[len(stream)-8:]
	}
	t.LiveStream = stream
	latest := stream[len(stream)-1]
	t.LiveAction = latest

	// 명시적 done 단계가 아직 없는 working 플랜이면 세션 이벤트 진행에 맞춰 To-do를 하나씩 전진
	advancePlanFromSessionEvents(t.Plan, allEvents, latest)
}

func advancePlanFromSessionEvents(plan []board.PlanStep, events []string, latest string) {
	n := len(plan)
	if n == 0 || len(events) == 0 {
		return
	}
	// 워커가 이미 명시적으로 단계들을 체크한 경우(2개 이상 done 또는 explicit detail 다수) 존중
	explicitDone := 0
	for _, s := range plan {
		if s.Status == "done" {
			explicitDone++
		}
	}
	if explicitDone > 0 {
		for i := range plan {
			if plan[i].Status == "in_progress" {
				plan[i].Detail = latest
				break
			}
		}
		return
	}

	// 1. 각 To-do 단계의 핵심 키워드가 세션 이벤트에서 마지막으로 관찰된 위치 탐색
	curIdx := 0
	matchedAny := false
	for i, step := range plan {
		tokens := stepKeywords(step.Title)
		if len(tokens) == 0 {
			continue
		}
		for _, ev := range events {
			low := strings.ToLower(ev)
			for _, tok := range tokens {
				if strings.Contains(low, tok) {
					if i > curIdx {
						curIdx = i
					}
					matchedAny = true
					break
				}
			}
		}
	}
	// 2. 키워드 매칭이 없거나 0번에만 머물러도 툴 콜이 누적되면 1단계씩 순차 전진(마지막 전 단계까지만)
	if !matchedAny || curIdx == 0 {
		stepByTurns := len(events) / 3
		if stepByTurns > n-1 {
			stepByTurns = n - 1
		}
		if stepByTurns > curIdx {
			curIdx = stepByTurns
		}
	}

	for i := range plan {
		switch {
		case i < curIdx:
			plan[i].Status = "done"
		case i == curIdx:
			plan[i].Status = "in_progress"
			plan[i].Detail = latest
		default:
			plan[i].Status = "pending"
		}
	}
}

func stepKeywords(title string) []string {
	repl := strings.NewReplacer(
		"`", " ", "(", " ", ")", " ", ",", " ", ":", " ", ";", " ",
		"·", " ", "→", " ", "/", " ", "[", " ", "]", " ", "\"", " ", "'", " ",
	)
	parts := strings.Fields(strings.ToLower(repl.Replace(title)))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) < 3 {
			continue
		}
		// 파일명·도구명·고유 식별자 우선 추출
		if strings.ContainsAny(p, "._-") || isASCIIAlphaNum(p) {
			out = append(out, p)
		}
	}
	return out
}

func isASCIIAlphaNum(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func findPiSessionFile(sessionRef string, createdAt float64) string {
	dir := os.Getenv("DOK3_TUI_PI_SESSION_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return ""
		}
		dir = filepath.Join(home, ".pi", "agent", "sessions")
	}
	matches, err := filepath.Glob(filepath.Join(dir, "*", "*.jsonl"))
	if err != nil || len(matches) == 0 {
		return ""
	}
	type cand struct {
		path  string
		mtime int64
	}
	cands := make([]cand, 0, len(matches))
	for _, p := range matches {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		if sessionRef != "" && strings.Contains(filepath.Base(p), sessionRef) {
			return p
		}
		cands = append(cands, cand{path: p, mtime: info.ModTime().UnixNano()})
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mtime > cands[j].mtime })
	if createdAt <= 0 || float64(cands[0].mtime)/1e9 >= createdAt-60 {
		return cands[0].path
	}
	return ""
}

func tailPiSessionEvents(path string, limit int) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	const tailBytes = 96 * 1024
	size := info.Size()
	if size > tailBytes {
		_, _ = f.Seek(size-tailBytes, io.SeekStart)
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return nil
	}
	lines := strings.Split(string(raw), "\n")
	events := make([]string, 0, limit)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line[0] != '{' {
			continue
		}
		var rec struct {
			Timestamp string `json:"timestamp"`
			Message   *struct {
				Role         string `json:"role"`
				ErrorMessage string `json:"errorMessage"`
				Content      []struct {
					Type      string         `json:"type"`
					Name      string         `json:"name"`
					Text      string         `json:"text"`
					Arguments map[string]any `json:"arguments"`
				} `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil || rec.Message == nil {
			continue
		}
		if rec.Message.Role != "assistant" {
			continue
		}
		ts := ""
		if len(rec.Timestamp) >= 19 {
			ts = "[" + rec.Timestamp[11:19] + "] "
		}
		if rec.Message.ErrorMessage != "" {
			events = append(events, ts+"ERR: "+compactRunes(rec.Message.ErrorMessage, 96))
			continue
		}
		for _, item := range rec.Message.Content {
			switch item.Type {
			case "toolCall":
				arg := summarizeToolArg(item.Arguments)
				if arg != "" {
					events = append(events, fmt.Sprintf("%s%s(%s)", ts, item.Name, arg))
				} else {
					events = append(events, fmt.Sprintf("%s%s()", ts, item.Name))
				}
			case "text":
				txt := compactRunes(item.Text, 96)
				if txt != "" {
					events = append(events, ts+txt)
				}
			}
		}
	}
	if len(events) > limit {
		events = events[len(events)-limit:]
	}
	return events
}

func summarizeToolArg(args map[string]any) string {
	for _, k := range []string{"command", "path", "file_path", "pattern", "query"} {
		if v, ok := args[k].(string); ok && strings.TrimSpace(v) != "" {
			return compactRunes(v, 72)
		}
	}
	return ""
}

func compactRunes(s string, max int) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " "))
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	r := []rune(s)
	if len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
