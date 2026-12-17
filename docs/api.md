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
- **Permissions**: the scopes the token has, whether it sees private data, and whether it may change
  only what it created itself; see [Scopes](#scopes). The presets cover the common cases.
- **Works until** (optional): the token stops working after that day (UTC).
- **Your password**: asked again, because a token outlives the session it was made in.

A token is bound to the tree it was created in. It is shown once, right after creation; GoTree keeps
only a SHA-256 hash of it. Tokens start with `gotree_`, so they are easy to spot if one ends up in a
log or a repository. Revoke a token in the same place; it stops working immediately.

Changing your own password keeps your tokens working; **Settings → My account** offers to revoke
them all. When an administrator resets your password, or it is reset with `gotree reset-password`,
all your tokens are revoked. Administrators see everyone's tokens in the "⋯" menu under **Settings → People & access** and
can revoke them there.

Send the token in the `Authorization` header:

```sh
export GOTREE=https://gotree.example.org
export TOKEN=gotree_...

curl -fsS -H "Authorization: Bearer $TOKEN" "$GOTREE/api/persons?q=Weber"
```

Some things only work with a signed-in browser session, never with a token:

- creating, listing and revoking tokens (`/api/tokens`), so a leaked token cannot make more;
- the backup download (`/api/backup`), because it covers the whole instance, password hashes
  and Immich API keys included; use `GET /api/export/gedcom` and the media endpoints to back up a
  tree from a script;
- owner-only actions: share links (`/api/share-links`), calendar feeds (`/api/calendar-feeds`) and
  the Immich connection settings;
- accounts and members (`/api/users`, `/api/account`, `/api/trees/{id}/members`).

### Scopes

A token has one or more scopes, each an area with `read` or `write`. `write` includes `read` of the
same area. Every operation in the [OpenAPI document](openapi.json) lists the scopes it needs under
`security` → `bearerAuth`; some need two, such as `PUT /api/persons/{id}/portrait` (`persons:write`
and `media:read`).

| Area | Covers | read | write |
| ---- | ------ | :--: | :---: |
| `persons` | people (`/api/persons`) | ✓ | ✓ |
| `families` | families and their children | ✓ | ✓ |
| `events` | events, date parsing and date proposals | ✓ | ✓ |
| `places` | places | ✓ | ✓ |
| `sources` | sources, repositories, citations, transcription templates and transcriptions | ✓ | ✓ |
| `stories` | stories, also by external id | ✓ | ✓ |
| `media` | media, files, face tags, transcripts, voices, Immich photos | ✓ | ✓ |
| `heirlooms` | heirlooms | ✓ | ✓ |
| `research` | research tasks, log and suggestions | ✓ | ✓ |
| `tree` | tree views, relationships, statistics, map, checks, missing information, on this day; `write`: changes that span several areas (adding a relative, applying a transcription, normalizing dates in bulk) | ✓ | ✓ |
| `export` | GEDCOM export and its verification | ✓ | |
| `import` | GEDCOM and Gramps import | | ✓ |

A token never has more rights than its user. Write scopes are only offered to owners and editors; if
the user is later demoted to viewer, the token's write scopes act as read scopes, and if the user
leaves the tree, the token stops working. Owner-only actions are never open to tokens.

A request the token lacks a scope for gets 403. The body names what is missing, and so does the
`WWW-Authenticate` header (RFC 6750):

```json
{"error": "this API token lacks persons:write", "missingScopes": ["persons:write"]}
```

**Private data.** A token sees private data only with the **private** flag. Without it:

- private stories, and the recordings and photos of private stories, do not exist for it, except
  the ones it created itself;
- living people show only their name and sex, as on a share link with "living people by name only":
  no dates, events, notes, other names, citations or portrait. That holds wherever a person appears,
  also in the answers to changes, in face tags, voices and transcript speakers. Their events give
  404, a name search finds them only by the name it shows (not by a nickname or other name), and a
  GEDCOM export reduces them to their names and leaves out heirlooms and the media that only they
  have. The export check (`GET /api/export/verify`) needs the flag;
- stories about or by a living person do not exist for it either, as on such a share link, except
  the ones it created itself: a companion app keeps seeing what it sent, also about living people;
- it cannot change what it cannot see of a living person: editing, deleting or setting the portrait
  of a living person, adding, changing or deleting their events (also through
  `POST /api/dates/normalize`), changing or deleting a family with a living partner, adding photos
  to or removing them from a living person's, their events' or their family's gallery, tagging or
  untagging their face, and linking or unlinking them in Immich give 403 with
  `"missingScopes": ["private"]`. This also keeps it from declaring someone dead to read the rest.
  Adding people, families, children and relatives works;
- a source lists its citations only with the flag;
- media and citation links leave out what does not exist for it: links to hidden stories and to
  heirlooms are not listed, and the label of a living person's event names only the person
  (`"|Anna Müller"` instead of `"BIRT|Anna Müller"`). Linking a medium or citing in a citation a
  story it cannot see, or linking a medium to an heirloom, gives 422 "does not exist", and it cannot
  unlink a medium from such a story;
- tree views and relationships keep everyone's place in the family: `GET /api/tree/{id}` and
  `GET /api/relationship` show living people by name and sex, and a relationship still says what
  B is to A ("grandmother", "wife") and the people on the way;
- media, places, statistics and on this day are not reduced otherwise: with `media:read` the token
  sees every photo and recording except those of private stories;
- operations whose answers cannot be reduced that way need the flag and are marked
  `x-requires-private` in the OpenAPI document: heirlooms, research, transcriptions, citations, the
  map, checks, missing information, date proposals and a person's Immich photos. Changing or
  deleting a citation, and an import with `mode=replace`, which deletes the tree first, need it
  too. Without the flag they give 403 with `"missingScopes": ["private"]`.

Private stories also need the right to edit, as in the browser: a token sees them only with the flag
and at least one write scope, and only while its user may edit.

**Own content only.** A token with this limit may add new records in its write areas, but change or
delete only the **stories and media it created itself**: a story it sent (also by external id), a
recording it uploaded with its transcript, speakers, voices, links and face tags. Attaching a
medium to a story, on upload or later, needs the story to be its own too. Everything else that
changes existing records, such as editing a person or a family or importing with `mode=replace`,
gives 403 for such a token, and so does uploading again a file someone else uploaded first (it is the same medium) to link it or record
a voice on it. Content
belongs to the token that created it; for a service account it belongs to the account, so a
replacement token of the same account keeps it. A token of a person's account does not inherit
anything from a revoked one.

Tokens created before scopes existed were converted: `read` tokens read everything, `edit` tokens
change everything, and both have the private flag.

### A companion app

A voice diary that sends stories with their recordings, and reads people and their relatives to
link the stories to, needs little:

1. As an administrator, create a service account under **Settings → Apps & integrations → New service
   account**
   and make it an editor of the tree.
2. Create its token with the preset **Companion app: stories and recordings**: `stories:write`,
   `media:write`, `persons:read`, `tree:read`, own content only, without private data.
3. To find out who "grandma" or "my wife" is, the app reads the relatives of the account's person
   with `GET /api/tree/{id}?up=4&down=2&siblings=1` and asks `GET /api/relationship?a=…&b=…` what
   one is to the other.
4. The app sends each entry with `PUT /api/stories/by-external/{id}` (see below), uploads the
   recording with `POST /api/media?entityType=story&entityId=…`, and adds the transcript with
   `PUT /api/media/{id}/transcript`.

The app can then neither read the family's private stories nor change anything it did not send,
and it sees living people by name only. Tokens made with this preset before it included
`tree:read` were given it on upgrade. When the phone is lost, revoke the token and create a new
one for the same account; the app keeps its stories.

### Service accounts

An app that runs on its own, such as a voice diary on a phone, is better off with a **service
account** than with a token of a person: it shows up in the change log under its own name, and it
keeps working when that person leaves. An administrator creates it under **Settings → Apps & integrations →
New service account**, gives it access to a tree as editor or viewer, and creates its tokens there
(`POST /api/users/{id}/tokens` with a `treeId`). A service account has no password and cannot sign
in; it only works through its tokens, which behave like everyone else's. Disabling the account stops
all of its tokens until it is enabled again; deleting it removes them. Changes made by it are logged
under the account and the token name.

### Errors and throttling

| Status | Meaning |
| ------ | ------- |
| 401 | The token is unknown, expired or revoked, or its account is disabled. |
| 403 | The token may not do this: it lacks a scope or the private flag (`missingScopes` names them), it may only change its own content, or the operation is for browser sessions only, such as `/api/tokens`, `/api/backup` or `/api/users`. |
| 413 | The request body is too large: 1 MB for JSON, the upload limit for files. |
| 422 | Invalid input; `fields` names each invalid field. |
| 429 | Too many failed token attempts from this address; wait for `Retry-After` seconds. |

Errors are JSON: `{"error": "...", "fields": {"name": "..."}}`, with `missingScopes` on a 403 for a
missing scope. After 10 failed attempts within 15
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
- Writing needs `media:write`, reading `media:read`. A transcript is visible to exactly those who
  can see the recording: a recording of a private story hides it from viewers and from tokens
  without the private flag, and share links show neither.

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
`privacy: "private"` keeps the story from viewers, share links and tokens that may not see private
stories (see [Scopes](#scopes)). Attach a recording or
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
  an id. When the story with that id is one the caller may not see, such as a private one, the 409
  comes without `id`.
- `PUT /api/stories/{id}` without `externalId` (as the web app sends it) keeps the story's external
  id; `"externalId": ""` removes it.
- Share links never show external ids.
