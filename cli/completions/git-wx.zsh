#compdef git-wx
# Load with: source <(git-wx completion zsh), or put it in fpath as _git-wx.
#
# Defines _git-wx, which completes git-wx, and git wx as the completion of git calls
# _git-<subcommand>. It does not need bashcompinit, and can be loaded before compinit, in which
# case only git wx is completed.

_git-wx() {
  # words starts with the subcommand, as git-wx or as wx after git. The line ends at the cursor,
  # which the binary completes without COMP_POINT.
  local line=git-wx word
  for word in "${(@)words[2,CURRENT-1]}"; do
    line+=" $word"
  done
  line+=" $PREFIX"

  local -a candidates
  candidates=("${(@f)$(COMP_LINE=$line @BIN@ 2>/dev/null)}")
  candidates=("${(@)candidates:#}")

  if (( ${#candidates} )); then
    compadd -- "${candidates[@]}"
  else
    _default
  fi
}

if [[ $funcstack[1] == _git-wx ]]; then
  # Autoloaded from fpath, where compinit has registered it by #compdef: this file is the body of
  # _git-wx, which has just defined itself, so complete with the new definition now.
  _git-wx "$@"
elif (( $+functions[compdef] )); then
  compdef _git-wx git-wx
fi
