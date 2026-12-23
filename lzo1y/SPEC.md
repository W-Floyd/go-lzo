# LZO1Y-999 (LZO 2.10): behaviour

What an encoder must reproduce to give the same bytes as LZO 2.10's LZO1Y "999" compressor,
described from reading and experiment, not code. The stream is LZO1Y, as in [FORMAT.md](FORMAT.md). The
library's other LZO1Y compressor is in [SPEC-1.md](SPEC-1.md).

It is LZO1X-999 with other class limits. [../lzo1x/SPEC.md](../lzo1x/SPEC.md) is the description, with its terms, scope
and levels 1..9 (the plain entry point is level 8 here too); this document gives the differences, which are all
given below. Each section not named here was checked and holds unchanged: "Settings", "Limits", "Match
search", "Parse" but for one number, literal runs.

The output is a function of the input and the level only.

## Match classes

Differences in bold. The first row that fits applies.

| class | length | distance | R | bytes (cost) |
|---|---|---|---|---|
| pair | 2 | 1..1024 | 1..3 | 2 |
| near | **3..14** | **1..1024** | any | 2 |
| triple | 3 | **1025..2048** | >= 4 | 2 |
| mid | >= 3 | 1..16384 | any | 3, or 4 + (length-34)/255 from length 34 |
| far | >= 3 | 16385..49151 | any | 3, or 4 + (length-10)/255 from length 10 |

## Shortening (levels 8 and 9)

The first rule that fits, once, with steps of the same search as in LZO1X-999:

| L | D | needed | becomes |
|---|---|---|---|
| **4..15** | > **1024** | step of length L-1 at distance <= **1024** | that step |
| **10..16** | > 16384 | step of length L-2 at distance <= **1024** | that step |
| 10..34 | > 16384 | step of length L-1 at distance <= 16384 | that step |

The second rule is wider than in LZO1X-999, where it is for length 10 only: its upper bound is the longest near match
plus 2, as that of the first is the longest near match plus 1. The 10 does not move with them. It is one more than the
longest far match without an extended number.

Applying it again to its own output with the same steps still changes nothing.

## Parse

One number in step 1: a match of length 3 is passed over with R of 4 or more if its distance is over **2048**
(3072 in LZO1X-999).

Everything else is as written there: the test of 2-byte matches at 1024, the look-ahead and its cap c1 - 1, the needed gain,
and the pair for k = 2, whose distance limit is the pair's own 1024. The costs in them are those of the table above.

## Encoding

Literal runs are the same. Of the matches, two classes differ:

| class | bytes |
|---|---|
| pair | as LZO1X: with d = D-1: (d & 3) << 2, d >> 2 |
| near | with d = D-1: (L+1) << 4 \| (d & 3) << 2, d >> 2 |
| triple | with d = D-1025: (d & 3) << 2, d >> 2 |
| mid, far | as LZO1X |

## Small cases and consequences

- n = 0 gives 17, 0, 0; n = 1 to 3 is one literal run; the first byte is always a literal; an input with no usable match
  takes n + 4 bytes up to n = 238; the first match is never a pair. All as in LZO1X-999.
- 32 equal bytes, at every level: a run of 1, then a mid match of 31 at distance 1.
- As a match of up to 14 at distances up to 1024 costs 2, at most one later position is tried for it. The
  pair of step 4 needs k = 2, so it occurs only for a held match of 15 or more at a distance up to 1024.
- With n <= 1024 no shortening is possible. With n <= 16384 the class far does not occur, and only the first
  shortening rule can apply.
- At most n + n/22 + 5 bytes are written, by reckoning; tests with inputs made for the purpose reached n + n/23.2. The
  library's own bound for buffers, n + n/16 + 67, is always enough.
- Own lengths play no larger part than in LZO1X-999: they matter at levels 5 to 8 only.

## Releases

The bytes are the same in every release from 1.08 to 2.10, at every level. Checked by comparing the sources and by running all
twelve releases against each other (1.08, 2.00 to 2.10).

Earlier ones were not available. By the release notes, LZO1Y-999 appeared in 0.28 (1997), and its compression was improved
in 1.01 and again in 1.02, which also brought the levels. 1.03 (January 1998) claims a small gain in compression without
saying where. So expect other bytes from 1.01 and before, and perhaps from 1.02 to 1.07.

## What it does not depend on

Checked by reading and by building the library for x86-64, 32-bit x86, 32-bit and 64-bit ARM, little-endian PowerPC and
s390 (big-endian): previous contents of the working memory, alignment of the input, unaligned access allowed or
not, word size, byte order.
