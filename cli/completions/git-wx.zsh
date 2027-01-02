#compdef git-wx
# Load with: source <(git-wx completion zsh), or put it in fpath as _git-wx.
#
# Defines _git-wx, which completes git-wx, and git wx as the completion of git that comes with zsh
# calls _git-<subcommand>, and _git_wx, which completes git wx as the completion that comes with
# git (such as Homebrew's) calls _git_<subcommand>. It does not need bashcompinit, and can be
# loaded before compinit, in which case only git wx is completed. In fpath, it is loaded only when
# _git-wx is first called, so git wx is completed with the completion that comes with zsh only.

# __git_wx_complete completes the word at the cursor, given the words between the subcommand and
# it, by the binary with the line typed as git-wx, and fails if the binary has no candidates. The
# line ends at the cursor, which the binary completes without COMP_POINT.
__git_wx_complete() {
  local line=git-wx word
  for word in "$@"; do
    line+=" $word"
  done
  line+=" $PREFIX"

  local -a candidates
  candidates=("${(@f)$(COMP_LINE=$line @BIN@ 2>/dev/null)}")
  candidates=("${(@)candidates:#}")

  (( ${#candidates} )) && compadd -- "${candidates[@]}"
}

# words starts with the subcommand, as git-wx or as wx after git.
_git-wx() {
  __git_wx_complete "${(@)words[2,CURRENT-1]}" || _default
}

# The completion of git calls it under emulate ksh with words of the whole line, the index of the
# subcommand in __git_cmd_idx and that of the cursor in cword, both counted from 0, and falls back
# to _default unless it sets _ret to 0. It leaves the fallback to it, which calls _default with the
# options of the completion system, not those of emulate.
_git_wx() {
  emulate -L zsh
  __git_wx_complete "${(@)words[__git_cmd_idx+2,cword]}" && _ret=0
}

if [[ $funcstack[1] == _git-wx ]]; then
  # Autoloaded from fpath, where compinit has registered it by #compdef: this file is the body of
  # _git-wx, which has just defined itself, so complete with the new definition now.
  _git-wx "$@"
elif (( $+functions[compdef] )); then
  compdef _git-wx git-wx
fi
