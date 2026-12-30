# Source from a Bash packaging script and call from the project root.
ffw_set_git_build_flags() {
  local ldflags=${1:-} revision tag tag_hex
  if [[ -e .git ]] && revision=$(git rev-parse --verify 'HEAD^{commit}' 2>/dev/null); then
    tag=$(git describe --exact-match --tags "$revision" 2>/dev/null) || tag=''
    # Tag names can contain quotes; hex keeps the linker token unambiguous.
    tag_hex=$(printf '%s' "$tag" | LC_ALL=C od -An -v -tx1 | tr -d '[:space:]') || return 1
    ldflags+="${ldflags:+ }-X ffw-einsatzbericht/internal/webapp.gitBuildStamp=$revision:$tag_hex"
    ffw_git_build_flags=(-ldflags "$ldflags")
  else
    # A source export must not pick up a revision from an enclosing repository.
    ffw_git_build_flags=(-buildvcs=false -ldflags "$ldflags")
  fi
}