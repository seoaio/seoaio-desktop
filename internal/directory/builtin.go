package directory

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// Every address in this file was opened and looked at on the day it carries. To add one, do
// the same: the page must answer, belong to that directory, and be more than a link farm.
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
