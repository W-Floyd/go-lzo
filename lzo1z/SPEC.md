# LZO1Z-999 (LZO 2.10): behaviour

What an encoder must reproduce to give the same bytes as LZO 2.10's LZO1Z "999" compressor,
described from reading and experiment, not code. The stream is LZO1Z, as in [FORMAT.md](FORMAT.md). It is the library's
only LZO1Z compressor: there is no LZO1Z-1.

It is LZO1X-999 with other class limits and a preference for the last distance. [../lzo1x/SPEC.md](../lzo1x/SPEC.md) is the
description, with its terms, scope and levels 1..9 (the plain entry point is level 8 here too); this document gives
the differences. Each section not named here was checked and holds unchanged: "Settings", "Limits" and "Match
search", own lengths and steps included.

The output is a function of the input and the level only.

## Last distance

One more piece of state, called **Q** here: the distance of the last match written, of any class, a pair and a repeat
included. There is none until the first match is written. It is the decoder's last distance.

Q changes only when a match is written, not when one is held or found. While later positions are tried
(step 3), it is still the distance of the match before the held one.

It is used in four places: two rules of [shortening](#shortening-levels-8-and-9), one of the
[look-ahead](#look-ahead), and the [encoding](#encoding). The search does not know of it, nor does the cost.

## Match classes

Differences in bold. The first row that fits applies.

| class | length | distance | R | bytes (cost) |
|---|---|---|---|---|
| pair | 2 | 1..1024 | 1..3 | 2 |
| near | 3..8 | **1..1792** | any | 2 |
| triple | 3 | **1793..2816** | >= 4 | 2 |
| mid | >= 3 | 1..16384 | any | 3, or 4 + (length-34)/255 from length 34 |
| far | >= 3 | 16385..49151 | any | 3, or 4 + (length-10)/255 from length 10 |

The **cost takes no account of the repeat**. A match at distance Q that will be written in 1 byte has the cost of this
table, 2 or 3.

## Shortening (levels 8 and 9)

The first rule that fits, once, with steps of the same search as in LZO1X-999:

| L | D | needed | becomes |
|---|---|---|---|
| **4..8** | **= Q** | | **stays as it is** |
| **4..9** | **any other** | **step of length L-1 at distance Q** | **that step** |
| 4..9 | > **1792** | step of length L-1 at distance <= **1792** | that step |
| 10 | > 16384 | step of length 8 at distance <= **1792** | that step |
| 10..34 | > 16384 | step of length L-1 at distance <= 16384 | that step |

While there is no Q the first two rows do not apply. The second applies to near matches too: one of length 5 at distance 100 becomes
4 at distance Q, if that was a step. A match of 9 at distance Q is not covered by the first row, but no other row
fits it unless Q is over 1792.

**Applying it twice can change the result again**, unlike in LZO1X-999 and LZO1Y-999. It matters, because the
winner of a look-ahead is shortened there and once more when it is held (steps 3 and 2 of the parse). For example,
a far match of 7 becomes the step of 6 at distance 1000, and then, held, the step of 5 at distance Q. Do both, each
with the steps of the winner's own search. A result is never shortened more than twice.

## Parse

As in LZO1X-999, with these changes.

**Step 1.** A match of length 3 is passed over with R of 4 or more if its distance is over **2816** (3072 in LZO1X-999).
That holds even if the distance is Q and the match would take one byte.

### Look-ahead

**Step 3** has one more reason to go on to the next k. It is judged with the held match as shortened and the later one as the search
found it, before its shortening:

- D = Q, L is 3..8, and D' is not Q.

So a held match that will be written as a repeat gives way only to a longer one at the same distance. The passed-over position stays
searched, with its own length. This is at all levels that look ahead, 4 to 9.

The rest of step 3 is the same: the cap c1 - 1, the needed gain, the other reasons, in any order, as they all have the same effect.
The later match is shortened with the same Q as the held one.

**Step 4** is the same. When a pair is written there, Q becomes its distance, D. (The second shortening of the winner
then uses that Q. After a pair it never changes anything, by reckoning.)

## Encoding

**Literal run** of 1..3 after a match: R goes in the low two bits of the **last** byte written, not of the
second-to-last. After a repeat that is the opcode itself. The other forms are the same.

**Matches**, length L, distance D. The first row that fits applies, so a repeat goes before near, triple, mid and far, at any
distance and any R; each value is a byte, keep its low 8 bits:

| class | when | bytes |
|---|---|---|
| pair | L = 2, even if D = Q | with d = D-1: d >> 6, d << 2 |
| **repeat** | L is 3..8 and D = Q | (L-1) << 5 \| 28 |
| near | L is 3..8, D <= 1792 | with d = D-1: (L-1) << 5 \| d >> 6, d << 2 |
| triple | L = 3, D <= 2816, R >= 4 | with d = D-1793: d >> 6, d << 2 |
| mid | D <= 16384 | with d = D-1: head, d >> 6, d << 2 |
| far | | with d = D-16384: head, d >> 6, d << 2 |

Heads and extended numbers are LZO1X's. Then Q = D.

The repeat is used at every level, but only levels 4 to 9 favour it.

## Small cases and consequences

- n = 0 gives 17, 0, 0; n = 1 to 3 is one literal run; the first byte is always a literal; an input with no usable match
  takes n + 4 bytes up to n = 238; the first match is never a pair. All as in LZO1X-999. The first match is never a
  repeat either.
- 32 equal bytes, at every level: a run of 1, then a mid match of 31 at distance 1.
- With n <= 16384 the class far does not occur, and of the shortening rules only the first three can apply. This covers
  4096-byte blocks, where all of what is new here matters.
- At levels 1 to 3 the parse differs from LZO1X-999's only through step 1, that is, in blocks of more than 2816 bytes.
- What the parse does feeds back into searches in the same two ways as in LZO1X-999.
- At most n + n/22 + 5 bytes are written, by reckoning; tests with inputs made for the purpose reached n + n/23.2. The
  library's own bound for buffers, n + n/16 + 67, is always enough.

## Releases

Format and bytes are the same in every release from 1.08 to 2.10, at every level. Checked by comparing the sources, compressor
and decompressors, and by running all twelve releases against each other (1.08, 2.00 to 2.10).

LZO1Z is said to have changed incompatibly in an early release. There is no trace of that from 1.08 (July 2002) on: neither the
code nor the release notes mention one, which say only that LZO1Z was new in 1.02 (December 1997). 1.02 to 1.07 were not
available, so a change among them can be neither confirmed nor ruled out (1.03 claims a small gain in compression without
saying where). Data written by them needs a test of its own.

## What it does not depend on

Checked by reading and by building the library for x86-64, 32-bit x86, 32-bit and 64-bit ARM, little-endian PowerPC and
s390 (big-endian): previous contents of the working memory, alignment of the input, unaligned access allowed or
not, word size, byte order.
