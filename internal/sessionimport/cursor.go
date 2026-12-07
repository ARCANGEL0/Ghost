package sessionimport

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type cursorRecord struct {
	Role    string `json:"role"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type cursorSession struct {
	ID    string
	Title string
	Path  string
}

func cursorFile(path string) ([]Message, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open Cursor session: %w", err)
	}
	defer file.Close()

	reader := bufio.NewScanner(file)
	reader.Buffer(make([]byte, 64*1024), maxLineBytes)
	var importedMessages []Message
	for reader.Scan() {
		var record cursorRecord
		if json.Unmarshal(reader.Bytes(), &record) != nil || (record.Role != "user" && record.Role != "assistant") {
			continue
		}
		text, calls, results := readMessageContent(record.Message.Content, 0)
		text = strings.TrimSpace(text)
		if len(text) > maxMessageBytes {
			text = text[:maxMessageBytes] + "\n[message shortened during import]"
		}
		for i := range calls {
			if calls[i].ID == "" {
				calls[i].ID = fmt.Sprintf("cursor-%d-%d", len(importedMessages)+1, i+1)
			}
		}
		if text != "" || len(calls) > 0 {
			importedMessages = append(importedMessages, Message{Role: record.Role, Text: text, ToolCalls: calls})
		}
		for _, result := range results {
			importedMessages = append(importedMessages, Message{Role: "tool", ToolResults: []ToolResult{result}})
		}
		if len(importedMessages) > maxMessages {
			return nil, errors.New("Cursor session has too many messages to import")
		}
	}
	if err := reader.Err(); err != nil {
		return nil, fmt.Errorf("read Cursor session: %w", err)
	}
	if len(importedMessages) == 0 {
		return nil, errors.New("Cursor session contains no importable messages")
	}
	return importedMessages, nil
}

func findCursorSession(reference string) (cursorSession, error) {
	if len(reference) > 256 || strings.ContainsAny(reference, "\x00\n\r") {
		return cursorSession{}, errors.New("invalid Cursor session reference")
	}
	root := os.Getenv("CURSOR_HOME")
	if root == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return cursorSession{}, fmt.Errorf("find Cursor config: %w", err)
		}
		root = filepath.Join(homeDir, ".cursor")
	}
	projectsDir := filepath.Join(root, "projects")
	query := strings.ToLower(strings.TrimSpace(reference))
	var directMatches []cursorSession
	var promptMatches []cursorSession
	err := filepath.WalkDir(projectsDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == projectsDir {
				return walkErr
			}
			return nil
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") || filepath.Base(filepath.Dir(path)) != "agent-transcripts" && filepath.Base(filepath.Dir(filepath.Dir(path))) != "agent-transcripts" {
			return nil
		}
		id := sessionIDFromPath(path)
		session := cursorSession{ID: id, Title: cursorSessionTitle(root, id), Path: path}
		if id == reference {
			directMatches = append(directMatches, session)
			return nil
		}
		if strings.Contains(strings.ToLower(session.Title), query) || strings.Contains(strings.ToLower(firstCursorPrompt(path)), query) {
			promptMatches = append(promptMatches, session)
		}
		return nil
	})
	if err != nil {
		return cursorSession{}, fmt.Errorf("find Cursor session: %w", err)
	}
	if len(directMatches) > 1 {
		return cursorSession{}, fmt.Errorf("Cursor session ID %q matches more than one file", reference)
	}
	if len(directMatches) == 1 {
		return directMatches[0], nil
	}
	if len(promptMatches) > 1 {
		return cursorSession{}, fmt.Errorf("more than one Cursor session matches %q; use its session ID", reference)
	}
	if len(promptMatches) == 0 {
		return cursorSession{}, fmt.Errorf("Cursor session %q was not found under %s", reference, projectsDir)
	}
	return promptMatches[0], nil
}

func cursorSessionTitle(root, id string) string {
	chatsDir := filepath.Join(root, "chats")
	workspaces, err := os.ReadDir(chatsDir)
	if err != nil {
		return ""
	}
	for _, workspace := range workspaces {
		if !workspace.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(chatsDir, workspace.Name(), id, "meta.json"))
		if err != nil {
			continue
		}
		var metadata struct {
			Title string `json:"title"`
		}
		if json.Unmarshal(data, &metadata) == nil && strings.TrimSpace(metadata.Title) != "" {
			return strings.TrimSpace(metadata.Title)
		}
	}
	return ""
}

func firstCursorPrompt(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	reader := bufio.NewScanner(file)
	reader.Buffer(make([]byte, 64*1024), maxLineBytes)
	for reader.Scan() {
		var record cursorRecord
		if json.Unmarshal(reader.Bytes(), &record) == nil && record.Role == "user" {
			return strings.TrimSpace(readContent(record.Message.Content, 0))
		}
	}
	return ""
}
