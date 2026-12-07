package model

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/swadhinbiswas/ghost/internal/agent/notify"
	"github.com/swadhinbiswas/ghost/internal/message"
	"github.com/swadhinbiswas/ghost/internal/session"
	"github.com/swadhinbiswas/ghost/internal/ui/chat"
	"github.com/swadhinbiswas/ghost/internal/ui/common"
	"github.com/swadhinbiswas/ghost/internal/ui/styles"
)

func newRetryTestUI() *UI {
	s := styles.DefaultStyles("default")
	com := &common.Common{Styles: &s}
	return &UI{
		session: &session.Session{ID: "session-1"},
		status:  &Status{},
		com:     com,
		chat:    NewChat(com),
	}
}

func addAssistantMessage(ui *UI, id string) *chat.AssistantMessageItem {
	msg := &message.Message{
		ID:     id,
		Role:   message.Assistant,
		Parts:  []message.ContentPart{message.TextContent{Text: "hello"}},
	}
	item := chat.NewAssistantMessageItem(ui.com.Styles, msg)
	ui.chat.AppendMessages(item)
	return item.(*chat.AssistantMessageItem)
}

func retryRendered(item *chat.AssistantMessageItem) bool {
	return strings.Contains(ansi.Strip(item.RawRender(80)), "Trying again")
}

func TestAgentRetryNotificationSetsStatus(t *testing.T) {
	ui := newRetryTestUI()
	item := addAssistantMessage(ui, "msg-1")

	ui.handleAgentNotification(notify.Notification{
		SessionID:    "session-1",
		MessageID:    "msg-1",
		Type:         notify.TypeAgentRetry,
		RetryTitle:   "Provider Error",
		RetryDetails: "Overloaded",
		RetryAttempt: 1,
		RetryMax:     10,
		RetryDelay:   5 * time.Second,
	})

	if !retryRendered(item) {
		t.Fatal("expected assistant message to render retry status after retry notification")
	}
}

func TestAgentRetryClearClearsStatus(t *testing.T) {
	ui := newRetryTestUI()
	item := addAssistantMessage(ui, "msg-1")

	ui.handleAgentNotification(notify.Notification{
		SessionID:    "session-1",
		MessageID:    "msg-1",
		Type:         notify.TypeAgentRetry,
		RetryTitle:   "Provider Error",
		RetryDetails: "Overloaded",
		RetryAttempt: 1,
		RetryMax:     10,
		RetryDelay:   5 * time.Second,
	})
	if !retryRendered(item) {
		t.Fatal("expected assistant message to render retry status after retry notification")
	}

	ui.handleAgentNotification(notify.Notification{
		SessionID: "session-1",
		MessageID: "msg-1",
		Type:      notify.TypeAgentRetryClear,
	})
	if retryRendered(item) {
		t.Fatal("expected assistant message to stop rendering retry after retry clear")
	}
}

func TestAgentRetryDifferentSessionDoesNotAffect(t *testing.T) {
	ui := newRetryTestUI()
	item := addAssistantMessage(ui, "msg-1")

	ui.handleAgentNotification(notify.Notification{
		SessionID:    "session-1",
		MessageID:    "msg-1",
		Type:         notify.TypeAgentRetry,
		RetryTitle:   "Provider Error",
		RetryDetails: "Overloaded",
		RetryAttempt: 1,
		RetryMax:     10,
		RetryDelay:   5 * time.Second,
	})
	if !retryRendered(item) {
		t.Fatal("expected assistant message to render retry status after retry notification")
	}

	// A clear for a different session should not clear the current message.
	ui.handleAgentNotification(notify.Notification{
		SessionID: "session-2",
		MessageID: "msg-1",
		Type:      notify.TypeAgentRetryClear,
	})
	if !retryRendered(item) {
		t.Fatal("expected assistant message to keep rendering retry after clear from different session")
	}
}

func TestAgentRetryDifferentMessageDoesNotAffect(t *testing.T) {
	ui := newRetryTestUI()
	item := addAssistantMessage(ui, "msg-1")
	addAssistantMessage(ui, "msg-2")

	ui.handleAgentNotification(notify.Notification{
		SessionID:    "session-1",
		MessageID:    "msg-2",
		Type:         notify.TypeAgentRetry,
		RetryTitle:   "Provider Error",
		RetryDetails: "Overloaded",
		RetryAttempt: 1,
		RetryMax:     10,
		RetryDelay:   5 * time.Second,
	})
	if retryRendered(item) {
		t.Fatal("expected msg-1 to not render retry when retry is for msg-2")
	}
}

func TestAgentRetryMissingMessageIDIsIgnored(t *testing.T) {
	ui := newRetryTestUI()
	addAssistantMessage(ui, "msg-1")

	ui.handleAgentNotification(notify.Notification{
		SessionID:    "session-1",
		Type:         notify.TypeAgentRetry,
		RetryTitle:   "Provider Error",
		RetryDetails: "Overloaded",
		RetryAttempt: 1,
		RetryMax:     10,
		RetryDelay:   5 * time.Second,
	})

	item := ui.chat.MessageItem("msg-1").(*chat.AssistantMessageItem)
	if retryRendered(item) {
		t.Fatal("expected no retry status when MessageID is empty")
	}
}
