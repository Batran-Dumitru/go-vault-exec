# Records docs/demo.mp4 + docs/demo.gif from one live 1Claw run: vhs docs/demo.tape (from the repo root).
# Then an ffmpeg pass adds the animated build-log intro and "What I learned" outro.
Output docs/demo.mp4
Output docs/demo.gif
Set Shell bash
Set FontSize 18
Set Width 1280
Set Height 720
Set Padding 28
Set Margin 24
Set MarginFill "#d79921"
Set BorderRadius 10
Set WindowBar RingsRight
Set WindowBarSize 36
Set TypingSpeed 25ms
Set Theme "Gruvbox Light"
Set WaitPattern /build \$$/

Hide
Type "export PS1='\[\e[1;33m\]build\[\e[0m\] \$ ' && set -a && . ./.env && set +a && clear" Enter
Show
Type "# 01 goal: run any program with secrets from 1Claw, in the child's env only, no .env file" Enter
Sleep 1s
Type `./vault-exec --map DB_URL=go-vault-exec/db/url -- sh -c 'echo "child sees DB_URL: ${#DB_URL} chars, host ${DB_URL#*@}"'` Enter
Wait@30s
Sleep 2s
Type "# 02 check: the parent shell never got it" Enter
Type "env | grep -c DB_URL" Enter
Sleep 2s
Type "# 03 check: a path with no policy. 1Claw says 403 and the app never starts." Enter
Type `./vault-exec --map OTHER=payroll/db-password -- sh -c 'echo app started'; echo "exit code: $?"` Enter
Wait@30s
Sleep 4s
