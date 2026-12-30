# Release

From main to what the user runs. A release reaches other people: it needs the user's word, for
this release or as a standing order. One yes does not cover the next.

## Before

1. Write the chain, in order: each repository that must release, what consumes it (a pin, an image,
   a module), and the installation at the end. Say which links you may cut yourself.
2. Read how this repository releases: its workflow, its script, its tag format. Use that. Do not
   invent another way, and do not build locally what the release workflow builds.
3. Main is green at the commit you release, the scheduled runs included.
4. Find who reads the old release (a pinned version, a download link, a site) before you delete or
   replace one.
5. Say what the installation must do that the release does not do for it: data to convert, keys or
   certificates to make again, a restart. Give the commands. If it can leave the installation
   unusable, say so in the first line.

## Each link

1. Take the version from a command, never from memory. Check that it does not exist yet.
2. Start the release the repository's way. Watch it to the end (`playbooks/landing.md`, Get it
   green).
3. Read back what was published: the tag, the files, their checksums, the notes.
4. Move the consumer to it in a pull request of its own, and land that before the next link.

## After

1. With permission for the installation, update it the way its operator does, and read the running
   version back from it (`references/surfaces.md`).
2. Use the change there as the user would. "Released" is not "works where they use it".
3. Update the issue and the tracker: released in which version, installed where, checked how.

If a link fails, stop the chain there and say what state each part is in. Fix forward unless the
user asks for the old version back.

**Report:** each link with its version, what is installed where, the check on the real thing, and
what the user must do by hand, if anything.
