# Performance

## Before running

- Write the sentence you want to be able to say ("opens in under 2 s at p50 on a cold start"), and
  the result that would prove you wrong.
- Measure what the person waits for, from their click to the result, with real sizes.
- Check that the machine is quiet (`uptime`, `free -g`), and measure on what production uses: the
  same kind of disk, instance and data.
- Count what it costs as well as how long it takes: machine-minutes, money, memory. The same work
  on more machines is not a gain, unless the user asks for exactly that.

## The loop

1. Take the baseline: at least five runs, median and range. Keep the command.
2. **Find what limits it**: a profile or a trace during a run, not a guess from the code. If you
   cannot say why it is not twice as fast, you do not know yet.
3. Look for what others who had this problem ended up using. Then try in this order: do not do it,
   do it once, do it less, do it later, do it cheaper, do it in parallel. Stop when the target is met.
4. One change, one measurement, with old and new alternating. Keep it only if it moves past the
   spread and the tests pass. Otherwise take it back whole.
5. Write a line per attempt: idea, before, after, kept or not. Read them before the next one.
6. When several fail in a row, the assumed limit is wrong. Profile again.

Stop at the target, or when what is left costs more than it gives. Do not lower the target to
declare success.

## Is the number true?

- Did the work happen, or was it cached, skipped, or an error that returned early? Count both.
- Did both sides run the way production does, with the same data and versions?
- Is the gain possible? Removing a part that takes 10% makes the whole at most 11% faster.
- Is the gap larger than the spread between runs? If not, there is no measurable difference.

A speedup that changes the answer is a bug. Hold a gain with a benchmark or a limit in CI.

For a slow test suite use `test-performance`, and for slow CI `gha-optimize`, both from this
marketplace. Then `playbooks/landing.md`.

**Report:** before and after with unit, runs and range, the cost before and after, what limited it, and what limits it now.
