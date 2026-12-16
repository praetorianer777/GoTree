package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/praetorianer777/gotree/internal/match"
)

// ImmichConfig is the Immich server of a tree. The key never leaves the
// server; KeyHint is what may be shown of it.
type ImmichConfig struct {
	URL       string
	APIKey    string
	UpdatedAt string
}

// KeyHint is the last four characters of the key.
func (c ImmichConfig) KeyHint() string {
	r := []rune(c.APIKey)
	return string(r[max(len(r)-4, 0):])
}

// ImmichSettingsLog is what the change log keeps of a settings change:
// never the key itself.
type ImmichSettingsLog struct {
	URL     string `json:"url"`
	KeyHint string `json:"keyHint"`
}

// ImmichConfig returns the tree's Immich settings or ErrNotFound.
func (s *Store) ImmichConfig(ctx context.Context, a Actor) (ImmichConfig, error) {
	var c ImmichConfig
	err := s.DB.QueryRowContext(ctx, `SELECT url, api_key, updated_at FROM immich_settings WHERE tree_id = ?`, a.TreeID).
		Scan(&c.URL, &c.APIKey, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ImmichConfig{}, ErrNotFound
	}
	return c, err
}

// SetImmichConfig stores the tree's Immich address and key. url must be
// normalized and checked by the caller; an empty key keeps the stored one,
// but only for the same address, so a changed address cannot be used to
// send the old key elsewhere.
func (s *Store) SetImmichConfig(ctx context.Context, a Actor, url, key string) (ImmichConfig, error) {
	key = strings.TrimSpace(key)
	var c ImmichConfig
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var before *ImmichSettingsLog
		var old ImmichConfig
		err := tx.QueryRowContext(ctx, `SELECT url, api_key FROM immich_settings WHERE tree_id = ?`, a.TreeID).Scan(&old.URL, &old.APIKey)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		default:
			before = &ImmichSettingsLog{URL: old.URL, KeyHint: old.KeyHint()}
		}
		var v validator
		v.check(utf8.RuneCountInString(url) <= 500, "url", "is too long")
		v.check(utf8.RuneCountInString(key) <= 500, "apiKey", "is too long")
		if key == "" {
			switch {
			case before == nil:
				v.add("apiKey", "is required")
			case old.URL != url:
				v.add("apiKey", "enter the key again for a new address")
			default:
				key = old.APIKey
			}
		}
		if err := v.err(); err != nil {
			return err
		}
		c = ImmichConfig{URL: url, APIKey: key, UpdatedAt: s.now()}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO immich_settings (tree_id, url, api_key, updated_at, updated_by) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (tree_id) DO UPDATE SET url = excluded.url, api_key = excluded.api_key,
				updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
			a.TreeID, c.URL, c.APIKey, c.UpdatedAt, nullID(a.UserID)); err != nil {
			return err
		}
		action := "update"
		if before == nil {
			action = "create"
		}
		return s.logChange(ctx, tx, a, "immich_settings", a.TreeID, action, before, ImmichSettingsLog{URL: c.URL, KeyHint: c.KeyHint()})
	})
	return c, err
}

