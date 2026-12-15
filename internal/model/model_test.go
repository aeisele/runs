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

func TestEmbeddedCredentials(t *testing.T) {
	args := Arguments{
		"-Dspring.datasource.url=jdbc:postgresql://db/app?user=test&password=hidden",
		"--endpoint=https://user:hidden@example.org/path",
		"https://user:hidden@example.org/path",
		"-Dspring.application.json={\"nested\":\"hidden\"}",
		"-Daws.secret-access-key=hidden",
		"--passphrase", "hidden",
		"-Dspring.profiles.active=dev,local",
	}
	data, err := json.Marshal(args)
	if err != nil || strings.Contains(string(data), "hidden") || !strings.Contains(string(data), "dev,local") {
		t.Fatal("credential masking or profile display failed")
	}
}

func TestBuildSecretsAcrossFields(t *testing.T) {
	for _, b := range []BuildInvocation{
		{Tool: "gradle", Tasks: Arguments{"record", "--token"}, Options: Arguments{"hidden", "--quiet"}},
		{Tool: "maven", Options: Arguments{"--password"}, Goals: Arguments{"hidden", "validate"}},
	} {
		original := b.Args()
		data, err := json.Marshal(b)
		if err != nil || strings.Contains(string(data), "hidden") || !strings.Contains(string(data), "redacted") {
			t.Fatal("sensitive value crossed a JSON field boundary")
		}
		if !slices.Equal(original, b.Args()) {
			t.Fatal("redaction mutated invocation")
		}
	}
}
