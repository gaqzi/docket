port module Ports exposing (clickedOutsideBead, glide, push, pushReported, reportStore, reportStored, storeUnsent)

{-| What the page asks of its shell.
-}

import Json.Encode as Encode


{-| Has the browser scroll the page smoothly to the given offset; with none,
stops a scroll of this kind under way.
-}
port glide : Maybe Float -> Cmd msg


{-| A click that began and ended outside the bead panel, the report box and the
report button.
-}
port clickedOutsideBead : (() -> msg) -> Sub msg


{-| Makes one of Sync.writes' writes to the changes kept in storage.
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
