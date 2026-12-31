module Work.SchedulerRunsTest exposing (suite)

{-| The scheduler's runs at the top of the Work section, driven through the
page: which are listed, in what order, what each line says, and when "No agents
at work" stands beside them.
-}

import Connection.SnapshotReads as SnapshotReads
import Expect
import Fixtures exposing (emptyBoard, emptyUnit)
import Page.Page as Page
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Time


suite : Test
suite =
    describe "the scheduler's runs on Work"
        [ test "are listed newest start first, above the projects" <|
            \_ ->
                loaded { emptyBoard | schedulerRuns = [ phone, fonts ], units = [ { emptyUnit | unit = "al-f", project = "/w/alpha", standing = "working" } ] }
                    |> Expect.all
                        [ linesAre [ "al-f Fonts: working, started 10:00", "al-e Phone app: ready to land, started 09:00" ]
                        , viewing
                            >> Query.find [ Selector.id "work" ]
                            >> Query.children []
                            >> Expect.all
                                [ Query.index 1 >> Query.has [ dataPiece "scheduler-runs" ]
                                , Query.index 2 >> Query.has [ dataPiece "work-project" ]
                                ]
                        , noAgents 0
                        ]
        , test "started in the same second list the later one first" <|
            \_ ->
                loaded { emptyBoard | schedulerRuns = [ { phone | startedAt = fonts.startedAt }, fonts ] }
                    |> linesAre [ "al-f Fonts: working, started 10:00", "al-e Phone app: ready to land, started 10:00" ]
        , describe "each say in one line"
            (List.map
                (\row -> test row.name <| \_ -> loaded { emptyBoard | schedulerRuns = [ row.run ] } |> linesAre [ row.want ])
                [ { name = "why one ended"
                  , run = { phone | standing = "ended", flag = Just (Snapshot.Ended "tab gone") }
                  , want = "al-e Phone app: ended: tab gone, started 09:00"
                  }
                , { name = "that one ended when no why is known"
                  , run = { phone | standing = "ended", flag = Just (Snapshot.Ended "") }
                  , want = "al-e Phone app: ended, started 09:00"
                  }
                , { name = "the weekday and date of a start before today"
                  , run = { phone | startedAt = Just (at -1 9 0) }
                  , want = "al-e Phone app: ready to land, started Tue 7 Jan 09:00"
                  }
                ]
            )
        , describe "mark after the start that one is stalled"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            loaded { emptyBoard | schedulerRuns = [ { fonts | flag = Just row.flag } ] }
                                |> viewing
                                |> Query.find [ dataPart "run" ]
                                |> Expect.all
                                    [ Query.has [ Selector.exactText "al-f Fonts: working, started 10:00; " ]
                                    , Query.find [ dataPart "flag" ] >> Query.has [ Selector.exactText row.want ]
                                    ]
                )
                [ { name = "idle after its nudge", flag = Snapshot.IdleAfterNudge (at 0 10 20), want = "stalled: idle since 10:20 after a nudge" }
                , { name = "its dispatcher stopped after a resume", flag = Snapshot.StoppedAfterResume (at 0 10 20), want = "stalled: dispatcher stopped, resumed at 10:20" }
                ]
            )
        , test "say their times in the page's zone" <|
            \_ ->
                loadedIn 120 (at 0 12 0) { emptyBoard | schedulerRuns = [ { phone | startedAt = Just (at -1 23 30) } ] }
                    |> linesAre [ "al-e Phone app: ready to land, started 01:30" ]
        , test "are listed for 7 days from their start by the time of the last reply" <|
            \_ ->
                loadedIn 0
                    (at 0 9 0)
                    { emptyBoard
                        | schedulerRuns =
                            [ { fonts | startedAt = Just (Time.millisToPosix (Time.posixToMillis (at -7 9 0) - 1000)) }
                            , { phone | startedAt = Just (at -7 9 0) }
                            ]
                    }
                    |> linesAre [ "al-e Phone app: ready to land, started Wed 1 Jan 09:00" ]
        , test "are listed with the scheduler off" <|
            \_ ->
                loaded { emptyBoard | schedulerOn = False, schedulerRuns = [ fonts ] }
                    |> linesAre [ "al-f Fonts: working, started 10:00" ]
        , test "have no list when there is none" <|
            \_ ->
                loaded emptyBoard
                    |> Expect.all
                        [ viewing >> Query.findAll [ dataPiece "scheduler-runs" ] >> Query.count (Expect.equal 0)
                        , noAgents 1
                        ]
        , describe "with no units and no sessions stand"
            (List.map
                (\row ->
                    test (row.standing ++ row.beside) <|
                        \_ ->
                            loaded { emptyBoard | schedulerRuns = [ { phone | standing = row.standing } ] }
                                |> Expect.all
                                    [ linesAre [ "al-e Phone app: " ++ row.standing ++ ", started 09:00" ]
                                    , noAgents row.count
                                    ]
                )
                [ { standing = "starting", beside = " alone", count = 0 }
                , { standing = "working", beside = " alone", count = 0 }
                , { standing = "blocked", beside = " alone", count = 0 }
                , { standing = "writing stories", beside = " alone", count = 0 }
                , { standing = "ready to land", beside = " beside \"No agents at work\"", count = 1 }
                , { standing = "landed", beside = " beside \"No agents at work\"", count = 1 }
                , { standing = "stories written", beside = " beside \"No agents at work\"", count = 1 }
                , { standing = "ended", beside = " beside \"No agents at work\"", count = 1 }
                ]
            )
        , test "leave \"No agents at work\" out while a session runs" <|
            \_ ->
                loaded { emptyBoard | schedulerRuns = [ { phone | standing = "landed" } ], running = [ Fixtures.running "s1" ] }
                    |> noAgents 0
        ]


{-| al-e, started at 09:00 on the day of the last reply.
-}
phone : Snapshot.Run
phone =
    { epic = "al-e", title = "Phone app", startedAt = Just (at 0 9 0), standing = "ready to land", flag = Nothing }


fonts : Snapshot.Run
fonts =
    { epic = "al-f", title = "Fonts", startedAt = Just (at 0 10 0), standing = "working", flag = Nothing }


{-| That time in UTC so many days from 8 January 2020, a Wednesday.
-}
at : Int -> Int -> Int -> Time.Posix
at days hour minute =
    Time.millisToPosix (1578441600000 + ((days * 24 + hour) * 60 + minute) * 60000)


{-| The Work section with this board, last replied to at 14:00 in UTC.
-}
loaded : Snapshot.Snapshot -> Page.Model
loaded =
    loadedIn 0 (at 0 14 0)


loadedIn : Int -> Time.Posix -> Snapshot.Snapshot -> Page.Model
loadedIn offset replied board =
    apply
        [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead offset)
        , TestPage.boardLoaded board
        , Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed replied)
        , Page.TabOpened "work"
        ]
        TestPage.fresh


linesAre : List String -> Page.Model -> Expect.Expectation
linesAre wanted model =
    viewing model
        |> Query.findAll [ dataPart "run" ]
        |> Expect.all
            (Query.count (Expect.equal (List.length wanted))
                :: List.indexedMap (\index words -> Query.index index >> Query.has [ Selector.exactText words ]) wanted
            )


noAgents : Int -> Page.Model -> Expect.Expectation
noAgents count =
    viewing >> Query.findAll [ Selector.exactText "No agents at work" ] >> Query.count (Expect.equal count)