// DeleteImmichConfig forgets the tree's Immich server. Links and imported
// photos stay.
func (s *Store) DeleteImmichConfig(ctx context.Context, a Actor) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var old ImmichConfig
		err := tx.QueryRowContext(ctx, `SELECT url, api_key FROM immich_settings WHERE tree_id = ?`, a.TreeID).Scan(&old.URL, &old.APIKey)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM immich_settings WHERE tree_id = ?`, a.TreeID); err != nil {
			return err
		}
		return s.logChange(ctx, tx, a, "immich_settings", a.TreeID, "delete", ImmichSettingsLog{URL: old.URL, KeyHint: old.KeyHint()}, nil)
	})
}

// ImmichLink ties a person to a person in Immich.
type ImmichLink struct {
	PersonID       int64  `json:"personId"`
	ImmichPersonID string `json:"immichPersonId"`
	// ImmichName is the name Immich had when the link was made.
	ImmichName string `json:"immichName"`
	CreatedAt  string `json:"createdAt"`
}

// ErrImmichTaken means the Immich person is already linked to someone
// else in the tree.
var ErrImmichTaken = errors.New("this Immich person is already linked to someone else in the tree")

// ImmichLink returns the link of a person, or ErrNotFound.
func (s *Store) ImmichLink(ctx context.Context, a Actor, personID int64) (ImmichLink, error) {
	return s.immichLink(ctx, s.DB, a, personID)
}

func (s *Store) immichLink(ctx context.Context, q queryer, a Actor, personID int64) (ImmichLink, error) {
	l := ImmichLink{PersonID: personID}
	err := q.QueryRowContext(ctx, `SELECT immich_person_id, immich_name, created_at FROM person_immich WHERE person_id = ? AND tree_id = ?`,
		personID, a.TreeID).Scan(&l.ImmichPersonID, &l.ImmichName, &l.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ImmichLink{}, ErrNotFound
	}
	return l, err
}

// LinkImmich links a person to an Immich person, replacing an earlier
// link of the person.
func (s *Store) LinkImmich(ctx context.Context, a Actor, personID int64, immichID, immichName string) (ImmichLink, error) {
	var l ImmichLink
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := requireInTree(ctx, tx, "persons", personID, a.TreeID); err != nil {
			return err
		}
		if err := s.checkLivingWrite(ctx, tx, a, personID); err != nil {
			return err
		}
		var other int64
		err := tx.QueryRowContext(ctx, `SELECT person_id FROM person_immich WHERE tree_id = ? AND immich_person_id = ?`, a.TreeID, immichID).Scan(&other)
		if err == nil && other != personID {
			return ErrImmichTaken
		} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		before, err := s.immichLink(ctx, tx, a, personID)
		var beforeLog any
		if err == nil {
			beforeLog = before
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO person_immich (person_id, tree_id, immich_person_id, immich_name, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (person_id) DO UPDATE SET immich_person_id = excluded.immich_person_id, immich_name = excluded.immich_name,
				created_at = excluded.created_at, created_by = excluded.created_by`,
			personID, a.TreeID, immichID, truncate(immichName, 200), s.now(), nullID(a.UserID)); err != nil {
			return err
		}
		if l, err = s.immichLink(ctx, tx, a, personID); err != nil {
			return err
		}
		action := "create"
		if beforeLog != nil {
			action = "update"
		}
		return s.logChange(ctx, tx, a, "person_immich", personID, action, beforeLog, l)
	})
	return l, err
}

// UnlinkImmich removes a person's link. Imported photos stay.
func (s *Store) UnlinkImmich(ctx context.Context, a Actor, personID int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.immichLink(ctx, tx, a, personID)
		if err != nil {
			return err
		}
		if err := s.checkLivingWrite(ctx, tx, a, personID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM person_immich WHERE person_id = ?`, personID); err != nil {
			return err
		}
		return s.logChange(ctx, tx, a, "person_immich", personID, "delete", before, nil)
	})
}

// ImmichLinks maps the linked Immich person ids of the tree to their
// people.
func (s *Store) ImmichLinks(ctx context.Context, a Actor) (map[string]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT immich_person_id, person_id FROM person_immich WHERE tree_id = ?`, a.TreeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var pid int64
		if err := rows.Scan(&id, &pid); err != nil {
			return nil, err
		}
		out[id] = pid
	}
	return out, rows.Err()
}

// ImmichAssetMedia is the medium an Immich asset is in the tree as.
type ImmichAssetMedia struct {
	MediaID int64
	Linked  bool
}

