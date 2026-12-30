# Driving the real thing

Use what the repository already has (its end-to-end tests, preview, demo or smoke script) before
building anything. Whatever you build is temporary and lives outside the repository.

**Web or Electron.** The host's browser tools, or the repository's Playwright. Select by role,
label or a stable attribute, not by coordinates. Take one action, wait for a visible condition, look
at the screenshot, go on. Look at both themes and at the size the user has. Read the console and
the failed requests too. Open every screenshot you offer as proof.

**Command line or terminal.** Run the built binary, not the package's tests. For something
interactive use `tmux`: `new-session -d`, `send-keys`, `capture-pane -p`, and wait for a text, not
for seconds.

**Service or host.** Call it as a client would. Read back the state from the other side: the row,
the file, the packet, the log line with this request's id.

**Live installation.** Only with the user's word. Create your own test objects, name them as yours,
delete them after, and touch nobody else's.

"Inconclusive" is not a pass. Neither is a pass on something else than what the user runs. If the
real thing cannot be reached, say what you ran in its place and what remains unproven.
