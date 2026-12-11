package cli

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"

	"github.com/alnah/moth/internal/audio"
	"github.com/alnah/moth/internal/audit"
	"github.com/alnah/moth/internal/browser"
	"github.com/alnah/moth/internal/config"
	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/egress"
	"github.com/alnah/moth/internal/extract"
	"github.com/alnah/moth/internal/httpclient"
	"github.com/alnah/moth/internal/httpdownload"
	"github.com/alnah/moth/internal/limits"
	"github.com/alnah/moth/internal/pdf2txt"
	"github.com/alnah/moth/internal/podcast"
	"github.com/alnah/moth/internal/supervisor"
	"github.com/alnah/moth/internal/tools"
	"github.com/alnah/moth/internal/transcription"
	"github.com/alnah/moth/internal/webfetch"
	"github.com/alnah/moth/internal/websearch"
	"github.com/alnah/moth/internal/youtube"
	"github.com/alnah/moth/internal/ytdlp"
)

// Dependencies contains the narrow services the CLI orchestrates.
type Dependencies struct {
	WebSearch     WebSearchService
	WebFetch      WebFetchService
	YouTube       YouTubeService
	YTDLP         YTDLPService
	Podcast       PodcastService
	PodcastAudio  PodcastAudioService
	PDF2Text      PDF2TextService
	Audio         AudioService
	Transcription TranscriptionService
	Tools         ToolsService
	Browser       BrowserService
}

// WebSearchService searches web, image, and video indexes.
type WebSearchService interface {
	SearchWeb(context.Context, websearch.Options) (content.Pack, error)
	SearchImages(context.Context, websearch.Options) (content.Pack, error)
	SearchVideos(context.Context, websearch.Options) (content.Pack, error)
}

// WebFetchService fetches one URL into a normalized content pack.
type WebFetchService interface {
	Fetch(context.Context, webfetch.Request) (content.Pack, error)
}

// rawFetchService is the optional exact-body capability of WebFetchService.
// The production fetcher implements it; injected test fakes may fetch only.
type rawFetchService interface {
	FetchRaw(context.Context, webfetch.Request) ([]byte, string, error)
}

var _ rawFetchService = (*webfetch.Fetcher)(nil)

// YouTubeService exposes YouTube Data API content commands.
type YouTubeService interface {
	SearchVideos(context.Context, youtube.SearchOptions) (content.Pack, error)
	VideoDetails(context.Context, youtube.VideoDetailsOptions) (content.Pack, error)
}

// YTDLPService exposes yt-dlp acquisition commands.
type YTDLPService interface {
	Metadata(context.Context, ytdlp.MetadataRequest) (content.Item, error)
	DownloadSubtitles(context.Context, ytdlp.SubtitleRequest) (ytdlp.SubtitleFiles, error)
	ExtractAudio(context.Context, ytdlp.AudioRequest) (ytdlp.AudioFile, error)
}

// PodcastService exposes Podcast Index discovery commands.
type PodcastService interface {
	Search(context.Context, podcast.SearchOptions) (content.Pack, error)
	EpisodesByFeedID(context.Context, podcast.EpisodesByFeedIDOptions) (content.Pack, error)
	EpisodeTranscript(context.Context, podcast.TranscriptRequest) (podcast.TranscriptDocument, error)
}

// PodcastAudioService downloads podcast episode audio from feeds.
type PodcastAudioService interface {
	DownloadEpisodeAudio(context.Context, podcast.AudioDownloadOptions) (podcast.AudioFile, error)
	DownloadEpisodeAudioToFile(context.Context, podcast.AudioDownloadOptions, string) (podcast.AudioFile, error)
}

// PDF2TextService extracts text from PDFs.
type PDF2TextService interface {
	Extract(context.Context, string, pdf2txt.Options) (content.Item, error)
}

// AudioService prepares an audio file for transcription.
type AudioService interface {
	Prepare(context.Context, string) (audio.Prepared, error)
}

// TranscriptionService transcribes audio through one provider router.
type TranscriptionService interface {
	Transcribe(context.Context, transcription.Request) (transcription.Result, error)
	Capabilities(transcription.Provider) transcription.Capabilities
}

