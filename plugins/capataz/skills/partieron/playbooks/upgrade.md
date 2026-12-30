# Upgrade

A newer version of a dependency, a tool, a base image, or the upstream of a fork.

1. **Confirm the version exists**, from the registry or the tags. A number in a request may be a
   slip: if it is not there, say which ones are and ask.
2. Read what changed between the two versions: release notes, then the commits for what you use.
   Note what was removed or made stricter. If upstream took something out, do not keep it alive on
   our side unless the user decides so.
3. **Find every place that names the version**: manifests, lock files, images, CI, scripts,
   documents, other repositories that pin this one. Search for the old number and for the name.
4. For a fork: use the repository's own script to rebuild its branches, if it has one. Rebase our
   changes onto the new upstream, one at a time. For each, say whether upstream now does the same,
   and drop it if so. Never merge upstream in when the repository rebases.
5. Change one thing, run what uses it (`references/surfaces.md`), commit. A failure after an
   upgrade is first a change of behavior to understand, not a test to adjust.
6. Land in the order of dependence: the thing, then what consumes it. Say which release carries it
   to the user (`playbooks/release.md`).
7. If the same upgrade will come again, make it one command or let a bot open it.

Then `playbooks/landing.md`. **Report:** from and to, what changed for us, what you dropped or
carried, every place updated, and what still pins the old one and why.
