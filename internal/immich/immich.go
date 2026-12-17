// Package immich talks to a self-hosted Immich server with an API key. It
// uses only endpoints a key with read permissions may call: people and
// their thumbnails, asset details, faces, search by person, previews and
// originals.
package immich

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Permissions are the Immich API key permissions GoTree needs, in the
// order the settings page lists them. Per the Immich OpenAPI spec
// (x-immich-permission): person.read covers GET /people, /people/{id} and
// /people/{id}/thumbnail; asset.read covers GET /assets/{id} and POST
// /search/metadata; face.read covers GET /faces; asset.view covers GET
// /assets/{id}/thumbnail; asset.download covers GET /assets/{id}/original.
var Permissions = []string{"person.read", "asset.read", "face.read", "asset.view", "asset.download"}

// OptionalPermission lets the connection test show the Immich version.
const OptionalPermission = "server.about"

var (
	// ErrUnreachable means no answer came from the server: a wrong
	// address, the server is down or it took too long.
	ErrUnreachable = errors.New("the Immich server cannot be reached")
	// ErrUnauthorized means Immich rejected the API key.
	ErrUnauthorized = errors.New("Immich rejected the API key")
	// ErrNotFound means the person or asset does not exist or the key's
	// user cannot see it.
	ErrNotFound = errors.New("not found in Immich")
	// ErrTooLarge means a response was larger than allowed.
	ErrTooLarge = errors.New("the Immich response is too large")
	// ErrRedirect means Immich redirected to another host, which is not
	// followed so the API key stays with the configured server.
	ErrRedirect = errors.New("Immich redirected to another host")
	// ErrNotImmich means the server answered, but not like Immich.
	ErrNotImmich = errors.New("the server does not answer like Immich")
)

// PermissionError is Immich's 403 "Missing required permission: X".
type PermissionError struct {
	Permission string
}

func (e *PermissionError) Error() string {
	return "the Immich API key lacks the permission " + e.Permission
}

// StatusError is any other unexpected answer.
type StatusError struct {
	Status  int
	Message string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("Immich answered %d: %s", e.Status, e.Message)
}

// Person is a person Immich recognised.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// BirthDate is YYYY-MM-DD or empty.
	BirthDate string `json:"birthDate"`
	IsHidden  bool   `json:"isHidden"`
}

// Face is a face box in pixels of an image of ImageWidth × ImageHeight,
// which Immich measures on the upright preview.
type Face struct {
	PersonID    string
	X1, Y1      int
	X2, Y2      int
	ImageWidth  int
	ImageHeight int
}

// Asset is a photo or video in Immich.
type Asset struct {
	ID               string
	Type             string
	OriginalFileName string
	OriginalMimeType string
	TakenAt          string
	Width, Height    int
	// FileSize is the size of the original in bytes, 0 when unknown.
	FileSize int64
	Faces    []Face
}

// AssetPage is one page of a search.
type AssetPage struct {
	Assets  []Asset
	HasNext bool
}

// Image is a small picture held in memory: a thumbnail or preview.
type Image struct {
	ContentType string
	Data        []byte
}

// Original is the original file of an asset, to be read and closed.
type Original struct {
	Body        io.ReadCloser
	ContentType string
	Size        int64
}

// Client is what GoTree needs from Immich.
type Client interface {
	Ping(ctx context.Context) error
	Version(ctx context.Context) (string, error)
	People(ctx context.Context, max int) ([]Person, error)
	Person(ctx context.Context, id string) (Person, error)
	PersonThumbnail(ctx context.Context, id string) (Image, error)
	PersonAssets(ctx context.Context, personID string, page, size int) (AssetPage, error)
	Asset(ctx context.Context, id string) (Asset, error)
	AssetPreview(ctx context.Context, id string) (Image, error)
	Original(ctx context.Context, id string, maxBytes int64) (Original, error)
	CheckPermissions(ctx context.Context) (missing []string, err error)
}

// Limits on what is read from Immich.
const (
	maxJSON  = 32 << 20
	maxImage = 16 << 20
	// maxPeoplePages bounds how many pages of 500 people are read.
	maxPeoplePages = 40
)

