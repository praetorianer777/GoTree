# The GoTree API

Everything the web app does goes through a JSON API under `/api`. Scripts and companion apps, such as
a diary app that sends confirmed entries or a nightly export, can use the same API with an
**API token**.

The full description is an OpenAPI 3.1 document. A running GoTree serves it at `/api/openapi.json`;
the source is [`docs/openapi.json`](openapi.json). Load it into any OpenAPI viewer or client
generator.

## API tokens

Create a token under **Settings → API tokens** in the web app:

- **Name**: what uses it. Every change made with the token is recorded in the change log under this
  name.
- **Access**: `read` can only call `GET` endpoints; `edit` can also change data. A token never has
  more rights than its user: `read` acts as a viewer, `edit` as an editor (only offered to owners and
  editors). If the user is later demoted to viewer, their edit tokens only read; if the user leaves
  the tree, their tokens stop working.
- **Works until** (optional): the token stops working after that day (UTC).

A token is bound to the tree it was created in. It is shown once, right after creation; GoTree keeps
only a SHA-256 hash of it. Tokens start with `gotree_`, so they are easy to spot if one ends up in a
log or a repository. Revoke a token in the same place; it stops working immediately.

Send the token in the `Authorization` header:

```sh
export GOTREE=https://gotree.example.org
export TOKEN=gotree_...

curl -fsS -H "Authorization: Bearer $TOKEN" "$GOTREE/api/persons?q=Weber"
```

Some things only work with a signed-in browser session, never with a token:

- creating, listing and revoking tokens (`/api/tokens`), so a leaked token cannot make more;
- the backup download (`/api/backup`), because it covers the whole instance, password hashes
  included; use `GET /api/export/gedcom` and the media endpoints to back up a tree from a script;
- owner-only actions such as share links, because a token acts at most as an editor;
- accounts and members (`/api/users`, `/api/account`, `/api/trees/{id}/members`).

### Service accounts

An app that runs on its own, such as a voice diary on a phone, is better off with a **service
account** than with a token of a person: it shows up in the change log under its own name, and it
keeps working when that person leaves. An administrator creates it under **Settings → Users → New
service account**, gives it access to a tree as editor or viewer, and creates its tokens there
(`POST /api/users/{id}/tokens` with a `treeId`). A service account has no password and cannot sign
in; it only works through its tokens, which behave like everyone else's. Disabling the account stops
all of its tokens until it is enabled again; deleting it removes them. Changes made by it are logged
under the account and the token name.

### Errors and throttling

| Status | Meaning |
| ------ | ------- |
| 401 | The token is unknown, expired or revoked, or its account is disabled. |
| 403 | The token may not do this, e.g. a read token writing, or any token calling `/api/tokens`, `/api/backup` or `/api/users`. |
| 422 | Invalid input; `fields` names each invalid field. |
| 429 | Too many failed token attempts from this address; wait for `Retry-After` seconds. |

Errors are JSON: `{"error": "...", "fields": {"name": "..."}}`. After 10 failed attempts within 15
minutes, an address is refused for the rest of that window, even with a valid token. This budget is
separate from the one for browser logins.

Bearer requests need no cookie and are not subject to the cross-origin (CSRF) check, because they
carry no credential a browser would send on its own.

## Examples

### Create a person

```sh
curl -fsS -X POST "$GOTREE/api/persons" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"givenNames": "Anna Maria", "surname": "Weber", "sex": "F"}'
```

The answer is the new person with its `id`. Unknown fields are rejected with 400, so typos in a
script fail loudly.

### Upload a photo and link it to a person

`POST /api/media` takes a multipart upload with a part named `file`. `entityType` and `entityId`
link the upload in the same step (`person`, `family`, `event`, `source`, `heirloom` or `story`):

```sh
curl -fsS -X POST "$GOTREE/api/media?entityType=person&entityId=42" \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@wedding.jpg"
```

The answer is 201 with the new media item, or 200 if the same file was uploaded before. To link an
existing item to something else:

```sh
curl -fsS -X POST "$GOTREE/api/media/7/links" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"entityType": "story", "entityId": 3}'
```

### Upload a recording as someone's voice

`voiceOf` marks the person whose voice a recording keeps. That is not the same as a link: the
recording appears under **Voices** on their page, apart from the media that only mention them. It
works together with `entityType`/`entityId`:

```sh
curl -fsS -X POST "$GOTREE/api/media?voiceOf=42&entityType=story&entityId=3" \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@interview.m4a"
```