// ImmichAssetsInTree maps those of the given Immich asset ids that are in
// the tree, linked or copied, to their media.
func (s *Store) ImmichAssetsInTree(ctx context.Context, a Actor, assetIDs []string) (map[string]ImmichAssetMedia, error) {
	out := map[string]ImmichAssetMedia{}
	if len(assetIDs) == 0 {
		return out, nil
	}
	args := []any{a.TreeID}
	for _, id := range assetIDs {
		args = append(args, id)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT immich_asset_id, id, storage FROM media m WHERE tree_id = ? AND immich_asset_id IN (`+placeholders(len(assetIDs))+`)`+hiddenMedia(a), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, storage string
		var mid int64
		if err := rows.Scan(&id, &mid, &storage); err != nil {
			return nil, err
		}
		out[id] = ImmichAssetMedia{MediaID: mid, Linked: storage == StorageImmich}
	}
	return out, rows.Err()
}

// ImmichFace is a face box from Immich, relative to the image, with the
// person it is linked to in the tree.
type ImmichFace struct {
	PersonID int64
	Name     string
	X, Y     float64
	W, H     float64
}

// ErrSameFileInTree means a linked photo cannot become a copy because the
// tree already has the same file as another medium.
var ErrSameFileInTree = errors.New("the tree already has this file as another photo")

// immichLinkKey is the sha256 column of a linked photo: a hash of the tree
// and the asset, never of a file, so the tree's unique index holds and
// the thumbnails cached under it belong to this tree alone.
func immichLinkKey(treeID int64, assetID string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "immich-link\x00%d\x00%s", treeID, assetID))
	return hex.EncodeToString(sum[:])
}

// AddImmichMedia puts an Immich photo into the tree and links it to
// personID. With in.SHA256 empty the photo is only linked: GoTree keeps
// its details but no file. Otherwise in is a stored copy; a file the tree
// already has is reused (by hash), and a linked medium of the same asset
// becomes that copy. Immich's faces become face tags, once per person on
// the medium, and each tagged person gets the photo in their gallery.
func (s *Store) AddImmichMedia(ctx context.Context, a Actor, in NewMedia, assetID string, personID int64, faces []ImmichFace) (m Media, created bool, err error) {
	if len(faces) > 0 {
		// The file's own XMP tags would repeat the faces Immich found.
		in.Regions = nil
	}
	linked := in.SHA256 == ""
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := requireInTree(ctx, tx, "persons", personID, a.TreeID); err != nil {
			return err
		}
		var id int64
		var storage string
		err := tx.QueryRowContext(ctx, `SELECT id, storage FROM media WHERE tree_id = ? AND immich_asset_id = ? ORDER BY storage = 'immich', id LIMIT 1`,
			a.TreeID, assetID).Scan(&id, &storage)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var before any
		switch {
		case err == nil && (linked || storage == StorageFile):
			if before, err = s.getMedia(ctx, tx, a, id); err != nil {
				return err
			}
		case err == nil:
			b, err := s.getMedia(ctx, tx, a, id)
			if err != nil {
				return err
			}
			before = b
			// The API converts through CopyLinkedMedia, which frees the
			// files a link leaves; this is the rare race with it.
			if _, err := s.storeLinkedCopy(ctx, tx, a, id, in); err != nil {
				return err
			}
		default:
			if linked {
				in.SHA256 = immichLinkKey(a.TreeID, assetID)
			}
			if id, created, err = s.insertMedia(ctx, tx, a, in); err != nil {
				return err
			}
			if !created {
				if before, err = s.getMedia(ctx, tx, a, id); err != nil {
					return err
				}
			}
			storage := StorageFile
			if linked {
				storage = StorageImmich
			}
			if _, err := tx.ExecContext(ctx, `UPDATE media SET immich_asset_id = coalesce(immich_asset_id, ?), storage = CASE WHEN ? THEN ? ELSE storage END WHERE id = ?`,
				assetID, created, storage, id); err != nil {
				return err
			}
		}
		var tagged bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_regions WHERE media_id = ? AND source = 'immich')`, id).Scan(&tagged); err != nil {
			return err
		}
		if in.Kind == "image" {
			for _, f := range faces {
				r := RegionInput{X: f.X, Y: f.Y, W: f.W, H: f.H}
				if !validRegion(r) {
					continue
				}
				// Adding a photo again tags only people linked since: those
				// without a face on it yet.
				if f.PersonID == 0 && tagged {
					continue
				}
				if f.PersonID != 0 {
					var has bool
					if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_regions WHERE media_id = ? AND person_id = ?)`, id, f.PersonID).Scan(&has); err != nil {
						return err
					}
					if has {
						continue
					}
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO media_regions (media_id, person_id, name, x, y, w, h, source) VALUES (?, ?, ?, ?, ?, ?, ?, 'immich')`,
					id, nullID(f.PersonID), truncate(f.Name, 200), f.X, f.Y, f.W, f.H); err != nil {
					return err
				}
				if f.PersonID != 0 {
					if err := insertMediaLink(ctx, tx, id, MediaLinkInput{EntityType: "person", EntityID: f.PersonID}); err != nil {
						return err
					}
				}
			}
		}
		if err := insertMediaLink(ctx, tx, id, MediaLinkInput{EntityType: "person", EntityID: personID}); err != nil {
			return err
		}
		if m, err = s.getMedia(ctx, tx, a, id); err != nil {
			return err
		}
		if before == nil {
			return s.logChange(ctx, tx, a, "media", id, "create", nil, m)
		}
		return s.logChange(ctx, tx, a, "media", id, "update", before, m)
	})
	return m, created, err
}

