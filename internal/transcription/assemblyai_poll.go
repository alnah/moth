package transcription

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (client *AssemblyAIClient) pollTranscript(
	ctx context.Context,
	apiKey string,
	transcriptID string,
) (assemblyAITranscript, error) {
	for {
		transcript, err := client.fetchTranscript(ctx, apiKey, transcriptID)
		if err != nil {
			return assemblyAITranscript{}, err
		}

		switch transcript.Status {
		case assemblyAIStatusCompleted:
			return transcript, nil
		case assemblyAIStatusError:
			return assemblyAITranscript{}, assemblyAITranscriptError(transcript, apiKey)
		case assemblyAIStatusQueued, assemblyAIStatusProcessing:
			if err := client.waitForNextPoll(ctx); err != nil {
				return assemblyAITranscript{}, err
			}
		default:
			return assemblyAITranscript{}, fmt.Errorf(
				"assemblyai transcription: unexpected transcript status %q",
				transcript.Status,
			)
		}
	}
}

// waitForNextPoll sleeps one poll interval and stops early when the context ends.
// It checks the injected clock against the context deadline before sleeping.
func (client *AssemblyAIClient) waitForNextPoll(ctx context.Context) error {
	now := client.now()
	if deadline, found := ctx.Deadline(); found && !now.Before(deadline) {
		return fmt.Errorf("assemblyai transcription: poll wait: %w", context.DeadlineExceeded)
	}

	timer := time.NewTimer(client.pollInterval())
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("assemblyai transcription: poll wait: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

func assemblyAITranscriptError(transcript assemblyAITranscript, apiKey string) error {
	detail := strings.ReplaceAll(strings.TrimSpace(transcript.Error), apiKey, "[redacted]")
	detail = assemblyAITruncateDetail(detail)
	if detail == "" {
		detail = "provider reported an error without detail"
	}

	return fmt.Errorf("assemblyai transcription failed: %s", detail)
}

// assemblyAITruncateDetail bounds provider text embedded in an error message.
func assemblyAITruncateDetail(detail string) string {
	if len(detail) <= assemblyAIErrorBodyMax {
		return detail
	}

	return strings.ToValidUTF8(detail[:assemblyAIErrorBodyMax], "")
}
