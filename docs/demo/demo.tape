# Re-record from the repo root: vhs docs/demo/demo.tape  (writes docs/demo.gif; needs go and zsh)
Output docs/demo.gif

Set Shell "zsh"
Set Theme "Catppuccin Mocha"
Set FontSize 18
Set Width 1100
Set Height 560
Set Padding 24
Set WindowBar Colorful
Set BorderRadius 10
Set TypingSpeed 55ms

Hide
Type "source docs/demo/setup.sh && clear"
Enter
Sleep 8s
Show

Type "# 3 OCI sessions. dev is about to expire."
Sleep 600ms
Enter
Type "oci-assume status"
Sleep 400ms
Enter
Sleep 3s

Type "oci-assume"
Sleep 400ms
Enter
Sleep 1.5s
Type "de"
Sleep 1s
Enter
Sleep 1.2s
Enter
Sleep 3s

Type "# refreshed, no browser. Every oci command just works:"
Sleep 600ms
Enter
Type "oci os ns get"
Sleep 400ms
Enter
Sleep 2.5s

Type "# new region? pick one."
Sleep 600ms
Enter
Type "oci-assume -R prod"
Sleep 400ms
Enter
Sleep 1.2s
Type "frank"
Sleep 1s
Enter
Sleep 3s

Type "oci-assume status"
Sleep 400ms
Enter
Sleep 3.5s

Type "# a background job keeps them all fresh. Done."
Sleep 600ms
Enter
Sleep 3s
