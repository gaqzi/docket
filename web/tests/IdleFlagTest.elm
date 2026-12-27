module IdleFlagTest exposing (suite)

{-| The flag of a session that went idle with nothing on the docket, on its Work
line. Docket decides which session is flagged and sends idleSince; the page reads
the time in the page's zone.

A scheduler run that stays idle after its nudge is flagged on the run, and the
line says so in that flag's place.

-}

import Board exposing (Status(..))
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Main
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
import Time


suite : Test
suite =
    describe "the flag of an idle session"
        [ flagged
        , zoned
        , stuck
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
                            base : Board.Session
                            base =
                                Fixtures.session []
                        in
                        apply
                            (Main.ClockRead row.offset
                                :: Main.BoardLoaded Nothing (Ok (boardOf 1 [ { base | idleSince = Just row.since } ]))
                                :: (row.replied |> Maybe.map (Main.ReplyTimed >> List.singleton) |> Maybe.withDefault [])
                                ++ [ Main.TabOpened "work" ]
                            )
                            Fixtures.fresh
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



-- A RUN STUCK AFTER ITS NUDGE


stuck : Test
stuck =
    describe "of a scheduled session whose run is idle after its nudge"
        [ stuckTimes
        , test "keeps the messages, Remove, the project's header and the tab count of an idle session" <|
            \_ ->
                let
                    base : Board.Session
                    base =
                        scheduled
                in
                loadedBoard (runsBoard 1 [ stuckRun "al-e" ] [] [ { base | lastPrompt = Just "Fix the footer" } ])
                    |> Expect.all
                        [ statusReads "stuck: idle since 11:02 after a nudge"
                        , view >> Query.find [ dataPiece "work-session" ] >> Query.find [ dataPart "status" ] >> Query.has [ marked ]
                        , view >> Query.find [ dataPiece "work-session" ] >> Query.hasNot [ Selector.text "idle since 10:42" ]
                        , view >> Query.find [ dataPiece "work-session" ] >> Query.find [ dataPart "last-prompt" ] >> Query.has [ Selector.text "Fix the footer" ]
                        , view >> Query.find [ dataPiece "work-session" ] >> Query.has [ dataPart "remove" ]
                        , view >> Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "header" ] >> Query.has [ Selector.attribute (Html.Attributes.attribute "data-blocked" "true") ]
                        , view >> Query.find [ dataPiece "tabs" ] >> Query.has [ Selector.exactText "Work (1 idle)" ]
                        ]
        , test "stands right after the status of a session waiting in its terminal, both shown and marked" <|
            \_ ->
                loadedBoard (runsBoard 1 [ stuckRun "al-e" ] [ waitingInTerminal ] [ scheduled ])
                    |> view
                    |> Query.find [ dataPiece "work-session" ]
                    |> Query.find [ Selector.class "session-line" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 1 >> Query.has [ dataPart "status", marked, Selector.exactText "waiting: permission prompt" ]
                        , Query.index 2 >> Query.has [ marked, Selector.exactText "stuck: idle since 11:02 after a nudge" ]
                        ]
        , describe "leaves the line as it is without a flag of its own"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            loadedBoard (runsBoard 1 row.runs row.running [ row.session ])
                                |> Expect.all
                                    [ statusReads row.want
                                    , view >> Query.find [ dataPiece "work-session" ] >> Query.hasNot [ Selector.text "stuck:" ]
                                    ]
                )
                [ { name = "when its run has no flag", runs = [ unflaggedRun "al-e" ], running = [], session = scheduled, want = "idle since 10:42" }
                , { name = "when the flagged run is another bead's", runs = [ stuckRun "al-x", unflaggedRun "al-e" ], running = [], session = scheduled, want = "idle since 10:42" }
                , { name = "when it is not idle, as a replaced session of the same bead", runs = [ stuckRun "al-e" ], running = [ Fixtures.running "s1" ], session = replacedScheduled, want = "idle" }
                , { name = "when it waits in its terminal and its run has no flag", runs = [ unflaggedRun "al-e" ], running = [ waitingInTerminal ], session = scheduled, want = "waiting: permission prompt" }
                ]
            )
        , test "is shown when a whole reply differs from the page's board in the flag alone" <|
            \_ ->
                loadedBoard (runsBoard 1 [ unflaggedRun "al-e" ] [] [ scheduled ])
                    |> apply [ Main.BoardLoaded Nothing (Ok (runsBoard 1 [ stuckRun "al-e" ] [] [ scheduled ])) ]
                    |> statusReads "stuck: idle since 11:02 after a nudge"
        , test "gives way to idle since after a changes reply without the flag" <|
            \_ ->
                let
                    flaggedPage : Main.Model
                    flaggedPage =
                        loadedBoard (runsBoard 1 [ stuckRun "al-e" ] [] [ scheduled ])
                in
                flaggedPage
                    |> Expect.all
                        [ statusReads "stuck: idle since 11:02 after a nudge"
                        , apply [ Main.BoardChanged Nothing (runsBoard 2 [ unflaggedRun "al-e" ] [] []) ]
                            >> statusReads "idle since 10:42"
                        ]
        ]


