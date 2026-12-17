# GEDCOM extensions written by GoTree

GoTree writes standard GEDCOM 5.5.1 or 7.0. Where the standard has no way to say something, it uses
the extension tags below; a GEDCOM 7 export declares them in `HEAD.SCHMA` with links to this page.
Anything GoTree read from another program and did not understand is written back unchanged.

## _frel

`FAM.CHIL._FREL <relation>` — how the child relates to the first partner of the family (`HUSB`).
Values: `Natural`, `Adopted`, `Foster`, `Step`, `Surrogate`, `Sealing`, `Unknown`. The same tag is
written by Ancestry and Family Tree Maker. Used only when the relation is not the same for both
partners or has no `PEDI` value.

## _mrel

`FAM.CHIL._MREL <relation>` — the same for the second partner (`WIFE`).

## _milt

`INDI._MILT` — military service, an event like `OCCU` with `DATE`, `PLAC` and a description.

## _stat

`<fact>._STAT <status>` with an optional `NOTE` giving the reason — marks a fact (event, attribute
or name) as `disputed` or `disproven`. GoTree keeps such facts instead of deleting them; programs
that do not know the tag still see the fact itself.

## _union

`FAM._UNION <type>` — what kind of couple the family is: `married` or `partners` (living together
without being married). Left out when unknown. Without it, GoTree reads a family with a `MARR` event
as married.

## Participants in GEDCOM 5.5.1

GEDCOM 5.5.1 has no participants of an event. GoTree writes them as `ASSO` on the record whose event
it is, the person or (outside the standard) the family, with `RELA <role> (<event tag>)`:

```
0 @F1@ FAM
1 MARR
2 DATE 1870
1 ASSO @I5@
2 RELA witness (MARR)
2 NOTE Brother of the bride.
```

The second event of a type is `(CENS 2)`, the third `(CENS 3)`; a role of its own is
`other: midwife (BIRT)`. GEDCOM 7 has `ASSO` with `ROLE` on the event itself; a role it has no word
for, such as `informant`, or a role of its own is `ROLE OTHER` with the role as `PHRASE`.

## Dates in GEDCOM 7

GEDCOM 7 has neither dual years nor `INT`. A date with dual years is written without them, with its
5.5.1 form as `PHRASE` (`DATE ABT 1750` / `PHRASE ABT 1750/51`); an `INT` date as the date with
its interpretation as `PHRASE`. A date that is not valid GEDCOM is an empty `DATE` with the text as
`PHRASE`, and comes back as a date phrase `(…)`.

## _heirloom

`0 @H1@ _HEIRLOOM` — an object handed down in the family, as a record of its own:

```
0 @H1@ _HEIRLOOM
1 NAME Pocket watch
1 TYPE jewellery
1 _DESC Silver, engraved J.W.
1 DATE ABT 1880
1 PLAC Leipzig, Sachsen, Deutschland
1 _LOC Paul's desk
1 NOTE Repaired in 1950.
1 _CUST @I12@
2 _FROM 1920
2 _TO 1965
2 TYPE inherited
1 _CUST
2 _FROM 1965
2 TYPE purchased
2 NOTE a dealer in Halle
1 SOUR @S3@
2 PAGE § 3
1 OBJE @O7@
```

`NAME` is the object, `TYPE` its kind (`jewellery`, `furniture`, `document`, `photo_album`, `tool`,
`textile`, `other`), `DATE` and `PLAC` when and where it was made, `NOTE` free notes, `SOUR` and
`OBJE` sources and photos as for any record.

## _immich

`OBJE._IMMICH <asset id>` — the photo is linked from Immich and GoTree keeps no file of it, so a
GEDZIP archive does not contain it. `FILE` then reads `immich/<asset id><ext>`, a path that only
names the photo. See [immich.md](immich.md).

## _desc

`_HEIRLOOM._DESC` — what the object looks like.

## _loc

`_HEIRLOOM._LOC` — where the object is now, as free text.

## _cust

`_HEIRLOOM._CUST [@I…@]` — one holder of the object, in order. The pointer is left out when the
holder is not in the file (not in the tree, or a living person left out for privacy); a `NOTE` then
says who it was. `TYPE` is how they got it: `inherited`, `gift`, `purchased`, `made`, `found` or
`other`.

## _from

`_HEIRLOOM._CUST._FROM` — since when the holder had the object, as GEDCOM date text.

## _to

`_HEIRLOOM._CUST._TO` — until when.

## _story

`0 @T1@ _STORY` — a story or diary entry told in the family's own words, as a record of its own:

```
0 @T1@ _STORY
1 TITL The wedding
1 TEXT It rained all day.
2 CONT
2 CONT We danced anyway.
1 DATE 12 JUN 1950
1 PLAC Leipzig, Sachsen, Deutschland
1 TYPE diary
1 _MOOD positive
1 _AUTH @I1@
1 _PRIV private
1 SOUR @S3@
1 OBJE @O7@
```

`TITL` is the title, `TEXT` the story in Markdown, `DATE` and `PLAC` when and where it happened,
`TYPE` its kind (`diary`, `memory`, `anecdote`, `other`), `SOUR` and `OBJE` sources, recordings and
photos as for any record.

The people, families and events a story is about point at it with `_STORY @T…@`, at level 1 under
`INDI` and `FAM` and at level 2 under an event:

```
0 @F1@ FAM
1 MARR
2 DATE 12 JUN 1950
2 _STORY @T1@
```

Private stories are only in a full export by someone who may edit the tree. A story about, or
written by, someone left out of the export or reduced to their name is left out, and so are its
recordings and photos.

## _mood

`_STORY._MOOD` — how the story feels: `positive`, `negative` or `informative`.

## _auth

`_STORY._AUTH @I…@` — the person in the tree who told or wrote the story.

## _priv

`_STORY._PRIV private` — the story is shown only to those who may edit the tree, not to viewers
or share links.
