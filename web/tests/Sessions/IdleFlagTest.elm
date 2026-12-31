module Sessions.IdleFlagTest exposing (suite)

{-| The flag of a session that went idle with nothing on the docket, on its Work
line. Docket decides which session is flagged and sends idleSince; the page reads
the time in the page's zone.

A scheduler run that stays idle after its nudge is flagged on the run, and the
line says so in that flag's place.

-}

import Connection.SnapshotReads as SnapshotReads
import Expect exposing (Expectation)
import Fixtures exposing (emptyBoard)
import Html.Attributes
import Json.Decode as Decode
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Time


suite : Test
suite =
    describe "the flag of an idle session"
        [ flagged
        , zoned
        , stalled
        ]


flagged : Test
flagged =
    describe "is on the session's Work line, though it has no thread"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        loaded [ row.session ]
                            |> statusReads "idle since 10:42"
            )
            [ { name = "when its threads are sent or withdrawn", session = idle (Fixtures.session [ card Sent "c1", card Withdrawn "c2" ]) }
            , { name = "when it ended", session = ended (idle (Fixtures.session [])) }
            ]
        )


{-| Days are counted from 25 December 2026. An offset is what the page reads of
its clock, so a zone behind UTC may read as most of a day ahead, and one ahead
as most of a day behind.
-}
zoned : Test
zoned =
    describe "reads the time in the page's zone, with the day when that is not the day of the last reply"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        let
                            base : Snapshot.Session
                            base =
                                Fixtures.session []
                        in
                        apply
                            (Page.SnapshotReadsMsg (SnapshotReads.ClockRead row.offset)
                                :: TestPage.boardLoaded (boardOf 1 [ { base | idleSince = Just row.since } ])
                                :: (row.replied |> Maybe.map (SnapshotReads.ReplyTimed >> Page.SnapshotReadsMsg >> List.singleton) |> Maybe.withDefault [])
                                ++ [ Page.TabOpened "work" ]
                            )
                            TestPage.fresh
                            |> statusReads row.want
            )
            [ { name = "the same day, from its first minute to its last", offset = 0, since = at 0 0, replied = Just (at 23 59), want = "idle since 00:00" }
            , { name = "the day before, a minute ago", offset = 0, since = on -1 23 59, replied = Just (at 0 0), want = "idle since yesterday 23:59" }
            , { name = "the day before, nearly two days ago", offset = 0, since = on -1 0 0, replied = Just (at 23 59), want = "idle since yesterday 00:00" }
            , { name = "two days back", offset = 0, since = on -2 23 59, replied = Just (at 0 0), want = "idle since 23 Dec 23:59" }
            , { name = "a day of one digit", offset = 0, since = on -22 9 5, replied = Just (at 19 44), want = "idle since 3 Dec 09:05" }
            , { name = "the day before across the new year", offset = 0, since = on 6 21 17, replied = Just (on 7 19 44), want = "idle since yesterday 21:17" }
            , { name = "the same date a year before", offset = 0, since = on -365 10 42, replied = Just (at 19 44), want = "idle since 25 Dec 10:42" }
            , { name = "a zone ahead of UTC, where both times are on the 25th", offset = 120, since = on -1 23 30, replied = Just (at 8 0), want = "idle since 01:30" }
            , { name = "a zone ahead of UTC read as behind, two days back there", offset = -1320, since = on -3 23 30, replied = Just (at 8 0), want = "idle since 23 Dec 01:30" }
            , { name = "a zone behind UTC, where the idle time is the day before", offset = -300, since = at 2 0, replied = Just (at 15 0), want = "idle since yesterday 21:00" }
            , { name = "a zone behind UTC read as ahead, three days back there", offset = 1140, since = on -2 2 0, replied = Just (at 15 0), want = "idle since 22 Dec 21:00" }
            , { name = "a zone ahead of UTC, on the next day there, padded", offset = 60, since = at 23 5, replied = Just (at 23 30), want = "idle since 00:05" }
            , { name = "with the date until a reply is timed, on the same day", offset = 0, since = at 10 42, replied = Nothing, want = "idle since 25 Dec 10:42" }
            ]
        )



-- A RUN STALLED AFTER ITS NUDGE


