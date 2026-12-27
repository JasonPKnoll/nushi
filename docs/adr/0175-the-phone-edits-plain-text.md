# 0175. The phone edits plain text

Status: accepted, 2026-12-27. Amends [0160](0160-the-box-draws-markdown-and-hides-its-markers.md) on the phone.

## Context

Flutter drew the draft while a hidden browser field handled text input. A long link could wrap to different lines in the two layouts even with the same font. Hiding Markdown markers made the difference larger. The phone could put a selection handle or spelling mark over the wrong word.

## Decision

Put one visible HTML text area in the message card. The browser draws the text, caret, selection and spelling marks and handles touch, scrolling, composition and undo. Flutter sizes the box from the browser's wrapped lines and the room above the keyboard. It keeps the card, buttons and suggestions.

Keep the same element across layout changes. Copy edits and selection changes into the chat's draft. Write back only when the app changes the draft, for example when the user recalls a message or picks a file suggestion. Writing keystrokes back to the field can interrupt composition or move the caret.

## Consequences

Markdown markers stay visible while writing on the phone. Return inserts a plain line break. The desktop editor and the transcript keep their formatting. A browser test covers editing with the shipped font and stylesheet. Widget renders on the VM use a Flutter field to check the surrounding layout.
