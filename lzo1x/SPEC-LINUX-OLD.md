# LZO1X-1 (Linux kernel, 2.6.23 to 3.8): behaviour

What an encoder must reproduce to give the same bytes as the Linux kernel's LZO compressor
before 3.9, described from reading and experiment, not code. It is a different algorithm from the
[one since 3.9](SPEC-LINUX.md), which also lists
[the releases that have each](SPEC-LINUX.md#kernel-versions) and what UBIFS and JFFS2 do. The stream
is LZO1X, as in [FORMAT.md](FORMAT.md).

The compressor does not clear its table. This document first describes the output with a **cleared table**,
which is a function of the input only, and then [what a table that was used before
changes](#stale-table). There are no levels.

n is the input length, b[i] its bytes. Distances count back from the current position, 1
being the previous byte. `/` rounds down, `^` is exclusive or.

## Outline

1. If n is at least 14, scan the input.
2. Write the bytes not yet covered as the last literal run.
3. Write 17, 0, 0.

The input is scanned as one piece, however long. There are no blocks.

## Scan

Let E = n - 13.

The table has 16384 entries. Each is empty or holds a position in the input, of any size, so 16 bits do not
suffice for long inputs. All are empty at the start.

State: the probe position p, starting at **4** (which is probed even if E is less), and the anchor A, the end of the last match,
starting at 0.

**A probe** at p looks at one or two entries.

First entry, number

    h1 = ((33 * (b[p] ^ b[p+1] << 5 ^ b[p+2] << 10 ^ b[p+3] << 16)) >> 5) & 16383

(shifts before exclusive or; nothing overflows 32 bits). Its content q is judged:

| | |
|---|---|
| **none** | the entry is empty, or p - q > 49151 |
| **good** | p - q <= 2048, or b[q+3] = b[p+3] |
| **poor** | anything else: farther than 2048, and the fourth bytes differ |

- none: the probe fails.
- good: if the *three* bytes at q equal those at p, it is a match with q. If not, the probe fails.
- poor: look at the second entry instead, number

      h2 = (h1 & 2047) ^ 8223

  and judge its content the same way. None or poor: the probe fails. Good: a match if the three
  bytes are equal, else the probe fails.

In every case, match or not, p is then stored in the **last entry looked at**: h2 if the probe got
that far, else h1. The other entry is not changed. The two kinds share one table: an h2 (8192..10239)
can be another probe's h1.

**After a failed probe**, p becomes p + 1. There is no longer step.

**After a match** of length L, both A and p become p + L.

In both cases the scan ends if p is now E or more; otherwise p is probed.

Every position from 4 to the end of the scan is entered in the table, except those inside matches (the first
position of a match is entered). Positions 0..3 never are. There are no chains, no look-ahead,
no comparison of candidates, and matches are not extended backwards.

### Match length

The number of equal bytes from q and p on, up to the **end of the input** (n - p); overlap is allowed.
It is at least 3. There is no other limit, and no regard for E.

A length of 3 occurs only at distances up to 2048: beyond, the fourth bytes are equal as well.

## Encoding

As in [SPEC-LINUX.md](SPEC-LINUX.md#encoding), tables and all.

At least 4 literals precede the first match, so the first run never has the 1..3 form. The last run can
have any length, 0 included, and the 1..3 form does occur there.

## Small cases and consequences

- n = 0 gives 17, 0, 0.
- n = 1..18 is one literal run: n + 4 bytes. The first match can start at 5 at the earliest (at
  position 4 the table is still empty), and that needs E > 5.
- 19 equal bytes: a run of 5, a match of 14 at distance 1, and nothing after it.
- An input with no match takes n + 4 bytes up to n = 238, and n + 5 + (n-19)/255 beyond.
- With n <= 2048 no entry is ever poor, so h2 is not used.

At most n + n/22 + 5 bytes are written. The kernel's bound, n + n/16 + 67, is always enough.

## Stale table

The entries hold **memory addresses**, and what earlier calls left in the table stays there. An
entry left by an earlier call counts if its address falls inside the current input, before p. It is then
position q = address - start of the input, and is judged and used by the rules above, with the bytes that are in the input
*now*. An address before the input, at p or after p is treated as empty.

The output always decompresses correctly, but it can differ from that of a cleared table:

- q can be a position that this call has not entered: 0..3, or one inside a match.
- A stale entry that is poor leads to h2, where a cleared table would have stopped at h1. A different entry is
  then written, which affects later probes.

This needs an earlier call whose input overlapped the current one in memory, and an entry of it not
overwritten since. It happens in the kernel: UBIFS and JFFS2 each keep one table for as long as
they are loaded, and page buffers are used again. The first call finds whatever the memory held.

So the exact output of a device cannot always be computed from the block. How often it differs depends
on how soon a page's address comes round again. In a test with blocks of 4096 bytes of many
kinds, compressed in random order from a fixed number of addresses:

| addresses | blocks that differ |
|---|---|
| 1 | 28% |
| 8 | 4% |
| 64 | 0.6% |
| 256 | 0.1% |
| 1024 | 0.03% |

### Every input at the same address

Here the output is again a function of the inputs alone: of this one and all before it since the
table was clear. An entry is a position within an input, and one that an earlier input left is a candidate at that
position in the current one, if it is before p.

- Position 0 needs no care: no input enters 0..3, so q is at least 4.
- An entry at p itself is not rare, as when an input comes twice. It is empty, not a match at distance 0.
- With n = 14..17 the probe at 4 matters, though it cannot match: it leaves an entry for later inputs. Shorter
  inputs leave the table as it is.
- An entry beyond the end of one or more shorter inputs stays, and counts again in a longer one.

lzop built with LZO 1.08 or 2.00 to 2.04 is such a case. It reads every block of a file into one buffer and
never clears the table, so each block depends on those before it. Its levels 2 to 6 are LZO1X-1, level 1 is
[LZO1X-1(15)](SPEC-1.md#old). In six files of 12 blocks a cleared table gave only the first block, once the
first two; a kept one gave all. Tested with lzop 1.04 and LZO 2.04.

### Only the block

An encoder that gets only the block can offer only the cleared-table output. Whoever compares it with a stored block must
expect some to differ.

## What it does not depend on

With a cleared table: alignment of the input, unaligned access, comparison width (all comparison is
bytewise in effect), byte order, and the size of a pointer. The last two were checked by reading and
simulation, the others by reading and experiment. The code was changed once between its arrival and
2.6.23, without effect on the output, and not again until it was replaced.
