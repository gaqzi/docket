module Page.Title exposing (fromBoard)

{-| The words in the browser tab's title.
-}

import State.Snapshot as Snapshot exposing (Status(..))


{-| The tab's title: the count of asks waiting on the owner (open and parked) and of units and sessions that need them in the terminal.
-}
fromBoard : Snapshot.Snapshot -> String
fromBoard board =
    let
        waiting : Int
        waiting =
            board.sessions
                |> List.concatMap .cards
                |> List.filter (\card -> card.status == Open || card.status == Later)
                |> List.length

        blocked : Int
        blocked =
            Snapshot.blockedCount board
    in
    case ( waiting, blocked ) of
        ( 0, 0 ) ->
            "docket"

        ( _, 0 ) ->
            "(" ++ String.fromInt waiting ++ ") docket"

        ( 0, _ ) ->
            "(" ++ String.fromInt blocked ++ " blocked) docket"

        _ ->
            "(" ++ String.fromInt waiting ++ ", " ++ String.fromInt blocked ++ " blocked) docket"
