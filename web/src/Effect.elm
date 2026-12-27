module Effect exposing (Effect(..), map, requests)

{-| What handling a message asks to be done, as a value, which Main.elm's
carryOut turns into commands.

Every part of the page that has a module has an `update` of this shape:

    update : Context -> Msg -> State -> ( State, List (Effect Msg) )

`Context` is a record of what the part reads and does not own; `Msg` and
`State` are the part's. The backlog tab's also gives an `Effect` of its own, for
what Main.elm still does for it; a new part's does not.

-}

import Api
import Http


{-| What has nothing to do gives no effect, never `Do Cmd.none`: once mapped it
no longer equals `Cmd.none`, which the tests compare with.
-}
type Effect msg
    = Ask Api.Request (Http.Response String -> msg)
    | CheckBoard -- the board's check, timed by the clock before and after
    | Do (Cmd ()) -- sends nothing back and no test looks into it: a focus, a port
    | Run (Cmd msg) -- a command whose answer is a message


map : (a -> msg) -> Effect a -> Effect msg
map toMsg effect =
    case effect of
        Ask request read ->
            Ask request (read >> toMsg)

        CheckBoard ->
            CheckBoard

        Do cmd ->
            Do cmd

        Run cmd ->
            Run (Cmd.map toMsg cmd)


{-| The requests of the asks, in order: what of the effects can be compared, as
comparing two functions stops the program.
-}
requests : List (Effect msg) -> List Api.Request
requests =
    List.filterMap
        (\effect ->
            case effect of
                Ask request _ ->
                    Just request

                _ ->
                    Nothing
        )