// HTTPClient is the Client for a real Immich server.
type HTTPClient struct {
	base *url.URL
	key  string
	http *http.Client
	// Timeouts per kind of request; tests shorten them.
	JSONTimeout     time.Duration
	ImageTimeout    time.Duration
	OriginalTimeout time.Duration
}

// NormalizeURL checks an Immich address and returns it without a trailing
// slash or "/api", so the client can append API paths.
func NormalizeURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Hostname() == "" {
		return "", errors.New("enter an http:// or https:// address")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("enter the address without a user name, query or fragment")
	}
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/api")
	u.RawPath = ""
	return strings.TrimRight(u.String(), "/"), nil
}

// New makes a client for the Immich at baseURL (as NormalizeURL returns
// it). Addresses on private networks are allowed: GoTree and Immich
// usually run side by side at home.
func New(baseURL, apiKey string) (*HTTPClient, error) {
	norm, err := NormalizeURL(baseURL)
	if err != nil {
		return nil, err
	}
	base, _ := url.Parse(norm)
	c := &HTTPClient{
		base:            base,
		key:             apiKey,
		JSONTimeout:     20 * time.Second,
		ImageTimeout:    30 * time.Second,
		OriginalTimeout: 10 * time.Minute,
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
	}
	c.http = &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Go drops the x-api-key header on a redirect to another host
			// anyway; refusing it also keeps answers from elsewhere out.
			if req.URL.Scheme != base.Scheme || req.URL.Host != base.Host {
				return ErrRedirect
			}
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
	return c, nil
}

func (c *HTTPClient) endpoint(path string, query url.Values) string {
	u := *c.base
	u.Path = strings.TrimRight(c.base.Path, "/") + "/api" + path
	u.RawQuery = query.Encode()
	return u.String()
}

// do sends a request and returns the response if it is a 2xx; any other
// answer becomes an error. The caller closes the body.
func (c *HTTPClient) do(ctx context.Context, method, path string, query url.Values, body any, accept string) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint(path, query), rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", c.key)
	req.Header.Set("Accept", accept)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, ErrRedirect) {
			return nil, ErrRedirect
		}
		return nil, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, ErrRedirect
	}
	return nil, statusError(resp)
}

