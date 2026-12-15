# YouTube metadata contract

Contract note for `skixx youtube metadata`. The YouTube Data API is the primary
source; yt-dlp is a named fallback for documented fields the API omits. If this
note and the code disagree, the official documentation wins and the code is a
bug.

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
| `part` | `snippet,contentDetails,statistics` | Required; every part is needed by this contract. |
| `id` | one video ID | The endpoint accepts up to `50` comma-separated IDs; `youtube metadata` sends one. |
| `key` | API key | Redacted from every error message. |

Quota cost is `1 unit` per `videos.list` call, the cheapest documented read
operation. `search.list` costs 100 units by comparison.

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

`statistics.viewCount` is a string in the API response, not a JSON number, and
is converted once. No null and no fake zero is published: a key is absent when
its API field is absent or cannot be converted. A genuine zero (`PT0S`,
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

Years and months are rejected because they have no fixed second count. Weeks
are a fixed seven days but outside the `PnDTnHnMnS` subset the API publishes,
so they are rejected as well.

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

A failed call returns no item. The API key never appears in an error message:
both the raw key and its URL-encoded form are redacted.

## Fallback rule

The API stays primary. yt-dlp runs only when the API item lacks one of
`duration_seconds`, `channel`, or `upload_date`, and it fills only those missing
keys. A present API value is never overwritten, and `view_count` is API-only.
An API failure is reported explicitly and never triggers the fallback; yt-dlp
is not a retry for API errors. The fallback receives the canonical watch URL. yt-dlp names the channel
`uploader`, and its `upload_date` is `YYYYMMDD`, which is normalized to
`YYYY-MM-DD`. If the fallback fails, the command fails explicitly instead of
returning a partially documented item; an upstream HTTP 429 from yt-dlp
surfaces as `rate_limited`.
