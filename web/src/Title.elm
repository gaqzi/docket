module Title exposing (fromBoard)

import Board exposing (Status(..))


{-| The tab's title: the count of asks waiting on the owner (open and parked) and of units blocked on them.
-}
fromBoard : Board.Board -> String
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
            List.length (List.filter Board.blockedOnOwner board.units)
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
