module Work.SchedulerRuns exposing (anyUnderWay, listed, stalledWords, view)

{-| The scheduler's runs at the top of the Work section: which are listed, in
what order, and what the line of each says.
-}

import Connection.Connection as Connection
import Html exposing (Html, li, span, text, ul)
import Html.Attributes exposing (attribute)
import State.Snapshot as Snapshot exposing (RunFlag(..))
import Time


{-| How long after its start a run is listed, in milliseconds: 7 days.
-}
listedFor : Int
listedFor =
    7 * 24 * 60 * 60 * 1000


{-| The runs to list, newest start first: those started at most 7 days before
the last timed reply, and all until a reply is timed. A run with no start, as a
page saved it once, is left out.
-}
listed : Connection.State -> List Snapshot.Run -> List Snapshot.Run
listed connection runs =
    let
        isRecent : Time.Posix -> Bool
        isRecent startedAt =
            case Connection.repliedAt connection of
                Just now ->
                    Time.posixToMillis now - Time.posixToMillis startedAt <= listedFor

                Nothing ->
                    True
    in
    -- Docket lists them in the order they started, so that of two in the same
    -- second the later is first.
    List.reverse runs
        |> List.filterMap (\run -> Maybe.map (\at -> ( Time.posixToMillis at, isRecent at, run )) run.startedAt)
        |> List.filter (\( _, recent, _ ) -> recent)
        |> List.sortBy (\( at, _, _ ) -> negate at)
        |> List.map (\( _, _, run ) -> run)


{-| Whether a run is starting, writing stories, working or blocked.
-}
anyUnderWay : List Snapshot.Run -> Bool
anyUnderWay =
    List.any (\run -> List.member run.standing [ "starting", "writing stories", "working", "blocked" ])


{-| The list of these runs, nothing with none.
-}
view : Connection.State -> List Snapshot.Run -> Html msg
view connection runs =
    if List.isEmpty runs then
        text ""

    else
        ul
            [ attribute "data-piece" "scheduler-runs"
            , attribute "data-state" "default"
            , attribute "aria-label" "Runs of the scheduler"
            ]
            (List.map (viewRun connection) runs)


{-| "<id> <title>: <standing>, started <time>", with why it ended, and the flag
of a run that is stalled.
-}
viewRun : Connection.State -> Snapshot.Run -> Html msg
viewRun connection run =
    let
        ( standing, stalled ) =
            case run.flag of
                Just (Ended why) ->
                    ( String.join ": " (List.filter ((/=) "") [ "ended", why ]), Nothing )

                Just (IdleAfterNudge at) ->
                    ( run.standing, Just (stalledWords connection at) )

                Just (StoppedAfterResume at) ->
                    ( run.standing, Just ("stalled: dispatcher stopped, resumed at " ++ Connection.timeOrDate connection at) )

                Nothing ->
                    ( run.standing, Nothing )

        started : String
        started =
            run.startedAt
                |> Maybe.map (\at -> ", started " ++ Connection.timeOrWeekday connection at)
                |> Maybe.withDefault ""

        line : String
        line =
            run.epic ++ " " ++ run.title ++ ": " ++ standing ++ started
    in
    li [ attribute "data-part" "run" ]
        (case stalled of
            Just words ->
                [ text (line ++ "; "), span [ attribute "data-part" "flag" ] [ text words ] ]

            Nothing ->
                [ text line ]
        )


{-| What the page says of a run idle after its nudge since that instant.
-}
stalledWords : Connection.State -> Time.Posix -> String
stalledWords connection at =
    "stalled: idle since " ++ Connection.timeSince connection at ++ " after a nudge"
