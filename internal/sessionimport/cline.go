package sessionimport

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type clineRecord struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

func clineFile(path string) ([]Message, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open Cline session: %w", err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	if err := consumeArrayStart(decoder); err != nil {
		return nil, fmt.Errorf("read Cline session: %w", err)
	}
	var importedMessages []Message
	for decoder.More() {
		var record clineRecord
		if err := decoder.Decode(&record); err != nil {
			return nil, fmt.Errorf("read Cline session: %w", err)
		}
		if record.Role != "user" && record.Role != "assistant" {
			continue
		}
		text, calls, results := readMessageContent(record.Content, 0)
		text = strings.TrimSpace(text)
		if len(text) > maxMessageBytes {
			text = text[:maxMessageBytes] + "\n[message shortened during import]"
		}
		if text != "" || len(calls) > 0 {
			importedMessages = append(importedMessages, Message{Role: record.Role, Text: text, ToolCalls: calls})
		}
		for _, result := range results {
			importedMessages = append(importedMessages, Message{Role: "tool", ToolResults: []ToolResult{result}})
		}
		if len(importedMessages) > maxMessages {
			return nil, errors.New("Cline session has too many messages to import")
		}
	}
	if _, err := decoder.Token(); err != nil {
		return nil, fmt.Errorf("read Cline session: %w", err)
	}
	if len(importedMessages) == 0 {
		return nil, errors.New("Cline session contains no importable messages")
	}
	return importedMessages, nil
}

func findClineSession(reference string) (string, error) {
	if len(reference) > 256 || strings.ContainsAny(reference, "\x00\n\r") {
		return "", errors.New("invalid Cline session reference")
	}
	tasksDirs, err := clineTasksDirs()
	if err != nil {
		return "", err
	}
	query := strings.ToLower(strings.TrimSpace(reference))
	var directMatches []string
	var promptMatches []string
	for _, tasksDir := range tasksDirs {
		tasks, err := os.ReadDir(tasksDir)
		if err != nil {
			continue
		}
		for _, task := range tasks {
			if !task.IsDir() {
				continue
			}
			path := filepath.Join(tasksDir, task.Name(), "api_conversation_history.json")
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
				continue
			}
			if task.Name() == reference {
				directMatches = append(directMatches, path)
				continue
			}
			if strings.Contains(strings.ToLower(firstClinePrompt(path)), query) {
				promptMatches = append(promptMatches, path)
			}
		}
	}
	if len(directMatches) > 1 {
		return "", fmt.Errorf("Cline session ID %q matches more than one file", reference)
	}
	if len(directMatches) == 1 {
		return directMatches[0], nil
	}
	if len(promptMatches) > 1 {
		return "", fmt.Errorf("more than one Cline session matches %q; use its task ID", reference)
	}
	if len(promptMatches) == 0 {
		return "", fmt.Errorf("Cline session %q was not found", reference)
	}
	return promptMatches[0], nil
}

func clineTasksDirs() ([]string, error) {
	if storageDir := os.Getenv("CLINE_GLOBAL_STORAGE_DIR"); storageDir != "" {
		return []string{filepath.Join(storageDir, "tasks")}, nil
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("find Cline config: %w", err)
	}
	var dirs []string
	for _, product := range []string{"Code", "Code - OSS", "Code - Insiders", "VSCodium"} {
		dirs = append(dirs, filepath.Join(configDir, product, "User", "globalStorage", "saoudrizwan.claude-dev", "tasks"))
	}
	return dirs, nil
}

func firstClinePrompt(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	if consumeArrayStart(decoder) != nil {
		return ""
	}
	for decoder.More() {
		var record clineRecord
		if decoder.Decode(&record) != nil {
			return ""
		}
		if record.Role == "user" {
			text := strings.TrimSpace(readContent(record.Content, 0))
			if text != "" {
				return text
			}
		}
	}
	return ""
}

func consumeArrayStart(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if delimiter, ok := token.(json.Delim); !ok || delimiter != '[' {
		return errors.New("expected a JSON message array")
	}
	return nil
}