// ToolsService reports external tool status.
type ToolsService interface {
	Doctor(context.Context, tools.DoctorOptions) (tools.DoctorReport, error)
}

// BrowserService exposes stable browser capabilities without Rod details.
type BrowserService interface {
	Start(context.Context, browser.StartRequest) (browser.BrowserStatus, error)
	Stop(context.Context, browser.StopRequest) (browser.BrowserStatus, error)
	Status(context.Context, browser.StatusRequest) (browser.BrowserStatus, error)
	Connect(context.Context, browser.ConnectRequest) (browser.BrowserStatus, error)
	Prune(context.Context, browser.MaintenanceOptions) (browser.ReapReport, error)
	ReapAll(context.Context, browser.ReapOptions) (browser.ReapReport, error)
	OpenPage(context.Context, browser.OpenPageRequest) (browser.PageInfo, error)
	ListPages(context.Context, browser.SessionRequest) ([]browser.PageInfo, error)
	SwitchPage(context.Context, browser.PageSelection) (browser.PageInfo, error)
	ClosePage(context.Context, browser.PageSelection) error
	Click(context.Context, browser.InteractionRequest) error
	Input(context.Context, browser.InputRequest) error
	Wait(context.Context, browser.WaitRequest) error
	ResponseMetadata(context.Context, browser.ResponseMetadataRequest) (browser.ResponseMetadata, error)
	AccessibilityTree(context.Context, browser.AccessibilityRequest) (browser.AccessibilityTree, error)
	DetectManualChallenge(context.Context, browser.ManualChallengeRequest) (browser.ManualChallengeResult, error)
	Screenshot(context.Context, browser.ScreenshotRequest) error
	PDF(context.Context, browser.PDFRequest) error
	Download(context.Context, browser.DownloadRequest) (browser.CapturedDownload, error)
}

type defaultDependencyOptions struct {
	Limits                 limits.Options
	NoInput                bool
	BrowserBin             string
	BrowserBackend         string
	BrowserIsolation       string
	BrowserMode            string
	BrowserApprovalHosts   []string
	BrowserCriticalActions []string
	BrowserAllowHosts      []string
	BrowserAllowPorts      []int
	BrowserImage           string
	BrowserSeccompProfile  string
}

type defaultDependencySet struct {
	Dependencies
	supervisorClient *supervisor.Client
}

type defaultDependencyRuntime struct {
	options *rootFlags
	set     defaultDependencySet
}

func newDefaultDependencyRuntime(options *rootFlags) *defaultDependencyRuntime {
	return &defaultDependencyRuntime{options: options}
}

func (runtime *defaultDependencyRuntime) fill(deps *Dependencies) {
	if dependenciesComplete(*deps) {
		return
	}

	runtime.set = defaultDependencyFactory(defaultDependencyOptions{
		Limits:                 runtime.options.Runtime.Limits,
		NoInput:                runtime.options.Terminal.NoInput,
		BrowserBin:             runtime.options.Runtime.BrowserBin,
		BrowserBackend:         runtime.options.Runtime.BrowserBackend,
		BrowserIsolation:       runtime.options.Runtime.BrowserIsolation,
		BrowserMode:            runtime.options.Runtime.BrowserMode,
		BrowserApprovalHosts:   runtime.options.Runtime.BrowserApprovalHosts,
		BrowserCriticalActions: runtime.options.Runtime.BrowserCriticalActions,
		BrowserAllowHosts:      runtime.options.Runtime.BrowserAllowHosts,
		BrowserAllowPorts:      runtime.options.Runtime.BrowserAllowPorts,
		BrowserImage:           runtime.options.Runtime.BrowserImage,
		BrowserSeccompProfile:  runtime.options.Runtime.BrowserSeccompProfile,
	})
	if deps.WebSearch == nil {
		deps.WebSearch = runtime.set.WebSearch
	}
	if deps.WebFetch == nil {
		deps.WebFetch = runtime.set.WebFetch
	}
	if deps.YouTube == nil {
		deps.YouTube = runtime.set.YouTube
	}
	if deps.YTDLP == nil {
		deps.YTDLP = runtime.set.YTDLP
	}
	if deps.Podcast == nil {
		deps.Podcast = runtime.set.Podcast
	}
	if deps.PodcastAudio == nil {
		deps.PodcastAudio = runtime.set.PodcastAudio
	}
	if deps.PDF2Text == nil {
		deps.PDF2Text = runtime.set.PDF2Text
	}
	if deps.Transcription == nil {
		deps.Transcription = runtime.set.Transcription
	}
	if deps.Audio == nil {
		deps.Audio = runtime.set.Audio
	}
	if deps.Tools == nil {
		deps.Tools = runtime.set.Tools
	}
	if deps.Browser == nil {
		deps.Browser = runtime.set.Browser
	}
}

