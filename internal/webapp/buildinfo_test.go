package webapp

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"runtime/debug"
	"testing"
)

func TestGitBuildInfoResolvesRevisionAndOnlyMatchingTag(t *testing.T) {
	const head = "61ac52032755e9f6044098ebcae1a5e1fb42ac74"
	const other = "6903b12b020b5094737e577bdcb7a63ebe0489cf"
	const tag = "release/v1.2.3+O'Reilly"
	const sha256Head = head + "123456789012345678901234"
	encodedTag := hex.EncodeToString([]byte(tag))
	for _, tc := range []struct {
		name, vcs, revision, injected, wantRevision, wantTag string
	}{
		{name: "no metadata"},
		{name: "non-Git metadata", vcs: "hg", revision: head},
		{name: "malformed revision", vcs: "git", revision: "unknown", injected: "unknown:" + encodedTag},
		{name: "Go fallback", vcs: "git", revision: head, wantRevision: "61ac520"},
		{name: "SHA-256 revision", vcs: "git", revision: sha256Head, wantRevision: "61ac520"},
		{name: "untagged packaged build", injected: head + ":", wantRevision: "61ac520"},
		{name: "matching exact tag", vcs: "git", revision: head, injected: head + ":" + encodedTag, wantRevision: "61ac520", wantTag: tag},
		{name: "packaged build without Go VCS stamp", injected: head + ":" + encodedTag, wantRevision: "61ac520", wantTag: tag},
		{name: "stale tag for a different commit", vcs: "git", revision: head, injected: other + ":" + encodedTag, wantRevision: "61ac520"},
		{name: "invalid tag encoding", injected: head + ":invalid", wantRevision: "61ac520"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var info *debug.BuildInfo
			if tc.vcs != "" {
				info = &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: tc.revision}, {Key: "vcs", Value: tc.vcs}}}
			}
			got := resolveGitBuildInfo(info, tc.injected)
			if got.Revision != tc.wantRevision || got.Tag != tc.wantTag {
				t.Fatalf("got revision %q tag %q, want %q %q", got.Revision, got.Tag, tc.wantRevision, tc.wantTag)
			}
		})
	}
}

func TestInitIncludesGitBuildMetadata(t *testing.T) {
	app, err := New(t.TempDir(), os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Result map[string]json.RawMessage
		Error  string
	}
	if err := json.Unmarshal([]byte(app.Handle(`{"id":1,"method":"init"}`)), &response); err != nil || response.Error != "" {
		t.Fatalf("init: %v %s", err, response.Error)
	}
	if _, ok := response.Result["buildInfo"]; !ok {
		t.Fatal("init is missing buildInfo")
	}
}
