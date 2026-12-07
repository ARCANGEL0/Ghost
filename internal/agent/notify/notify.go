package notify

import "time"

type Type string

const (
	TypeAgentFinished   Type = "agent_finished"
	TypeAgentRetry      Type = "agent_retry"
	TypeAgentRetryClear Type = "agent_retry_clear"
)

type Notification struct {
	SessionID    string
	SessionTitle string
	MessageID    string
	Type         Type
	RetryTitle   string
	RetryDetails string
	RetryAttempt int
	RetryMax     int
	RetryDelay   time.Duration
}