// storeLinkedCopy turns a linked medium into a stored copy of in. It
// returns the files the medium no longer needs: the key its thumbnails
// were cached under while linked, and the face crops kept for portraits,
// which the copy can render itself.
func (s *Store) storeLinkedCopy(ctx context.Context, tx *sql.Tx, a Actor, id int64, in NewMedia) ([]string, error) {
	var other int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM media WHERE tree_id = ? AND sha256 = ? AND id <> ?`, a.TreeID, in.SHA256, id).Scan(&other)
	if err == nil {
		return nil, ErrSameFileInTree
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	var oldKey string
	if err := tx.QueryRowContext(ctx, `SELECT sha256 FROM media WHERE id = ? AND tree_id = ? AND storage = 'immich'`, id, a.TreeID).Scan(&oldKey); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	files := []string{oldKey}
	rows, err := tx.QueryContext(ctx, `SELECT crop_sha256 FROM media_regions WHERE media_id = ? AND crop_sha256 IS NOT NULL`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var sha string
		if err := rows.Scan(&sha); err != nil {
			rows.Close()
			return nil, err
		}
		files = append(files, sha)
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, `
		UPDATE media SET sha256 = ?, storage = 'file', mime = ?, size = ?, width = coalesce(?, width), height = coalesce(?, height),
			orientation = ?, taken_at = CASE WHEN taken_at = '' THEN ? ELSE taken_at END,
			gps_lat = coalesce(gps_lat, ?), gps_lng = coalesce(gps_lng, ?), updated_at = ?, updated_by = ?
		WHERE id = ? AND tree_id = ?`,
		in.SHA256, in.Mime, in.Size, in.Width, in.Height, max(in.Orientation, 1), in.TakenAt, in.Lat, in.Lng,
		s.now(), nullID(a.UserID), id, a.TreeID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE media_regions SET crop_sha256 = NULL WHERE media_id = ?`, id); err != nil {
		return nil, err
	}
	return unusedFiles(ctx, tx, files)
}

// CopyLinkedMedia turns a linked photo into a copy kept in GoTree: in is
// the stored file. It returns the files the photo no longer needs (its
// cached thumbnails while linked, its face crops) for the caller to
// delete.
func (s *Store) CopyLinkedMedia(ctx context.Context, a Actor, id int64, in NewMedia) (m Media, unused []string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.getMedia(ctx, tx, a, id)
		if err != nil {
			return err
		}
		if !before.Linked() {
			return &ValidationError{Fields: map[string]string{"id": "this photo is already kept in GoTree"}}
		}
		if unused, err = s.storeLinkedCopy(ctx, tx, a, id, in); err != nil {
			return err
		}
		if m, err = s.getMedia(ctx, tx, a, id); err != nil {
			return err
		}
		return s.logChange(ctx, tx, a, "media", id, "update", before, m)
	})
	return m, unused, err
}

// SetRegionCrop records the stored face crop of a region on a linked
// photo. It returns the crop it replaces when no one else uses that file.
func (s *Store) SetRegionCrop(ctx context.Context, a Actor, mediaID, regionID int64, sha string) (unused []string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var old sql.NullString
		err := tx.QueryRowContext(ctx, `
			SELECT r.crop_sha256 FROM media_regions r JOIN media m ON m.id = r.media_id
			WHERE r.id = ? AND r.media_id = ? AND m.tree_id = ?`, regionID, mediaID, a.TreeID).Scan(&old)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_regions SET crop_sha256 = ? WHERE id = ?`, sha, regionID); err != nil {
			return err
		}
		if old.Valid && old.String != sha {
			unused, err = unusedFiles(ctx, tx, []string{old.String})
		}
		return err
	})
	return unused, err
}

// ImmichFaceRegion returns the Immich face tag of a person on a medium,
// for a portrait.
func (s *Store) ImmichFaceRegion(ctx context.Context, a Actor, mediaID, personID int64) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT r.id FROM media_regions r JOIN media m ON m.id = r.media_id
		WHERE r.media_id = ? AND r.person_id = ? AND m.tree_id = ? ORDER BY r.source <> 'immich', r.id LIMIT 1`,
		mediaID, personID, a.TreeID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// ImmichCandidate is an Immich person to choose from when linking.
type ImmichCandidate struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	BirthDate string `json:"birthDate"`
	// Score is between 0 and 1; candidates from 0.6 on are suggested.
	Score float64 `json:"score"`
	// LinkedTo is the person in the tree already linked to them.
	LinkedTo *PersonRef `json:"linkedTo"`
}

