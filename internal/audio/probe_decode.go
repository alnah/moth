package audio

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// decodeProbeResponse converts ffprobe JSON stdout into channels and duration.
// It returns wrapped errors for malformed JSON, missing streams, or invalid duration.
func decodeProbeResponse(sourcePath string, data []byte) (Probe, error) {
	var response ffprobeResponse
	if decodeErr := json.Unmarshal(data, &response); decodeErr != nil {
		return Probe{}, fmt.Errorf("audio probe %q decode: %w", sourcePath, decodeErr)
	}
	if len(response.Streams) == 0 {
		return Probe{}, fmt.Errorf("audio probe %q: no audio stream", sourcePath)
	}
	seconds, parseErr := strconv.ParseFloat(strings.TrimSpace(response.Format.Duration), 64)
	if parseErr != nil {
		return Probe{}, fmt.Errorf("audio probe %q duration: %w", sourcePath, parseErr)
	}

	return Probe{
		Channels: response.Streams[0].Channels,
		Duration: time.Duration(seconds * float64(time.Second)),
	}, nil
}

// ffprobeResponse is the ffprobe JSON subset used by Probe.
type ffprobeResponse struct {
	Streams []struct {
		Channels int `json:"channels"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}
