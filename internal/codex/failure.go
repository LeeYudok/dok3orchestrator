package codex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"
)

// failedEventMessage prefers the terminal failure over transport warnings.
// Bad or incomplete lines do not hide diagnostic events that were received.
func failedEventMessage(stdout []byte) string {
	var lastError, lastFailure string
	sc := bufio.NewScanner(bytes.NewReader(stdout))
	sc.Buffer(make([]byte, 64*1024), maxJSONLLine)
	for sc.Scan() {
		var event struct {
			Type    string `json:"type"`
			Message string `json:"message"`
			Error   struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &event) != nil {
			continue
		}
		switch event.Type {
		case "turn.failed":
			if message := strings.TrimSpace(event.Error.Message); message != "" {
				lastFailure = message
			}
		case "error":
			if message := strings.TrimSpace(event.Message); message != "" {
				lastError = message
			}
		}
	}
	if lastFailure != "" {
		return lastFailure
	}
	return lastError
}