// statusError reads Immich's error body: {"message": …, "statusCode": …}.
func statusError(resp *http.Response) error {
	var e struct {
		Message any `json:"message"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	_ = json.Unmarshal(raw, &e)
	msg := ""
	switch m := e.Message.(type) {
	case string:
		msg = m
	case []any:
		parts := make([]string, 0, len(m))
		for _, p := range m {
			parts = append(parts, fmt.Sprint(p))
		}
		msg = strings.Join(parts, "; ")
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return ErrUnauthorized
	case resp.StatusCode == http.StatusForbidden:
		if perm, ok := strings.CutPrefix(msg, "Missing required permission: "); ok {
			return &PermissionError{Permission: strings.TrimSpace(perm)}
		}
	case resp.StatusCode == http.StatusNotFound,
		// Immich answers 400 "Not found or no asset.view access" for assets
		// the key's user may not see.
		resp.StatusCode == http.StatusBadRequest && strings.HasPrefix(msg, "Not found or no "):
		return ErrNotFound
	}
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return &StatusError{Status: resp.StatusCode, Message: msg}
}

func (c *HTTPClient) getJSON(ctx context.Context, method, path string, query url.Values, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, c.JSONTimeout)
	defer cancel()
	resp, err := c.do(ctx, method, path, query, body, "application/json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxJSON {
		return ErrTooLarge
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxJSON+1))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	if len(raw) > maxJSON {
		return ErrTooLarge
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return ErrNotImmich
	}
	return nil
}

func (c *HTTPClient) image(ctx context.Context, path string, query url.Values) (Image, error) {
	ctx, cancel := context.WithTimeout(ctx, c.ImageTimeout)
	defer cancel()
	resp, err := c.do(ctx, http.MethodGet, path, query, nil, "image/*")
	if err != nil {
		return Image{}, err
	}
	defer resp.Body.Close()
	ct := mediaType(resp.Header.Get("Content-Type"))
	if !imageTypes[ct] {
		return Image{}, ErrNotImmich
	}
	if resp.ContentLength > maxImage {
		return Image{}, ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImage+1))
	if err != nil {
		return Image{}, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	if len(data) > maxImage {
		return Image{}, ErrTooLarge
	}
	return Image{ContentType: ct, Data: data}, nil
}

// imageTypes are the pictures GoTree passes on; SVG, which can carry
// scripts, is not among them.
var imageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true, "image/avif": true}

func mediaType(v string) string {
	t, _, err := mime.ParseMediaType(v)
	if err != nil {
		return ""
	}
	return t
}

// Ping needs no permission; it tells whether the address is Immich.
func (c *HTTPClient) Ping(ctx context.Context) error {
	var out struct {
		Res string `json:"res"`
	}
	if err := c.getJSON(ctx, http.MethodGet, "/server/ping", nil, nil, &out); err != nil {
		return err
	}
	if out.Res != "pong" {
		return ErrNotImmich
	}
	return nil
}

// Version needs server.about.
func (c *HTTPClient) Version(ctx context.Context) (string, error) {
	var out struct {
		Version string `json:"version"`
	}
	err := c.getJSON(ctx, http.MethodGet, "/server/about", nil, nil, &out)
	return out.Version, err
}

type personDTO struct {
	ID        string  `json:"id"`
	Name      *string `json:"name"`
	BirthDate *string `json:"birthDate"`
	IsHidden  bool    `json:"isHidden"`
	// Faces is only filled in asset details of older Immich versions.
	Faces []faceDTO `json:"faces"`
}

func (p personDTO) person() Person {
	out := Person{ID: p.ID, IsHidden: p.IsHidden}
	if p.Name != nil {
		out.Name = strings.TrimSpace(*p.Name)
	}
	if p.BirthDate != nil {
		out.BirthDate = *p.BirthDate
	}
	return out
}

type faceDTO struct {
	X1          int        `json:"boundingBoxX1"`
	Y1          int        `json:"boundingBoxY1"`
	X2          int        `json:"boundingBoxX2"`
	Y2          int        `json:"boundingBoxY2"`
	ImageWidth  int        `json:"imageWidth"`
	ImageHeight int        `json:"imageHeight"`
	Person      *personDTO `json:"person"`
}

// People lists up to max people, hidden ones left out, reading page after
// page.
func (c *HTTPClient) People(ctx context.Context, max int) ([]Person, error) {
	var all []Person
	for page := 1; page <= maxPeoplePages && len(all) < max; page++ {
		var out struct {
			People      []personDTO `json:"people"`
			Total       int         `json:"total"`
			HasNextPage *bool       `json:"hasNextPage"`
		}
		q := url.Values{"page": {strconv.Itoa(page)}, "size": {"500"}, "withHidden": {"false"}}
		if err := c.getJSON(ctx, http.MethodGet, "/people", q, nil, &out); err != nil {
			return nil, err
		}
		for _, p := range out.People {
			if !p.IsHidden {
				all = append(all, p.person())
			}
		}
		// Servers before hasNextPage existed return everyone at once.
		if out.HasNextPage == nil || !*out.HasNextPage || len(out.People) == 0 {
			break
		}
	}
	if len(all) > max {
		all = all[:max]
	}
	return all, nil
}

// Person returns one person.
func (c *HTTPClient) Person(ctx context.Context, id string) (Person, error) {
	if !ValidID(id) {
		return Person{}, ErrNotFound
	}
	var out personDTO
	if err := c.getJSON(ctx, http.MethodGet, "/people/"+id, nil, nil, &out); err != nil {
		return Person{}, err
	}
	return out.person(), nil
}

// PersonThumbnail is the face crop Immich shows for a person.
func (c *HTTPClient) PersonThumbnail(ctx context.Context, id string) (Image, error) {
	if !ValidID(id) {
		return Image{}, ErrNotFound
	}
	return c.image(ctx, "/people/"+id+"/thumbnail", nil)
}

type assetDTO struct {
	ID               string      `json:"id"`
	Type             string      `json:"type"`
	OriginalFileName string      `json:"originalFileName"`
	OriginalMimeType string      `json:"originalMimeType"`
	LocalDateTime    string      `json:"localDateTime"`
	FileCreatedAt    string      `json:"fileCreatedAt"`
	Width            *int        `json:"width"`
	Height           *int        `json:"height"`
	People           []personDTO `json:"people"`
	ExifInfo         *struct {
		ImageWidth  *int   `json:"exifImageWidth"`
		ImageHeight *int   `json:"exifImageHeight"`
		FileSize    *int64 `json:"fileSizeInByte"`
	} `json:"exifInfo"`
}

func (a assetDTO) asset() Asset {
	out := Asset{ID: a.ID, Type: a.Type, OriginalFileName: a.OriginalFileName, OriginalMimeType: a.OriginalMimeType, TakenAt: a.LocalDateTime}
	if out.TakenAt == "" {
		out.TakenAt = a.FileCreatedAt
	}
	if a.Width != nil && a.Height != nil {
		out.Width, out.Height = *a.Width, *a.Height
	} else if a.ExifInfo != nil && a.ExifInfo.ImageWidth != nil && a.ExifInfo.ImageHeight != nil {
		out.Width, out.Height = *a.ExifInfo.ImageWidth, *a.ExifInfo.ImageHeight
	}
	if a.ExifInfo != nil && a.ExifInfo.FileSize != nil {
		out.FileSize = *a.ExifInfo.FileSize
	}
	for _, p := range a.People {
		for _, f := range p.Faces {
			out.Faces = append(out.Faces, Face{PersonID: p.ID, X1: f.X1, Y1: f.Y1, X2: f.X2, Y2: f.Y2, ImageWidth: f.ImageWidth, ImageHeight: f.ImageHeight})
		}
	}
	return out
}

// PersonAssets lists the photos a person is in, newest first. Immich does
// not tell how many there are in all: the "total" of /search/metadata is
// the number on the page, and Immich 3.2 dropped it.
func (c *HTTPClient) PersonAssets(ctx context.Context, personID string, page, size int) (AssetPage, error) {
	if !ValidID(personID) {
		return AssetPage{}, ErrNotFound
	}
	var out struct {
		Assets struct {
			Items    []assetDTO `json:"items"`
			NextPage *string    `json:"nextPage"`
		} `json:"assets"`
	}
	body := map[string]any{
		"personIds": []string{personID},
		"type":      "IMAGE",
		"page":      max(page, 1),
		"size":      min(max(size, 1), 250),
		"order":     "desc",
	}
	if err := c.getJSON(ctx, http.MethodPost, "/search/metadata", nil, body, &out); err != nil {
		return AssetPage{}, err
	}
	res := AssetPage{Assets: []Asset{}, HasNext: out.Assets.NextPage != nil && *out.Assets.NextPage != ""}
	for _, a := range out.Assets.Items {
		res.Assets = append(res.Assets, a.asset())
	}
	return res, nil
}

// Asset returns an asset with its faces. Older Immich versions list the
// faces with the people of the asset; newer ones only through /faces.
func (c *HTTPClient) Asset(ctx context.Context, id string) (Asset, error) {
	if !ValidID(id) {
		return Asset{}, ErrNotFound
	}
	var dto assetDTO
	if err := c.getJSON(ctx, http.MethodGet, "/assets/"+id, nil, nil, &dto); err != nil {
		return Asset{}, err
	}
	a := dto.asset()
	if len(a.Faces) > 0 || len(dto.People) == 0 {
		return a, nil
	}
	var faces []faceDTO
	if err := c.getJSON(ctx, http.MethodGet, "/faces", url.Values{"id": {id}}, nil, &faces); err != nil {
		return Asset{}, err
	}
	for _, f := range faces {
		if f.Person == nil {
			continue
		}
		a.Faces = append(a.Faces, Face{PersonID: f.Person.ID, X1: f.X1, Y1: f.Y1, X2: f.X2, Y2: f.Y2, ImageWidth: f.ImageWidth, ImageHeight: f.ImageHeight})
	}
	return a, nil
}

// AssetPreview is the large preview of an asset, a JPEG or WebP.
func (c *HTTPClient) AssetPreview(ctx context.Context, id string) (Image, error) {
	if !ValidID(id) {
		return Image{}, ErrNotFound
	}
	return c.image(ctx, "/assets/"+id+"/thumbnail", url.Values{"size": {"preview"}})
}

// Original opens the original file. It fails early with ErrTooLarge when
// Immich announces more than maxBytes; the caller still limits the read.
func (c *HTTPClient) Original(ctx context.Context, id string, maxBytes int64) (Original, error) {
	if !ValidID(id) {
		return Original{}, ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, c.OriginalTimeout)
	resp, err := c.do(ctx, http.MethodGet, "/assets/"+id+"/original", nil, nil, "*/*")
	if err != nil {
		cancel()
		return Original{}, err
	}
	if resp.ContentLength > maxBytes {
		resp.Body.Close()
		cancel()
		return Original{}, ErrTooLarge
	}
	return Original{
		Body:        cancelOnClose{resp.Body, cancel},
		ContentType: mediaType(resp.Header.Get("Content-Type")),
		Size:        resp.ContentLength,
	}, nil
}

type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c cancelOnClose) Close() error {
	err := c.ReadCloser.Close()
	c.cancel()
	return err
}

// probeID is a well-formed id no asset has. Immich checks the key's
// permission before it looks the id up, so a call with it answers 403
// only when the permission is missing.
const probeID = "00000000-0000-4000-8000-000000000000"

// CheckPermissions calls one endpoint per needed permission and returns
// those the key lacks. Any other failure, such as a rejected key, an
// unreachable server or an unexpected answer, is an error, so a key is never
// reported as complete without every probe having succeeded.
func (c *HTTPClient) CheckPermissions(ctx context.Context) ([]string, error) {
	probes := map[string]func() error{
		"person.read": func() error {
			var out json.RawMessage
			return c.getJSON(ctx, http.MethodGet, "/people", url.Values{"page": {"1"}, "size": {"1"}}, nil, &out)
		},
		"asset.read": func() error {
			var out json.RawMessage
			return c.getJSON(ctx, http.MethodPost, "/search/metadata", nil, map[string]any{"size": 1}, &out)
		},
		"face.read": func() error {
			var out json.RawMessage
			return probeFound(c.getJSON(ctx, http.MethodGet, "/faces", url.Values{"id": {probeID}}, nil, &out))
		},
		"asset.view": func() error {
			_, err := c.image(ctx, "/assets/"+probeID+"/thumbnail", url.Values{"size": {"thumbnail"}})
			return probeFound(err)
		},
		"asset.download": func() error {
			o, err := c.Original(ctx, probeID, 1)
			if err == nil {
				o.Body.Close()
			}
			return probeFound(err)
		},
	}
	missing := []string{}
	for _, perm := range Permissions {
		err := probes[perm]()
		var pe *PermissionError
		switch {
		case err == nil:
		case errors.As(err, &pe):
			missing = append(missing, pe.Permission)
		default:
			return nil, err
		}
	}
	return missing, nil
}

// probeFound treats "not found" as success: the probes ask for probeID, so
// Immich granting the permission and then not finding the asset is the
// expected answer.
func probeFound(err error) error {
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// ValidID accepts Immich's UUIDs, so an id never changes the path.
func ValidID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, r := range id {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if r != '-' {
				return false
			}
		case (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F'):
		default:
			return false
		}
	}
	return true
}

// Relative converts a face box to coordinates relative to the image
// (0-1), clamped to it. ok is false for a box without area or an image
// without size.
func (f Face) Relative() (x, y, w, h float64, ok bool) {
	if f.ImageWidth <= 0 || f.ImageHeight <= 0 {
		return 0, 0, 0, 0, false
	}
	clamp := func(v, size int) float64 { return min(max(float64(v)/float64(size), 0), 1) }
	x1, x2 := clamp(min(f.X1, f.X2), f.ImageWidth), clamp(max(f.X1, f.X2), f.ImageWidth)
	y1, y2 := clamp(min(f.Y1, f.Y2), f.ImageHeight), clamp(max(f.Y1, f.Y2), f.ImageHeight)
	if x2-x1 <= 0 || y2-y1 <= 0 {
		return 0, 0, 0, 0, false
	}
	return x1, y1, x2 - x1, y2 - y1, true
}
