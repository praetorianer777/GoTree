# Changelog

All notable changes to this project are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the versioning [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.5.1] - 2026-12-17

### Security

- Creating an administrator, making someone an administrator and creating a service account's API
  token now ask for the administrator's own password again, like creating your own token, so a
  hijacked session alone cannot mint a lasting credential or a new admin (#163).
- A sign-in now ends 90 days after it started however often it is used; before, a session used at
  least once a month never expired (#163).
- Only instance administrators can set or change the Immich address. Tree owners who are not
  administrators may still replace the key, test the connection and remove the settings; before,
  they could point the server at internal hosts and tell from the test which ones answered (#163).
- Photos listed for a person linked to Immich stop being viewable through GoTree as soon as the
  person is unlinked, linked to someone else or deleted, or a replacing import removes them; before,
  they stayed viewable for up to six hours (#163).
- A share link limited to one person's descendants no longer shows family stories about nobody
  (no linked person, no author), neither by address nor under "on this day" (#163).
- Backup snapshots and the export check now write their copy of the database to `tmp/` in the
  data directory instead of the system's temp directory, and GoTree empties `tmp/` and `media/tmp/`
  on start, so copies and partial uploads left by a crash do not linger (#163).
- A failed login logs the username only if the account exists, and otherwise a fingerprint of what
  was typed, so a password typed into the username field does not end up in the log (#163).
- GEDCOM and Gramps imports keep a repository URL only if it is http(s) (or a bare host, which gets
  `https://`); anything else, such as `javascript:`, goes into the repository's notes (#163).
- A tree must keep an owner who can sign in: disabled owners no longer count, and the only active
  owner of a tree cannot be disabled (#163).
- Removing someone from a tree now revokes their API tokens for that tree (each revocation is in
  the change log). Before, the tokens only stopped working while the person was not a member, and
  adding them back made the old tokens work again with their old permissions (#145).
- An administrator's password reset now says how many share links and calendar addresses the
  person created that still work. The reset leaves them alone, since relatives use them; they can
  be withdrawn under Sharing (#145).
- When a session ends without "Log out" (it expired, an administrator disabled the account, or
  "sign out other sessions" was used) and someone else signs in at the same browser, the app no
  longer shows the previous person's cached people, stories and photos. All cached data except
  the sign-in state is now dropped whenever the signed-in user or tree changes and after every
  sign-in, setup or invitation link, so a failed request of the new user cannot leave the old
  data on screen either (#144).
- Uploaded photos, documents and thumbnails are no longer cached by the browser for a year
  (`private, immutable`). They are now sent as `private, no-cache` with an `ETag` or
  `Last-Modified`, so the browser asks the server before each use and the server checks access
  every time; an unchanged file costs a 304 without a body. Their URLs name a media id, not the
  content, and access to them can change, and `Clear-Site-Data` on logout only works over HTTPS.
  API routes now pass `If-None-Match` and `If-Modified-Since` through instead of dropping them
  (#144).
- An export that leaves living people out, or keeps only their names, also leaves out their photos
  and recordings: it now keeps only the media that an exported record points at, so a GEDZIP no
  longer contains the photo of a living person. The export check no longer shows people who may
  not see private stories how many there are, nor reports their absence as a loss; API tokens need
  the private flag for it (#142).
- Private stories keep their media and titles from tokens without the private flag: such a token
  can no longer unlink a private story's photo or recording (which made it readable to everyone),
  link its own medium to a story it cannot see or to an heirloom, or read story titles, heirloom
  names and living people's event types from media and citation link labels. Viewers and others
  who cannot see private stories no longer read the citations of private stories on a source, and
  the citation counts leave them out; replacing a citation's links keeps the links to stories the
  token cannot see (#140).
- API tokens limited to their own content, or without the private flag, are held to those limits
  on more writes (#141):
  - An import with `mode=replace` deletes the whole tree first; it now needs the private flag and
    is refused for tokens limited to their own content.
  - `POST /api/dates/normalize` refuses changes to a living person's events without the private
    flag, before it compares any date, so its counts no longer confirm a guessed birth date.
  - Changing or deleting a citation, or unlinking it from a fact, needs the private flag, as
    reading it does.
  - Adding photos to or removing them from a living person's (or their event's or family's)
    gallery, tagging or untagging their face, and linking or unlinking them in Immich need the
    private flag.
- A password change that was already running when an administrator reset the account (on the
  Users page or with `gotree reset-password`) no longer undoes the reset: the change now only
  succeeds if the password it checked is still the account's password, and otherwise fails with
  "is not your current password" (#143).
- Imports, the export check and thumbnail renders can no longer tie up the server. Matching the
  media of a Gramps import to its objects no longer compares every file with every object, which
  let one upload of a few megabytes keep a core busy for minutes. Both importers refuse a tree
  that already has data before reading the upload, and stop when the client goes away. One import
  or export check runs at a time; another one is answered with 503 and `Retry-After`. Thumbnails
  are rendered together only up to 150 megapixels in all, so a gallery of large photos cannot
  exhaust memory. The export check (`GET /api/export/verify`) is now for owners and editors only;
  the Import & export page hides it from viewers (#162).
- The release workflow builds in a job without write access and publishes from a separate job
  that runs no third-party code. The checkout no longer keeps the token, npm install scripts are
  skipped, and nothing is restored from the Actions cache, which CI jobs on `main` can write to.
  Binaries and the Docker image now get a build provenance attestation; the README shows how to
  check one with `gh attestation verify` (#161).
- A fresh instance can no longer be claimed from the network by whoever opens it first. The binary
  now listens on `127.0.0.1:8080` by default (the Docker image keeps `:8080` inside the
  container, and compose still publishes it on `127.0.0.1`), and the README's `docker run` line
  publishes on `127.0.0.1` too. Setup from anywhere but the server's own machine, including
  through a reverse proxy or Docker's port mapping, needs a setup code that GoTree prints to its
  log at startup while no account exists; the setup screen asks for it. Use `-listen :8080` or
  `GOTREE_LISTEN_ADDR=:8080` to listen on every interface again (#146).
- `POST /api/auth/setup` answers 409 before validating or hashing anything once an account exists,
  and its attempts count against the login throttle, so it can no longer be used to burn CPU on
  bcrypt hashes (#146).

### Fixed

- Upgrading no longer makes the password of the administrator created from
  `GOTREE_ADMIN_PASSWORD` expire after 72 hours if it was never replaced: migration 00018 had
  given it an expiry, which locked out installs whose only administrator it was (#163).

## [0.5.0] - 2026-12-16

### Added

- A "Missing information" tab on the Data quality page (`/quality/missing`) lists everyone in the
  tree for whom something is missing: sex unknown, no birth date, no birthplace, no parents, no
  death or burial (only for people who are not living), a birth without a source, or no photo.
  Each kind shows how many people it affects and can be picked as a filter; names link to the
  person. Birth date, birthplace, parents, death and birth source gaps can be made into research
  tasks; they share the origins of the "Worth researching" suggestions, so one gap cannot become
  two tasks. The API is `GET /api/missing` (`tree:read` and the private flag, like the checks).
  The Data quality page now has tabs, like Settings (#133).

### Fixed

- Photos copied from Immich ("Keep a copy in GoTree" and adding photos with a copy) are held to
  the 150-megapixel limit when they are imported, not only when a thumbnail is drawn: an original
  over the limit is replaced by Immich's preview, and a photo whose preview is over it too is
  reported as not added ("more than 150 megapixels"), leaving no file behind (#107).
- The "A new version of GoTree is ready" notice no longer covers the page heading on desktop: it
  now sits at the top of the page content and pushes the page down, on phones too, clear of the
  header and the bottom bar (#108).

## [0.4.1] - 2026-12-15

### Changed

- Settings is split into tabs with their own addresses: My account, Appearance, People & access,
  Apps & integrations and Backup (`/settings/account` and so on; `/settings` opens the first).
  Only the tabs someone may use are shown; they wrap on phones and keep the focus when switched by
  keyboard (#125).
- People & access lists every person once instead of users and tree members apart: status and
  administrator badges, the role in the current tree as a select with "No access", and the other
  actions (change name, reset password, API tokens, make or remove administrator, disable, remove
  from tree, delete) in an accessible "⋯" menu. "Invite someone" creates the account and its
  access to the tree in one dialog and shows the invitation link or a suggested temporary password
  once, with a copy button. Tree owners who are not administrators manage the members' roles and
  add an existing account by its username (#125).
- Service accounts moved to Apps & integrations, next to Immich and the personal API tokens; the
  backup download moved from Import & export to Settings → Backup (#125).
- The API token preset "Companion app: stories and recordings" includes `tree:read`, so an app
  such as a voice diary can look up the relatives of the account's person. Tokens made with the
  old preset (exactly `stories:write`, `media:write`, `persons:read`, own content only, no private
  flag) get it on upgrade; other tokens keep their scopes (#121).

### Fixed

- `GET /api/relationship` works for API tokens without the private flag: living people on the way
  show only their name and sex, and the kind of relationship and the path come back. Before, the
  companion app preset could not resolve "grandma" or "my wife" (#121).
- Tree chart: an arrow key followed quickly by "/" no longer moves the focus out of the search box
  again when the card the arrow key went to receives its delayed focus; leaving the tree page
  cancels that pending focus as well (#124).

## [0.4.0] - 2026-12-14

### Added

- `gotree reset-password <username>` sets a new password from the command line, also while the
  server runs and inside the Docker image (`docker compose exec gotree /gotree reset-password
  admin`). It asks twice without echo, or reads the first line of standard input with `--stdin`;
  never from an argument. The setup rules apply, the user is signed out everywhere (API tokens stay),
  and `--admin` makes them an administrator. `gotree users` lists usernames, roles and the last
  sign-in. README section "Lost password" (#93).
- Accounts remember when they last signed in; for earlier sign-ins the newest live session is
  taken (#93).
- Settings → Users for administrators: list accounts with their trees, roles, status and last
  sign-in; create users with a temporary password (replaced by the user after signing in) or a
  single-use invitation link (7 days); change display name and administrator role; reset a password
  to a temporary one or with a reset link (72 hours; the old password stops at once), signing the
  user out everywhere; disable and enable accounts (sessions end, API tokens stop until enabled
  again, signing in says the account is disabled); delete accounts. The last active administrator
  cannot be demoted, disabled or deleted, nobody disables or deletes themselves, and the last owner
  of a tree cannot be deleted (#94).
- Service accounts for apps such as a voice diary: created by administrators, listed apart from
  people, members of trees as editor or viewer, no password and no sign-in, working only through API
  tokens an administrator creates for them (shown once). Disabling or deleting one stops all its
  tokens; its changes are logged under the account and token name. `gotree users` shows the kind
  and status, and `gotree reset-password` refuses service accounts (#94).
- Settings → Members of … (the tree) for its owners (and administrators): add existing accounts by
  username as owner, editor or viewer, change roles, remove members; a tree always keeps an owner
  (#94).
- Settings → Account for everyone: change the display name and the password (current password
  needed, other sessions signed out) and sign out all other sessions (#94).
- API: `/api/users`, `/api/account`, `/api/trees/{id}/members` and `/api/auth/links/{token}`,
  described in the OpenAPI document. Account and member management needs a browser session; API
  tokens get 403. Changes to accounts and members are written to the change log; account changes
  have no tree there (#94).
- Fine-grained permissions for API tokens: instead of read or edit, a token has scopes per area
  (`persons`, `families`, `events`, `places`, `sources`, `stories`, `media`, `heirlooms`,
  `research`, `tree` with `read` or `write`; `export:read`, `import:write`, `changes:read`), a
  `private` flag and an optional "own content only" limit. Without `private` a token sees no private
  stories and only the names of living people, and operations that cannot hide living people's
  details refuse it; with "own content only" it changes and deletes only the stories and media it
  created (for a service account: any of the account's tokens). Settings → API tokens and the
  service account tokens offer the presets "Read everything", "Edit everything" and "Companion app:
  stories and recordings", or a custom choice, and list each token's scopes and last use. Every API
  route declares its scopes (a test walks the router), the OpenAPI document lists them per
  operation, a 403 names the missing scopes in `missingScopes` and `WWW-Authenticate`, and
  docs/api.md has the scope table and a companion-app recipe (#95).

### Changed

- Existing API tokens become scoped tokens: read tokens get every read scope, edit tokens every
  write scope, both with the private flag. A token's write scopes only read while its user may
  only view the tree (#95).
- Share links and calendar feeds can no longer be listed or managed with an API token (they already
  needed the tree owner, which a token never is) (#95).

- An unknown command such as `gotree reset-pasword` is an error instead of starting the server
  (#93).
- A session whose tree membership is gone, or that started before the user belonged to any tree,
  now uses the user's first tree, so being added to a tree takes effect without signing in again
  (#94).

### Security

- Place names on the migration map are shown as text: markup in a name (from an editor, an API
  token or an imported GEDCOM or Gramps file) ran as script for whoever hovered the marker (#99).
- The app is served with a Content-Security-Policy that allows scripts only from GoTree itself,
  map tiles from OpenStreetMap and nothing in frames (#99).
- Over HTTPS, directly or behind a proxy that sends `X-Forwarded-Proto: https`, responses carry
  `Strict-Transport-Security` for a year (#99).
- Logging out clears the browser's cache for GoTree (`Clear-Site-Data: "cache"`), so photos and
  documents cannot be reopened from it at a shared computer (#99).
- Images over 150 megapixels are refused on upload and never decoded for thumbnails, so a small
  file claiming a huge size cannot exhaust the memory; concurrent requests for the same thumbnail
  share one render (#100).
- Gramps imports have a budget for what they unpack: twice the upload limit of Gramps XML, and the
  whole package and media archive to twice the import upload limit, skipped files included. Only
  media files the XML refers to are written to disk, each at most the upload limit (#100).
- A GEDCOM file inside a zip larger than the upload limit is refused with 413 instead of being read
  up to 1 GB and silently cut off (#100).
- Rejected uploads and failed imports no longer leave their files behind in the media store (#100).
- A lone carriage return in a value can no longer start a new line in a GEDCOM export and so inject
  records (#100).
- Request bodies get a read deadline that moves with their progress (a minute, plus a second per KiB
  received), and idle keep-alive connections close after two minutes (#100).
- The login throttle counts failures per client address and per username, and a successful sign-in
  clears only that username's failures from that address; before, signing in to any account reset
  the address and allowed unlimited guessing against others. Attempts are reserved before the
  password is checked, so parallel requests no longer get past the limit. IPv6 clients are counted
  per /64, and old entries are pruned. A username that fails 30 times within 15 minutes from all
  addresses together is refused, except from addresses where it signed in during the last 30 days,
  so a distributed guesser cannot lock its owner out everywhere (#102).
- `GOTREE_TRUSTED_PROXIES` (comma-separated CIDR ranges) lets the throttle use the client address
  from `X-Forwarded-For` behind a reverse proxy, taking the right-most address that is not a
  trusted proxy; without it, the header is ignored as before (#102).
- Resetting a person's password (by an administrator, with a reset link or with
  `gotree reset-password`) revokes their API tokens. Changing your own password keeps them, and
  Settings → Account offers to revoke them all. Creating an API token asks for your password, and
  administrators see and revoke people's tokens under Settings → Users (#102).
- A user with a temporary password can only read and rename their account and change the password
  until they do; the server answers everything else with 403 and the code
  `password_change_required`. Temporary passwords stop working after 72 hours (#102).
- The admin created from `GOTREE_ADMIN_PASSWORD` must choose a new password after signing in, so
  the one in the environment stops working. `GOTREE_ADMIN_PASSWORD_FILE` reads it from a file such
  as a Docker secret instead (#102).
- API tokens without the private flag no longer read living people's details through side doors:
  the answers to their changes (people, families, events, children, relatives), face tags, voices
  and transcript speakers keep living people to name and sex; a source lists no citations; a GEDCOM
  export leaves out heirlooms; and a name search, also on a share link with living people by name
  only, no longer finds a living person by a nickname or other name it does not show (#101).
- Such a token can no longer change what it cannot see of a living person: editing, deleting or
  setting the portrait of a living person, changing their events and changing a family with a
  living partner give 403 with `missingScopes: ["private"]`. This closes declaring someone dead
  (death event, birth date moved back, `isLiving: false`) to read their details (#101).
- Stories about or by living people are hidden from such a token, as on a share link with living
  people by name only, except the stories it created itself (#101).
- A 409 for a taken external id no longer names the id of a story the caller may not see (#101).
- A token limited to its own content can no longer link someone else's medium, or record a voice on
  it, by uploading the same file again (#101).
- Release binaries are built with the newest Go instead of the minimum in `go.mod`, so they carry
  the standard library's security fixes; CI runs govulncheck on every PR and nightly (#103).
- `compose.yaml` publishes the port on `127.0.0.1` only (`GOTREE_BIND` changes it), since a fresh
  instance lets the first visitor create the admin account. The README says to finish the setup
  or set `GOTREE_ADMIN_PASSWORD` before exposing GoTree, and to use TLS through a reverse proxy
  (#103).
- The database and its `-wal`/`-shm` files are created readable by their owner only (`0600`), and
  existing ones are tightened on start; the data directory is `0700`, also in the Docker image
  (#103).
- GitHub Actions are pinned to commit SHAs and the Docker base images by digest; Dependabot keeps
  them, the Go modules and the npm packages current (#103).
- Updated react-router to 8.5.4, chi to 5.5.0 and golang.org/x/crypto to 0.61.0 (#103).
- The Immich connection test fails when a permission check fails for any reason other than a
  missing permission, instead of reporting the key as complete (#103).
- The README and the note in the backup zip say that a backup holds the password hashes and the
  Immich API keys (#103).

## [0.3.0] - 2026-12-14

### Added

- Tree chart: family junctions can be reached by keyboard. Tab goes from the person in focus on
  to their families (their own and their parents'), each named like "Family of A and B" or "Family
  of A, other parent unknown", and focusing one highlights its lines as hovering does. Arrow keys
  lead from a junction to the nearest person in that direction (#90).
- The heirloom list now returns `photoStorage` alongside `photoId` (#90).
- Voices: record in the browser on the story page, the person page (new **Voices** section) and the
  media list, on phones too, with pause, a level meter and elapsed time, listening before saving,
  record again and discard. Recordings are uploaded as recorded (Opus in WebM, or AAC in MP4 on
  Safari and iOS) through the media upload; recording needs HTTPS (or localhost), and the recorder
  says so when it is missing. A recording can be marked as the voice of one or more people
  (`voiceOf` on upload, `/api/media/{id}/voices`), shown under Voices on their page apart from the
  media that only mention them; on a story it defaults to the teller.
- Timed transcripts: import WebVTT, SRT or Whisper JSON (also WhisperX and whisper.cpp) on the
  recording's page or with `PUT /api/media/{id}/transcript`, so an external tool can transcribe and
  upload; export as WebVTT. While playing, the current sentence is marked and kept in view,
  clicking a sentence plays from there, and the transcript is the player's captions track. Speaker
  names from the file can be matched to people of the tree. Transcripts are as visible as their
  recording and need an edit token to change (#56)

### Changed

- A new version of GoTree is announced by a banner at the top that stays until you choose Reload
  or Later; Later leaves a small "Update available" button. GoTree never reloads on its own, and
  asks again before reloading over typed input that has not been saved. New builds are found on
  in-app navigation, when the tab becomes visible again and hourly, without a manual hard
  reload (#90).

### Fixed

- While Immich is unreachable, linked photos in the heirloom list and the face-tag list on a
  photo's page show the "Not available in Immich right now" placeholder instead of a broken
  image (#90).

## [0.2.0] - 2026-12-14

### Added

- Immich: link people in the tree to people in a self-hosted Immich and add their photos. The
  tree's owner or an admin sets the address and an API key under Settings → Immich (or with curl
  from a file); the key stays on the server, only its last four characters are shown, and a new
  address needs the key again. The key needs only `person.read`, `asset.read`, `face.read`,
  `asset.view` and `asset.download` (`server.about` optionally), and "Test connection" lists any
  that are missing. On the person page, "Link to Immich" picks the person by face, with likely
  matches by name and birth date first; "Photos in Immich" shows their photos a page at a time,
  loaded through GoTree, so Immich need not be reachable from the browser. "Add to this person"
  links chosen photos: GoTree keeps their details and Immich's face boxes of every linked person as
  face tags, but no file, and shows them everywhere through its own endpoints, caching thumbnails
  up to 512 px. "Keep a copy in GoTree", when adding or later on the photo's page, stores the
  original (or Immich's preview for HEIC and RAW files) like an upload. "Use as portrait" takes the
  Immich face crop and keeps it as a small file, so tree cards show faces while Immich is offline.
  When Immich cannot give a photo it reads "Not available in Immich right now" with retry and
  unlink; unlinking never deletes anything in Immich. Share links show the portraits of people they
  show in full, linked ones fetched by GoTree, and never see Immich. Backups and GEDCOM archives
  keep linked photos as references without their files (`_IMMICH`). Changes are logged with the API
  token name when one was used (#59)
- Stories: an optional `externalId` (up to 200 characters, unique within the tree) that companion
  apps can give a story, returned with every story. `PUT /api/stories/by-external/{externalId}`
  creates the story or replaces it, so an app can send it again after a lost response without
  making a duplicate; `GET` and `DELETE` on the same path and `GET /api/stories?externalId=…` find
  and remove it. `POST /api/stories` with an id already in use answers 409 with the existing
  story's id. Editing a story in the web app keeps its external id (#77)
- Phones: every page is reachable from the bottom bar. Its last tab, More, opens a sheet with the
  pages the bar has no room for (photos & media, stories, heirlooms, map, statistics, transcribe,
  research, relationships, data quality, sharing, import & export and settings) with the sidebar's
  icons and labels. The sheet closes with Escape, a tap outside or on navigation and gives focus
  back to the tab; More shows as active on those pages. The desktop sidebar is unchanged (#81)
- Docker Compose: `compose.yaml` runs `ghcr.io/praetorianer777/gotree` with a named volume for
  `/data`, `restart: unless-stopped` and a health check; `GOTREE_TAG` and `GOTREE_PORT` choose the
  image tag and host port, and the optional settings are listed commented out (#86)
- `gotree healthcheck` requests `/api/health` on the configured listen address and exits 0 when it
  answers 200, 1 otherwise, so the shell-less image can check itself; the image declares it as its
  `HEALTHCHECK` (#86)
- Edge image: every push to `main` that passes CI publishes `ghcr.io/praetorianer777/gotree:edge`
  and `:sha-<commit>` for amd64 and arm64, reporting a version like `0.1.0-dev+3c7d404`. Releases
  and edge images are built by the same shared workflow (#86)

### Changed

- Wide screens: from 1280 px the person page shows its header across the top and two columns
  below, life events and family on the left, photos, stories, heirlooms, research, sources and notes
  on the right; narrower screens keep the single column in the same order. The people, sources,
  stories and heirlooms lists flow into two columns from about 1330 px and three from about 1840 px,
  with the search fields kept at their old width. Photo galleries pick their number of columns from
  the space they have (up to ten on the media page), the statistics figures sit two by two, and the
  migration map uses the full width. Running text keeps its 60rem measure (#79)
- Very wide screens: every page sits centred in the main area once it reaches its maximum width,
  instead of against the left edge, through one shared page container; forms and reading pages
  keep their narrow measure, and the person page keeps its cap. The people, sources, stories and
  heirlooms lists grow further and flow into four columns from about 2350 px, galleries show up to
  twelve photos a row, and the home page gives the day's events, the research tasks and the
  shortcuts a column each from about 1840 px. The tree canvas fills the width while no person is
  open (#83)

### Fixed

- Tree chart: the lines of a person with several families can be told apart again. Every family's
  junction sits between exactly its two partners, on the line joining them; a family without a known
  partner hangs below its one parent (its tooltip says the other parent is unknown). Partners stand
  on either side of the person, and a partner who is not next to them is reached by a line of its
  own below the cards. Each family drops to a bar of its own above its children, at a different
  height where two bars would overlap, so lines of different families never merge, and children
  are ordered by family. A descendant's partner is joined to them side by side instead of through
  the parent's bar. Hovering a person or junction, or focusing a person, highlights its lines (parents,
  partners, children). Applies to all views, the classic and lineage styles and the wall chart (#84)

## [0.1.0] - 2026-12-13

### Added

- German: the whole interface in German, with genealogy terms (Stammbaum, Vorfahren, Nachkommen,
  Taufe, Beerdigung, Quelle, Zitat) and "du" throughout. The language follows the browser (German for
  `de*`, otherwise English) until one is chosen in Settings → Appearance, the account menu or the
  sign-in pages; the choice is remembered in the browser and sets `<html lang>`. In German, GEDCOM
  dates are spelled out ("um 12. März 1890", "zwischen 1923 und 1931"), and numbers and days use the
  German formats. Kinship names are built the German way (Urgroßvater, Großtante, Cousine 2. Grades,
  Halbbruder). Server validation messages are translated by their text, and a calendar address
  created in German titles its events in German (`?lang=de`). Long German labels keep their words
  whole: the phone bar says "Baum", buttons and segmented controls wrap between words only, and a
  unit test checks that every language has exactly the keys of English (#66)

- Vector logo: the gopher hugging a family tree whose branches end in gopher portraits, as
  `assets/logo-mark.svg`, `assets/logo.svg` with the wordmark and `assets/logo-on-dark.svg` for dark
  surfaces; the favicon, app icons and README logo are now drawn from it. An animated version for the
  login page grows the tree, lets the gopher peek out from behind the trunk and then only blinks now
  and then; with reduced motion it shows the finished logo (#68)

- Family tree: a search box inside the chart, in Classic and Lineage, finds a person without
  leaving it. People already in the chart come first; choosing one moves to their card, selects it
  and opens the person panel, while choosing anyone else makes them the center person. `/` focuses
  the box, arrow keys and Enter pick a result and Escape clears it and returns to the chart (#63)

- Themes: two designed looks, Forest (the default: a deep forest sidebar, a grey-green ground and
  burnt amber for actions, Inter throughout) and Paper & ink (warm white paper, ink text, an emerald
  accent and Fraunces for headings and numbers), each with a light and a dark mode. Settings →
  Appearance chooses the theme and the mode, remembered in the browser; the account menu offers the
  mode too and both stay in step. The colours, fonts and radii are design tokens switched by a
  `data-theme` attribute, the fonts are bundled so nothing loads from Google, and buttons and fields
  are 36px with a mouse and 44px on touch screens. The Classic tree chart and the public share view
  follow the theme; the share view gets the same System / Light / Dark control as the app (#65)

- Sign-in pages: login and first-run setup are a split screen with the animated logo, the tagline
  and an "About GoTree" link on a dark panel beside the form, which on a phone shrinks to a band
  above it. "Log in" is now "Sign in" (#65)

- Gramps import: a Gramps XML file (.gramps) or a Gramps package (.gpkg) comes in without the detour
  through GEDCOM. Shared events keep everyone who took part with their role, children keep their
  relation to each parent, places keep their hierarchy, types and coordinates, citations keep their
  confidence, and photos come along from the package or a zip of the media folder, matched by path,
  name or checksum, with Gramps' photo regions as face tags. The report lists media files that
  were not in the upload and everything GoTree had no place for (#58)

- API tokens for scripts and companion apps: create them under Settings with a name, read or edit
  access (never more than your own) and an optional end date; each is bound to one tree, shown once,
  stored only as a hash, shows when it was last used and can be revoked. Send it as
  `Authorization: Bearer`; failed attempts are throttled, and changes made with a token are logged
  under its name. The API is described in OpenAPI at `/api/openapi.json`, with curl examples in
  `docs/api.md` (#57)

- Stories: diary entries, memories and anecdotes in Markdown with a date, place, kind, mood and
  author, linked to people, families and events, with recordings and their transcripts, photos and
  sources; a list with search and filters by person, kind, mood and year, a section on each person
  page and in share links, and stories in "On this day". Private stories are only for those who may
  edit the tree and stay out of share links and exports; GEDCOM files carry the others as
  documented _STORY records that GoTree reads back (#55)

- Statistics: lifespan by decade of birth, age at first and later marriages, children per family,
  the most common surnames and given names and how given names changed by decade, each chart with
  its numbers; migration map: watch the family move through their dated events on an
  OpenStreetMap map with a year slider and play button, for everyone or the ancestors or
  descendants of a person, with a table of who was where in the chosen year (#38)

- Heirlooms: record objects handed down in the family with what they are, when and where they were
  made and where they are now, a timeline of who held them and how they got them, photos and
  sources; each person page lists the heirlooms they held, and GEDCOM files carry them as
  documented _HEIRLOOM records that GoTree reads back (#36)

- Wall chart: ancestors, descendants or both as a print-ready chart on A4 to A0, Letter, Tabloid
  or a custom size, fitted to the page with a warning when names get too small, with photos and a
  title; print it or save it as PDF from the browser, or download a standalone SVG (#34)

- Source-first transcription: copy a census household, baptism, marriage, burial, death or any
  other record into a grid, or define your own record templates; each person is matched against
  the tree, also across spelling variants (Meyer, Maier, Mayr), and adding the record creates the
  new people, the event with everyone's role, the couple's or parents' family, occupations,
  residences and births estimated from ages, each cited to its line in the record and to the value
  it supports (#32)

- Research tasks and a research log: plan what to find out (status, priority, due date, linked
  people, sources and places) and record every search with where and when, including the ones that
  found nothing; a missing or unsourced birth, a missing death or any data-quality problem becomes
  a task with one click; open tasks show on the home page, and each person page lists their tasks,
  searches and suggestions (#30)

- Calendar of birthdays, wedding anniversaries and remembrance days to subscribe to in any
  calendar app, through a secret address that can be withdrawn; living people only when chosen
  (#25)

- Share links: the owner creates read-only links for relatives without an account, for the whole
  tree or one branch, leaving living people out or showing them by name only, optionally until a
  date; visitors browse people and the tree, and a link can be withdrawn at any time. “On this
  day” lists births, marriages and deaths of deceased relatives on today's date, on the home page
  and in the shared view (#24)

- Backup: administrators download the database (a consistent snapshot taken while GoTree runs)
  and all photos and documents as one zip, with restore instructions inside; light, dark or
  system theme, chosen in the header and remembered per browser (#23)

- Data quality: GoTree checks the tree for dates that contradict each other (born after death,
  parents too young or too old, events after a burial, marriages outside a lifetime) and for dates
  it cannot read, on a data quality page and on each person's page; vague dates only count when
  every reading of them is impossible. “Tidy up dates” rewrites dates such as “12.3.1850”,
  “ca. 1850” or “March 12, 1850” in standard GEDCOM form after a preview where each row can be
  left out. The relationship calculator names how two people are related (cousins with removals,
  half and step relations, in-laws, pedigree collapse) and shows the line connecting them (#21)

- GEDCOM export as 5.5.1 or 7.0, optionally zipped with all photos and documents, with everyone,
  living people by name only, or without living people; everything an import could not use is
  written back, and “Check the export” reads the file back to show that nothing was lost (#19)

- GEDCOM import (5.5, 5.5.1 and 7.0, also zipped) from Ancestry, MyHeritage, FamilySearch,
  webtrees, Gramps or RootsMagic, in UTF-8, UTF-16, ANSI or ANSEL; a report shows what was imported,
  kept unchanged for the export, or dropped, and lists dates and references that need attention
  (#17)

- Photos, documents and recordings: upload them to people (stored once even when uploaded twice),
  view, describe and transcribe them, tag faces by drawing a box or import the face tags other
  photo tools wrote, and use a photo or a face as a person's portrait, shown in lists and on the
  tree (#15)

### Fixed

- Accessibility: the outlines of inputs, buttons and tree cards reach 3:1 contrast in both themes,
  running text keeps a readable line length on wide screens, and long names no longer push pages
  sideways at 320px; the end-to-end tests now check contrast, line length, reflow and visible
  focus on every page they visit (#61)

- A data directory whose path contains `#` or `?` no longer opens the wrong database file (#19)

### Changed

- The header's theme select, user name and log-out button are now one account menu with the
  user's initial: who is signed in, the theme (system, light or dark), the settings and logging
  out, usable by keyboard and screen reader; text is never smaller than 14px except credits, navigation labels
  and running text get more line height, spacing follows one 4px scale, and the dashboard uses
  two columns on wide screens (#64)

- Family tree: the leafy look with vines and parchment cards is gone; the chart now comes in two
  styles, Classic with plain connectors and Lineage, and the "Leafy look" checkbox was removed
  (#60)

- A new version of GoTree no longer reloads open pages by itself; a notice offers to reload, so
  nothing being typed or uploaded is lost (#15)

- Sources and archives: record where facts come from, cite a source with page and reliability
  on events, people and relationships, and see on each source what it supports (#13)

- Family tree charts: ancestors (pedigree), descendants, both (hourglass) and the family group,
  with pan and zoom, a generations slider and a "blood relatives only" filter; select a person to
  center the tree on them, open their page or add relatives (#11)
- Arrow keys move between related people in the chart, and every chart is also available as a
  list for screen readers and small screens (#11)

- People list with search, and a person page with life events in date order, parents and
  siblings, partners and children (#9)
- Add parents, partners, children and siblings in any order, as new or existing people; adding
  a married partner creates the marriage event (#9)
- Dialogs to edit people, events (with a live date preview, place search and creation, shared
  participants and fact status) and families; keyboard shortcuts, `?` lists them (#9)

- People with alternate names, families with unknown partners and per-parent child relations,
  events with GEDCOM dates, shared events with roles, a place hierarchy, and disputed or
  disproven facts; name search ignores accents and covers alternate names (#7)
- First-run setup, login and logout; every change is recorded in a change log (#7)

- Single-binary server with embedded web UI, SQLite storage with automatic migrations, a
  health endpoint and a Docker image; the responsive, accessible app shell installs as a
  web app (#5)

- Release script and workflow: `release.sh` cuts a tagged release from the commit history, and
  the release workflow publishes binaries and a Docker image for every tag (#1)
