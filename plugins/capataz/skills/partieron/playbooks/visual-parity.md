# Visual parity

The baseline is the specification. A difference is decided by comparing images, not by eye.

1. Capture the baseline first: every state, both themes, fixed size, fonts, data and time. Capture
   it twice. If the two differ, fix the capture before anything else.
2. Do not edit the baseline, loosen the comparison or restructure a component to make it pass. If
   the baseline is wrong, say so and get a decision.
3. Shared pieces first, then one component at a time, each by one owner.
4. Any difference is a failure until explained. Look at the pixels that differ.
5. When a design guide and the product must agree, the check that compares them runs in CI.
   Without it they drift apart.

To make a UI better, not equal: `playbooks/prototype.md` first, until the user has approved a
direction. Then `ui-hill-climb` from this marketplace can spread it. It runs only when the user
calls it by name, so tell them to.
Then `playbooks/landing.md`. **Report:** what matches, what does not and why, and the images.
