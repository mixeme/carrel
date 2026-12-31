package mailbox

import (
	"strings"

	"github.com/emersion/go-imap/v2"
)

// SearchByMessageID asks the server for the letters of a folder whose
// Message-ID is one of ids — the mid: links of an album (C-5.10). Some
// clients write the header with angle brackets and some without: the
// reference and the header are compared whole, angle brackets aside. The
// matching is the server's, as SEARCH does it; the newest limit letters are
// taken, as Search takes them.
func (c *Conn) SearchByMessageID(folder string, ids []string, limit int) ([]Searched, error) {
	var conds []imap.SearchCriteria
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.Trim(strings.TrimSpace(id), "<>")
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		conds = append(conds, imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: id}}})
	}
	if len(conds) == 0 {
		return nil, nil
	}
	// SEARCH has no n-ary OR: the alternatives are one chain, as the
	// addresses of a person's timeline are (SearchByAddress).
	crit := conds[len(conds)-1]
	for i := len(conds) - 2; i >= 0; i-- {
		crit = imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{conds[i], crit}}}
	}
	return c.search(folder, &crit, limit)
}