func (runtime *defaultDependencyRuntime) closeDependencies() error {
	var errs []error
	if runtime.set.supervisorClient != nil {
		errs = append(errs, runtime.set.supervisorClient.Close())
	}
	return errors.Join(errs...)
}

var defaultDependencyFactory = defaultDependencies

func defaultDependencies(options defaultDependencyOptions) defaultDependencySet {
	credentials, environmentSettings, _ := config.LoadFromEnv(nil)
	retryingHTTPClient := defaultRetryingHTTPClient(options.Limits)
	browserBin := ""
	if !isContainerIsolation(options.BrowserIsolation) {
		browserBin = resolvedBrowserBin(options.BrowserBin, environmentSettings.RodBrowserBin)
	}
	var approver audit.Approver
	if !options.NoInput {
		approver = audit.NewTTYApprover(audit.TTYApproverOptions{
			In:  os.Stdin,
			Out: os.Stderr,
		})
	}
	supervisorClient := supervisor.NewClient(supervisor.ClientOptions{
		Version:                version,
		BrowserBin:             browserBin,
		BrowserBackend:         options.BrowserBackend,
		BrowserIsolation:       options.BrowserIsolation,
		BrowserMode:            options.BrowserMode,
		BrowserApprovalHosts:   options.BrowserApprovalHosts,
		BrowserCriticalActions: options.BrowserCriticalActions,
		BrowserAllowHosts:      options.BrowserAllowHosts,
		BrowserAllowPorts:      options.BrowserAllowPorts,
		BrowserImage:           options.BrowserImage,
		BrowserSeccompProfile:  options.BrowserSeccompProfile,
		Approver:               approver,
		CommandFunc:            startDaemonProcess,
	})

	ytdlpToolPath := resolvedYTDLPPath()
	trafilaturaPython := resolvedTrafilaturaPython(environmentSettings.TrafilaturaPython)

	return defaultDependencySet{
		Dependencies: Dependencies{
			WebSearch: websearch.NewClient(websearch.Config{
				Credentials: credentials,
				HTTPClient:  retryingHTTPClient,
			}),
			WebFetch: webfetch.New(webfetch.Options{
				Downloader:     newDownloaderFromLimits(options.Limits, nil),
				BrowserFetcher: supervisorBrowserFetcher{client: supervisorClient},
				Extractor: extract.NewTrafilatura(extract.TrafilaturaOptions{
					PythonPath: trafilaturaPython,
				}),
				Fallback: extract.Visible{},
			}),
			YouTube: youtube.NewClient(youtube.Config{
				Credentials: credentials,
				HTTPClient:  retryingHTTPClient,
			}),
			YTDLP: ytdlp.New(ytdlp.Config{ToolPath: ytdlpToolPath}),
			Podcast: podcast.NewClient(podcast.Config{
				Credentials:        credentials,
				HTTPClient:         retryingHTTPClient,
				TranscriptMaxBytes: options.Limits.MaxBytes,
				TranscriptTimeout:  options.Limits.Timeout,
			}),
			PodcastAudio:  podcast.NewAudioDownloader(podcast.AudioDownloaderConfig{}),
			PDF2Text:      pdf2TextAdapter{},
			Audio:         audio.NewPreparer(audio.PreparerOptions{}),
			Transcription: newTranscriptionRouter(credentials, retryingHTTPClient),
			Tools:         toolsAdapter{},
			Browser:       supervisorClient,
		},
		supervisorClient: supervisorClient,
	}
}

