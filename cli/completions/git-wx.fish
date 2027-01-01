# Load with: git-wx completion fish | source
#
# Completes git-wx. The completion of git in fish completes git wx as git-wx.

function __git_wx_complete
  set -lx COMP_LINE (commandline -cp)
  test -z (commandline -ct)
  and set COMP_LINE "$COMP_LINE "
  @BIN@
end

complete -f -c git-wx -a "(__git_wx_complete)"