// ImmichPerson is the part of an Immich person the store needs.
type ImmichPerson struct {
	ID, Name, BirthDate string
}

// ImmichSuggestMin is the score from which a candidate counts as a
// suggestion.
const ImmichSuggestMin = 0.6

// RankImmichPeople scores Immich people against a person of the tree by
// name (with spelling variants) and birth date, and returns them best
// first. Unnamed people come last, in Immich's order.
func (s *Store) RankImmichPeople(ctx context.Context, a Actor, personID int64, people []ImmichPerson) ([]ImmichCandidate, error) {
	var given, surname, sex string
	var birth sql.NullInt64
	err := s.DB.QueryRowContext(ctx, `
		SELECT p.given_names, p.surname, p.sex,
			(SELECT e.date_sort FROM events e WHERE e.person_id = p.id AND e.type IN ('BIRT', 'CHR', 'BAPM')
				AND e.status <> 'disproven' AND e.date_sort IS NOT NULL ORDER BY e.type <> 'BIRT', e.date_sort LIMIT 1)
		FROM persons p WHERE p.id = ? AND p.tree_id = ?`, personID, a.TreeID).Scan(&given, &surname, &sex, &birth)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	links, err := s.ImmichLinks(ctx, a)
	if err != nil {
		return nil, err
	}
	var linkedIDs []int64
	for _, pid := range links {
		linkedIDs = append(linkedIDs, pid)
	}
	refs, err := s.personRefsChunked(ctx, a, linkedIDs)
	if err != nil {
		return nil, err
	}

	c := match.Candidate{Given: given, Surname: surname, Sex: sex}
	var birthDay int64
	if birth.Valid && birth.Int64 > 0 {
		c.BirthYear = int(birth.Int64 / 10000)
		birthDay = birth.Int64
	}
	out := make([]ImmichCandidate, 0, len(people))
	raw := map[string]float64{}
	for _, p := range people {
		cand := ImmichCandidate{ID: p.ID, Name: p.Name, BirthDate: p.BirthDate}
		if pid, ok := links[p.ID]; ok {
			ref := refs[pid]
			cand.LinkedTo = &ref
		}
		if p.Name != "" {
			q := match.Query{BirthYear: immichBirthYear(p.BirthDate)}
			words := strings.Fields(p.Name)
			q.Given = strings.Join(words[:max(len(words)-1, 1)], " ")
			if len(words) > 1 {
				q.Surname = words[len(words)-1]
			}
			score := match.Score(q, c)
			// The same day of birth is a strong sign on its own.
			if birthDay != 0 && birthDay%100 != 0 && immichBirthDay(p.BirthDate) == birthDay {
				score += (1 - score) * 0.6
			}
			raw[p.ID] = score
			cand.Score = float64(int(score*100)) / 100
		}
		out = append(out, cand)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Name == "") != (out[j].Name == "") {
			return out[i].Name != ""
		}
		return raw[out[i].ID] > raw[out[j].ID]
	})
	return out, nil
}

func immichBirthYear(d string) int {
	if len(d) < 4 {
		return 0
	}
	y := 0
	for _, r := range d[:4] {
		if r < '0' || r > '9' {
			return 0
		}
		y = y*10 + int(r-'0')
	}
	return y
}

// immichBirthDay turns YYYY-MM-DD into the YYYYMMDD form of date_sort.
func immichBirthDay(d string) int64 {
	if len(d) < 10 || d[4] != '-' || d[7] != '-' {
		return 0
	}
	var n int64
	for _, r := range d[:4] + d[5:7] + d[8:10] {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int64(r-'0')
	}
	return n
}
