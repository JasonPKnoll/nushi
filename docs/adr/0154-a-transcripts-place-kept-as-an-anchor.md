# 0154. A transcript's place kept as an anchor

Status: accepted, 2026-12-02, amended 2026-12-26 (the phone, in the run). Amends [0027](0027-what-lives-only-in-memory.md) (its amendment of the same day).

## Context
An update quits the app and opens the new one at once. A chat left scrolled up opened at its bottom afterwards: its place lived only in memory, as its distance from the bottom in pixels, which holds only while nothing above or below it is laid out anew. After a relaunch the window can be another width, a font or theme another size, the chat longer (it went on meanwhile) and its recent part a different number of items.

## Decision
- **An anchor, never a pixel offset**: what's kept is the item whose entry was at the view's top (that entry's first item, which stays its own as a run of calls grows), how far into the entry the view's top was, and how many items the chat had loaded (`ScrollAnchor`, `scroll_anchor.dart`; the transcript's side, putting it back and reading it, is `TranscriptAnchor` in `transcript_anchor.dart`, which the transcript calls in one line each where it opens, is left and has laid out). It's kept in `app.json` with the chat's look (`chatLooks`, ADR 0027's amendment), saved as the app goes to the back or quits, and taken when its transcript is left in the run.
- **At the end is no anchor**: a chat following its bottom (Jump to latest not showing) keeps none, and opens at its end following it, as before; so does one that needs you.
- **Put back unseen, once laid out**: the first load asks for as many items as were loaded (at most 2,000), the transcript fills in from the bottom a few entries a frame as it does for a place kept in the run, invisible meanwhile, and jumps to the entry's top plus the offset (cut to the entry's height) once the entry is laid out: no glide, and no row built twice. An anchor above what loaded is paged to once (`GetChatItems` through it); one the chat no longer has (a rewind, or a replay whose ids differ) or no longer draws (a scheduled turn that stayed quiet) opens at the end.
- **In the run, as before**: a chat left and picked again in the same run goes back by its distance from the bottom (`ChatState.kept`), which the layout it was taken in still holds.

## Consequences
- A relaunch onto a narrower or wider window puts the same line at the top, a little off within the entry where its text wraps differently.
- The anchor is only as stable as item ids: Nushi's copy keeps them across a daemon restart (ADR 0047), so the usual case finds it; when an agent's replay renumbers what the copy doesn't have, the chat opens at its end.

## Alternatives considered
- A pixel offset from the top or bottom: right only for the same layout, which a relaunch doesn't keep.
- Restoring the scroll after laying out the whole chat: a second layout pass of every row on a long chat, and a visible jump.

## Amendment (2026-12-26): on the phone, in the run too
On the phone a chat goes on while its list shows: turns come in below, an answer streams on, and the keyboard the chat was left over is gone. Its distance from the bottom then named another line, thousands of points down after a few turns. So the phone opens a chat at the anchor taken as it was left, in the same run too. The anchor stays in memory there, `app.json` being the Mac's, and nothing is asked of the daemon for it unless the item isn't among those loaded: then one `GetChatItems` through it, never a second. The daemon reaches back 2,000 items at most in one, so a place further up than that, a page that fails, or the link lost while it's on its way opens the chat at its latest, and a page without the item is dropped rather than put in: a chat that went on for thousands of items must not keep the phone waiting for all of them. The Mac's relaunch still pages until the item comes. With no anchor to read (the view past the last entry) it goes by the distance. At its latest, needing you, or with the item gone, the chat opens at its latest, as before. The Mac still goes by the distance in the run. On a screen of another width the entry at the top wraps anew, so the line lands a little off within it.

While it's put back, on the phone and the Mac alike, the list isn't only undrawn: nothing in it takes a tap, a selection, focus, a key or a screen reader (`Concealed`), from its first frame and not only once the loading look shows. The header, the pins' rail, the status and the composer stay usable.

A question or permission that comes while the list is being put back at an anchor ends that at once, ahead of finding the entry, a page on its way or asking for one: the chat shows its latest, with the prompt, and what the page brings later goes in above without moving it. One that comes as the user reads moves nothing; Jump to latest says that it waits.

After a lost link the phone opens a chat on the items it still has, at its place among them, before the fresh snapshot is in; what it has stays readable for as long as none comes. The place is held on to until then: a snapshot whose recent part no longer reaches it puts the list back anew, with the one page it may ask for, else at its latest. It isn't once the reader has pressed or scrolled the list or gone elsewhere in it. A place no longer among what the phone has waits for the snapshot, and shows the latest it has when the link is down or the load fails.

That page is all the phone asks for on its own in such an opening. A list put back near the top of what's loaded (a page of calls is one row) would ask for the page before as it's placed or as its height changes there, which isn't the reader going up. It waits for them to scroll up, pull at the top, even with all of it in view (`PullPhysics`), pick a pin, go to a match or tap the earlier items; from then on it pages as ever. A chat opened with no place to go to, and the Mac, page as before. A pin picked while the list is being put back is gone to instead.
