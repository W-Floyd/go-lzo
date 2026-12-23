# Preset dictionaries (LZO 2.10): behaviour

What the library's dictionary functions do for LZO1X, LZO1Y and LZO1Z: `lzo1*_decompress_dict_safe`,
`lzo1*_999_compress_dict` and `lzo1*_999_compress_level`. Described from reading and experiment, not code. It builds on
[FORMAT.md](FORMAT.md) and [SPEC.md](SPEC.md), and on the same two documents of [LZO1Y](../lzo1y/SPEC.md) and
[LZO1Z](../lzo1z/SPEC.md), whose terms it uses. What it does not mention is as written there.

A preset dictionary is a string that both sides know. It acts as output that is already there: the stream does not contain
it, but matches may copy from it. The library's other compressors (LZO1X-1 and its kin) take none.

**T** is the last 49151 bytes of the dictionary, or all of it if it is shorter, and m is the length of T. The rest of a
longer dictionary has no effect on either side. No dictionary, a null pointer with any length, and an empty one are the
same thing.

Nothing in a stream tells that it needs a dictionary, or which. With a wrong one of sufficient length it decodes to wrong
bytes without an error. With none, a stream that uses its dictionary is always refused, as it has a distance greater than the
output so far. A container needs its own identification or checksum.

## Decoder

The opcodes, classes, lengths and distances do not change. One limit does:

- A distance may be up to o + m, where o is the length of the output so far. More is refused. Without a dictionary that is
  the usual rule.

T ends where the output starts. With o bytes written, distance o + 1 is the last byte of T and o + m its first.
Copying is as if one byte at a time from T followed by the output, so a match may

- lie wholly in T
- start in T and run on into the output, from its first byte
- run on into bytes it has itself written: with "xyz" and one byte written, length 8 at distance 4 is valid

The first byte rule, R, tails, the output limit (T is not counted) and the end marker do not change. The format's farthest distance of
49151 still counts back from the current position, so T moves out of reach as the output grows, and wholly once o is 49151.

### What becomes valid

FORMAT.md calls these streams invalid in general; that is true only without a dictionary:

- **A match as first instruction.** First bytes 16 and 17 are ordinary far opcodes, valid if m is at least the distance.
  c & 8 is 0 in them, so the distance is 16385..32767. The tail and R follow as after any match. 17, 0, 0 is still the end
  marker.
- **A triple straight after a first-byte run** of 4 or more, if it reaches no farther than T.
- **17, 1 as the first two bytes**: a far match with, for LZO1X and LZO1Y, a tail of 1, at distance 16384 + 64*q, q > 0. So
  LZO-RLE must not be recognised by these bytes when there is a dictionary.

The library's compressor writes only the second: its first instruction is always a run.

### LZO1Z: the last distance

There is none at the start, dictionary or not. A distance that reaches into T becomes the last distance like any other, and a
repeat of it is always within reach.

**Library bug.** A repeat before any match is refused by the library's plain decoder, but not by the dictionary one, whatever the
dictionary, even an empty one. It takes the distance as 0 and "copies" each byte onto itself: the output has the
right length, but those bytes are whatever the caller's buffer held before. **Refuse it**, as FORMAT.md says. No compressor writes it.

### Errors

As in the FORMAT documents. The library checks the output limit before the distance here, the other way round from its plain decoder,
so a match that breaks both is an output overrun. No other read outside T, the input or the output was found (2.07 to
2.10).

## Compressor

The output is a function of the input, T, the level and the format only.

It is SPEC.md's compressor, with positions -m..-1 for T in front of the input's 0..n-1, as one string without a seam. The
differences follow; there are no others.

**1. Entry of T.** All positions of T are entered into the search structure before anything is searched, first to last, as positions
that were **not searched**: they have no own length, so they never stop a search. No position is left out:

- The hash of the last two positions, and the byte pair of the last one, extend into the input's first bytes. So a match can start at the
  last byte of T.
- They are in the same chains as input positions. They count towards the chain limit, collisions included, and the nearest wins.

**2. Window.** It slides over T and input alike: a search at i sees positions from i - 49151, but not before -m. Nothing is special
about T's end, the start of the input or any other point, and nothing of T is re-entered or dropped early. With m = 49151,
all of T is visible at position 0, and at position 1 all but its first byte.

