// Package importplan produces a dry run. It cannot write to the economy.
package importplan

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"sort"
)

type Row struct{ LegacyID, Owner, Definition, Origin string }
type Entry struct {
	Row
	SourceID, Problem string
}

var valid = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")
var owner = regexp.MustCompile("^[1-9][0-9]{0,17}$")

func DryRun(economy string, rows []Row, allowed map[string]bool) []Entry {
	count := map[string]int{}
	for _, r := range rows {
		count[r.LegacyID]++
	}
	result := []Entry{}
	for _, r := range rows {
		e := Entry{Row: r}
		switch {
		case !valid.MatchString(economy) || !valid.MatchString(r.LegacyID) || !owner.MatchString(r.Owner):
			e.Problem = "missing or invalid identity"
		case count[r.LegacyID] != 1:
			e.Problem = "ambiguous copies"
		case !valid.MatchString(r.Definition) || !allowed[r.Definition] || r.Origin != "earned":
			e.Problem = "unverified origin or definition"
		default:
			e.SourceID = fmt.Sprintf("%x", sha256.Sum256([]byte("import/v1/"+economy+"/"+r.LegacyID)))
		}
		result = append(result, e)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].LegacyID < result[j].LegacyID })
	return result
}
