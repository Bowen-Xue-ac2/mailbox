package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/floatpane/matcha/config"
)

func TestMailboxFlagsAndCache(t *testing.T) {
	for _, tc := range []struct {
		cmd  string
		args []string
	}{
		{"fetch", []string{"--limit", "0"}}, {"fetch", []string{"--limit", "1001"}},
		{"list", []string{"--offset", "-1"}}, {"list", []string{"--offset", "4294967295"}},
		{"refresh", []string{"--cached"}}, {"refresh", []string{"--limit", "5"}},
	} {
		if _, err := parseMailbox(tc.cmd, tc.args, io.Discard); err == nil {
			t.Fatalf("accepted %v", tc)
		}
	}
	opts, err := parseMailbox("fetch", []string{"--cached", "inbox", "--offset", "1", "--json", "--limit", "1"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	load := func(folder string) ([]config.CachedEmail, error) {
		if folder != "INBOX" {
			t.Fatal(folder)
		}
		return []config.CachedEmail{
			{AccountID: "b", UID: 10}, {AccountID: "a", UID: 9}, {AccountID: "b", UID: 8}, {AccountID: "a", UID: 7, Subject: "right"}, {AccountID: "a", UID: 6},
		}, nil
	}
	account := &config.Account{ID: "a"}
	if err := opts.run(nil, account, nil, load, &out); err != nil {
		t.Fatal(err)
	}
	var got []ListJSON
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got) != 1 || got[0].UID != 7 || got[0].Subject != "right" {
		t.Fatalf("bad page: %s", out.String())
	}
	if opts.run(nil, &config.Account{}, nil, load, &out) == nil {
		t.Fatal("empty ID allowed")
	}
	missing := errors.New("missing")
	if err := opts.run(nil, account, nil, func(string) ([]config.CachedEmail, error) { return nil, missing }, &out); !errors.Is(err, missing) {
		t.Fatal(err)
	}
	if strings.ContainsAny(sanitizeTextForTable("a\x1b]2;m\a\t\nb"), "\t\n\x1b\a") {
		t.Fatal("unsafe header")
	}
}

func TestShellInput(t *testing.T) {
	input := []string{`fetch "All Mail" --cached`, "exit"}
	var got []string
	err := shellLoop(func() (string, error) { v := input[0]; input = input[1:]; return v, nil }, func(cmd string, args []string) error { got = append([]string{cmd}, args...); return nil }, nil)
	if err != nil || !reflect.DeepEqual(got, []string{"fetch", "All Mail", "--cached"}) {
		t.Fatalf("%v %v", got, err)
	}
	for s, want := range map[string]string{"ref": "refresh ", "fetch --c": "fetch --cached ", "list --l": "list --limit "} {
		if line, pos, ok := completeMailbox(s, len(s), '\t'); !ok || line != want || pos != len(line) {
			t.Fatalf("completion of %q: %q", s, line)
		}
	}
	if _, _, ok := completeMailbox("refresh --c", 11, '\t'); ok {
		t.Fatal("invalid refresh flag suggested")
	}
}
