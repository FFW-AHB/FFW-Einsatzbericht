package webapp

import (
	"encoding/hex"
	"runtime/debug"
	"strings"
	"unicode/utf8"
)

// gitBuildStamp is set by the packaging scripts to <full revision>:<hex tag>.
// A single stamp binds the tag to its commit and keeps linker arguments shell-safe.
var gitBuildStamp string

type gitBuildInfo struct {
	Revision string `json:"revision,omitempty"`
	Tag      string `json:"tag,omitempty"`
}

func currentGitBuildInfo() gitBuildInfo {
	info, _ := debug.ReadBuildInfo()
	return resolveGitBuildInfo(info, gitBuildStamp)
}

func resolveGitBuildInfo(info *debug.BuildInfo, stamp string) gitBuildInfo {
	var vcs, revision string
	if info != nil {
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs":
				vcs = setting.Value
			case "vcs.revision":
				revision = setting.Value
			}
		}
	}
	stampedRevision, encodedTag, hasStamp := strings.Cut(stamp, ":")
	if !hasStamp || !validGitRevision(stampedRevision) {
		stampedRevision = ""
	}
	if vcs != "git" || !validGitRevision(revision) {
		revision = stampedRevision
	}
	if revision == "" {
		return gitBuildInfo{}
	}
	out := gitBuildInfo{Revision: revision[:7]}
	if revision == stampedRevision {
		if tag, err := hex.DecodeString(encodedTag); err == nil && utf8.Valid(tag) {
			out.Tag = string(tag)
		}
	}
	return out
}

func validGitRevision(revision string) bool {
	if len(revision) != 40 && len(revision) != 64 {
		return false
	}
	_, err := hex.DecodeString(revision)
	return err == nil
}
