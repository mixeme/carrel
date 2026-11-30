package file

import (
	"bytes"
	"context"
	"encoding/xml"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"carrel.dev/carrel/server/internal/dav"
)

// Entry is one member of a folder, as a depth-1 PROPFIND reports it.
type Entry struct {
	Path     string // server path, decoded; a folder's ends in "/"
	Name     string
	Dir      bool
	Size     int64
	Type     string // getcontenttype as the server sent it; empty for a folder
	ETag     string
	Modified time.Time
	// Items is how many members a folder holds, as its server said in the
	// same answer (docs/servers.md, SV-57); nil — it did not say.
	Items *int `json:",omitempty"`
	// Perms are the rights the server named (oc:permissions of Nextcloud and
	// OpenCloud: C — create a file, K — a folder, D — delete, N — rename,
	// V — move, W — write); empty — it named none, and a write is answered
	// by the server (S-6: rights are a folder's).
	Perms string `json:",omitempty"`
}

// CanCreate says whether something may be made in the folder e: its server
// named rights without C and K — no; it named none — the server's answer
// decides.
func (e Entry) CanCreate() bool {
	return e.Perms == "" || strings.ContainsAny(e.Perms, "CK")
}

var (
	propResourceType  = xml.Name{Space: "DAV:", Local: "resourcetype"}
	propContentLength = xml.Name{Space: "DAV:", Local: "getcontentlength"}
	propContentType   = xml.Name{Space: "DAV:", Local: "getcontenttype"}
	propETag          = xml.Name{Space: "DAV:", Local: "getetag"}
	propLastModified  = xml.Name{Space: "DAV:", Local: "getlastmodified"}

	// What a folder holds, said in the same answer (docs/servers.md, SV-57):
	// Nextcloud counts the folders and the files inside each folder; the
	// draft of collection properties (draft-hopmann-collection-props, as IIS
	// and Exchange answer it) names DAV:childcount. A server that knows
	// neither answers them 404 beside the rest, and the folder has no count.
	propFolderCount = xml.Name{Space: "http://nextcloud.org/ns", Local: "contained-folder-count"}
	propFileCount   = xml.Name{Space: "http://nextcloud.org/ns", Local: "contained-file-count"}
	propChildCount  = xml.Name{Space: "DAV:", Local: "childcount"}
	// The rights the server names (S-6), in the same answer.
	propPermissions = xml.Name{Space: "http://owncloud.org/ns", Local: "permissions"}

	entryProps = []xml.Name{propResourceType, propContentLength, propContentType, propETag, propLastModified,
		propFolderCount, propFileCount, propChildCount, propPermissions}
)

// List reads one folder with PROPFIND depth 1 (S-17): names, sizes, types and
// versions, no bodies. The folder itself is not among the entries, and neither
// is anything the server names outside it.
func (p *Provider) List(ctx context.Context, folder string) ([]Entry, error) {
	out, _, err := p.ListSelf(ctx, folder)
	return out, err
}

// ListSelf is List and the folder itself as the same answer named it — its
// rights above all (S-6); the folder's Entry is empty when the answer left
// it out.
func (p *Provider) ListSelf(ctx context.Context, folder string) ([]Entry, Entry, error) {
	ms, err := p.t.PropFind(ctx, folder, dav.DepthOne, entryProps)
	if err != nil {
		return nil, Entry{}, err
	}
	self := strings.TrimSuffix(hrefPath(folder), "/")
	out := make([]Entry, 0, len(ms.Responses))
	var me Entry
	for _, r := range ms.Responses {
		if r.StatusCode != 0 && r.StatusCode/100 != 2 {
			continue
		}
		e, ok := entryOf(r)
		if ok && strings.TrimSuffix(e.Path, "/") == self {
			me = e
			continue
		}
		if !ok || !strings.HasPrefix(e.Path, self+"/") ||
			strings.Contains(strings.TrimSuffix(strings.TrimPrefix(e.Path, self+"/"), "/"), "/") {
			continue
		}
		out = append(out, e)
	}
	return out, me, nil
}

// Stat reads one file or folder with PROPFIND depth 0. Nothing at the path is
// a 404, whether the server said so by status or by an empty answer.
func (p *Provider) Stat(ctx context.Context, path string) (Entry, error) {
	ms, err := p.t.PropFind(ctx, path, dav.DepthZero, entryProps)
	if err != nil {
		return Entry{}, err
	}
	for _, r := range ms.Responses {
		if r.StatusCode != 0 && r.StatusCode/100 != 2 {
			continue
		}
		if e, ok := entryOf(r); ok {
			return e, nil
		}
	}
	return Entry{}, &dav.StatusError{Code: http.StatusNotFound, Msg: "nothing at " + path}
}

// NotFound reports whether err says nothing is at the path.
func NotFound(err error) bool {
	return dav.IsStatus(err, http.StatusNotFound)
}

func entryOf(r dav.Response) (Entry, bool) {
	bare := strings.TrimSuffix(hrefPath(r.Href), "/")
	if bare == "" {
		return Entry{}, false
	}
	e := Entry{
		Path:  bare,
		Name:  bare[strings.LastIndex(bare, "/")+1:],
		Dir:   isCollection(r.Props[propResourceType]),
		ETag:  strings.Trim(propText(r.Props[propETag]), `"`),
		Perms: strings.TrimSpace(propText(r.Props[propPermissions])),
	}
	if e.Dir {
		e.Path += "/"
		e.Items = folderItems(r.Props)
	} else {
		e.Type = propText(r.Props[propContentType])
	}
	if n, err := strconv.ParseInt(propText(r.Props[propContentLength]), 10, 64); err == nil {
		e.Size = n
	}
	if t, err := http.ParseTime(propText(r.Props[propLastModified])); err == nil {
		e.Modified = t
	}
	return e, true
}

// folderItems is how many members a folder holds by its own answer: the
// folders and the files Nextcloud counts, else DAV:childcount; nil when the
// server said neither.
func folderItems(props map[xml.Name][]byte) *int {
	count := func(n xml.Name) (int, bool) {
		v, err := strconv.Atoi(propText(props[n]))
		return v, err == nil && v >= 0
	}
	if folders, ok := count(propFolderCount); ok {
		if files, ok := count(propFileCount); ok {
			n := folders + files
			return &n
		}
	}
	if n, ok := count(propChildCount); ok {
		return &n
	}
	return nil
}

func hrefPath(href string) string {
	if u, err := url.Parse(href); err == nil {
		return u.Path
	}
	return href
}

// isCollection looks for DAV:collection in a resourcetype. The inner XML keeps
// the reply's prefixes, whose declarations sit on outer elements, so the
// element is matched by its local name.
func isCollection(inner []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(inner))
	for {
		tok, err := d.Token()
		if err != nil {
			return false
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "collection" {
			return true
		}
	}
}

// propText is the text of a property: its character data, unescaped.
func propText(inner []byte) string {
	d := xml.NewDecoder(bytes.NewReader(inner))
	var b strings.Builder
	for {
		tok, err := d.Token()
		if err != nil {
			return strings.TrimSpace(b.String())
		}
		if cd, ok := tok.(xml.CharData); ok {
			b.Write(cd)
		}
	}
}