// newTranscriptionRouter wires every supported provider behind one router.
// The AssemblyAI client reports a missing key on Transcribe, not at build time.
func newTranscriptionRouter(
	credentials config.Credentials,
	httpClient *httpclient.Client,
) *transcription.Router {
	return transcription.NewRouter(
		transcription.ProviderConfig{
			Provider: transcription.ProviderAssemblyAI,
			Transcriber: &transcription.AssemblyAIClient{
				APIKey: credentials.AssemblyAIAPIKey,
				HTTP:   httpClient,
			},
		},
		transcription.ProviderConfig{
			Provider: transcription.ProviderOpenAI,
			Transcriber: transcription.NewClient(transcription.Config{
				Credentials: credentials,
				HTTPClient:  httpClient,
			}),
		},
	)
}

func resolvedTrafilaturaPython(configuredPath string) string {
	resolved, err := tools.ResolveTrafilaturaPython(context.Background(), tools.ResolveOptions{
		ExplicitPath: configuredPath,
	})
	if err != nil {
		return configuredPath
	}
	return resolved.Path
}

var resolveHostBrowser = tools.ResolveBrowser

func resolvedBrowserBin(configuredPath string, environmentPath string) string {
	if configuredPath != "" {
		return configuredPath
	}
	if environmentPath != "" {
		return environmentPath
	}

	resolved, err := resolveHostBrowser(context.Background(), tools.BrowserDoctorOptions{
		SearchCommonInstallPaths: true,
	}, tools.Platform{OS: runtime.GOOS})
	if err != nil {
		return ""
	}
	return resolved.Path
}

func isContainerIsolation(isolation string) bool {
	return strings.EqualFold(strings.TrimSpace(isolation), string(browser.IsolationContainer))
}

func resolvedYTDLPPath() string {
	resolved, err := tools.Resolve(context.Background(), tools.ResolveOptions{Name: tools.ToolYTDLP})
	if err != nil {
		return ""
	}
	return resolved.Path
}

// defaultRetryingHTTPClient builds the retrying client shared by provider API
// calls. Zero attempts and default delay bounds stay zero so httpclient applies
// its own defaults; the bounded downloader maps the same limits explicitly in
// newDownloaderFromLimits.
func defaultRetryingHTTPClient(options limits.Options) *httpclient.Client {
	httpOptions := httpclient.Options{}
	if options.Retries > 0 {
		httpOptions.Attempts = options.Retries + 1
	}
	if options.RetryBase != limits.DefaultRetryBase {
		httpOptions.RetryBase = options.RetryBase
	}
	if options.RetryMax != limits.DefaultRetryMax {
		httpOptions.RetryMax = options.RetryMax
	}
	return httpclient.New(httpOptions)
}

// newDownloaderFromLimits builds the bounded HTTP downloader used by fetch.
// --retries counts retries, so total attempts are retries+1, and the retry
// delays are always forwarded. It stays a package variable so tests can
// observe the limits wired by dependencies.
var newDownloaderFromLimits = func(options limits.Options, policy *egress.Policy) *httpdownload.Downloader {
	return httpdownload.New(httpdownload.Options{
		Policy:    policy,
		Attempts:  options.Retries + 1,
		RetryBase: options.RetryBase,
		RetryMax:  options.RetryMax,
	})
}

func dependenciesComplete(deps Dependencies) bool {
	return deps.WebSearch != nil &&
		deps.WebFetch != nil &&
		deps.YouTube != nil &&
		deps.YTDLP != nil &&
		deps.Podcast != nil &&
		deps.PodcastAudio != nil &&
		deps.PDF2Text != nil &&
		deps.Audio != nil &&
		deps.Transcription != nil &&
		deps.Tools != nil &&
		deps.Browser != nil
}

type pdf2TextAdapter struct{}

func (pdf2TextAdapter) Extract(ctx context.Context, inputPDF string, options pdf2txt.Options) (content.Item, error) {
	return pdf2txt.New(options).Extract(ctx, inputPDF)
}

type toolsAdapter struct{}

func (toolsAdapter) Doctor(ctx context.Context, options tools.DoctorOptions) (tools.DoctorReport, error) {
	return tools.Doctor(ctx, options)
}
