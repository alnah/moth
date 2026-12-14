package cli

import "maps"

// schemaNext is one published guidance edge from a command to a follow-up
// command. Command may cite flags, such as "web.fetch --raw --output-file".
type schemaNext struct {
	Command string `json:"command"`
	When    string `json:"when"`
	Why     string `json:"why"`
}

// schemaRecipeStep is one command invocation inside a recipe. Args carries the
// illustrative input values, not a validation schema.
type schemaRecipeStep struct {
	Command string         `json:"command"`
	Args    map[string]any `json:"args,omitempty"`
}

// schemaRecipe is one named workflow with its trigger signals, expected cost,
// and recovery guidance.
type schemaRecipe struct {
	ID      string             `json:"id"`
	Goal    string             `json:"goal"`
	Steps   []schemaRecipeStep `json:"steps"`
	Signals []string           `json:"signals"`
	Cost    string             `json:"cost"`
	Failure string             `json:"failure"`
}

// schemaGuidanceEdge is the authored form of one next edge.
type schemaGuidanceEdge struct {
	source  string
	command string
	when    string
	why     string
}

// schemaGuidanceEdges lists every published next edge. The source key is a
// catalog command ID; command may append flags. Edges required by a recipe pair
// are included even when they are not otherwise documented.
var schemaGuidanceEdges = []schemaGuidanceEdge{
	{
		source:  "web.search",
		command: "web.fetch",
		when:    "always",
		why:     "read one of the ranked pages",
	},
	{
		source:  "web.search",
		command: "web.search",
		when:    "warning low_relevance or warning no_results",
		why:     "rephrase or widen the query",
	},
	{
		source:  "web.search",
		command: "web.search",
		when:    "offset < 9",
		why:     "next page, offset is capped at 9",
	},
	{
		source:  "images.search",
		command: "web.fetch",
		when:    "always",
		why:     "item.metadata.page_url is the source page",
	},
	{
		source:  "images.search",
		command: "images.search",
		when:    "offset < 9",
		why:     "next page of images",
	},
	{
		source:  "videos.search",
		command: "youtube.metadata",
		when:    "item.url host is youtube.com or youtu.be",
		why:     "duration, channel, views, upload date",
	},
	{
		source:  "videos.search",
		command: "web.fetch",
		when:    "item.url host is not youtube",
		why:     "read the video page as a document",
	},
	{
		source:  "youtube.search",
		command: "youtube.metadata",
		when:    "always",
		why:     "duration_seconds decides subtitles versus audio",
	},
	{
		source:  "youtube.search",
		command: "youtube.search",
		when:    "metadata.has_more is true",
		why:     "next page via metadata.next_page_token",
	},
	{
		source:  "podcast.search",
		command: "podcast.episodes",
		when:    "always",
		why:     "item.metadata.feed_id is the input of episodes",
	},
	{
		source:  "podcast.search",
		command: "podcast.search",
		when:    "warning no_results",
		why:     "rephrase the query",
	},
	{
		source:  "web.fetch",
		command: "web.fetch",
		when:    "item.links is not empty",
		why:     "links are the resource map of the page",
	},
	{
		source:  "web.fetch",
		command: "web.fetch --raw --output-file",
		when:    "item.kind is file or warning text_unsupported",
		why:     "download the binary, its text is not extractable in place",
	},
	{
		source:  "web.fetch",
		command: "pdf.extract-text",
		when:    "item.kind is file and metadata.content_type is application/pdf",
		why:     "extract the text of the downloaded PDF",
	},
	{
		source:  "web.fetch",
		command: "web.fetch --render",
		when:    "warning login_wall or warning captcha_possible or warning empty_page",
		why:     "static HTML does not carry the content",
	},
	{
		source:  "web.fetch",
		command: "help config",
		when:    "error browser_isolation_unavailable",
		why:     "--render needs the browser, set browser.isolation=host",
	},
	{
		source:  "web.fetch",
		command: "web.fetch --max-text-bytes",
		when:    "item.truncated is true",
		why:     "widen the text budget, metadata.text_budget_bytes is the current cap",
	},
	{
		source:  "web.fetch",
		command: "web.fetch --output-file",
		when:    "item.truncated is true and the whole document is needed",
		why:     "write the full text to a file",
	},
	{
		source:  "web.fetch",
		command: "web.fetch --extractor visible",
		when:    "item.text is empty but item.links is not",
		why:     "keep link labels that trafilatura drops",
	},
	{
		source:  "web.fetch",
		command: "audio.transcribe",
		when:    "item.kind is file and content_type starts with audio/",
		why:     "transcribe the downloaded audio",
	},
	{
		source:  "web.fetch",
		command: "youtube.metadata",
		when:    "metadata.final_url host is youtube",
		why:     "switch to the YouTube API",
	},
	{
		source:  "pdf.extract-text",
		command: "pdf.extract-text --pages",
		when:    "item.truncated is true",
		why:     "read the next slice, pages_returned and pages_total give the bound",
	},
	{
		source:  "pdf.extract-text",
		command: "pdf.extract-text --ocr",
		when:    "warning no_text",
		why:     "image-only PDF, no text exists without OCR",
	},
	{
		source:  "pdf.extract-text",
		command: "pdf.extract-text --max-text-bytes 0 --output-file",
		when:    "item.truncated is true and the whole document is needed",
		why:     "full file, no context cost",
	},
	{
		source:  "pdf.extract-text",
		command: "web.fetch --raw --output-file",
		when:    "error command_failed",
		why:     "download the PDF first",
	},
	{
		source:  "audio.transcribe",
		command: "audio.transcribe --provider",
		when:    "warning provider_rate_limited",
		why:     "switch between assemblyai and openai",
	},
	{
		source:  "audio.transcribe",
		command: "audio.transcribe --response-format verbose_json --model whisper-1",
		when:    "always",
		why:     "only combination with start_ms and end_ms",
	},
	{
		source:  "audio.transcribe",
		command: "audio.transcribe --diarization",
		when:    "always",
		why:     "assemblyai only",
	},
	{
		source:  "youtube.metadata",
		command: "youtube.subtitles",
		when:    "always",
		why:     "cheapest path, text file instead of audio",
	},
	{
		source:  "youtube.metadata",
		command: "youtube.audio",
		when:    "warning language_unavailable after subtitles or audio is needed",
		why:     "fallback when no subtitle exists",
	},
	{
		source:  "youtube.metadata",
		command: "audio.transcribe",
		when:    "item.metadata.artifacts is not empty",
		why:     "text from the audio",
	},
	{
		source:  "youtube.subtitles",
		command: "youtube.subtitles --automatic",
		when:    "warning language_unavailable",
		why:     "automatic captions often exist alone",
	},
	{
		source:  "youtube.subtitles",
		command: "youtube.audio",
		when:    "warning language_unavailable persists after --automatic",
		why:     "no subtitle at all",
	},
	{
		source:  "youtube.audio",
		command: "audio.transcribe",
		when:    "always",
		why:     "metadata.artifacts[0].path is the input",
	},
	{
		source:  "youtube.audio",
		command: "youtube.audio --format",
		when:    "item.metadata.format is not wanted",
		why:     "opus default, mp3 and webm accepted",
	},
	{
		source:  "youtube.audio",
		command: "youtube.audio --max-bytes",
		when:    "error file_too_large",
		why:     "global byte cap applies to the transfer",
	},
	{
		source:  "podcast.episodes",
		command: "podcast.transcript",
		when:    "always",
		why:     "cheapest, no audio download",
	},
	{
		source:  "podcast.episodes",
		command: "podcast.transcribe",
		when:    "warning no_transcript_found",
		why:     "transcribe on demand, feed_url plus guid",
	},
	{
		source:  "podcast.episodes",
		command: "podcast.audio",
		when:    "item.metadata.enclosure_url is not empty",
		why:     "feed_url plus guid plus output-file",
	},
	{
		source:  "podcast.episodes",
		command: "podcast.audio",
		when:    "metadata.enclosure_length exceeds max-bytes",
		why:     "raise the cap before calling",
	},
	{
		source:  "podcast.transcript",
		command: "podcast.transcribe",
		when:    "warning no_transcript_found",
		why:     "provider has no transcript",
	},
	{
		source:  "podcast.transcript",
		command: "podcast.transcript --format",
		when:    "always",
		why:     "vtt, srt, text or json",
	},
	{
		source:  "podcast.audio",
		command: "audio.transcribe",
		when:    "always",
		why:     "metadata.path is the input",
	},
	{
		source:  "podcast.audio",
		command: "podcast.audio --max-bytes",
		when:    "error file_too_large",
		why:     "raise the byte cap",
	},
	{
		source:  "podcast.transcribe",
		command: "podcast.audio",
		when:    "always",
		why:     "transcribe does not keep the file",
	},
	{
		source:  "podcast.transcribe",
		command: "audio.transcribe --provider",
		when:    "warning provider_rate_limited",
		why:     "switch provider",
	},
	{
		source:  "browser.session.status",
		command: "browser.session.start",
		when:    "status is missing",
		why:     "no session exists",
	},
	{
		source:  "browser.session.status",
		command: "browser.session.start",
		when:    "status is stale",
		why:     "dead state, relaunch",
	},
	{
		source:  "browser.session.status",
		command: "browser.page.list",
		when:    "status is running",
		why:     "inspect open pages",
	},
	{
		source:  "browser.session.status",
		command: "help config",
		when:    "error browser_isolation_unavailable",
		why:     "set browser.isolation=host",
	},
	{
		source:  "browser.session.start",
		command: "browser.page.open",
		when:    "always",
		why:     "open the first page",
	},
	{
		source:  "browser.session.start",
		command: "browser.session.start --show",
		when:    "always",
		why:     "visible mode",
	},
	{
		source:  "browser.session.start",
		command: "help config",
		when:    "error browser_isolation_unavailable",
		why:     "daemon runs without OCI",
	},
	{
		source:  "browser.session.connect",
		command: "browser.page.list",
		when:    "always",
		why:     "inventory external pages",
	},
	{
		source:  "browser.session.stop",
		command: "browser.session.status",
		when:    "always",
		why:     "confirm the stop",
	},
	{
		source:  "browser.page.open",
		command: "browser.inspect.metadata",
		when:    "always",
		why:     "HTTP status and final URL",
	},
	{
		source:  "browser.page.open",
		command: "browser.inspect.accessibility",
		when:    "always",
		why:     "accessibility ids to act on",
	},
	{
		source:  "browser.page.open",
		command: "browser.capture.screenshot",
		when:    "always",
		why:     "visual proof",
	},
	{
		source:  "browser.page.open",
		command: "browser.page.close",
		when:    "error page_limit_reached",
		why:     "free a slot, limit is 8",
	},
	{
		source:  "browser.page.open",
		command: "browser.inspect.challenge",
		when:    "status is not 200 or warning captcha_possible",
		why:     "detect a challenge",
	},
	{
		source:  "browser.page.list",
		command: "browser.page.select",
		when:    "page.active is false",
		why:     "target explicitly",
	},
	{
		source:  "browser.page.list",
		command: "browser.page.close",
		when:    "page.count is above 6",
		why:     "stay away from the limit of 8",
	},
	{
		source:  "browser.page.list",
		command: "browser.inspect.accessibility",
		when:    "page.active is true",
		why:     "act on the active page",
	},
	{
		source:  "browser.page.select",
		command: "browser.inspect.accessibility",
		when:    "always",
		why:     "ids change with the page",
	},
	{
		source:  "browser.page.select",
		command: "browser.capture.screenshot",
		when:    "always",
		why:     "capture selected page",
	},
	{
		source:  "browser.page.close",
		command: "browser.page.list",
		when:    "always",
		why:     "check what remains active",
	},
	{
		source:  "browser.inspect.accessibility",
		command: "browser.interact.click --a11y-id",
		when:    "node.role is link or button",
		why:     "click without CSS selectors",
	},
	{
		source:  "browser.inspect.accessibility",
		command: "browser.interact.type --a11y-id",
		when:    "node.role is textbox, searchbox or combobox",
		why:     "type without CSS selectors",
	},
	{
		source:  "browser.inspect.accessibility",
		command: "browser.inspect.accessibility --max-depth",
		when:    "tree.nodes count is above 300",
		why:     "cut the noise",
	},
	{
		source:  "browser.inspect.accessibility",
		command: "browser.inspect.accessibility",
		when:    "error selector_not_found",
		why:     "ids are short lived",
	},
	{
		source:  "browser.inspect.metadata",
		command: "web.fetch --raw",
		when:    "metadata.body_bytes is above 0",
		why:     "metadata gives headers and status, not content",
	},
	{
		source:  "browser.inspect.metadata",
		command: "browser.inspect.accessibility",
		when:    "status is 400 or above",
		why:     "read the error page",
	},
	{
		source:  "browser.inspect.challenge",
		command: "browser.capture.screenshot",
		when:    "challenge.manual_required is true",
		why:     "proof for a human",
	},
	{
		source:  "browser.inspect.challenge",
		command: "browser.session.stop",
		when:    "challenge.manual_required is true",
		why:     "give up cleanly",
	},
	{
		source:  "browser.interact.click",
		command: "browser.page.list",
		when:    "always",
		why:     "click may navigate or open a tab",
	},
	{
		source:  "browser.interact.click",
		command: "browser.inspect.metadata",
		when:    "always",
		why:     "status and URL after action",
	},
	{
		source:  "browser.interact.click",
		command: "browser.inspect.accessibility",
		when:    "error selector_not_found",
		why:     "id or CSS no longer exists",
	},
	{
		source:  "browser.interact.click",
		command: "browser.session.start",
		when:    "error policy_denied click_readonly",
		why:     "switch to interactive mode",
	},
	{
		source:  "browser.interact.type",
		command: "browser.interact.click",
		when:    "always",
		why:     "submit or confirm input",
	},
	{
		source:  "browser.interact.type",
		command: "browser.inspect.accessibility",
		when:    "error element_not_interactive",
		why:     "id points to non editable node",
	},
	{
		source:  "browser.interact.wait",
		command: "browser.inspect.accessibility",
		when:    "always",
		why:     "see reached state",
	},
	{
		source:  "browser.interact.wait",
		command: "browser.capture.screenshot",
		when:    "always",
		why:     "visual proof",
	},
	{
		source:  "browser.capture.screenshot",
		command: "browser.inspect.accessibility",
		when:    "always",
		why:     "capture gives no selectors",
	},
	{
		source:  "browser.capture.screenshot",
		command: "browser.capture.screenshot --scale",
		when:    "artifacts[0].bytes is above 1e6",
		why:     "scale 0.1 to 1",
	},
	{
		source:  "browser.capture.pdf",
		command: "pdf.extract-text",
		when:    "always",
		why:     "PDF is an artifact, not text",
	},
	{
		source:  "browser.capture.pdf",
		command: "browser.capture.screenshot",
		when:    "always",
		why:     "lighter and faithful to viewport",
	},
	{
		source:  "browser.capture.download",
		command: "pdf.extract-text",
		when:    "artifacts[0].content_type is application/pdf",
		why:     "text of downloaded PDF",
	},
	{
		source:  "browser.capture.download",
		command: "audio.transcribe",
		when:    "content_type starts with audio/",
		why:     "transcribe download",
	},
	{
		source:  "browser.capture.download",
		command: "browser.capture.download",
		when:    "error selector_not_found",
		why:     "check link is a download",
	},
	{
		source:  "browser.maintenance.prune",
		command: "browser.page.list",
		when:    "always",
		why:     "check what is left",
	},
	{
		source:  "browser.maintenance.prune",
		command: "browser.maintenance.reap",
		when:    "always",
		why:     "prune kills nothing, reap --all kills",
	},
	{
		source:  "browser.maintenance.reap",
		command: "browser.session.status",
		when:    "always",
		why:     "check the session",
	},
	{
		source:  "browser.maintenance.reap",
		command: "browser.maintenance.prune",
		when:    "always",
		why:     "reap requires --all",
	},
	{
		source:  "daemon.status",
		command: "tools.check",
		when:    "always",
		why:     "daemon depends on external tools",
	},
	{
		source:  "daemon.status",
		command: "browser.session.status",
		when:    "browser.ready is true",
		why:     "readiness known, session state is not",
	},
	{
		source:  "daemon.status",
		command: "help config",
		when:    "browser.ready is false and browser.reason is browser_isolation_unavailable",
		why:     "set browser.isolation=host",
	},
	{
		source:  "daemon.stop",
		command: "daemon.status",
		when:    "always",
		why:     "confirm the stop",
	},
	{
		source:  "daemon.stop",
		command: "daemon.stop",
		when:    "error daemon_unavailable",
		why:     "stop is idempotent",
	},
	{
		source:  "tools.check",
		command: "browser.session.start",
		when:    "warning missing_required_tools and chromium is missing",
		why:     "no point starting without browser",
	},
	{
		source:  "tools.check",
		command: "help config",
		when:    "warning missing_required_tools",
		why:     "install tools or switch to host isolation",
	},
	{
		source:  "schema",
		command: "help",
		when:    "always",
		why:     "examples and see also",
	},
	{
		source:  "schema",
		command: "version",
		when:    "always",
		why:     "traceability",
	},
	{
		source:  "help",
		command: "schema",
		when:    "always",
		why:     "help is text, schema is JSON",
	},
	{
		source:  "web.fetch",
		command: "web.fetch --raw --output-dir",
		when:    "item.links is not empty",
		why:     "one URL per call, directory destination",
	},
	{
		source:  "audio.transcribe",
		command: "audio.transcribe",
		when:    "always",
		why:     "list providers and limits first",
	},
	{
		source:  "browser.inspect.metadata",
		command: "browser.capture.screenshot",
		when:    "always",
		why:     "metadata gives status and URL, not pixels",
	},
	{
		source:  "tools.check",
		command: "daemon.status",
		when:    "always",
		why:     "confirm the daemon and browser readiness",
	},
	{
		source:  "web.fetch",
		command: "browser.inspect.challenge",
		when:    "warning captcha_possible or warning login_wall",
		why:     "detect a challenge on the rendered page",
	},
	{
		source:  "browser.page.close",
		command: "browser.maintenance.prune",
		when:    "always",
		why:     "prune the session",
	},
	{
		source:  "browser.maintenance.prune",
		command: "browser.session.stop",
		when:    "always",
		why:     "stop the session",
	},
	{
		source:  "browser.session.stop",
		command: "browser.session.start",
		when:    "always",
		why:     "relaunch after cleanup",
	},
	{
		source:  "browser.session.status",
		command: "version",
		when:    "always",
		why:     "traceability",
	},

	{
		source: "web.fetch", command: "images.search",
		when: "item.metadata.page_url is not empty", why: "return to the image results",
	},
	{
		source: "browser.page.open", command: "browser.capture.download",
		when: "always", why: "download a linked asset",
	},
	{
		source: "browser.page.open", command: "browser.capture.pdf",
		when: "always", why: "capture the page as PDF",
	},
	{
		source: "browser.inspect.accessibility", command: "browser.interact.wait",
		when: "always", why: "wait for the reached state",
	},
	{
		source: "daemon.status", command: "browser.session.connect",
		when: "always", why: "inventory an external browser",
	},
	{
		source: "browser.session.connect", command: "browser.maintenance.reap",
		when: "always", why: "clean stale sessions",
	},
	{
		source: "browser.maintenance.reap", command: "daemon.stop",
		when: "always", why: "stop the daemon after cleanup",
	},
	{
		source: "daemon.stop", command: "schema",
		when: "always", why: "review the schema after maintenance",
	},
}

