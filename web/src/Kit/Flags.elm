module Kit.Flags exposing (Flags, startsFromStorage)

{-| What the page's shell starts it with, and what follows from that alone.
-}


{-| What the page's shell starts it with: unsent is what storage holds of the
changes not yet sent, and touch that the device has a touch screen and no mouse.
connection is what the connection record starts from: the loads storage kept, and
when, how and from where this one was loaded. project and day are those the
address names, if it names them.
-}
type alias Flags =
    { page : String
    , pageBuild : String
    , pageCommit : String
    , report : Maybe String
    , view : String
    , project : Maybe String
    , day : Maybe String
    , unsent : Maybe String
    , touch : Bool
    , connection : { kept : Maybe String, at : Int, how : String, served : String }
    }


{-| Whether the page takes up what storage holds: not while it restores a
report, nor as the style guide. keepsRecord in the page's shell must match this.
-}
startsFromStorage : Flags -> Bool
startsFromStorage flags =
    flags.report == Nothing && flags.view /= "style-guide"
