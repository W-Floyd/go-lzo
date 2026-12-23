# lzo1x_optimize and lzo1y_optimize: behaviour

What it takes to give the same bytes as the LZO library's optimizers, which rewrite a compressed block
in place so that it decodes faster: short matches become literals. The block keeps its size and
its output. Written from a reading of the library and experiment, in its own words: it holds no text or code of
theirs. Terms (run, tail, pair, triple, near, mid, far, first byte) are those of [FORMAT.md](FORMAT.md) and
[LZO1Y's](../lzo1y/FORMAT.md).

"The library" is LZO 2.10 unless a release is named. There is no optimizer for LZO1Z: a declaration of one is
commented out in 1.08 to 2.06 as not yet implemented, and gone in 2.07.

## Rules

Go through the instructions once, first to last. Look at each match M before the instruction after it, with

- **L**, the literals directly before M: the tail of the match before it, or the length of the run before it,
  *as earlier rewrites in this pass left them*
- **N**, the next byte after M: the opcode of the instruction that follows M, if M has no tail

M is left alone if

- it has a tail,
- it is a triple, or
- it is the first match of a block whose first byte is 18 or more (first-byte form), whatever its kind.

Otherwise the first row that fits applies. Lengths are of M:

| rule | M | L literals, as | N | M's output becomes |
|---|---|---|---|---|
| **P1** | pair | 1, a tail | >= 16 | the end of that tail, now 3 |
| **P2** | pair | 1..3, a tail | 1..13-L | part of the run that follows |
| **N1** | near, length 3 | 4..11, a run | 1..12-L | part of one run, with those before and after |
| **G1** | mid or far, length 3 | 0, after a match | >= 16 | the tail of the match before, now 3 |
| **G2** | mid or far, length 3 | 0..3, a tail | 1..12-L | part of the run that follows |

No row fits N = 0, a run of 19 or more.
A mid match counts whatever its distance, so also where near would do. In LZO1Y "near, length 3" is an opcode of
64..79; in LZO1X, of 64..95. That and the distances are the only differences between the two.

### Bytes

"The tail count" is the low two bits of the byte that holds the length of the tail of the match before M: its
opcode if that is a pair, triple or near, p if mid or far. Its other bits stay. "M's output" is the 2 or 3 bytes it
copies, overlap included.

- **P1, G1.** The tail count becomes 3. M's bytes (2 for a pair, 3 for mid and far) are overwritten with M's output.
- **P2, G2.** The tail count becomes 0. The bytes from the L literals up to and including N become

      a run opcode, the L literals, M's output

  where the opcode is L + N + 2 for P2 and L + N + 3 for G2, both 4..15. The literals after N stay where they are,
  and end the run.
- **N1.** The opcode of the run before M becomes L + N + 3, 8..15. M's two bytes and N become M's output.

So a new run is at most 18 long. All of them have the one-byte form, and a run of 19 or more, on either side, is
never joined.

### One rewrite feeds the next

After P1 or G1, L is 3 for the next match, and that is a tail. Of the rules only G2 can follow: the tail then goes back to 0, and
its 3 literals move into the run. After P2, N1 or G2, L is the length of the new run, and only N1 can
follow. If M is left alone, L starts again from M's own tail.

Nothing else is looked at: not the content of literals, not the distance, and nothing before
the match or run directly before M. It is not looked at again if a rewrite makes the match before it fit a rule
(see [Idempotence](#idempotence)).

### Start and end

- A first-byte run is never lengthened and does not serve as L. The first match after it is left alone, and the
  rules hold from the second match on. A block that starts with an ordinary run (first byte 0..15) has no such exception. No
  rewrite makes a first byte above 15, so the form of the first byte never changes.
- The end marker is an instruction with an opcode >= 16, so it serves as N for P1 and G1. It is not itself a match.

### Examples

LZO1X blocks and what the library makes of them. `|` separates instructions. The end marker is left out unless it
matters.

| case | in | out |
|---|---|---|
| P1 | `01 61 62 63 64 \| 4d 00 65 \| 00 00 \| 11 00 00` | `01 61 62 63 64 \| 4f 00 65 65 65 \| 11 00 00` |
| P2 | `01 61 62 63 64 \| 4d 00 65 \| 00 00 \| 01 77 78 79 7a` | `01 61 62 63 64 \| 4c 00 \| 04 65 65 65 77 78 79 7a` |
| N1 | `01 61 62 63 64 \| 4c 00 \| 01 77 78 79 7a` | `08 61 62 63 64 61 62 63 77 78 79 7a` |
| G1 | `01 61 62 63 64 \| 4c 00 \| 21 08 00 \| 11 00 00` | `01 61 62 63 64 \| 4f 00 61 62 63 \| 11 00 00` |
| G1, far | `15 61 62 63 64 \| 20 00*64 1c 00 00 \| 11 04 00 \| 11 00 00` | `15 61 62 63 64 \| 20 00*64 1c 03 00 61 62 63 \| 11 00 00` |
| G2, L = 0 | `01 61 62 63 64 \| 4c 00 \| 21 08 00 \| 01 77 78 79 7a` | `01 61 62 63 64 \| 4c 00 \| 04 61 62 63 77 78 79 7a` |
| G2, L = 2 | `01 61 62 63 64 \| 4e 00 65 66 \| 21 08 00 \| 01 77 78 79 7a` | `01 61 62 63 64 \| 4c 00 \| 06 65 66 63 65 66 77 78 79 7a` |
| P1, then G2 | `01 61 62 63 64 \| 6d 00 65 \| 00 00 \| 21 08 00 \| 01 77 78 79 7a` | `01 61 62 63 64 \| 6c 00 \| 07 65 65 65 65 65 65 77 78 79 7a` |
| G1, then G2 | `01 61 62 63 64 \| 6c 00 \| 21 04 00 \| 21 08 00 \| 01 77 78 79 7a` | `01 61 62 63 64 \| 6c 00 \| 07 63 64 63 63 64 63 77 78 79 7a` |
| P2, then N1 | `01 61 62 63 64 \| 6d 00 65 \| 0c 00 \| 01 77 78 79 7a \| 4c 00 \| 01 70 71 72 73` | `01 61 62 63 64 \| 6c 00 \| 0b 65 62 63 77 78 79 7a 77 78 79 70 71 72 73` |
| first-byte run: not N1 | `15 61 62 63 64 \| 4c 00 \| 01 77 78 79 7a` | the same |
| first-byte run: not P2 | `14 61 62 63 \| 08 00 \| 01 77 78 79 7a` | the same |

The N1 example is the same in LZO1Y. With `5c` for `4c` LZO1Y leaves it alone: it is a match of 4 there.

## Call

`lzo1x_optimize` and `lzo1y_optimize` take the block, its size, an output buffer, the buffer's size, which is
replaced by the size of the output, and working memory, which is not used.

- **The output buffer is a result, not an input.** What it held does not matter. The function decodes the whole
  block into it, as matches are replaced with bytes of the output, and it holds the decoded block afterwards. It must be
  apart from the block.
- **Block size.** It must be exact: bytes after the end marker are not touched, but reported with the error for input not
  consumed (-8), with the rewrites done and the output complete.
- **Output size.** Any size from the decoded size up gives success. The value returned is the decoded size.
- The end marker's other forms are taken as [FORMAT.md](FORMAT.md) says of the decompressor, and not changed.

**Nothing is checked** apart from two comparisons, input used up and output *over* the given size, either of
which ends the call with "end marker not found" (-7). They are made before every instruction except one that follows a
run. So in the library:

- A given output size that is too small is passed by at least one instruction before it is noticed. It is not noticed at
  all if only a run is left before the end marker: `15 61 62 63 64 | 11 00 00` with a size of 0 writes 4 bytes and
  returns success.
- A distance that reaches before the start reads there, and may put what it finds into the block.
- A truncated block is read past its end, and can be written past it: in
  `01 61 62 63 64 | 4d 00 65 | 00 00`, cut there, N is the byte after the block. If it is 1..12, P2 overwrites it.
- Rewrites before a fault stay.

### What an implementation should do

Check as a decoder does, and refuse what [FORMAT.md](FORMAT.md#what-to-refuse) says to refuse, output larger than the
caller's limit included. For every valid block the result is then the library's. A match with no byte after it
is a truncated block; it must not be rewritten. As the library has no defined result
for an invalid block, there is nothing to reproduce; leave the block as it was, or say that it is not to be trusted after an
error. The first needs a copy of the block, or a check of it beforehand.

An implementation need not hold the whole output: the last 49151 bytes are enough.

## The result is valid

The size, the output and the end marker are unchanged, for every valid block. Each rewrite keeps the count of bytes: a pair is
2 bytes and copies 2, mid and far of length 3 are 3 bytes, and a near of 3 is 2 bytes, with the opcode of the
following run as the third. What follows keeps its meaning: after P1 and G1 the next opcode is >= 16, which does
not depend on R, and after the others the last run is longer but still 4 or more, so a triple stays a triple.

## Idempotence

**It is not idempotent.** P2 and G2 with L of 1 or more set the tail count of the match before to 0 and put a short run after
it, so that match may now fit P2, N1 or G2, which this pass has gone by:

| pass | block |
|---|---|
| | `01 61 62 63 64 \| 4d 00 65 \| 00 00 \| 01 77 78 79 7a` |
| 1 | `01 61 62 63 64 \| 4c 00 \| 04 65 65 65 77 78 79 7a` |
| 2 | `0b 61 62 63 64 61 62 63 65 65 65 77 78 79 7a` |

G2 with L = 0 also puts a run where the match before was followed by M. At most four
passes change anything, as the run grows by 3 or more each time and stops at 18. This takes all four:

    01 61 62 63 64 | 4d 00 65 | 01 00 66 | 01 00 67 | 01 00 68 | 00 00 | 01 77 78 79 7a

It happens in LZO1X-999 output too, in about 1 of 15 test blocks that the first pass changed. To match the library, make
exactly one pass, on the compressor's own output.

## Which compressors it changes

| written by | rules that apply |
|---|---|
| LZO1X-999 and LZO1Y-999, all levels | all; mostly G1, then P1 |
| LZO1X-1, 1(11), 1(12), 1(15), LZO1Y-1, 1.08 to 2.04 ("old" in [SPEC-1.md](SPEC-1.md)) | N1 only |
| the same, current and "generic" | none: they write no match shorter than 4 |

## Releases and builds

Release by release, 1.08 and 2.00 to 2.10 have the same rules, for both formats; the source differs only in types, layout and
spelling. There is nothing in it that depends on processor, word size or byte order, and no assembler version. So
no variants are needed.

A build with the library's debugging option aborts on some input that others accept: a block below 3 bytes, bytes after the
end marker of an empty block, an end marker whose length bits are not 1 (`12 00 00`).

## Going back

The optimized block does not determine the original. What is lost is that there was a match, its class and its distance, and where one run
ended and the next began. In LZO1X, LZO1X-999 at two levels gives different blocks for the same input,

| | |
|---|---|
| input | `00 01 01 01 01 00 00 00 01 01 00 00` |
| level 1 | `13 00 01 \| 41 00 00 \| 00 00 \| 70 00 \| 11 00 00` |
| level 4 | `13 00 01 \| 43 00 00 00 00 \| 70 00 \| 11 00 00` |

and both become the second (P1 on the first; nothing on the second).

But the *data* is not lost, and that is enough for a tool that has the right compressor. For a block b, with one pass
of optimize and a given compressor and level:

- If optimize(compress(decompress(b))) = b, then b can be rebuilt exactly from its data and the level. That is a
  proof, and nothing more need be known of where b came from.
- If b was made by that compressor and level and then optimized, the test always succeeds, and compress(decompress(b))
  is the block before.
- Success does not prove the level: several often give the same bytes, and here also where their unoptimized blocks
  differ. Any that passes will rebuild b.
- Nor does it prove that b was optimized. If the compressor's block has nothing to rewrite, it equals its
  optimized form, and either way of rebuilding will do.
- A failure means another compressor, level, release (for LZO1X-1), number of passes, or none. Test without
  optimize too.

## How this was checked

An implementation written from this document gave the library's block, output and result on every block below, with no
difference left. All results decoded to the original output, after one pass and after as many as change
anything. "All builds" is the installed 2.10, the twelve releases compiled for 64-bit ARM, and 2.10 with debugging on.

| blocks | LZO1X | LZO1Y | against |
|---|---|---|---|
| random valid streams, half of them rich in short runs and matches | 380730 | 451154 | all builds |
| every sequence of up to 4 instructions from a set at the rules' limits, after 7 different starts | 466341 | 466341 | installed |
| 999, levels 1 to 9, on 81028 synthetic inputs of 0 to 262144 bytes | 729252 | 729252 | all builds |
| 1, and for LZO1X 1(11), 1(12), 1(15), current, on the same inputs | 324112 | 81028 | all builds |
| the same compressors of 1.08, 2.04 and 2.05 | 10872 | 2718 | all builds |
| other end markers, bytes after the end, damaged but still valid | 295466, both together | | installed |

| times applied in the first pass | P1 | P2 | N1 | G1 | G2 | P1 or G1, then G2 |
|---|---|---|---|---|---|---|
| random, LZO1X | 210111 | 367195 | 52476 | 174457 | 187584 | 35630 |
| random, LZO1Y | 249505 | 436162 | 62642 | 208647 | 224084 | 42561 |
| 999, first half of the inputs, both formats | 221558 | 22669 | 469 | 3411686 | 17696 | 838 |

Of 2.10 also builds without optimization, with full optimization, free-standing, and with address and undefined-behaviour checks,
the last with buffers of exact size: the same on 60000 random blocks, with no report. That other processors do not differ
is from reading only.