// schemaGuidanceRecipes lists the twenty-one published workflows. Steps are
// ordered: every consecutive pair is a published next edge.
var schemaGuidanceRecipes = []schemaRecipe{
	{
		ID:   "browse-and-act",
		Goal: "Drive a browser page through accessibility ids and capture the result.",
		Steps: []schemaRecipeStep{
			{Command: "browser.session.status"},
			{Command: "browser.session.start"},
			{Command: "browser.page.open", Args: map[string]any{"url": "<url>"}},
			{Command: "browser.inspect.metadata"},
			{Command: "browser.inspect.accessibility"},
			{Command: "browser.interact.type", Args: map[string]any{"a11y-id": "<id>", "text": "<text>"}},
			{Command: "browser.interact.click", Args: map[string]any{"a11y-id": "<id>"}},
			{Command: "browser.inspect.metadata"},
			{Command: "browser.capture.screenshot"},
		},
		Signals: []string{"captcha_possible", "login_wall"},
		Cost:    "9 calls",
		Failure: "Re-read accessibility ids after every action; ids are short lived.",
	},
	{
		ID:   "capture-current-state",
		Goal: "Capture a screenshot of the page selected for the next action.",
		Steps: []schemaRecipeStep{
			{Command: "browser.page.open", Args: map[string]any{"url": "<url>"}},
			{Command: "browser.capture.screenshot"},
		},
		Signals: []string{"empty_page"},
		Cost:    "2 calls",
		Failure: "Select the page before capturing; the screenshot uses the active page.",
	},
	{
		ID:   "cleanup-browser",
		Goal: "Close pages, prune state, and relaunch a clean browser session.",
		Steps: []schemaRecipeStep{
			{Command: "browser.page.list"},
			{Command: "browser.page.close", Args: map[string]any{"page": "<page-id>"}},
			{Command: "browser.maintenance.prune"},
			{Command: "browser.session.stop"},
			{Command: "browser.session.start"},
		},
		Signals: []string{"timeout"},
		Cost:    "5 calls",
		Failure: "Reap orphan processes when prune leaves state behind.",
	},
	{
		ID:   "collect-assets",
		Goal: "Download binary assets from one page into a directory.",
		Steps: []schemaRecipeStep{
			{Command: "web.fetch", Args: map[string]any{"urls": []string{"<url>"}}},
			{Command: "web.fetch --raw --output-dir", Args: map[string]any{"urls": []string{"<url>"}, "output-dir": "<dir>"}},
		},
		Signals: []string{"truncated", "text_unsupported"},
		Cost:    "1 call per URL",
		Failure: "One URL per call; check content_type before extracting text.",
	},
	{
		ID:   "detect-gating",
		Goal: "Confirm whether a page is gated by a login or a challenge.",
		Steps: []schemaRecipeStep{
			{Command: "web.fetch", Args: map[string]any{"urls": []string{"<url>"}}},
			{Command: "web.fetch --render", Args: map[string]any{"urls": []string{"<url>"}}},
			{Command: "browser.inspect.challenge"},
		},
		Signals: []string{"login_wall", "captcha_possible", "empty_page"},
		Cost:    "2 calls plus browser startup",
		Failure: "Set browser.isolation=host when the browser is unavailable.",
	},
	{
		ID:   "podcast-audio",
		Goal: "Download the audio enclosure of one podcast episode.",
		Steps: []schemaRecipeStep{
			{Command: "podcast.episodes", Args: map[string]any{"feed-id": "<feed-id>"}},
			{Command: "podcast.audio", Args: map[string]any{"feed-id": "<feed-id>", "episode-guid": "<guid>"}},
		},
		Signals: []string{"file_too_large"},
		Cost:    "1 download",
		Failure: "Raise --max-bytes when the enclosure exceeds the cap.",
	},
	{
		ID:   "podcast-to-text",
		Goal: "Read a podcast episode as text, preferring an existing transcript.",
		Steps: []schemaRecipeStep{
			{Command: "podcast.search", Args: map[string]any{"query": "<query>"}},
			{Command: "podcast.episodes", Args: map[string]any{"feed-id": "<feed-id>"}},
			{Command: "podcast.transcript", Args: map[string]any{"feed-id": "<feed-id>", "episode-guid": "<guid>"}},
			{Command: "podcast.transcribe", Args: map[string]any{"feed-id": "<feed-id>", "episode-guid": "<guid>"}},
		},
		Signals: []string{"no_transcript_found"},
		Cost:    "3 calls when a transcript exists",
		Failure: "Transcribe on demand when the provider publishes no transcript.",
	},
	{
		ID:   "read-long-pdf",
		Goal: "Read a long PDF in bounded text slices.",
		Steps: []schemaRecipeStep{
			{Command: "pdf.extract-text", Args: map[string]any{"input": "<path>"}},
			{Command: "pdf.extract-text --pages", Args: map[string]any{"input": "<path>", "pages": "1-20"}},
		},
		Signals: []string{"truncated"},
		Cost:    "1 call per slice",
		Failure: "Loop until pages_returned reaches pages_total.",
	},
	{
		ID:   "read-page",
		Goal: "Read one web page as text.",
		Steps: []schemaRecipeStep{
			{Command: "web.fetch", Args: map[string]any{"urls": []string{"<url>"}}},
		},
		Signals: []string{"login_wall", "captcha_possible", "empty_page"},
		Cost:    "1 call, 230-300 ms",
		Failure: "Retry with --render when static HTML is gated.",
	},
	{
		ID:   "read-web-pdf",
		Goal: "Download a PDF found on the web and extract its text.",
		Steps: []schemaRecipeStep{
			{Command: "web.search", Args: map[string]any{"query": "<query>"}},
			{Command: "web.fetch", Args: map[string]any{"urls": []string{"<url>"}}},
			{Command: "web.fetch --raw --output-file", Args: map[string]any{"urls": []string{"<url>"}, "output-file": "<path>"}},
			{Command: "pdf.extract-text", Args: map[string]any{"input": "<path>"}},
		},
		Signals: []string{"truncated", "text_unsupported"},
		Cost:    "4 calls",
		Failure: "Download the PDF first when local input is missing.",
	},
	{
		ID:   "search-and-read",
		Goal: "Search the web and read one ranked page.",
		Steps: []schemaRecipeStep{
			{Command: "web.search", Args: map[string]any{"query": "<query>"}},
			{Command: "web.fetch", Args: map[string]any{"urls": []string{"<url>"}}},
		},
		Signals: []string{"low_relevance", "no_results"},
		Cost:    "2 calls",
		Failure: "Rephrase or widen the query when relevance is low.",
	},
	{
		ID:   "transcribe-file",
		Goal: "Transcribe a local audio file with the right provider limits.",
		Steps: []schemaRecipeStep{
			{Command: "audio.transcribe --capabilities"},
			{Command: "audio.transcribe", Args: map[string]any{"input": "<path>"}},
		},
		Signals: []string{"provider_rate_limited"},
		Cost:    "1 call plus provider latency",
		Failure: "Switch provider on rate limit.",
	},
	{
		ID:   "triage-environment",
		Goal: "Check the binary, tools, daemon, and browser before a browser run.",
		Steps: []schemaRecipeStep{
			{Command: "tools.check"},
			{Command: "daemon.status"},
			{Command: "browser.session.status"},
			{Command: "version"},
		},
		Signals: []string{"missing_required_tools", "tool_missing"},
		Cost:    "4 calls",
		Failure: "Fix missing tools before starting the browser.",
	},
	{
		ID:   "verify-http",
		Goal: "Verify the HTTP status and final URL of a page.",
		Steps: []schemaRecipeStep{
			{Command: "browser.page.open", Args: map[string]any{"url": "<url>"}},
			{Command: "browser.inspect.metadata"},
		},
		Signals: []string{"fetch_failed"},
		Cost:    "2 calls",
		Failure: "Use web.fetch --raw when the body is needed.",
	},
	{
		ID:   "youtube-to-text",
		Goal: "Turn a YouTube video into text, preferring subtitles.",
		Steps: []schemaRecipeStep{
			{Command: "youtube.search", Args: map[string]any{"query": "<query>"}},
			{Command: "youtube.metadata", Args: map[string]any{"url": "<url>"}},
			{Command: "youtube.subtitles", Args: map[string]any{"url": "<url>"}},
			{Command: "youtube.audio", Args: map[string]any{"url": "<url>"}},
			{Command: "audio.transcribe", Args: map[string]any{"input": "<path>"}},
		},
		Signals: []string{"language_unavailable", "automatic_fallback"},
		Cost:    "2 calls plus audio when needed",
		Failure: "Fall back to audio and transcription when no subtitle exists.",
	},

	{
		ID: "image-discovery", Goal: "Find images and read their source pages.",
		Steps: []schemaRecipeStep{
			{Command: "images.search", Args: map[string]any{"query": "<query>"}},
			{Command: "web.fetch", Args: map[string]any{"urls": []string{"<page_url>"}}},
			{Command: "images.search", Args: map[string]any{"query": "<query>", "offset": 1}},
		},
		Signals: []string{"no_results"}, Cost: "2 calls plus one page",
		Failure: "Use item.metadata.page_url as the page input.",
	},
	{
		ID: "video-discovery", Goal: "Find a video and inspect or download it.",
		Steps: []schemaRecipeStep{
			{Command: "videos.search", Args: map[string]any{"query": "<query>"}},
			{Command: "youtube.metadata", Args: map[string]any{"video": "<url>"}},
			{Command: "youtube.audio", Args: map[string]any{"url": "<url>"}},
		},
		Signals: []string{"no_results"}, Cost: "3 calls",
		Failure: "Use web.fetch for non-YouTube hosts.",
	},
	{
		ID: "download-asset", Goal: "Download a linked asset and extract its text.",
		Steps: []schemaRecipeStep{
			{Command: "browser.page.open", Args: map[string]any{"url": "<url>"}},
			{Command: "browser.capture.download", Args: map[string]any{"selector": "<selector>"}},
			{Command: "pdf.extract-text", Args: map[string]any{"file": "<artifact path>"}},
		},
		Signals: []string{"fetch_failed"}, Cost: "3 calls",
		Failure: "Check that the link is a download, not a navigation.",
	},
	{
		ID: "capture-page-pdf", Goal: "Capture a page as PDF and extract its text.",
		Steps: []schemaRecipeStep{
			{Command: "browser.page.open", Args: map[string]any{"url": "<url>"}},
			{Command: "browser.capture.pdf", Args: map[string]any{"output-file": "<path>"}},
			{Command: "pdf.extract-text", Args: map[string]any{"file": "<path>"}},
		},
		Signals: []string{"no_text"}, Cost: "3 calls",
		Failure: "Capture a screenshot when an image is needed.",
	},
	{
		ID: "page-targeting", Goal: "Select a page explicitly before acting on it.",
		Steps: []schemaRecipeStep{
			{Command: "browser.page.list"},
			{Command: "browser.page.select", Args: map[string]any{"page": "<page id>"}},
			{Command: "browser.inspect.accessibility"},
			{Command: "browser.interact.wait", Args: map[string]any{"mode": "load"}},
		},
		Signals: []string{"no_results"}, Cost: "4 calls",
		Failure: "Select explicitly; the implicit active page can drift.",
	},
	{
		ID: "environment-maintenance", Goal: "Check, connect, clean, and stop the browser environment.",
		Steps: []schemaRecipeStep{
			{Command: "daemon.status"},
			{Command: "browser.session.connect", Args: map[string]any{"host": "<host:port>"}},
			{Command: "browser.maintenance.reap", Args: map[string]any{"all": true}},
			{Command: "daemon.stop"},
			{Command: "schema"},
			{Command: "help"},
		},
		Signals: []string{"missing_required_tools"}, Cost: "6 calls",
		Failure: "Use prune when no process must be killed.",
	},
}

