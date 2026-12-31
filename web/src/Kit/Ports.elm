port module Kit.Ports exposing (clickedOutsideBead, connectionTested, focusUnmoved, glide, holdFeed, leaveBox, pageEventSeen, push, pushReported, releaseFocus, reportStore, reportStored, screenAsked, screenRead, selectFocus, showScreen, storeConnection, storeUnsent, testConnection)

{-| What the page asks of its shell.
-}

import Json.Encode as Encode


{-| Has the browser scroll the page smoothly to the given offset; with none,
stops a scroll of this kind under way.
-}
port glide : Maybe Float -> Cmd msg


{-| Has the shell keep the entry being read where it is through a draw that
changes which entries the Feed section holds. Sent while the old entries are
still drawn.
-}
port holdFeed : () -> Cmd msg


{-| A click that began and ended outside the bead modal, the report box and the
report button.
-}
port clickedOutsideBead : (() -> msg) -> Sub msg


{-| Takes the cursor out of the text box it is in, whichever that is.
-}
port leaveBox : () -> Cmd msg


{-| Focuses the element with this id once it is drawn, unless the owner has
moved the focus since opening the start form.
-}
port focusUnmoved : String -> Cmd msg


{-| Takes the focus off whatever has it, so that a later focusUnmoved sees only
focus the owner moved after this.
-}
port releaseFocus : () -> Cmd msg


{-| Focuses the field with this id once it is drawn, with its text selected.
-}
port selectFocus : String -> Cmd msg


{-| Makes one of SavedChanges.writes', UnsentPriorities.writes' or
Start.writes' writes to the changes kept in storage.
-}
port storeUnsent : Encode.Value -> Cmd msg


{-| Makes a list of operations, in order, on the reports kept in storage.
-}
port reportStore : Encode.Value -> Cmd msg


{-| What storage answers to a list or a read.
-}
port reportStored : (Encode.Value -> msg) -> Sub msg


{-| Asks the shell to turn the browser's push subscription on or off.
-}
port push : Encode.Value -> Cmd msg


{-| What the shell reports of web push.
-}
port pushReported : (Encode.Value -> msg) -> Sub msg


{-| Tells the shell that a section's screen was opened, from the screen shown
until then, which may be the same one, so that it sets the address, keeps the
old screen's scroll position and returns to the new one's, once that screen has
been read (screenRead). With fromTop it scrolls to the top at once instead,
before any scroll the page's later commands make. Sent while the old screen is
still drawn. query is what the address has after the section's path, "" or from
its "?".
-}
port showScreen : { from : String, to : String, fromTop : Bool, query : String } -> Cmd msg


{-| Tells the shell that content, empty or not, has been read: the snapshot's,
which Threads and Work both draw, or the backlog's. A screen's scroll position
is returned to only from then on.
-}
port screenRead : String -> Cmd msg


{-| The screen the shell asks for: the address after Back or Forward, or the
Threads section after a pressed notification, with the project and the day the
address names, if it names them.
-}
port screenAsked : ({ screen : String, project : Maybe String, day : Maybe String } -> msg) -> Sub msg


{-| Has the shell write this page's load into the connection record, as
{ load, start }. start is null but with the write at the start of a load, where
it is { was, tidied }: the kept text the page was given, or null, and its
loads with this one, as text.
-}
port storeConnection : Encode.Value -> Cmd msg


{-| Has the shell test the connection, for the run of this number.
-}
port testConnection : Int -> Cmd msg


{-| What a test found, sent as each finding happens.
-}
port connectionTested : (Encode.Value -> msg) -> Sub msg


{-| The page was hidden or shown, or Reload pressed: the event and its time.
-}
port pageEventSeen : (Encode.Value -> msg) -> Sub msg