stalled : Test
stalled =
    describe "of a scheduled session whose run is idle after its nudge"
        [ stalledTimes
        , test "keeps the messages, Remove, the project's header and the tab count of an idle session" <|
            \_ ->
                let
                    base : Snapshot.Session
                    base =
                        scheduled
                in
                loadedBoard (runsBoard 1 [ stalledRun "al-e" ] [] [ { base | lastPrompt = Just "Fix the footer" } ])
                    |> Expect.all
                        [ statusReads "stalled: idle since 11:02 after a nudge"
                        , viewing >> Query.find [ dataPiece "work-session" ] >> Query.find [ dataPart "status" ] >> Query.has [ marked ]
                        , viewing >> Query.find [ dataPiece "work-session" ] >> Query.hasNot [ Selector.text "idle since 10:42" ]
                        , viewing >> Query.find [ dataPiece "work-session" ] >> Query.find [ dataPart "last-prompt" ] >> Query.has [ Selector.text "Fix the footer" ]
                        , viewing >> Query.find [ dataPiece "work-session" ] >> Query.has [ dataPart "remove" ]
                        , viewing >> Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "header" ] >> Query.has [ Selector.attribute (Html.Attributes.attribute "data-blocked" "true") ]
                        , viewing >> Query.find [ dataPiece "tabs" ] >> Query.has [ Selector.exactText "Work (1 idle)" ]
                        ]
        , test "stands right after the status of a session waiting in its terminal, both shown and marked" <|
            \_ ->
                loadedBoard (runsBoard 1 [ stalledRun "al-e" ] [ waitingInTerminal ] [ scheduled ])
                    |> viewing
                    |> Query.find [ dataPiece "work-session" ]
                    |> Query.find [ Selector.class "session-line" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 1 >> Query.has [ dataPart "status", marked, Selector.exactText "waiting: permission prompt" ]
                        , Query.index 2 >> Query.has [ marked, Selector.exactText "stalled: idle since 11:02 after a nudge" ]
                        ]
        , describe "leaves the line as it is without a flag of its own"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            loadedBoard (runsBoard 1 row.runs row.running [ row.session ])
                                |> Expect.all
                                    [ statusReads row.want
                                    , viewing >> Query.find [ dataPiece "work-session" ] >> Query.hasNot [ Selector.text "stalled:" ]
                                    ]
                )
                [ { name = "when its run has no flag", runs = [ unflaggedRun "al-e" ], running = [], session = scheduled, want = "idle since 10:42" }
                , { name = "when the flagged run is another bead's", runs = [ stalledRun "al-x", unflaggedRun "al-e" ], running = [], session = scheduled, want = "idle since 10:42" }
                , { name = "when it is not idle, as a replaced session of the same bead", runs = [ stalledRun "al-e" ], running = [ Fixtures.running "s1" ], session = replacedScheduled, want = "idle" }
                , { name = "when it waits in its terminal and its run has no flag", runs = [ unflaggedRun "al-e" ], running = [ waitingInTerminal ], session = scheduled, want = "waiting: permission prompt" }
                ]
            )
        , test "is shown when a whole reply differs from the page's board in the flag alone" <|
            \_ ->
                loadedBoard (runsBoard 1 [ unflaggedRun "al-e" ] [] [ scheduled ])
                    |> apply [ TestPage.boardLoaded (runsBoard 1 [ stalledRun "al-e" ] [] [ scheduled ]) ]
                    |> statusReads "stalled: idle since 11:02 after a nudge"
        , test "gives way to idle since after a changes reply without the flag" <|
            \_ ->
                let
                    flaggedPage : Page.Model
                    flaggedPage =
                        loadedBoard (runsBoard 1 [ stalledRun "al-e" ] [] [ scheduled ])
                in
                flaggedPage
                    |> Expect.all
                        [ statusReads "stalled: idle since 11:02 after a nudge"
                        , apply [ TestPage.boardChanged (runsBoard 2 [ unflaggedRun "al-e" ] [] []) ]
                            >> statusReads "idle since 10:42"
                        ]
        ]


{-| The flag's own time, with its day and in the page's zone as "idle since" has
them.
-}
stalledTimes : Test
stalledTimes =
    describe "says since when by the flag's time, with the day and zone of idle since"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        apply
                            [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead row.offset)
                            , TestPage.boardLoaded (runsBoard 1 (decodedRuns row.at) [] [ scheduled ])
                            , Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed row.replied)
                            , Page.TabOpened "work"
                            ]
                            TestPage.fresh
                            |> statusReads row.want
            )
            [ { name = "the same day, without its seconds", offset = 0, at = "2026-12-25T11:02:59Z", replied = at 19 44, want = "stalled: idle since 11:02 after a nudge" }
            , { name = "the day before", offset = 0, at = "2026-12-24T23:59:00Z", replied = at 0 0, want = "stalled: idle since yesterday 23:59 after a nudge" }
            , { name = "two days back", offset = 0, at = "2026-12-23T23:59:00Z", replied = at 0 0, want = "stalled: idle since 23 Dec 23:59 after a nudge" }
            , { name = "a zone ahead of UTC, on the next day there", offset = 120, at = "2026-12-24T23:30:00Z", replied = at 8 0, want = "stalled: idle since 01:30 after a nudge" }
            , { name = "a zone behind UTC, on the day before there", offset = -300, at = "2026-12-25T02:00:00Z", replied = at 15 0, want = "stalled: idle since yesterday 21:00 after a nudge" }
            , { name = "the same day in January", offset = 0, at = "2026-01-05T11:02:00Z", replied = on -354 14 30, want = "stalled: idle since 11:02 after a nudge" }
            , { name = "the same day in February", offset = 0, at = "2026-02-05T11:02:00Z", replied = on -323 14 30, want = "stalled: idle since 11:02 after a nudge" }
            ]
        )


