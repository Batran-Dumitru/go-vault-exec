# Records docs/demo.mp4 + docs/demo.gif from one live run: vhs docs/demo.tape
Output docs/demo.mp4
Output docs/demo.gif
Set Shell bash
Set FontSize 18
Set Width 1280
Set Height 720
Set Padding 20
Set TypingSpeed 25ms
Set Theme "Catppuccin Mocha"

Hide
Type "export PATH=$HOME/go-toolchain/go/bin:$PATH GOPATH=$HOME/go-toolchain/gopath GOCACHE=$HOME/go-toolchain/cache GOMODCACHE=$HOME/go-toolchain/gopath/pkg/mod" Enter
Type "export PS1='> ' && cd /home/ola/claude-projects/1claw-contest/Dumitru/go-vault-exec && set -a && . ./.env && set +a && go build -o vault-exec . && clear" Enter
Show

Type "# go-vault-exec: run any program with secrets from a 1Claw vault, in the child's env only." Enter
Type "# The agent key becomes a short-lived token; the app below never sees a .env file." Enter
Sleep 1s
Type `./vault-exec --map DB_URL=go-vault-exec/db/url -- sh -c 'echo "child sees DB_URL: ${#DB_URL} chars, host ${DB_URL#*@}"'` Enter
Wait@30s
Sleep 3s
Type "# The parent shell never got it:" Enter
Type "env | grep -c DB_URL" Enter
Sleep 3s
Type "# A path the agent has no policy for: 1Claw says 403 and the app never starts." Enter
Type `./vault-exec --map OTHER=payroll/db-password -- sh -c 'echo app started'; echo "exit code: $?"` Enter
Wait@30s
Sleep 5s
