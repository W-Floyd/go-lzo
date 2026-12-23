# LZO1Y-1 (the LZO library): behaviour

What an encoder must reproduce to give the same bytes as the LZO library's fast LZO1Y compressor,
described from reading and experiment, not code. The stream is LZO1Y, as in [FORMAT.md](FORMAT.md).

It is LZO1X-1 as described in [../lzo1x/SPEC-1.md](../lzo1x/SPEC-1.md), with another encoding of matches.
The one table size is that of LZO1X-1, 16384 entries; there are no LZO1Y-1(11), (12) or (15).

## Current behaviour

LZO 2.10, and every build of 2.08 and 2.09. [Older releases](#releases) are below.

**The parse is LZO1X-1's.** Blocks, table, entry number, probes, step, the length of a match and the
literals carried over do not depend on the match classes. So for any input the runs and matches,
with their lengths and distances, are exactly those of LZO1X-1; only the bytes that express the matches
differ.

**Matches**, length L at distance D. The first row that fits applies; differences in bold:

| class | length | distance | bytes |
|---|---|---|---|
| near | **4..14** | **1..1024** | with d = D-1: (L+1) << 4 \| (d & 3) << 2, d >> 2 |
| mid | >= 4 | 1..16384 | as LZO1X |
| far | >= 4 | 16385..49151 | as LZO1X |

Length 3 does not occur in the current behaviour. Pairs and triples are never written, in any release.

**Literals** as in LZO1X-1. In particular 17 + R is used only if the whole input is one run, unlike in
[LZO1Y-999](SPEC.md).

The output is a function of the input only.

### Consequences

- n = 0 gives 17, 0, 0. n = 1..31 is one literal run, n + 4 bytes. The first 5 bytes are always literals.
- 32 equal bytes: a run of 5, a match of 12 at distance 5, a run of 15. The match is near here, so this takes 27 bytes,
  one fewer than in LZO1X-1.
- The last run is never shorter than 9 bytes if n > 20.
- The output differs in size from LZO1X-1's by one byte for each match of 9..14 at a distance up to 1024
  (shorter here) and of 4..8 at 1025..2048 (longer here).
- At most n + n/23 + 5 bytes are written, as in LZO1X-1. n + n/16 + 67 is always enough.

## Releases

The [table of LZO1X-1's document](../lzo1x/SPEC-1.md#releases) holds for LZO1Y-1 too, release by release and machine by
machine: old up to 2.04, carry, fine, swapped or generic in 2.05 and 2.06, current from 2.07 (from 2.06 on x86-64).

**Carry, fine, swapped** are as described there. They concern the parse, which is again that of
LZO1X-1 in the same build.

**Old** (1.08, 2.00 to 2.04) is [SPEC-LINUX-OLD.md](../lzo1x/SPEC-LINUX-OLD.md), cleared or
[stale](../lzo1x/SPEC-LINUX-OLD.md#stale-table) table included, with LZO1X-1's entry numbers and these numbers changed:

| | LZO1X-1 | LZO1Y-1 |
|---|---|---|
| input is scanned if n is at least | 14 | 20 |
| E | n - 13 | n - 19 |
| an entry is good at any fourth byte up to distance | 2048 | 1024 |
| so length 3 occurs only at distances up to | 2048 | 1024 |
| near match | 3..8 at 1..2048 | 3..14 at 1..1024, as encoded above |

Here the parse is **not** LZO1X-1's. Consequences:

- n = 1..24 is one literal run. The first match can start at 5 at the earliest, and that needs E > 5.
- 25 equal bytes: a run of 5, a match of 20 at distance 1, and nothing after it.
- With n <= 1024 no entry is ever poor.
- At most n + n/22 + 5 bytes.

**Generic** (2.05 and 2.06 on "all others") is as described there, with one change: as for old, an entry is good up to
distance 1024, not 2048, whatever the fourth byte. The limits n >= 32 and E = n - 20 are the same. The table is not cleared.

Releases before 1.08 were not available. By the release notes LZO1Y-1 came with 0.90 (1997).

## What it does not depend on

As for LZO1X-1: for the current behaviour nothing but the input matters. Checked by building the library for x86-64,
32-bit x86, 32-bit and 64-bit ARM, little-endian PowerPC and s390 (big-endian). Big-endian PowerPC was not
built; its entries in the table rest on reading, and on LZO1X-1, which shares the code.
