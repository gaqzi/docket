module Progress exposing (line, shown)

{-| What a unit's progress says on the Work tab. Every function here is pure.
-}

import Board
import Time


{-| The progress to draw for a unit: Nothing when its record has none, and for
a landed unit.
-}
shown : Board.Unit -> Maybe Board.Progress
shown unit =
    if unit.standing == "landed" then
        Nothing

    else
        unit.progress


{-| The unit's progress in words, its times counted to now, the time of the
last board reply. With no reply yet, they are as the record has them.
-}
line : Maybe Time.Posix -> Board.Unit -> Board.Progress -> String
line now unit progress =
    let
        sinceRecord : Int
        sinceRecord =
            now
                |> Maybe.map (\time -> max 0 (Time.posixToMillis time - Time.posixToMillis progress.timedTo) // 1000)
                |> Maybe.withDefault 0

        worked : Int
        worked =
            if unit.standing == "working" && not unit.stopped then
                progress.worked + sinceRecord

            else
                progress.worked

        waited : Int
        waited =
            -- A session that is gone still waits on the owner's answer.
            if unit.standing == "blocked" && unit.waitingOn == "human" then
                progress.waited + sinceRecord

            else
                progress.waited

        step : Maybe String
        step =
            if unit.standing == "done" || progress.lastStep == "" then
                Nothing

            else
                Just progress.lastStep

        waiting : Maybe String
        waiting =
            if waited < 60 then
                Nothing

            else
                Just (duration waited ++ " waiting on you")
    in
    [ step
    , Just (storiesDone progress)
    , Just (duration worked ++ " worked")
    , waiting
    ]
        |> List.filterMap identity
        |> String.join " · "


storiesDone : Board.Progress -> String
storiesDone progress =
    String.fromInt progress.storiesDone
        ++ " of "
        ++ String.fromInt progress.stories
        ++ (if progress.stories == 1 then
                " story done"

            else
                " stories done"
           )


{-| Seconds as whole hours and minutes, such as "2 h 5 min".
-}
duration : Int -> String
duration seconds =
    let
        hours : Int
        hours =
            seconds // 3600

        minutes : Int
        minutes =
            modBy 60 (seconds // 60)
    in
    if hours == 0 then
        String.fromInt minutes ++ " min"

    else if minutes == 0 then
        String.fromInt hours ++ " h"

    else
        String.fromInt hours ++ " h " ++ String.fromInt minutes ++ " min"
