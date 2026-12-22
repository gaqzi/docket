port module Ports exposing (storeUnsent)

{-| What the page asks of its shell.
-}

import Json.Encode as Encode


{-| Makes one of Sync.writes' writes to the changes kept in storage.
-}
port storeUnsent : Encode.Value -> Cmd msg