// newSchemaGuidance builds the next and recipes sections for catalog. Every
// catalog command gets an entry, including commands with no outgoing edge.
func newSchemaGuidance(catalog *Catalog) (map[string][]schemaNext, []schemaRecipe) {
	next := make(map[string][]schemaNext)
	for _, spec := range catalog.List() {
		next[string(spec.ID)] = []schemaNext{}
	}
	for _, edge := range schemaGuidanceEdges {
		entries, found := next[edge.source]
		if !found {
			continue
		}
		next[edge.source] = append(entries, schemaNext{
			Command: edge.command,
			When:    edge.when,
			Why:     edge.why,
		})
	}
	return next, cloneSchemaRecipes(schemaGuidanceRecipes)
}

// cloneSchemaRecipes returns a deep copy, so a caller cannot mutate the
// published guidance between documents.
func cloneSchemaRecipes(recipes []schemaRecipe) []schemaRecipe {
	cloned := make([]schemaRecipe, 0, len(recipes))
	for _, recipe := range recipes {
		steps := make([]schemaRecipeStep, 0, len(recipe.Steps))
		for _, step := range recipe.Steps {
			steps = append(steps, schemaRecipeStep{
				Command: step.Command,
				Args:    cloneSchemaArgs(step.Args),
			})
		}
		cloned = append(cloned, schemaRecipe{
			ID:      recipe.ID,
			Goal:    recipe.Goal,
			Steps:   steps,
			Signals: cloneSlice(recipe.Signals),
			Cost:    recipe.Cost,
			Failure: recipe.Failure,
		})
	}
	return cloned
}

