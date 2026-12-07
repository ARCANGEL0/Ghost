package agent

import (
	"context"
	"errors"
	"time"

	"charm.land/fantasy"
)

const providerRetryCooldown = 5 * time.Second

type automaticRetryModel struct {
	fantasy.LanguageModel
	maxRetries int
	cooldown   time.Duration
	onRetry    func(error, int, time.Duration)
	sleep      func(context.Context, time.Duration) error
}

func (m *automaticRetryModel) Stream(ctx context.Context, call fantasy.Call) (fantasy.StreamResponse, error) {
	return func(yield func(fantasy.StreamPart) bool) {
		retries := 0
		for {
			stream, err := m.LanguageModel.Stream(ctx, call)
			if err == nil && stream == nil {
				err = errors.New("model returned an empty stream")
			}
			if err == nil {
				finished := false
				for part := range stream {
					if part.Type == fantasy.StreamPartTypeError {
						err = part.Error
						if err == nil {
							err = errors.New("model stream failed")
						}
						break
					}
					if part.Type == fantasy.StreamPartTypeFinish {
						finished = true
					}
					if !yield(part) {
						return
					}
				}
				if err == nil {
					if finished {
						return
					}
					err = fantasy.NewIncompleteStreamError()
				}
			}

			if retries >= m.maxRetries || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				yield(fantasy.StreamPart{Type: fantasy.StreamPartTypeError, Error: err})
				return
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				yield(fantasy.StreamPart{Type: fantasy.StreamPartTypeError, Error: ctxErr})
				return
			}

			retries++
			if m.onRetry != nil {
				m.onRetry(err, retries, m.cooldown)
			}
			sleep := m.sleep
			if sleep == nil {
				sleep = waitForProviderRetry
			}
			if err := sleep(ctx, m.cooldown); err != nil {
				yield(fantasy.StreamPart{Type: fantasy.StreamPartTypeError, Error: err})
				return
			}
		}
	}, nil
}

func waitForProviderRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
