module Work.Progress exposing (line, shown)

{-| What a unit's progress says on the Work section. Every function here is
pure.
-}

import Connection.Connection as Connection
import State.Snapshot as Snapshot
import Time


{-| The progress to draw for a unit: Nothing when its record has none, and for
a landed unit.
-}
shown : Snapshot.Unit -> Maybe Snapshot.Progress
shown unit =
    if unit.standing == "landed" then
        Nothing

    else
        unit.progress


{-| The unit's progress in words, its times counted to the time of the last
snapshot reply, ending with when it should be ready to land, the work left or
why there is neither. With no reply yet, the times are as the record has them
and that ending is left out.
-}
line : Connection.State -> Snapshot.Unit -> Snapshot.Progress -> String
line connection unit progress =
    let
        now : Maybe Time.Posix
        now =
            Connection.repliedAt connection

        current : Time.Posix
        current =
            Maybe.withDefault progress.timedTo now

        waited : Int
        waited =
            waitedBy current unit progress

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
    , Just (duration (workedBy current unit progress) ++ " worked")
    , waiting
    , now
        |> Maybe.andThen (\time -> estimate time unit progress)
        |> Maybe.map (estimateWords connection)
    ]
        |> List.filterMap identity
        |> String.join " · "


{-| The seconds worked by that time: those of the record, and those since then
while the unit is working and not stopped.
-}
workedBy : Time.Posix -> Snapshot.Unit -> Snapshot.Progress -> Int
workedBy time unit progress =
    if unit.standing == "working" && not unit.stopped then
        progress.worked + secondsSinceRecord time progress

    else
        progress.worked


{-| The seconds waited on the owner by that time: those of the record, and those
since then while the unit is blocked on the owner.
-}
waitedBy : Time.Posix -> Snapshot.Unit -> Snapshot.Progress -> Int
waitedBy time unit progress =
    -- A session that is gone still waits on the owner's answer.
    if unit.standing == "blocked" && unit.waitingOn == "human" then
        progress.waited + secondsSinceRecord time progress

    else
        progress.waited


secondsSinceRecord : Time.Posix -> Snapshot.Progress -> Int
secondsSinceRecord time progress =
    max 0 (Time.posixToMillis time - Time.posixToMillis progress.timedTo) // 1000


{-| What can be said about when a unit will be ready to land. WorkLeft holds
seconds; its ends and those of ReadyBetween are rounded to 5 minutes.
-}
type Estimate
    = NoStoryDone
    | NoStoryTimedYet
    | NoStoryTimed
    | Stopped
    | ReviewRunsLong
    | WorkLeft Int Int
    | ReadyBetween Time.Posix Time.Posix


{-| The estimate at that time, at the pace of the unit's finished stories;
Nothing for a done unit.
-}
estimate : Time.Posix -> Snapshot.Unit -> Snapshot.Progress -> Maybe Estimate
estimate time unit progress =
    if unit.standing == "done" then
        Nothing

    else
        case ( List.minimum progress.storyTimes, List.maximum progress.storyTimes ) of
            ( Just fastest, Just slowest ) ->
                if unit.standing == "working" && unit.stopped then
                    Just Stopped

                else
                    Just (estimateFromPace time unit progress fastest slowest)

            _ ->
                Just (whyUntimed progress)


whyUntimed : Snapshot.Progress -> Estimate
whyUntimed progress =
    if progress.storiesDone == 0 then
        NoStoryDone

    else if progress.storiesDone < progress.stories then
        NoStoryTimedYet

    else
        NoStoryTimed


{-| The estimate from the times of the fastest and slowest finished stories.
-}
estimateFromPace : Time.Posix -> Snapshot.Unit -> Snapshot.Progress -> Int -> Int -> Estimate
estimateFromPace time unit progress fastest slowest =
    let
        -- The time in the story at hand, which is the feature review once
        -- every story is done.
        spent : Int
        spent =
            max 0 (workedBy time unit progress - List.sum progress.storyTimes)

        -- The stories not done, less the one at hand, plus the feature review.
        left : Int
        left =
            progress.stories - progress.storiesDone

        near : Int
        near =
            max 0 (fastest - spent) + left * fastest

        -- At least one and a half times near, rounded up to a whole second.
        far : Int
        far =
            max (max 0 (slowest - spent) + left * slowest) ((near * 3 + 1) // 2)
    in
    if far == 0 then
        ReviewRunsLong

    else if unit.standing == "blocked" then
        WorkLeft (roundedDown 300 near) (roundedUp 300 far)

    else
        ReadyBetween
            (Time.millisToPosix (roundedDown 300000 (Time.posixToMillis time + near * 1000)))
            (Time.millisToPosix (roundedUp 300000 (Time.posixToMillis time + far * 1000)))


{-| The largest multiple of step that is not above n.
-}
roundedDown : Int -> Int -> Int
roundedDown step n =
    n // step * step


{-| The smallest multiple of step that is not below n.
-}
roundedUp : Int -> Int -> Int
roundedUp step n =
    ceiling (toFloat n / toFloat step) * step


estimateWords : Connection.State -> Estimate -> String
estimateWords connection given =
    let
        ifReviewIsShort : String
        ifReviewIsShort =
            ", if the feature review takes no longer than a story"
    in
    case given of
        NoStoryDone ->
            "no estimate until the first story is done"

        NoStoryTimedYet ->
            "no estimate until the next story is done"

        NoStoryTimed ->
            "no estimate: none of its stories was timed"

        Stopped ->
            "no estimate while it is stopped"

        ReviewRunsLong ->
            "no estimate: the feature review is taking longer than any of its stories"

        WorkLeft near far ->
            duration near ++ " to " ++ duration far ++ " of work left" ++ ifReviewIsShort

        ReadyBetween near far ->
            "ready to land about "
                ++ Connection.timeAhead connection near
                ++ " to "
                ++ Connection.timeAhead connection far
                ++ ifReviewIsShort


storiesDone : Snapshot.Progress -> String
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
