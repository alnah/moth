package transcription

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/tools"
)

func TestNormalizeChunkPlanDefaultsAndPreservation(t *testing.T) {
	tests := []struct {
		name    string
		options ChunkPlanOptions
		want    ChunkPlanOptions
	}{
		{
			name: "zero values use defaults",
			options: ChunkPlanOptions{
				InputPath: "/memory/input.mp3",
				OutputDir: "/memory/output",
			},
			want: ChunkPlanOptions{
				InputPath:      "/memory/input.mp3",
				OutputDir:      "/memory/output",
				MaxUploadBytes: defaultMaxUploadBytes,
				ChunkDuration:  defaultChunkDuration,
				Overlap:        defaultChunkOverlap,
			},
		},
		{
			name: "negative max upload and duration use defaults",
			options: ChunkPlanOptions{
				InputPath:      "/memory/input.mp3",
				OutputDir:      "/memory/output",
				MaxUploadBytes: -1,
				ChunkDuration:  -time.Second,
			},
			want: ChunkPlanOptions{
				InputPath:      "/memory/input.mp3",
				OutputDir:      "/memory/output",
				MaxUploadBytes: defaultMaxUploadBytes,
				ChunkDuration:  defaultChunkDuration,
				Overlap:        defaultChunkOverlap,
			},
		},
		{
			name: "custom duration keeps default overlap",
			options: ChunkPlanOptions{
				InputPath:     "/memory/input.mp3",
				OutputDir:     "/memory/output",
				ChunkDuration: time.Minute,
			},
			want: ChunkPlanOptions{
				InputPath:      "/memory/input.mp3",
				OutputDir:      "/memory/output",
				MaxUploadBytes: defaultMaxUploadBytes,
				ChunkDuration:  time.Minute,
				Overlap:        defaultChunkOverlap,
			},
		},
		{
			name: "explicit values are preserved",
			options: ChunkPlanOptions{
				InputPath:      "/memory/input.wav",
				OutputDir:      "/memory/chunks",
				MaxUploadBytes: 1234,
				ChunkDuration:  5 * time.Second,
				Overlap:        time.Second,
			},
			want: ChunkPlanOptions{
				InputPath:      "/memory/input.wav",
				OutputDir:      "/memory/chunks",
				MaxUploadBytes: 1234,
				ChunkDuration:  5 * time.Second,
				Overlap:        time.Second,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := normalizeChunkPlan(test.options)
			if err != nil {
				t.Fatalf("normalizeChunkPlan() error = %v, want nil", err)
			}
			if got != test.want {
				t.Fatalf("normalizeChunkPlan() = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestNormalizeChunkPlanRejectsInvalidOptions(t *testing.T) {
	tests := []struct {
		name    string
		options ChunkPlanOptions
		want    string
	}{
		{
			name: "negative overlap",
			options: ChunkPlanOptions{
				OutputDir:     "/memory/output",
				ChunkDuration: time.Minute,
				Overlap:       -time.Nanosecond,
			},
			want: "negative",
		},
		{
			name: "overlap equals duration",
			options: ChunkPlanOptions{
				OutputDir:     "/memory/output",
				ChunkDuration: time.Minute,
				Overlap:       time.Minute,
			},
			want: "less than chunk duration",
		},
		{
			name: "overlap exceeds duration",
			options: ChunkPlanOptions{
				OutputDir:     "/memory/output",
				ChunkDuration: time.Minute,
				Overlap:       2 * time.Minute,
			},
			want: "less than chunk duration",
		},
		{
			name: "default overlap equals duration",
			options: ChunkPlanOptions{
				OutputDir:     "/memory/output",
				ChunkDuration: defaultChunkOverlap,
			},
			want: "less than chunk duration",
		},
		{
			name: "default overlap exceeds tiny duration",
			options: ChunkPlanOptions{
				OutputDir:     "/memory/output",
				ChunkDuration: time.Nanosecond,
			},
			want: "less than chunk duration",
		},
		{
			name: "missing output directory",
			options: ChunkPlanOptions{
				InputPath: "/memory/input.mp3",
			},
			want: "output directory",
		},
		{
			name: "negative overlap precedes missing output directory",
			options: ChunkPlanOptions{
				Overlap: -time.Second,
			},
			want: "negative",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := normalizeChunkPlan(test.options)
			if err == nil {
				t.Fatal("normalizeChunkPlan() error = nil, want error")
			}
			assertTranscriptionErrorContains(t, err, test.want)
			if got != (ChunkPlanOptions{}) {
				t.Fatalf("normalizeChunkPlan() = %+v, want zero options", got)
			}
		})
	}
}

func TestPlanChunksProducesEmptyPlanForSubNanosecondDuration(t *testing.T) {
	runner := newRecordingAudioRunner(t, audioRunnerOptions{
		Duration:  "0.0000000001",
		ChunkSize: 1,
	})
	client := newOpenAITestClient("https://openai.example.test", runner)

	chunks, err := client.PlanChunks(context.Background(), ChunkPlanOptions{
		InputPath:      "/memory/tiny.mp3",
		OutputDir:      t.TempDir(),
		MaxUploadBytes: 10,
		ChunkDuration:  time.Minute,
		Overlap:        10 * time.Second,
	})
	if err != nil {
		t.Fatalf("PlanChunks() error = %v, want nil", err)
	}
	if len(chunks) != 0 {
		t.Fatalf("len(chunks) = %d, want 0", len(chunks))
	}
	if len(runner.commands) != 1 || runner.commands[0].tool != tools.ToolFFprobe {
		t.Fatalf("commands = %#v, want only ffprobe", runner.commands)
	}
}

func TestPlanChunksProducesSingleChunk(t *testing.T) {
	tests := []struct {
		name          string
		duration      string
		chunkDuration time.Duration
		overlap       time.Duration
		wantDuration  time.Duration
	}{
		{
			name:          "short duration under chunk",
			duration:      "30",
			chunkDuration: time.Minute,
			overlap:       10 * time.Second,
			wantDuration:  30 * time.Second,
		},
		{
			name:          "duration equals step boundary",
			duration:      "50",
			chunkDuration: time.Minute,
			overlap:       10 * time.Second,
			wantDuration:  50 * time.Second,
		},
		{
			name:          "default options for short duration",
			duration:      "30",
			chunkDuration: 0,
			overlap:       0,
			wantDuration:  30 * time.Second,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outputDir := t.TempDir()
			runner := newRecordingAudioRunner(t, audioRunnerOptions{
				Duration:  test.duration,
				ChunkSize: 9,
			})
			client := newOpenAITestClient("https://openai.example.test", runner)

			chunks, err := client.PlanChunks(context.Background(), ChunkPlanOptions{
				InputPath:      "/memory/input.mp3",
				OutputDir:      outputDir,
				MaxUploadBytes: 10,
				ChunkDuration:  test.chunkDuration,
				Overlap:        test.overlap,
			})
			if err != nil {
				t.Fatalf("PlanChunks() error = %v, want nil", err)
			}
			assertTranscriptChunks(t, chunks, []Chunk{
				{
					Path:      filepath.Join(outputDir, "chunk-000.mp3"),
					Offset:    0,
					Duration:  test.wantDuration,
					SizeBytes: 9,
				},
			})
		})
	}
}

func TestPlanChunksSplitsAtDurationAndStepBoundaries(t *testing.T) {
	tests := []struct {
		name     string
		duration string
		options  func(outputDir string) ChunkPlanOptions
		want     []Chunk
	}{
		{
			name:     "duration equals two steps",
			duration: "100",
			options: func(outputDir string) ChunkPlanOptions {
				return ChunkPlanOptions{
					InputPath:      "/memory/input.mp3",
					OutputDir:      outputDir,
					MaxUploadBytes: 10,
					ChunkDuration:  time.Minute,
					Overlap:        10 * time.Second,
				}
			},
			want: []Chunk{
				{Path: "chunk-000.mp3", Offset: 0, Duration: time.Minute, SizeBytes: 9},
				{Path: "chunk-001.mp3", Offset: 50 * time.Second, Duration: 50 * time.Second, SizeBytes: 9},
			},
		},
		{
			name:     "duration past step boundary",
			duration: "51",
			options: func(outputDir string) ChunkPlanOptions {
				return ChunkPlanOptions{
					InputPath:      "/memory/input.mp3",
					OutputDir:      outputDir,
					MaxUploadBytes: 10,
					ChunkDuration:  time.Minute,
					Overlap:        10 * time.Second,
				}
			},
			want: []Chunk{
				{Path: "chunk-000.mp3", Offset: 0, Duration: 51 * time.Second, SizeBytes: 9},
				{Path: "chunk-001.mp3", Offset: 50 * time.Second, Duration: time.Second, SizeBytes: 9},
			},
		},
		{
			name:     "default duration and overlap",
			duration: "600",
			options: func(outputDir string) ChunkPlanOptions {
				return ChunkPlanOptions{
					InputPath:      "/memory/input.mp3",
					OutputDir:      outputDir,
					MaxUploadBytes: 10,
				}
			},
			want: []Chunk{
				{Path: "chunk-000.mp3", Offset: 0, Duration: 10 * time.Minute, SizeBytes: 9},
				{Path: "chunk-001.mp3", Offset: 598 * time.Second, Duration: 2 * time.Second, SizeBytes: 9},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outputDir := t.TempDir()
			runner := newRecordingAudioRunner(t, audioRunnerOptions{
				Duration:  test.duration,
				ChunkSize: 9,
			})
			client := newOpenAITestClient("https://openai.example.test", runner)

			chunks, err := client.PlanChunks(context.Background(), test.options(outputDir))
			if err != nil {
				t.Fatalf("PlanChunks() error = %v, want nil", err)
			}
			for index := range test.want {
				test.want[index].Path = filepath.Join(outputDir, test.want[index].Path)
			}
			assertTranscriptChunks(t, chunks, test.want)
			for index, want := range test.want {
				assertFFmpegSplitCommand(
					t,
					runner.ffmpegCommand(index),
					"/memory/input.mp3",
					want.Offset,
					want.Duration,
				)
			}
		})
	}
}

func TestPlanChunksEnforcesUploadSizeBoundary(t *testing.T) {
	tests := []struct {
		name           string
		maxUploadBytes int64
		chunkSize      int
		wantError      string
	}{
		{
			name:           "below limit accepted",
			maxUploadBytes: 10,
			chunkSize:      9,
		},
		{
			name:           "at limit rejected",
			maxUploadBytes: 10,
			chunkSize:      10,
			wantError:      "under",
		},
		{
			name:           "above limit rejected",
			maxUploadBytes: 10,
			chunkSize:      11,
			wantError:      "under",
		},
		{
			name:           "zero max upload uses default",
			maxUploadBytes: 0,
			chunkSize:      9,
		},
		{
			name:           "negative max upload uses default",
			maxUploadBytes: -5,
			chunkSize:      9,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := newRecordingAudioRunner(t, audioRunnerOptions{
				Duration:  "30",
				ChunkSize: test.chunkSize,
			})
			client := newOpenAITestClient("https://openai.example.test", runner)

			chunks, err := client.PlanChunks(context.Background(), ChunkPlanOptions{
				InputPath:      "/memory/input.mp3",
				OutputDir:      t.TempDir(),
				MaxUploadBytes: test.maxUploadBytes,
				ChunkDuration:  time.Minute,
				Overlap:        10 * time.Second,
			})
			if test.wantError != "" {
				if err == nil {
					t.Fatal("PlanChunks() error = nil, want error")
				}
				assertTranscriptionErrorContains(t, err, test.wantError)
				if chunks != nil {
					t.Fatalf("chunks = %#v, want nil", chunks)
				}
				return
			}
			if err != nil {
				t.Fatalf("PlanChunks() error = %v, want nil", err)
			}
			if len(chunks) != 1 || chunks[0].SizeBytes != int64(test.chunkSize) {
				t.Fatalf("chunks = %#v, want one chunk of %d bytes", chunks, test.chunkSize)
			}
		})
	}
}

func TestPlanChunksValidatesOptionsBeforeTools(t *testing.T) {
	tests := []struct {
		name          string
		chunkDuration time.Duration
		overlap       time.Duration
		omitOutputDir bool
		wantError     string
	}{
		{
			name:          "negative overlap",
			chunkDuration: time.Minute,
			overlap:       -time.Second,
			wantError:     "negative",
		},
		{
			name:          "overlap equals duration",
			chunkDuration: time.Minute,
			overlap:       time.Minute,
			wantError:     "less than chunk duration",
		},
		{
			name:          "overlap exceeds duration",
			chunkDuration: time.Minute,
			overlap:       2 * time.Minute,
			wantError:     "less than chunk duration",
		},
		{
			name:          "default overlap equals duration",
			chunkDuration: defaultChunkOverlap,
			wantError:     "less than chunk duration",
		},
		{
			name:          "default overlap exceeds duration",
			chunkDuration: time.Second,
			wantError:     "less than chunk duration",
		},
		{
			name:          "missing output directory",
			omitOutputDir: true,
			wantError:     "output directory",
		},
		{
			name:          "negative overlap precedes missing output directory",
			overlap:       -time.Second,
			omitOutputDir: true,
			wantError:     "negative",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := newRecordingAudioRunner(t, audioRunnerOptions{
				Duration:  "60",
				ChunkSize: 1,
			})
			client := newOpenAITestClient("https://openai.example.test", runner)
			options := ChunkPlanOptions{
				InputPath:      "/memory/input.mp3",
				MaxUploadBytes: 10,
				ChunkDuration:  test.chunkDuration,
				Overlap:        test.overlap,
			}
			if !test.omitOutputDir {
				options.OutputDir = t.TempDir()
			}

			chunks, err := client.PlanChunks(context.Background(), options)
			if err == nil {
				t.Fatal("PlanChunks() error = nil, want error")
			}
			assertTranscriptionErrorContains(t, err, test.wantError)
			if chunks != nil {
				t.Fatalf("chunks = %#v, want nil", chunks)
			}
			if len(runner.commands) != 0 {
				t.Fatalf("commands = %#v, want validation to fail before tools", runner.commands)
			}
		})
	}
}
