package script

import (
	"slices"
	"testing"
)

func TestSplit(t *testing.T) {
	for script, want := range map[string][]string{
		"SELECT 1":                                 {"SELECT 1"},
		"USE a; SELECT 1 ;\n":                      {"USE a", "SELECT 1"},
		" ;; -- nothing; here\n /* ; */ ;":         nil,
		"SELECT ';' ; SELECT \";\"":                {"SELECT ';'", "SELECT \";\""},
		`SELECT 'it\'s; one'; SELECT 2`:            {`SELECT 'it\'s; one'`, "SELECT 2"},
		`SELECT 'a\\'; SELECT 2`:                   {`SELECT 'a\\'`, "SELECT 2"},
		"SELECT 'it''s; one'; SELECT 2":            {"SELECT 'it''s; one'", "SELECT 2"},
		"SELECT `a\\`; SELECT `b;c`":               {"SELECT `a\\`", "SELECT `b;c`"},
		"SELECT 1 /* a /* ; */ ; */ + 1; SELECT 2": {"SELECT 1 /* a /* ; */ ; */ + 1", "SELECT 2"},
		"-- first;\nSELECT 1; SELECT 2":            {"-- first;\nSELECT 1", "SELECT 2"},
		"(SELECT 1); SELECT 2":                     {"(SELECT 1)", "SELECT 2"},
		"BEGIN SET x = 1; SELECT x; END;":          {"BEGIN SET x = 1; SELECT x; END"},
		"SELECT 1 AS begin; SELECT 2":              {"SELECT 1 AS begin", "SELECT 2"},
		"SELECT 'open; SELECT 2":                   {"SELECT 'open; SELECT 2"},
		"SELECT 1 /* open; SELECT 2":               {"SELECT 1 /* open; SELECT 2"},
		`SELECT 'open\`:                            {`SELECT 'open\`},
	} {
		if got := Split(script, Dialect{NestedComments: true, Blocks: true}); !slices.Equal(got, want) {
			t.Errorf("%q\n is %q\nwant %q", script, got, want)
		}
	}
}

func TestSplitWithoutNestedCommentsAndBlocks(t *testing.T) {
	for script, want := range map[string][]string{
		"SELECT 1 /* a /* ; */ ; SELECT 2": {"SELECT 1 /* a /* ; */", "SELECT 2"},
		"BEGIN; SELECT 1;":                 {"BEGIN", "SELECT 1"},
		"/* open; SELECT 1":                nil,
		"/*/ ; */ SELECT 1; SELECT 2":      {"/*/ ; */ SELECT 1", "SELECT 2"},
	} {
		if got := Split(script, Dialect{}); !slices.Equal(got, want) {
			t.Errorf("%q\n is %q\nwant %q", script, got, want)
		}
	}
}