`POST /api/media/{id}/voices` with `{"personId": 42}` adds a voice to an existing recording,
`DELETE /api/media/{id}/voices/42` removes it, and `GET /api/media?voiceOf=42` lists a person's
voices. The original file is kept as uploaded; Opus, AAC and MP3 are all fine for the archive.

### Upload a transcript

GoTree does not transcribe; a tool of your choice does, on any machine, and sends the result. The
timed transcript of a recording or video is replaced with `PUT /api/media/{id}/transcript`, whose
body is the file as it is. GoTree recognises the format from the content:

- **WebVTT** (`WEBVTT` header); `<v Name>` voice tags become the speaker,
- **SRT**,
- **Whisper JSON** (`whisper --output_format json`, also WhisperX with `speaker` per segment, and
  whisper.cpp `-oj`),
- GoTree's own form, `{"segments": [{"startMs": 0, "endMs": 2400, "text": "…", "speaker": "Oma",
  "speakerId": 42}]}`, where `speakerId` is a person of the tree.

`?format=vtt|srt|whisper|json` forces a format. For example with
[openai-whisper](https://github.com/openai/whisper):

```sh
whisper interview.m4a --model small --language de --output_format vtt --output_dir .
curl -fsS -X PUT "$GOTREE/api/media/7/transcript" \
  -H "Authorization: Bearer $TOKEN" \
  --data-binary @interview.vtt
```

The answer is the transcript as GoTree stored it, `{"mediaId": 7, "segments": [...]}`. Invalid
files give 422 with the reason in `fields.transcript` (e.g. `line 12: cannot read the timing …`),
unknown ones 415; up to 20,000 segments and 8 MB are accepted. The plain `transcript` text of the
recording is filled from the segments while it is empty or still the text of the previous import;
once someone edited it by hand it stays.

- `GET /api/media/{id}/transcript` returns the segments, `GET /api/media/{id}/transcript.vtt` the
  WebVTT the players use as captions (`?download=1` to save it), `DELETE` on the first removes it.
- `PUT /api/media/{id}/speakers` with `{"speaker": "Oma", "personId": 42}` says who a speaker name
  is, for all their segments, and adds them to the voices; `"personId": null` forgets it.
- Writing needs an `edit` token; `read` tokens and viewers can read. A transcript is visible to
  exactly those who can see the recording: a recording of a private story hides it from viewers and
  read tokens, and share links show neither.

### Create a story

A diary entry told by person 42 about the day the whole family moved, linked to the people it is
about:

```sh
curl -fsS -X POST "$GOTREE/api/stories" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "title": "Moving day",
    "text": "We loaded the cart before sunrise ...",
    "date": "12 MAY 1952",
    "kind": "diary",
    "mood": "positive",
    "authorId": 42,
    "privacy": "family",
    "links": [
      {"entityType": "person", "entityId": 42},
      {"entityType": "person", "entityId": 43}
    ]
  }'
```

`text` is Markdown, `date` is read like any other GoTree date (`12 MAY 1952`, `ABT 1950`, …), and
`privacy: "private"` keeps the story from viewers, read tokens and share links. Attach a recording or
photo with the media upload above and `entityType=story`.

### Send a story without making duplicates

A companion app that keeps its own id for each entry can send it as the story's `externalId`. With
`PUT /api/stories/by-external/{externalId}` the same request can be repeated safely, e.g. after a
timeout: the first one creates the story (201), every further one replaces it (200), and there is
never more than one story with that id.

```sh
curl -fsS -X PUT "$GOTREE/api/stories/by-external/diary-2026-05-12-001" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"title": "Moving day", "text": "We loaded the cart ...", "kind": "diary"}'
```

The body is the same as for `POST /api/stories` and replaces the whole story, links included.

- An external id has 1 to 200 characters, without control characters or leading or trailing
  spaces, and is compared exactly. It is unique within the tree, whichever token or user sent it.
- In the path it is one percent-encoded segment: send `diary/2026` as `diary%2F2026` and a space as
  `%20`. An unencoded slash makes a different path and gives 404.
- `GET` and `DELETE` on the same path read and delete the story; `GET /api/stories?externalId=…`
  lists it.
- `POST /api/stories` with an `externalId` that another story already has gives 409 with that
  story's id: `{"error": "externalId is already used", "id": 17}`. So does changing a story to such
  an id.
- `PUT /api/stories/{id}` without `externalId` (as the web app sends it) keeps the story's external
  id; `"externalId": ""` removes it.
- Share links never show external ids.
