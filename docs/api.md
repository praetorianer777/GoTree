# The GoTree API

Everything the web app does goes through a JSON API under `/api`. Scripts and companion apps, such as
a diary app that sends confirmed entries or a nightly backup job, can use the same API with an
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
- owner-only actions such as share links, because a token acts at most as an editor.

The backup download (`/api/backup`) covers the whole instance and needs an administrator. A token of
an administrator can download it, so a backup job can run unattended; give such a token a name that
says so, and keep it as safe as the password.

### Errors and throttling

| Status | Meaning |
| ------ | ------- |
| 401 | The token is unknown, expired or revoked. |
| 403 | The token may not do this, e.g. a read token writing, or any token calling `/api/tokens`. |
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
