# Immich

GoTree can link people in the tree to people in a self-hosted [Immich](https://immich.app), show
their Immich photos on the person page and import the ones you choose, with Immich's face boxes as
face tags.

GoTree talks to Immich from the server. The browser never contacts Immich, so Immich need not be
reachable from where you use GoTree, and share links never see it. Nothing is written back to Immich.

## Create an API key

In Immich, open **Account settings → API keys → New API key** and tick only these permissions
(Immich 1.116 and later let you choose them per key):

| Permission | What GoTree uses it for | Immich endpoints |
| ---------- | ----------------------- | ---------------- |
| `person.read` | The people to link, and their face thumbnails | `GET /api/people`, `GET /api/people/{id}`, `GET /api/people/{id}/thumbnail` |
| `asset.read` | A person's photos, and the details of a photo | `POST /api/search/metadata` (by `personIds`), `GET /api/assets/{id}` |
| `face.read` | The face boxes on a photo | `GET /api/faces?id={assetId}` |
| `asset.view` | Previews in the photo grid | `GET /api/assets/{id}/thumbnail?size=preview` |
| `asset.download` | The original file when importing | `GET /api/assets/{id}/original` |
| `server.about` (optional) | Shows the Immich version in the connection test | `GET /api/server/about` |

`GET /api/server/ping`, which GoTree uses to recognise Immich, needs no permission. The names are
the `x-immich-permission` values of these operations in Immich's OpenAPI description
(`open-api/immich-openapi-specs.json`). Older Immich versions list the face boxes with the people of
a photo; GoTree uses those when they are there and only then gets by without `face.read`.

The key acts as its Immich user: GoTree sees the people and photos that user can see.

## Set it up in GoTree

The tree's owner or an instance admin enters the Immich address and the key under
**Settings → Immich**, then presses **Test connection**: it checks each permission once and lists
the missing ones. The key is stored on the GoTree server (it is part of the database, so also of
backups) and is never sent back to the browser; the form only shows its last four characters. To
change the address you need to enter the key again, so the stored key cannot be redirected to
another server.

The address is the one the GoTree server reaches Immich at, e.g. `http://immich:2283` when both
run in the same Docker network. Addresses on the local network are fine. GoTree does not follow
redirects to another host.

### From a file with curl

The settings endpoint takes the key in a JSON body, so it can be set from a file without it showing
up in the shell history or the process list. It needs a signed-in session (an API token cannot
change the settings):

```sh
GOTREE=https://gotree.example.org

# Sign in and keep the session cookie.
curl -fsS -c cookies.txt -H 'Content-Type: application/json' \
  -d '{"username": "admin", "password": "…"}' "$GOTREE/api/auth/login"

# Set the address and the key; whitespace around the key is ignored.
jq -n --arg url http://immich:2283 --rawfile key immich.key '{url: $url, apiKey: $key}' |
  curl -fsS -b cookies.txt -X PUT -H 'Content-Type: application/json' --data-binary @- \
    "$GOTREE/api/immich/settings"

# Check the connection and the permissions.
curl -fsS -b cookies.txt -X POST "$GOTREE/api/immich/test"
```

`PUT /api/immich/settings` takes `{"url": "...", "apiKey": "..."}` and answers with the settings as
`GET /api/immich/settings` shows them, without the key. `DELETE /api/immich/settings` removes them;
links and imported photos stay.

## On the person page

Once Immich is set up, a person page has a **Photos in Immich** section:

- **Link to Immich** opens a picker with the faces of the people in Immich. Likely matches come
  first, judged by the name (spelling variants such as Meyer and Maier count) and the birth date.
  An Immich person can be linked to one person per tree; **Unlink** removes the link.
- The photos of a linked person are shown a page at a time, loaded through GoTree. Editors select
  some and press **Import**: GoTree downloads each original, stores it like an upload (a file the
  tree already has is not stored twice) and links it to the person. The face boxes Immich found for
  every person linked in the tree become face tags, so each of them gets the photo too. Files GoTree
  cannot show, such as HEIC or RAW, are imported as Immich's large JPEG preview instead.
  Imported photos are marked **Already imported**.
- **Use as portrait** with one photo selected imports it if needed and makes the person's face on
  it their portrait.

Viewers see the photos but cannot import or link. If Immich is unreachable or the key is wrong, the
section says so and the rest of the page works as usual.
