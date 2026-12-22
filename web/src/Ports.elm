port module Ports exposing (reportStore, reportStored, storeUnsent)

{-| What the page asks of its shell.
-}

import Json.Encode as Encode


{-| Makes one of Sync.writes' writes to the changes kept in storage.
-}
port storeUnsent : Encode.Value -> Cmd msg


{-| Makes a list of operations, in order, on the reports kept in storage.
-}
port reportStore : Encode.Value -> Cmd msg


{-| What storage answers to a list or a read.
-}
port reportStored : (Encode.Value -> msg) -> Sub msg