{-| The flag's own time, with its day and in the page's zone as "idle since" has
them.
-}
stuckTimes : Test
stuckTimes =
    describe "says since when by the flag's time, with the day and zone of idle since"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        apply
                            [ Main.ClockRead row.offset
                            , Main.BoardLoaded Nothing (Ok (runsBoard 1 (decodedRuns row.at) [] [ scheduled ]))
                            , Main.ReplyTimed row.replied
                            , Main.TabOpened "work"
                            ]
                            Fixtures.fresh
                            |> statusReads row.want
            )
            [ { name = "the same day, without its seconds", offset = 0, at = "2026-12-25T11:02:59Z", replied = at 19 44, want = "stuck: idle since 11:02 after a nudge" }
            , { name = "the day before", offset = 0, at = "2026-12-24T23:59:00Z", replied = at 0 0, want = "stuck: idle since yesterday 23:59 after a nudge" }
            , { name = "two days back", offset = 0, at = "2026-12-23T23:59:00Z", replied = at 0 0, want = "stuck: idle since 23 Dec 23:59 after a nudge" }
            , { name = "a zone ahead of UTC, on the next day there", offset = 120, at = "2026-12-24T23:30:00Z", replied = at 8 0, want = "stuck: idle since 01:30 after a nudge" }
            , { name = "a zone behind UTC, on the day before there", offset = -300, at = "2026-12-25T02:00:00Z", replied = at 15 0, want = "stuck: idle since yesterday 21:00 after a nudge" }
            , { name = "the same day in January", offset = 0, at = "2026-01-05T11:02:00Z", replied = on -354 14 30, want = "stuck: idle since 11:02 after a nudge" }
            , { name = "the same day in February", offset = 0, at = "2026-02-05T11:02:00Z", replied = on -323 14 30, want = "stuck: idle since 11:02 after a nudge" }
            ]
        )


{-| The runs as the page reads them from docket's board: al-e's, flagged idle
after its nudge since that time. None if the board cannot be read.
-}
decodedRuns : String -> List Board.Run
decodedRuns since =
    Decode.decodeString Board.decoder
        ("{\"seq\":1,\"sessions\":[],\"scheduler\":{\"on\":true,\"runs\":[{\"epic\":\"al-e\",\"flag\":{\"kind\":\"idle after nudge\",\"at\":\"" ++ since ++ "\"}}]}}")
        |> Result.map .schedulerRuns
        |> Result.withDefault []


{-| s1, idle since 10:42 UTC, started by the scheduler for al-e.
-}
scheduled : Board.Session
scheduled =
    let
        base : Board.Session
        base =
            idle (Fixtures.session [])
    in
    { base | scheduledFor = Just "al-e" }


replacedScheduled : Board.Session
replacedScheduled =
    { scheduled | idleSince = Nothing, replacedBy = Just "s2" }


waitingInTerminal : Board.Running
waitingInTerminal =
    let
        base : Board.Running
        base =
            Fixtures.running "s1"
    in
    { base | status = "waiting", waitingFor = "permission prompt" }


{-| The bead's run, flagged idle after its nudge since 11:02 UTC on 25 December.
-}
stuckRun : String -> Board.Run
stuckRun epic =
    { epic = epic, stuckAt = Just (at 11 2) }


unflaggedRun : String -> Board.Run
unflaggedRun epic =
    { epic = epic, stuckAt = Nothing }


runsBoard : Int -> List Board.Run -> List Board.Running -> List Board.Session -> Board.Board
runsBoard seq runs running sessions =
    let
        base : Board.Board
        base =
            boardOf seq sessions
    in
    { base | schedulerRuns = runs, running = running }


{-| The Work tab as loaded, showing this board.
-}
loadedBoard : Board.Board -> Main.Model
loadedBoard shown =
    apply [ Main.ClockRead 0, Main.BoardLoaded Nothing (Ok shown), Main.ReplyTimed (at 19 44), Main.TabOpened "work" ] Fixtures.fresh


marked : Selector
marked =
    Selector.attribute (Html.Attributes.attribute "data-marked" "true")



-- THE BOARD


{-| The session, idle since 10:42 UTC.
-}
idle : Board.Session -> Board.Session
idle session =
    { session | idleSince = Just (at 10 42) }


ended : Board.Session -> Board.Session
ended session =
    { session | ended = True }


card : Status -> String -> Board.Card
card status cardId =
    let
        base : Board.Card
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


boardOf : Int -> List Board.Session -> Board.Board
boardOf seq sessions =
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [], sessions = sessions }



-- THE PAGE


{-| The Work tab of the page in a zone at UTC, showing these sessions, last
replied to at 19:44 on 25 December.
-}
loaded : List Board.Session -> Main.Model
loaded sessions =
    apply [ Main.ClockRead 0, Main.BoardLoaded Nothing (Ok (boardOf 1 sessions)), Main.ReplyTimed (at 19 44), Main.TabOpened "work" ] Fixtures.fresh


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


view : Main.Model -> Query.Single Main.Msg
view =
    Main.view >> Query.fromHtml


statusReads : String -> Main.Model -> Expectation
statusReads words =
    view >> Query.find [ dataPiece "work-session" ] >> Query.find [ dataPart "status" ] >> Query.has [ Selector.exactText words ]


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)
