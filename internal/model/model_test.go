package model

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestRedactionPreservesLaunchValues(t *testing.T) {
	args := Arguments{"-Ddb.password=private", "--token", "private", "--mode=demo", "api-key=private", ""}
	original := slices.Clone(args)
	env := Environment{"KEY": "private", "EMPTY": ""}
	data, err := json.Marshal(Application{VMArgs: args, ProgramArgs: args, Env: env})
	if err != nil || strings.Contains(string(data), "private") || !strings.Contains(string(data), "--mode=demo") {
		t.Fatalf("%s, %v", data, err)
	}
	if got := args.Redacted(); !slices.Equal(got, []string{"-Ddb.password=<redacted>", "--token", "<redacted>", "--mode=demo", "api-key=<redacted>", ""}) {
		t.Fatal(got)
	}
	if !slices.Equal(original, args) || env["KEY"] != "private" {
		t.Fatal("inspection mutated launch values")
	}
}
