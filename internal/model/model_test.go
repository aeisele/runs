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
	data, err := json.Marshal(Application{VMArgs: VMArguments(args), ProgramArgs: args, Env: env})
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

func TestRedactionEdgeCases(t *testing.T) {
	for _, tc := range []struct{ in, want []string }{
		// A masked value is still inspected as a flag of its own.
		{[]string{"--no-token", "--password", "hidden"}, []string{"--no-token", "<redacted>", "<redacted>"}},
		// Credentials can contain '=' before the '@'.
		{[]string{"https://user:a=hidden@host/path"}, []string{"<redacted>"}},
		{[]string{"--url=https://user:a=hidden@host/path"}, []string{"--url=<redacted>"}},
		{[]string{"-D", "token=hidden"}, []string{"-D", "token=<redacted>"}},
		// A program argument that merely starts with -D still hides its
		// value, even one that starts with '-'.
		{[]string{"-DB_PASSWORD", "hidden"}, []string{"-DB_PASSWORD", "<redacted>"}},
		{[]string{"-DB_PASSWORD", "-hidden"}, []string{"-DB_PASSWORD", "<redacted>"}},
		{[]string{"--password", "-hidden", "--mode"}, []string{"--password", "<redacted>", "--mode"}},
		// A URL credential with '=' beside a sensitive query parameter.
		{[]string{"https://user:hidden=pass@host/path?token=hidden"}, []string{"<redacted>"}},
		{[]string{"https://host/path?token=hidden"}, []string{"<redacted>"}},
		// OAuth and signed-URL parameters end in a sensitive word.
		{[]string{"--url=https://host/?user=a&client_secret=hidden"}, []string{"--url=<redacted>"}},
		{[]string{"https://host/?refresh_token=hidden&x=1"}, []string{"<redacted>"}},
		{[]string{"https://bucket/key?X-Amz-Signature=hidden"}, []string{"<redacted>"}},
		{[]string{"https://host/?tokenizer=simple"}, []string{"https://host/?tokenizer=simple"}},
		// Headers passed as one argument.
		{[]string{"--header", "Authorization: Bearer hidden"}, []string{"--header", "Authorization: <redacted>"}},
		{[]string{"-H", "x-api-key:hidden", "-H", "Accept: text/plain"}, []string{"-H", "x-api-key: <redacted>", "-H", "Accept: text/plain"}},
		{[]string{"--header=Cookie: session=hidden"}, []string{"--header=Cookie: <redacted>"}},
		{[]string{"--password", "Authorization: Bearer hidden"}, []string{"--password", "<redacted>"}},
		// Sensitive names and URL credentials win over the header form.
		{[]string{"--password=hidden:xyz"}, []string{"--password=<redacted>"}},
		{[]string{"https://user:hidden=token:xyz@host/"}, []string{"<redacted>"}},
		{[]string{"--url=https://example.com/?access_key=hidden"}, []string{"--url=<redacted>"}},
		// Nested command lines, as Gradle --args and Maven exec.args carry.
		{[]string{"--args=--password=hidden"}, []string{"--args=<redacted>"}},
		{[]string{"-Dexec.args=--token hidden"}, []string{"-Dexec.args=<redacted>"}},
		{[]string{"--args", "--token hidden --mode demo"}, []string{"--args", "<redacted>"}},
		{[]string{"--args=--mode demo", "--message=two words"}, []string{"--args=--mode demo", "--message=two words"}},
	} {
		if got := Arguments(tc.in).Redacted(); !slices.Equal(got, tc.want) {
			t.Errorf("%q => %q, want %q", tc.in, got, tc.want)
		}
		if data, _ := json.Marshal(Arguments(tc.in)); strings.Contains(string(data), "hidden") {
			t.Errorf("%q => %s", tc.in, data)
		}
	}
	// A bare -D system property never hides the next JVM option, but a
	// stray positional value after it is masked.
	for _, tc := range []struct{ in, want []string }{
		{[]string{"-Dtoken", "-javaagent:agent.jar"}, []string{"-Dtoken", "-javaagent:agent.jar"}},
		{[]string{"-Dtoken", "-agentlib:jdwp=transport=dt_socket"}, []string{"-Dtoken", "-agentlib:jdwp=transport=dt_socket"}},
		{[]string{"-Dtoken", "hidden"}, []string{"-Dtoken", "<redacted>"}},
		{[]string{"-ea:example.Token", "-javaagent:agent.jar"}, []string{"-ea:example.Token", "-javaagent:agent.jar"}},
		{[]string{"-ea:example.Token", "-agentlib:jdwp=transport=dt_socket,server=y"}, []string{"-ea:example.Token", "-agentlib:jdwp=transport=dt_socket,server=y"}},
		{[]string{"-Ddb.password=hidden", "-Xmx1g"}, []string{"-Ddb.password=<redacted>", "-Xmx1g"}},
	} {
		if got := VMArguments(tc.in).Redacted(); !slices.Equal(got, tc.want) {
			t.Errorf("VM %q => %q, want %q", tc.in, got, tc.want)
		}
		if data, _ := json.Marshal(Application{VMArgs: tc.in}); strings.Contains(string(data), "hidden") {
			t.Errorf("VM %q => %s", tc.in, data)
		}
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
