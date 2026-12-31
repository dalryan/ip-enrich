Output assets/demo.gif

Require ip-enrich
Require jq
Require tabs

Set Shell "bash"
Set Theme "Catppuccin Mocha"
Set FontFamily "JetBrains Mono"
Set FontSize 22
Set Width 1280
Set Height 520
Set Padding 32
Set Framerate 24
Set TypingSpeed 38ms

Hide
Type "PS1='\[\e[1;32m\]$\[\e[0m\] '; tabs -16"
Enter
Sleep 250ms
Ctrl+L
Show

Type@75ms "ip-enrich list"
Sleep 300ms
Enter
Sleep 2.5s

Ctrl+L
Type "ip-enrich 1.1.1.1 -p shodan | jq '.results[] | {outcome, ports: .data.ports}'"
Sleep 350ms
Enter
Wait /^\$ *$/
Sleep 3s

Ctrl+L
Type "ip-enrich 1.1.1.1 -o json | jq -r '.results[] | [.provider_id, .outcome] | @tsv'"
Sleep 350ms
Enter
Wait /^\$ *$/
Sleep 3.5s
