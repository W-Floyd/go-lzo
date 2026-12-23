# LZO1X-999 (LZO 2.10): behaviour

What an encoder must reproduce to give the same bytes as LZO 2.10's LZO1X
"999" compressor, described from reading and experiment, not code. No preset
dictionary, no progress callback, 64-bit little-endian. The library's plain
"999" entry point is level 8. Levels outside 1..9 are an error.

The output is a function of the input and the level only.

n is the input length, b[i] its bytes, "left at i" is n - i. Distances count
back from the current position, 1 being the previous byte. All arithmetic is
on ordinary integers unless a mask is given; `/` rounds down.

## Settings

| level | chain | tries | lazy below | quarter from | shorten |
|---|---|---|---|---|---|
| 1 | 4 | 0 | - | - | no |
| 2 | 8 | 0 | - | - | no |
| 3 | 16 | 0 | - | - | no |
| 4 | 16 | 1 | 4 | - | no |
| 5 | 32 | 1 | 16 | 8 | no |
| 6 | 128 | 1 | 16 | 8 | no |
| 7 | 256 | 2 | 32 | 8 | no |
| 8 | 2048 | 2 | 128 | 32 | yes |
| 9 | 4096 | 2 | 2048 | - | yes |

- chain: candidates examined per search
- tries: how many positions ahead a better match is looked for
- lazy below: only matches shorter than this are compared with later ones
- quarter from: while comparing a match at least this long with later ones, the
  later searches examine only chain/4 candidates
- shorten: the swap to a shorter, nearer match (below) is on

There is no "nice length" setting: levels do not differ in when a search is
content.

## Limits

| | |
|---|---|
| longest match | 2048 |
| farthest distance (the window) | 49151 |
| farthest distance, 2-byte match | 1024 |

## Match classes

The class follows from length, distance and R, the number of literals between
the previous match (or the start) and this one. The first row that fits
applies.

| class | length | distance | R | bytes |
|---|---|---|---|---|
| pair | 2 | 1..1024 | 1..3 | 2 |
| near | 3..8 | 1..2048 | any | 2 |
| triple | 3 | 2049..3072 | >= 4 | 2 |
| mid | >= 3 | 1..16384 | any | 3, or 4 + (length-34)/255 from length 34 |
| far | >= 3 | 16385..49151 | any | 3, or 4 + (length-10)/255 from length 10 |

"Bytes" is the match's **cost**, used by the parse. It is the encoded size, not
counting literals. Anything that fits no row (a 2-byte match with another
distance or R) has no encoding, and its cost is 0.

## Match search

Every position is entered into the search structure once, in order, whether it
was searched or skipped inside a match. So a search at i sees every
position before i that is in the window, and nothing else.

Hash of position i:

    h = (b[i] << 10) ^ (b[i+1] << 5) ^ b[i+2]
    hash = ((h * 40799) >> 5) & 16383

(32-bit wraparound of the product makes no difference.) Different 3-byte strings can
share a hash. Two strings with the same first two bytes and the same hash are the
same string (checked for all 2^24).

A search at i, given a chain limit C, has the cap M = min(left at i, 2048), and
gives a length and distance, or nothing:

1. If fewer than 2 bytes are left: nothing.
2. The nearest earlier position with the same two bytes as i, if its distance is
   at most 49151, gives a best match of length 2. If there is none, the result is
   nothing. (No 3-byte match can exist either.)
3. If at least 3 bytes are left, go through the earlier positions with the same
   *hash* as i, nearest first, distance at most 49151, at most C of them. A
   position whose bytes differ (a collision) uses up one of the C like any other.
   For each, take the common length of the strings at the two positions, up to M
   (overlap with i is allowed). If it is strictly longer than the best so far, it
   becomes the best, and then the search stops if either
   - the length is M, or
   - the candidate position was itself searched, and this length is greater than
     the length *its* search found (its "own length").

So of equally long matches the nearest one examined wins, and a 2-byte match is
always the nearest one.

**Own length.** For each position that was searched, keep the length its search
returned, before any shortening, whether or not the match was used, and also when
the search had only chain/4 candidates. Nothing found counts as 1; found or
not, a value of 1 or 2 has the same effect. Positions skipped inside a match were not
searched and never cause a stop.

The stop on own length changes the outcome only where searches with different
chain limits mix, that is, at levels 5 to 8. At the other levels it only saves time.

A shortcut that changes nothing: 2-byte matches farther than 1024 can be treated
as nothing.

Positions with 1 or 2 bytes left would need bytes past the end for their hash.
They can never be a candidate for a later 3-byte search, so they need not be entered.

**Steps.** The *steps* of a search are the successive best matches it went
through, 2-byte one included: lengths and distances both rise strictly, except that
the first 3-byte or longer step may be at the same position as the 2-byte one. The
last step is the result. Only shortening uses them.