{-| The runs as the page reads them from docket's snapshot: al-e's, flagged idle
after its nudge since that time. None if the snapshot cannot be read.
-}
decodedRuns : String -> List Snapshot.Run
decodedRuns since =
    Decode.decodeString Snapshot.decoder
        ("{\"seq\":1,\"sessions\":[],\"scheduler\":{\"on\":true,\"runs\":[{\"epic\":\"al-e\",\"flag\":{\"kind\":\"idle after nudge\",\"at\":\"" ++ since ++ "\"}}]}}")
        |> Result.map .schedulerRuns
        |> Result.withDefault []


{-| s1, idle since 10:42 UTC, started by the scheduler for al-e.
-}
scheduled : Snapshot.Session
scheduled =
    let
        base : Snapshot.Session
        base =
            idle (Fixtures.session [])
    in
    { base | scheduledFor = Just "al-e" }


replacedScheduled : Snapshot.Session
replacedScheduled =
    { scheduled | idleSince = Nothing, replacedBy = Just "s2" }


waitingInTerminal : Snapshot.Running
waitingInTerminal =
    let
        base : Snapshot.Running
        base =
            Fixtures.running "s1"
    in
    { base | status = "waiting", waitingFor = "permission prompt" }


{-| The bead's run, flagged idle after its nudge since 11:02 UTC on 25 December.
-}
stalledRun : String -> Snapshot.Run
stalledRun epic =
    let
        run : Snapshot.Run
        run =
            Fixtures.schedulerRun epic
    in
    { run | flag = Just (Snapshot.IdleAfterNudge (at 11 2)) }


unflaggedRun : String -> Snapshot.Run
unflaggedRun epic =
    Fixtures.schedulerRun epic


runsBoard : Int -> List Snapshot.Run -> List Snapshot.Running -> List Snapshot.Session -> Snapshot.Snapshot
runsBoard seq runs running sessions =
    let
        base : Snapshot.Snapshot
        base =
            boardOf seq sessions
    in
    { base | schedulerRuns = runs, running = running }


{-| The Work section as loaded, showing this snapshot.
-}
loadedBoard : Snapshot.Snapshot -> Page.Model
loadedBoard shown =
    apply [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0), TestPage.boardLoaded shown, Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (at 19 44)), Page.TabOpened "work" ] TestPage.fresh


marked : Selector
marked =
    Selector.attribute (Html.Attributes.attribute "data-marked" "true")



-- THE SNAPSHOT


{-| The session, idle since 10:42 UTC.
-}
idle : Snapshot.Session -> Snapshot.Session
idle session =
    { session | idleSince = Just (at 10 42) }


ended : Snapshot.Session -> Snapshot.Session
ended session =
    { session | ended = True }


card : Status -> String -> Snapshot.Card
card status cardId =
    let
        base : Snapshot.Card
        base =
            Fixtures.card
    in
    { base | id = cardId, status = status }


{-| That time of 2026-12-25, UTC.
-}
at : Int -> Int -> Time.Posix
at =
    on 0


{-| That time, UTC, so many days after 2026-12-25.
-}
on : Int -> Int -> Int -> Time.Posix
on day hour minute =
    Time.millisToPosix (1798156800000 + ((day * 24 + hour) * 60 + minute) * 60000)


boardOf : Int -> List Snapshot.Session -> Snapshot.Snapshot
boardOf seq sessions =
    { emptyBoard | seq = seq, sessions = sessions }



-- THE PAGE


{-| The Work section of the page in a zone at UTC, showing these sessions, last
replied to at 19:44 on 25 December.
-}
loaded : List Snapshot.Session -> Page.Model
loaded sessions =
    apply [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0), TestPage.boardLoaded (boardOf 1 sessions), Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (at 19 44)), Page.TabOpened "work" ] TestPage.fresh


statusReads : String -> Page.Model -> Expectation
statusReads words =
    viewing >> Query.find [ dataPiece "work-session" ] >> Query.find [ dataPart "status" ] >> Query.has [ Selector.exactText words ]