// cloneSchemaArgs copies an illustrative argument map.
func cloneSchemaArgs(args map[string]any) map[string]any {
	if args == nil {
		return nil
	}
	cloned := make(map[string]any, len(args))
	maps.Copy(cloned, args)
	return cloned
}

// selectSchemaGuidance filters next and recipes to the published command set.
// Next keeps one entry per published command; recipes stay when at least one
// step targets a published command. Both results are non-nil.
func selectSchemaGuidance(
	next map[string][]schemaNext, recipes []schemaRecipe, commands []schemaCommand,
) (map[string][]schemaNext, []schemaRecipe) {
	selected := make(map[string]bool, len(commands))
	for _, command := range commands {
		selected[string(command.ID)] = true
	}
	selectedNext := make(map[string][]schemaNext, len(selected))
	for id := range selected {
		entries, found := next[id]
		if !found {
			entries = []schemaNext{}
		}
		selectedNext[id] = entries
	}
	selectedRecipes := make([]schemaRecipe, 0, len(recipes))
	for _, recipe := range recipes {
		for _, step := range recipe.Steps {
			if selected[schemaGuidanceCommandName(step.Command)] {
				selectedRecipes = append(selectedRecipes, recipe)
				break
			}
		}
	}
	return selectedNext, selectedRecipes
}

// schemaGuidanceSourceIDs returns every command ID that owns a next entry.
func schemaGuidanceSourceIDs() map[string]bool {
	sources := map[string]bool{"version": true}
	for _, edge := range schemaGuidanceEdges {
		sources[edge.source] = true
	}
	return sources
}