**3. Start.** Position 0 is **always a literal**, even if a match was found there. The parse then goes on at position 1 with
R = 1. Without a dictionary this needs no rule. In LZO1X and LZO1Y the search at 0 is redundant: entering position 0 without searching
it, and so without an own length, gives the same output, as it can only stop searches that would find nothing better. **In LZO1Z position 0
must be searched** (levels 8 and 9), as its own length decides what later searches [remember](../lzo1z/SPEC.md#remembered-matches).

**4. The first match** is still never a pair, since nothing is written before it. With R >= 1 there, step 1 passes over a
length of 2. It may be of any other class now, triple and far included.

**5. The cap** M on a match length depends on the input left, not on T. A match may start in T and run on into the input,
over position i itself too.

R counts from the start of the input. For LZO1Z there is no Q until the first match is written.

### Levels

`compress_level` takes 1..9, with SPEC.md's table unchanged; others are an error. `compress_dict` is level 8. The size
of the dictionary changes no setting. Shortening (8 and 9) may choose a step in T like any other. In LZO1Z
matches in T are remembered by the same rule as those in the input.

The callback argument reports progress and does not affect the output.

There are no raw parameters to `compress_level`. The function under it, which takes the chain limit and the other settings singly,
is in the binary, but in no header. It is not needed for any output of the public functions.

### Small cases and consequences

- n = 0 gives 17, 0, 0; n = 1 to 3 is one literal run, whatever T is. At n = 4 a match is possible: one literal, then length 3.
- SPEC.md's statements that far matches, or shortening rules, cannot occur up to some n hold for m + n instead.
- An input equal to the dictionary is a literal and matches at distance m, if m is at most 49151 and nothing nearer is as good.
- The library's bound for buffers, n + n/16 + 67, remains enough.
- The output can be larger than without a dictionary, by a little: 18 of 20000 random inputs of under 60 bytes were.
- To compress blocks that depend on each other, the last 49151 bytes before a block are all the dictionary that can matter.

## LZO1X, LZO1Y, LZO1Z

Everything above holds for all three. They differ only as their own documents say: class limits, shortening, encoding, and Q. The
triple that can follow the first run reaches back 2049, 1025 and 1793 bytes or more respectively. In LZO1Z the first bytes 17, 1 are a
far match for any third byte, at 16448..16511.

## Releases

The bytes written, and the streams accepted, are the same from 1.08 to 2.10. Checked by comparing the sources and by running all
twelve releases (1.08, 2.00 to 2.10). Dictionaries appeared in 1.02; 1.02 to 1.07 were not available. The release notes claim a small
gain in compression for 1.03, so 1.02 at least probably writes other bytes.

- The LZO1Z bug above is in all of them.
- 2.07 added checks for a length that overflows, and stricter ones for input that ends early. Before it, the dictionary decoder too could
  read a few bytes past a damaged or empty input, and an overflow was possible where sizes have 32 bits.

## Undefined behaviour

Only the LZO1Z repeat. The compressor reads nothing outside the dictionary and the input, and its output does not depend on what the working
memory held. Where it makes up bytes, past the end of the input, they cannot affect the output, with T as without.

## Examples

Hex; `e*2045` is 2045 times the letter e. `|` separates instructions. In `pqrstuvw abc` the space is a byte, 20; in the
decoder's output it only separates. All were produced by the library, 2.10.

### Compressor

Level 8, and the same at every level unless given.

| dictionary | input | format | output |
|---|---|---|---|
| `abcd` | empty | all | `11 00 00` |
| `abcd` | `a` | all | `12 61 \| 11 00 00` |
| `abc` | `abc` | all | `14 61 62 63 \| 11 00 00` |
| `abcd` | `abcd` | X, Y | `12 61 \| 4c 00 \| 11 00 00` |
| | | Z | `12 61 \| 40 0c \| 11 00 00` |
| `xyab` (from its last two bytes into the input) | `cdabcd` | X | `13 63 64 \| 6c 00 \| 11 00 00` |
| | | Y | `13 63 64 \| 5c 00 \| 11 00 00` |
| | | Z | `13 63 64 \| 60 0c \| 11 00 00` |
| `..ab` (length 9 at distance 3, over itself) | `cabcabcabc` | X | `12 63 \| 27 08 00 \| 11 00 00` |
| | | Y | `12 63 \| a8 00 \| 11 00 00` |
| | | Z | `12 63 \| 27 00 08 \| 11 00 00` |
| `pqrstuvw abc` (then a pair in it) | `_pqrstuv.ab!` | X | `12 5f \| d1 01 2e \| 0d 02 21 \| 11 00 00` |
| | | Y | `12 5f \| 81 03 2e \| 0d 02 21 \| 11 00 00` |
| | | Z | `12 5f \| c0 31 2e \| 00 2d 21 \| 11 00 00` |
| `abcdefghijklmnopqrstuvwxyz` (Z repeats) | `_abcdef-hijklm+opqrst` | X | `12 5f \| a9 03 2d \| a9 03 2b \| a8 03 \| 11 00 00` |
| | | Z | `12 5f \| a0 69 2d \| bd 2b \| bc \| 11 00 00` |
| `abcd`, `e*16381` | `abcd` | X, Y | `12 61 \| 11 04 00 \| 11 00 00` |
| | | Z | `12 61 \| 11 00 04 \| 11 00 00` |
| `abcd`, `e*49147` (distance 49151) | `abcd` | X, Y | `12 61 \| 19 fc ff \| 11 00 00` |
| | | Z | `12 61 \| 19 ff fc \| 11 00 00` |
| `abcd`, `e*49148` (one too far) | `abcd` | all | `15 61 62 63 64 \| 11 00 00` |
| `mnopqrs`, `e*2050`, `mnopqr`, `e*30` | `-mnopqrs` | X, levels 1 to 7 | `12 2d \| 25 b4 20 \| 11 00 00` |
| | | X, 8 and 9 (shortened) | `12 2d \| b1 04 73 \| 11 00 00` |

Two for LZO1Z's remembered matches, levels 8 and 9:

| dictionary | input | output |
|---|---|---|
| `PQR!abcZefabcde1`, `.*1773`, `abcd2xab3` | `?PQRxabcdef` | `12 3f \| 21 1c 19 78 \| 5f 64 65 66 \| 11 00 00` |
| the same, `Zeg` for `Zef` | the same | `12 3f \| 21 1c 19 78 \| 60 36 65 66 \| 11 00 00` |
| `PQR!abcZef` | `abcde1`, `.*1774`, `abcd2xab3PQRxabcdef` | ends in `78 60 32 65 66 11 00 00`; in `78 5f 64 65 66 11 00 00` if position 0 is not searched: wrong |

### Decoder

Output as text.

| dictionary | format | in | library |
|---|---|---|---|
| `abc` | all | `11 00 00` | empty output |
| `xyz` | X | `12 61 \| 6c 00 \| 11 00 00` | `a xyza` |
| `xyz` | X | `12 61 \| ec 00 \| 11 00 00` | `a xyzaxyza` |
| `yz` | X | `12 61 \| 6c 00 \| 11 00 00` | lookbehind overrun |
| none | X | `12 61 \| 6c 00 \| 11 00 00` | lookbehind overrun |
| `z` | X | `14 61 62 63 \| 0c 00 \| 11 00 00` | `abc za` |
| `abc`, `e*16382` | X | `11 04 00 \| 11 00 00` | `abc` |
| `abc`, `e*16382` | X | `11 05 00 78 \| 11 00 00` | `abc x` |
| `abc`, `e*16382` | Z | `11 00 04 \| 11 00 00` | `abc` |
| `bc`, `e*16382` | X | `11 04 00 \| 11 00 00` | lookbehind overrun |
| `abc`, `e*16445` | X | `11 01 01 78 \| 11 00 00` | `abc x` |
| `abc`, `e*2042` | X | `15 77 78 79 7a \| 00 00 \| 11 00 00` | `wxyz abc` |
| `abc`, `e*1018` | Y | the same | `wxyz abc` |
| `abc`, `e*1786` | Z | the same | `wxyz abc` |
| `abc` | Z | `12 61 \| 7c \| 11 00 00` | **bug**: accepted, `a` and 4 bytes left from before; refuse |
