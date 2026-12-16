# YouTube metadata contract

Contract note for `skixx youtube metadata`. The YouTube Data API is the primary
source. yt-dlp is the fallback for documented fields the API does not return.
If this note and the code disagree, the official documentation wins and the code
is a bug.

## Sources

- Videos list parameters and quota:
  https://developers.google.com/youtube/v3/docs/videos/list
- Video resource fields:
  https://developers.google.com/youtube/v3/docs/videos
- `contentDetails.duration`:
  https://developers.google.com/youtube/v3/docs/videos#contentDetails.duration
- Error envelope and reasons:
  https://developers.google.com/youtube/v3/docs/errors
- Default quota:
  https://developers.google.com/youtube/v3/getting-started
- ISO 8601 duration grammar:
  https://en.wikipedia.org/wiki/ISO_8601#Durations

## Request

One call to `GET /youtube/v3/videos` with:

| Parameter | Value | Notes |
| --- | --- | --- |
| `part` | `snippet,contentDetails,statistics` | Required. This contract needs every part. |
| `id` | one video ID | The endpoint accepts up to `50` comma-separated IDs; `youtube metadata` sends one. |
| `key` | API key | Redacted from every error message. |

A `videos.list` call costs 1 quota unit, the cheapest documented read
operation. By comparison, `search.list` costs 100 units.

## Fields

| Contract key | API path | API type | Contract type | Conversion |
| --- | --- | --- | --- | --- |
| `video_id` | `id` | string | string | Copied as is. |
| `channel_id` | `snippet.channelId` | string | string | Copied as is. |
| `channel` | `snippet.channelTitle` | string | string | Copied as is; `channel_title` keeps the raw provider name. |
| `upload_date` | `snippet.publishedAt` | string, RFC3339 timestamp | string, `YYYY-MM-DD` | Timestamp converted to `UTC`, then truncated to the calendar date. |
| `duration_seconds` | `contentDetails.duration` | string, ISO 8601 duration | int, seconds | Parsed from `PnDTnHnMnS`. |
| `view_count` | `statistics.viewCount` | string-encoded integer | uint64 | Parsed as an unsigned base-10 integer. |
| `published_at` | `snippet.publishedAt` | string, RFC3339 | string | Copied as is for callers that need the timestamp. |
| `duration` | `contentDetails.duration` | string | string | Raw ISO 8601 value kept for traceability. |
| `thumbnail_url` | `snippet.thumbnails` | object | string | First available size: `maxres`, `standard`, `high`, `medium`, `default`. |

The API returns `statistics.viewCount` as a string, not a JSON number. Skixx
converts it once. Skixx never publishes null or a fake zero: a key is absent
when its API field is absent or cannot be converted. A genuine zero (`PT0S`,
`viewCount` `0`) stays present.

## Duration conversion

YouTube publishes the ISO 8601 subset `PnDTnHnMnS` with seconds precision:

| API value | `duration_seconds` | Reason |
| --- | --- | --- |
| `PT15S` | 15 | Seconds only. |
| `PT2M` | 120 | Minutes only. |
| `PT1H` | 3600 | Hours only. |
| `PT1H2M3S` | 3723 | Full clock. |
| `P1D` | 86400 | Days only. |
| `P1DT2H3M4S` | 93784 | Days plus clock. |
| `PT0S` | 0 | Known zero-length video. |
| `P0D` | absent | Live broadcast marker; playback duration is unknown, not zero. |
| missing | absent | Upcoming or active live premiere. |

Skixx rejects years and months because they have no fixed second count. A week
is seven days, but the API subset `PnDTnHnMnS` does not include weeks, so Skixx
rejects them too.

## Upload date semantics

The YouTube Data API has no upload date field. `snippet.publishedAt` is the
publish timestamp in RFC3339, and `upload_date` is its `UTC` calendar date. An
offset timestamp can fall on another UTC date than its local date, so the date
is always computed in `UTC`.

## Errors

Failures use the documented error envelope
`{"error":{"code":...,"message":...,"errors":[{"reason":...}]}}`. The returned
error names the operation, the HTTP status, and the provider `reason`:

| Status | Documented reason | Meaning |
| --- | --- | --- |
| 400 | `keyInvalid` | The API key is not valid. |
| 403 | `quotaExceeded` | The daily quota is exhausted. |
| 403 | `keyExpired` / `ipRefererBlocked` | The key or its restrictions reject this caller. |
| 404 | `videoNotFound` | The video does not exist or is not visible. |

A failed call returns no item. Skixx redacts the raw key and its URL-encoded
form, so the API key never appears in an error message.

## Fallback rule

The API stays primary. yt-dlp runs only when the API item lacks one of
`duration_seconds`, `channel`, or `upload_date`. yt-dlp fills only those missing
keys. Skixx never overwrites a present API value, and `view_count` comes only
from the API. Skixx reports an API failure explicitly and never triggers the
fallback; yt-dlp is not a retry for API errors. The fallback receives the
canonical watch URL. yt-dlp names the channel `uploader`, and its `upload_date`
is `YYYYMMDD`, which Skixx normalizes to `YYYY-MM-DD`. If the fallback fails,
Skixx fails the command instead of returning a partially documented item. If
yt-dlp returns HTTP 429, the command fails with `rate_limited`.
