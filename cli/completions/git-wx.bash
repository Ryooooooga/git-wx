# Load with: source <(git-wx completion bash)
#
# Completes git-wx with the binary, and git wx with _git_wx, which the completion of git calls for
# the subcommand wx.

complete -o default -o bashdefault -C @BIN@ git-wx

_git_wx() {
  # Complete the line up to the cursor as if it were typed as git-wx. Without COMP_POINT, which
  # counts bytes, the binary completes the end of the line.
  local line=${COMP_LINE:0:COMP_POINT}
  line="git-wx${line#* wx}"

  COMPREPLY=()
  local candidate
  while IFS= read -r candidate; do
    # The completion of git does not add a space after a candidate by itself.
    [[ -n $candidate ]] && COMPREPLY+=("$candidate ")
  done < <(COMP_LINE=$line @BIN@ 2>/dev/null)
}