The library also remembers some matches that were no improvement, for the same use. That
never changes the output of LZO1X-999 or LZO1Y-999, so it is left out here, but it does
change [LZO1Z-999's](../lzo1z/SPEC.md#remembered-matches). Such a match is at least 2 shorter
than the best at the time, and farther. So it never has length L-1, and one of
length L-2 is farther than D, while the rule for L-2 wants a nearer one.

## Shortening (levels 8 and 9)

Applied to a search result (length L, distance D). It looks for a step of the same
search of exactly length L-1 or L-2. First rule that fits, once:

| L | D | needed | becomes |
|---|---|---|---|
| 4..9 | > 2048 | step of length L-1 at distance <= 2048 | that step |
| 10 | > 16384 | step of length 8 at distance <= 2048 | that step |
| 10..34 | > 16384 | step of length L-1 at distance <= 16384 | that step |

Anything else stays as it is. Applying it again to its own output with the same
steps changes nothing.

## Parse

State: the current position p, its search result, and R, the number of pending
literals just before p. Start with p = 0, R = 0 and a search at 0 (which finds
nothing). "Written" means that at least one byte of output has been produced;
pending literals are not yet written.

Every search uses the full chain, except as stated in step 3. Repeat until p = n:

**1. Is the match usable?** p becomes a pending literal (R+1), and the next position
is searched and becomes p, if any of these holds:

- the search found nothing
- length 2, and the distance is over 1024, or R is 0, or R is 4 or more, or nothing
  is written yet
- length 3, distance over 3072, and R is 4 or more

This is tested on the result before shortening.

**2. Shorten** the result, if the level does. Call it the held match, (L, D), and
let c1 be its cost at R.

**3. Look ahead.** Skipped if tries is 0 or L is at least "lazy below". Otherwise
for k = 1, 2, ..., up to the smaller of tries and c1 - 1:

- Before each k: stop looking if the bytes left at p+k-1 are not more than L.
- Search p+k, with chain/4 candidates if L is at least "quarter from", else with the
  full chain. Call the result (L', D').
- Go on to the next k if it found nothing, if L' < L, or if L' = L and D' >= D.
- Shorten (L', D'), if the level does. L' may now be less than L.
- Let c2 be its cost at R+k literals. If 0, go on to the next k.
- The needed gain is

      G = k + S + 2*(c2 - c1), but at least 0

  | R | R+k | S |
  |---|---|---|
  | <= 3 | <= 3 | 0 |
  | <= 3 | > 3 | 2 |
  | 4..18 | <= 18 | 0 |
  | 4..18 | > 18 | 1 |
  | > 18 | any | 0 |

- If L' >= L + G the later match wins (step 4); otherwise go on to the next k. A
  loser is forgotten, but its position stays searched, with its own length.

If no later match wins, write the pending literals and the held match, set R = 0,
enter the rest of the match's positions without searching them (those after p+k for
the last k searched), search the position after the match, and make it p.

**4. The later match wins.** The bytes p .. p+k-1 are dealt with in one of two ways:

- If k = 2, D <= 1024, R is 1..3 and something is already written: write the pending
  literals, then a *pair* at the held distance D (the held match cut to 2 bytes).
  R = 0.
- Otherwise they become pending literals: R grows by k.

Then p+k becomes p with the search result it already has, as shortened, and the
whole thing starts again at step 1. It is not searched again. Step 1 never rejects
a winner (the needed gain rules that out), but step 3 may drop it for a still later
one, with its own full number of tries.

At the end of the input, write the pending literals if R > 0, then the end marker,
the three bytes 17, 0, 0.

## Encoding

**Extended number** x >= 1: (x-1)/255 zero bytes, then the byte x - 255*((x-1)/255),
which is 1..255.

**Literal run** of R >= 1, followed by its R bytes as they are:

| where | R | prefix |
|---|---|---|
| nothing written yet | 1..238 | byte 17 + R |
| after a match | 1..3 | none: R goes in the low two bits of the second-to-last byte written, which are 0 until then |
| after a match | 4..18 | byte R - 3 |
| anywhere, if no row above fits | >= 19 | byte 0, then extended number R - 18 |

The second-to-last byte written belongs to the match before the run. There is no upper
limit on a run. The last run, before the end marker, follows the same rules.

**Matches**, length L, distance D; each value is a byte, keep its low 8 bits:

| class | bytes |
|---|---|
| pair | with d = D-1: (d & 3) << 2, d >> 2 |
| near | with d = D-1: (L-1) << 5 \| (d & 7) << 2, d >> 3 |
| triple | with d = D-2049: (d & 3) << 2, d >> 2 |
| mid | with d = D-1: head, d << 2, d >> 6. Head: 32 + L-2 up to L = 33; from 34, the byte 32 then extended number L-33 |
| far | with d = D-16384: head, d << 2, d >> 6. With t = 16, or 24 if d >= 16384, head: t + L-2 up to L = 9; from 10, the byte t then extended number L-9 |

## Small cases and consequences

- n = 0 gives 17, 0, 0.
- n = 1 to 3 is always one literal run. The input's first byte is always a literal.
- An input with no usable match is one run: up to n = 238 it takes n + 4 bytes.
- The first match written is never a pair, as nothing is written before it.
- With n <= 16384 the class far does not occur, and of the shortening rules only the
  first can apply. This covers 4096-byte blocks. The chain limits still matter there.
- What the parse does feeds back into searches in just two ways: which positions
  have an own length, and which were searched with chain/4.
