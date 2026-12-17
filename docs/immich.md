# Immich

GoTree can link people in the tree to people in a self-hosted [Immich](https://immich.app), show
their Immich photos on the person page and add the ones you choose, with Immich's face boxes as
face tags. Added photos stay in Immich and GoTree links to them; you can keep a copy in GoTree
instead, photo by photo.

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
| `asset.view` | Previews in the photo grid, and the pictures of linked photos | `GET /api/assets/{id}/thumbnail?size=preview` |
| `asset.download` | The original file, to open or download a linked photo or keep a copy | `GET /api/assets/{id}/original` |
| `server.about` (optional) | Shows the Immich version in the connection test | `GET /api/server/about` |

`GET /api/server/ping`, which GoTree uses to recognise Immich, needs no permission. The names are
the `x-immich-permission` values of these operations in Immich's OpenAPI description
(`open-api/immich-openapi-specs.json`). Older Immich versions list the face boxes with the people of
a photo; GoTree uses those when they are there and only then gets by without `face.read`.

The key acts as its Immich user: GoTree sees the people and photos that user can see.

## Set it up in GoTree

An instance admin enters the Immich address and the key under
**Settings → Apps & integrations → Immich**, then presses **Test connection**: it checks each permission once and lists
the missing ones. The key is stored on the GoTree server (it is part of the database, so also of
backups) and is never sent back to the browser; the form only shows its last four characters. To
change the address you need to enter the key again, so the stored key cannot be redirected to
another server. Only instance admins choose the address: GoTree sends requests to it from the server and
the test reports how they went, which would otherwise let a tree owner probe hosts and ports on the
server's network. Once it is set, the tree's owner can replace the key, test the connection and
remove the settings.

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
links to Immich people and the photos added stay, but linked photos cannot be shown until Immich
is set up again (copies kept in GoTree still show).

## On the person page

Once Immich is set up, a person page has a **Photos in Immich** section:

- **Link to Immich** opens a picker with the faces of the people in Immich. Likely matches come
  first, judged by the name (spelling variants such as Meyer and Maier count) and the birth date.
  An Immich person can be linked to one person per tree; **Unlink** removes the link.
- The photos of a linked person are shown a page at a time, loaded through GoTree. Editors select
  some and press **Add to this person**. The face boxes Immich found for every person linked in the
  tree become face tags, so each of them gets the photo too; adding a photo again tags only people
  linked since. Photos already in the tree are marked **Linked in GoTree** or **Copy in GoTree**.
- **Use as portrait** with one photo selected adds it if needed and makes the person's face on it
  their portrait.

Viewers see the photos but cannot add or link. If Immich is unreachable or the key is wrong, the
section says so and the rest of the page works as usual.

## Linked photos and copies

By default an added photo is **linked**: GoTree keeps its Immich asset id, file name, type, size,
dimensions, date and face tags, but not the file. Everywhere photos appear (the person page, Photos
& media, the photo's own page, tree cards, stories and share links) GoTree fetches a linked photo
from Immich on the server and passes it on; the browser never sees Immich's address or the key.

- **Thumbnails** up to 512 pixels (lists, tree cards, avatars) are rendered from Immich's preview
  and cached on disk next to the other thumbnails, so lists stay fast and keep working while Immich
  is briefly away. The large view on a photo's page and the original are fetched each time. The
  cache is bounded: at most the three small sizes per linked photo (plus small face crops for the
  face tag list), under `media/thumbs/` with the thumbnails of uploads. It is regenerable, not part
  of backups, and goes with the photo when it is unlinked or turned into a copy. A photo edited in
  Immich afterwards (rotated, say) keeps its cached thumbnails; delete `media/thumbs/` to have them
  made again.
- **Original**: "Open original" and "Download" stream the original from Immich; files browsers cannot
  show, such as HEIC or RAW, come as Immich's JPEG preview.
- **Portraits**: when a person's portrait is a face on a linked photo, GoTree keeps that face as a
  small JPEG (512 pixels at most) in its media store, so the tree still shows faces while Immich is
  offline.
- **Keep a copy in GoTree**, ticked before adding, or pressed later on a linked photo's page,
  downloads the original (or, for HEIC or RAW, Immich's large JPEG preview) and stores it like an
  upload. From then on the photo no longer needs Immich; its id, face tags and links stay.
- **When Immich cannot give a photo** (it is down, the key was withdrawn or lost a permission, the
  photo was deleted in Immich) its place shows **Not available in Immich right now**, avatars fall
  back to initials, and the photo's page offers **Try again** and **Unlink photo**. Nothing else in
  GoTree depends on Immich.
- **Unlinking or deleting** a photo in GoTree only removes GoTree's record of it (and its cached
  thumbnails). Nothing is ever deleted or changed in Immich.

### Share links

A share link shows the portraits of the people it shows in full, through
`/api/share/{token}/persons/{id}/portrait`, linked ones included: GoTree fetches them from Immich
(or uses the kept face) and the visitor only ever talks to GoTree. People shown by name only get no
portrait, the Immich endpoints answer 404 to share links, and if Immich cannot give a portrait the
visitor sees initials instead.

### Backups and exports

The [backup](../README.md#backup-and-restore) contains the database, so the links, details and face tags of linked
photos, and the face crops kept for portraits, but **not the linked photos themselves**: they stay
in Immich. After a restore they show again once the Immich settings work.

A GEDCOM archive (`.gdz` / `.zip`) contains the files of photos kept in GoTree only. A linked photo
is still an `OBJE` record, with `FILE immich/<asset id><ext>` and the extension tag `_IMMICH <asset
id>` (see [GEDCOM extensions](gedcom-extensions.md#_immich)), but no file in the archive. GoTree's
GEDCOM import leaves out media records, linked or not, so it does not link these photos again.
