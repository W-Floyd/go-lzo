# LZO1X-1, 1(11) and 1(12) (the LZO library): behaviour

What an encoder must reproduce to give the same bytes as the fast LZO1X compressors of the LZO
library: LZO1X-1, LZO1X-1(11), LZO1X-1(12), and LZO1X-1(15) for its history. miniLZO has the first
only. Described from reading and experiment, not code. The stream is LZO1X, as in
[FORMAT.md](FORMAT.md).

They are the algorithm of [SPEC-LINUX.md](SPEC-LINUX.md) ("3.9") with other table sizes. That
document is the description; this one gives the differences.

n is the input length, b[i] its bytes. `/` rounds down, `^` is exclusive or.

## Current behaviour

LZO 2.10, and every build of 2.08 and 2.09. [Older releases](#releases) are below.

w is the four bytes at the probe as in SPEC-LINUX.md, first byte lowest.

| | table entries | entry number |
|---|---|---|
| LZO1X-1 | 16384 | ((w * 0x1824429d) mod 2^32) >> 18 |
| LZO1X-1(11) | 2048 | ((w * 0x1824429d) mod 2^32) >> 21 |
| LZO1X-1(12) | 4096 | ((w * 0x1824429d) mod 2^32) >> 20 |
| LZO1X-1(15) | 8192 | ((w * 0x1824429d) mod 2^32) >> 19 |

These are the only differences. The last row is SPEC-LINUX.md's own, so LZO1X-1(15) gives the bytes of
Linux 3.9 and later. Its table is smaller than LZO1X-1's, in spite of the name.

Everything else in "Outline", "Scanning a block", "Match" and "Encoding" of SPEC-LINUX.md holds for
all four, unchanged: blocks of 49152, a margin of 20, the test for 32, the first probe at
S + max(1, 5 - P), the step, a table of zeros for each block with position S as the candidate of
an entry never written, one candidate per probe, the four-byte test, the length min(k, m) with m from
12, 20, 28, ..., literals pending across blocks, and the choice of encoding.

The output is a function of the input only.

### Consequences

Checked again for each of the four.

- Table entries are at most 49131, so 16 bits are enough. The farthest distance is 49131.
- n = 0 gives 17, 0, 0. n = 1..31 is one literal run, n + 4 bytes.
- The first 5 bytes are always literals.
- 32 equal bytes: a run of 5, a match of 12 at distance 5, a run of 15. This is the same for all four, as the
  first probe always gets position 0.
- The last run is never shorter than 9 bytes if n > 20.
- An input with no match takes n + 4 bytes up to n = 238, and n + 5 + (n-19)/255 beyond.
- At most n + n/23 + 5 bytes are written. Inputs made for the purpose reached n + n/24.2.
  n + n/16 + 67 is always enough.

The four can differ from n = 32 on, but only because positions share an entry in one table and not in
another. So they often agree on small inputs. In a test with compressible blocks of 4096 bytes of many kinds,
LZO1X-1 gave the same bytes as 1(11) for 43%, 1(12) for 64% and 1(15) for 86% (at 131072 bytes, 12%,
23% and 27%). One matching block does not settle which was used.

## Releases

For all four compressors, and miniLZO like the library of the same number:

| release | x86-64 | 32-bit x86, little-endian PowerPC | big-endian PowerPC | all others |
|---|---|---|---|---|
| 1.08, 2.00 to 2.04 | [old](#old) | old | old | old |
| 2.05 | [carry](#205-and-206) | carry, fine | carry, fine, swapped | [generic](#generic) |
| 2.06 | **current** | fine | fine, swapped | generic |
| 2.07 | **current** | **current** | current ([but](#207-big-endian)) | **current**; big-endian: swapped |
| 2.08 to 2.10 | **current** | **current** | **current** | **current** |

"All others" includes 32-bit and 64-bit ARM, MIPS, SPARC, s390 and RISC-V. In 2.05 and 2.06, a build told not to use
unaligned access is generic on any machine; in the other releases that makes no difference.

Data from x86-64 is therefore current from 2.06 on, and old up to 2.04. Data from 32-bit x86 is current only from 2.07 on.

### 2.05 and 2.06

Current, with one to three changes.

**Carry** (2.05). The P literals carried into a block count in the step until the block's first
match. The first probe is at S + max(1, 5 - P) + P/32, and until that match the next probe is at
p + 1 + (p - S + P)/32. After the match the step is the usual one. This can matter only in the
second and later blocks, so an input up to 49152 bytes gives the current bytes.

**Fine.** In the match length, m is the first of 8, 12, 16, 20, ... with p + m >= E, instead of
12, 20, 28, ... It matters only to a match that reaches the end of its block. 32 equal bytes give a
run of 5, a match of 8, a run of 19. The last run is never shorter than 13 bytes if n > 20. (The current bytes for
73% of the 4096-byte blocks above.)

**Swapped.** The entry number is taken from the four bytes with the first one highest:
2^24*b[p] + 65536*b[p+1] + 256*b[p+2] + b[p+3] in place of w.

The bound on the output size is unchanged.

### 2.07, big-endian

Current but swapped, on every big-endian machine except PowerPC built with GCC and unaligned access,
which is current. Little such data can exist: the library's own start-up check
fails in these builds (seen on s390). The PowerPC exception is from reading only.

### Old

The algorithm of [SPEC-LINUX-OLD.md](SPEC-LINUX-OLD.md), which is LZO1X-1 as it was. The others differ from
it in the table only. Here x and y are the two entry numbers there called h1 and h2.

| | table entries | x | y |
|---|---|---|---|
| LZO1X-1 | 16384 | as there | as there: (x & 2047) ^ 8223 |
| LZO1X-1(15) | 32768 | as there, but & 32767 | (x & 2047) ^ 16415 |
| LZO1X-1(12) | 4096 | ((33 * (b[p] ^ b[p+1] << 4 ^ b[p+2] << 9)) >> 5) & 4095 | 4095 - x |
| LZO1X-1(11) | 2048 | ((33 * (b[p] ^ b[p+1] << 3 ^ b[p+2] << 8)) >> 5) & 2047 | 2047 - x |

(Shifts before exclusive or, as there.) The numbers for 1(11) and 1(12) use three bytes, not four.
The judging of entries as none, good or poor, which looks at the fourth byte, is the same. So are the small cases and
the bound, n + n/22 + 5, which 1(11) and 1(12) can almost reach: n + n/22.1.

The library **does not clear its table** in these releases, so
[Stale table](SPEC-LINUX-OLD.md#stale-table) applies to all four: the output can depend on what the
caller's working memory holds from earlier calls, and on the addresses of the inputs. With a cleared table, or
one never used for an input that overlapped this one in memory, it is a function of the input.

### Generic

2.05 and 2.06 on "all others". It is the old algorithm with the four entry number rules above, and
these changes:

- The input is scanned only if n is at least 32. It is still one piece, without blocks.
- E = n - 20.
- A match needs **four** equal bytes, at any distance.
- After a failed probe, p becomes p + 1 + (p - A)/32.
- The match length is min(k, max(5, E - p)), k being the number of equal bytes from q and p on.

The first probe is still at 4, the entries start empty and hold positions of any size, distances go up to 49151,
the judging of the entries and which of them is written are as in the old one, and the encoding is the common one.

- n = 0 gives 17, 0, 0. n = 1..31 is one literal run.
- 32 equal bytes: a run of 5, a match of 7 at distance 1, a run of 20.
- The last run is never shorter than 16 bytes if n > 20.
- At most n + n/23 + 5 bytes.
- The table is not cleared here either, and [Stale table](SPEC-LINUX-OLD.md#stale-table) applies.
  So do the rules for [every input at the same address](SPEC-LINUX-OLD.md#every-input-at-the-same-address), but
  for the one about n = 14..17: an input of less than 32 bytes leaves the table as it is. lzop with one of
  these builds is such a case, too. In files of 12 blocks a cleared table gave only the first, a kept one all.

## What it does not depend on

For the current behaviour, checked by reading and by building the library for x86-64, 32-bit x86, 32-bit and 64-bit
ARM, little-endian PowerPC and s390 (big-endian), and big-endian PowerPC in simulation: previous
contents of the working memory, alignment of the input, unaligned access allowed or not, width of the comparison, word size, byte order.

The assembler files that come with the library are decompressors only.

As in SPEC-LINUX.md, a block whose end is within (P + N)/32 bytes of the top of the address space is
not scanned. Ignore it.
