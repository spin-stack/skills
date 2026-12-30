---
name: d2-diagrams
description: Put a D2 diagram in a page or a repository so that it reads well there. Renders with a pinned D2, says how large the text will be at the page's width, and looks before calling it done. Use when asked to make, restyle or re-render a .d2 diagram, or to choose between D2 and a hand-drawn SVG. D2's own skill teaches the language, and this one starts by reading it. Not for charts.
---

# D2 diagrams

D2 publishes [its own agent skill](https://github.com/d2lang/d2/tree/v0.12.1/skills/d2) with each
release. It teaches the language, the layout engines and the visual checklist, and none of that is
repeated here. This skill adds five things: when to draw by hand instead, whose version of D2
renders, how large the text is where the page shows it, the classes that spin-stack's diagrams
share, and a script that does not finish without a picture to look at.

`scripts/` and `examples/` are beside this file. Call them by absolute path.

## Steps

1. **Read D2's skill**, unless it is installed:
   `curl -fsSL https://raw.githubusercontent.com/d2lang/d2/v0.12.1/skills/d2/SKILL.md`, and from the
   same folder `references/patterns.md` for styles, grids and sequences or `references/animation.md`
   for animation. Do not write D2 from memory: the syntax changed in 0.10 and again in 0.12. Where it
   puts previews in `/tmp`, use the PNG of step 5.
2. **D2 or by hand.** D2 places the shapes, you do not. Use it when the message is what connects to
   what or what is inside what. When the message is the placement (a timeline, a hand-off over
   time, a composition), write the SVG by hand and stop here.
3. **Choose the D2 that renders.** If the repository pins D2 and has a command that renders its
   diagrams, use that command, whatever its version. Its committed SVGs come from that version, and
   another one changes all of them. If it has none, use `scripts/render.sh`.
4. **Write it.** One class for each kind of thing, in the colors of the page, and no color on a
   single node. `examples/release.d2` shows the form. In a spin-stack repository start from the
   classes in [spin-terraform-aws's `_style.d2`](https://github.com/spin-stack/spin-terraform-aws/blob/main/docs/diagrams/_style.d2)
   and the ELK flags in its `Taskfile.yml` (`D2_FLAGS`).
5. **Render it** with the width in pixels of the column that will show it:

   ```
   scripts/render.sh diagram.d2 diagram.svg --width 960
   ```

   It validates the source, writes the SVG and a PNG beside it, and prints the size of the smallest
   text in that column. `--fonts <folder>` draws with the page's fonts. Any other flag goes to D2.
   **Below 11 px, restructure**: fewer words, another direction, two diagrams. Only a map that the
   page links to at full size may stay smaller.
6. **Look at the PNG.** Open it and name one thing that is wrong, or say what you checked: text that
   touches a line, a box or an arrowhead, an arrow that crosses a box, an empty quarter, a title
   louder than what it names. Fix the structure first (engine, direction, grouping), then the style,
   and render again. A small edit can move everything, so the last render is the one you look at.
   A diagram that nobody looked at is not done.
7. **Commit the `.d2` and the SVG together**, not the PNG. Where the repository's checks can run D2,
   propose one that renders again and compares the bytes: the same D2 draws the same source the same
   way.

## What D2's skill does not say

Checked with 0.12.1 on 2026-12-30.

- **Make a PNG for publication with D2** (`diagram.png` as the output), not from the SVG with librsvg
  (`rsvg-convert`, sharp). librsvg ignores the fonts in the SVG and their weights. It writes the text
  in a system font, at the places computed for the other one.
- **An icon grows its box.** `icon.near: top-left` takes back most of it with TALA and dagre, and
  nothing with ELK. With ELK, make the icon the node (`shape: image`) and the text its label.
- **Icons are embedded whole**, once for each use. Keep them as files in the repository, not as URLs,
  and run svgo on them first.
- **`--scale 1` gives the SVG its own width and height**, and `render.sh` passes it. Without it a page
  stretches a small diagram to the whole column.

## Moving the pin

The version and the checksums are in `scripts/render.sh`, from the `SHA256SUMS` of
[D2's release](https://github.com/d2lang/d2/releases). Change them, change the version in the links
above, run `bash scripts/render_test.sh`, then render `examples/release.d2` and look at it. Check the
list above again with the new version, and correct its date.
