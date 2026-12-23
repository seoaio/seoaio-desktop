package directory

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// The file has two parts. The entries of SEOAIO carry the day on which their address was
// opened and looked at; to add one, do the same: the page must answer, belong to that place,
// and be more than a link farm. The entries with source "backlink-launchpad" come from the
// catalog of Wriai (github.com/BoxiBoxi/backlink-launchpad, MIT, licence in third_party),
// downloaded on 23 December 2026: they carry no "checked" day, and "unverified" when the
// catalog itself has not verified the start page or the rules. "reached" is the day on which a
// program asked their address with one GET and found it answering on its own site; nobody
// looked at the page. Those that had no name any more, served someone else's certificate or
// another business, or doubled an entry, were taken out; those blocking the check stay without
// a day.
//
//go:embed directories.json
var builtinJSON []byte

// Builtin returns the directories that come with the app.
func Builtin() ([]Directory, error) {
	var list []Directory
	if err := json.Unmarshal(builtinJSON, &list); err != nil {
		return nil, fmt.Errorf("read built-in directories: %w", err)
	}
	return list, nil
}
