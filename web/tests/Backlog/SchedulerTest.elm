module Backlog.SchedulerTest exposing (suite)

{-| The scheduler's switch on the Backlog section, driven through the page:
where it stands, what a press shows and sends, and what docket then says of it.
-}

import Backlog.BacklogSection as BacklogSection
import Connection.Requests as Requests
import Expect exposing (Expectation)
import Fixtures exposing (emptyBacklog, emptyProject)
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import State.Changes.SavedChanges as SavedChanges
import State.Snapshot as Snapshot
import State.Snapshot.Backlog as Backlog
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.Threads as Threads


suite : Test
suite =
    describe "the scheduler's switch"
        [ describe "stands on the Backlog tab once the page has a board"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply row.msgs TestPage.fresh
                                |> viewing
                                |> Query.findAll [ dataPiece "scheduler" ]
                                |> Query.count (Expect.equal row.count)
                )
                [ { name = "is there on an empty log's board", msgs = [ Page.TabOpened "backlog", TestPage.boardLoaded (boardOf 0 False) ], count = 1 }
                , { name = "is not there before a board, though the backlog is listed", msgs = [ Page.TabOpened "backlog", listed ], count = 0 }
                , { name = "is not there on Threads", msgs = [ board 1 False, listed ], count = 0 }
                , { name = "is not there on Work", msgs = [ board 1 False, listed, Page.TabOpened "work" ], count = 0 }
                ]
            )
        , test "stands below the \"Start work on selected\" button and above the projects" <|
            \_ ->
                apply [ board 1 False, Page.TabOpened "backlog", listed ] TestPage.fresh
                    |> viewing
                    |> Query.children []
                    |> Expect.all
                        [ Query.index -3 >> Query.has [ Selector.id "start-selected" ]
                        , Query.index -2 >> Query.has [ dataPiece "scheduler" ]
                        , Query.index -1 >> Query.has [ dataPiece "backlog-project" ]
                        ]
        , test "is the first thing on the tab when no project is listed" <|
            \_ ->
                apply [ board 1 False, Page.TabOpened "backlog" ] TestPage.fresh
                    |> viewing
                    |> Expect.all
                        [ Query.children [] >> Query.index -1 >> Query.has [ dataPiece "scheduler" ]
                        , Query.findAll [ Selector.id "start-selected" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ Selector.tag "input" ] >> Query.count (Expect.equal 0)
                        ]
        , describe "says whether the scheduler is on, and its one button asks for the other"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply [ board 1 row.on, Page.TabOpened "backlog" ] TestPage.fresh
                                |> Expect.all
                                    [ switchShows { on = row.on, unsent = False, refused = Nothing }
                                    , viewing
                                        >> Query.find [ dataPiece "scheduler" ]
                                        >> Query.find [ Selector.tag "button" ]
                                        >> Event.simulate Event.click
                                        >> Event.expect (Page.SchedulerPressed (not row.on))
                                    ]
                )
                [ { name = "while it is off", on = False }
                , { name = "while it is on", on = True }
                ]
            )
        , describe "says which bead is next only while the scheduler is on"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                shown : Snapshot.Snapshot
                                shown =
                                    boardOf 1 row.on
                            in
                            apply ([ TestPage.boardLoaded { shown | schedulerNext = row.next }, Page.TabOpened "backlog" ] ++ row.msgs) TestPage.fresh
                                |> viewing
                                |> Expect.all
                                    [ Query.find [ dataPiece "scheduler" ]
                                        >> Query.findAll [ Selector.exactText "Next: al-g Icons" ]
                                        >> Query.count (Expect.equal row.count)
                                    , Query.findAll [ dataPiece "scheduler-runs" ] >> Query.count (Expect.equal 0)
                                    ]
                )
                [ { name = "beside the switch while on", on = True, next = Just icons, msgs = [], count = 1 }
                , { name = "not when nothing is next", on = True, next = Nothing, msgs = [], count = 0 }
                , { name = "not while off", on = False, next = Just icons, msgs = [], count = 0 }
                , { name = "not once you switch it off, before docket has taken that", on = True, next = Just icons, msgs = [ Page.SchedulerPressed False ], count = 0 }
                ]
            )
        , test "the next bead shows when it alone is new on the board" <|
            \_ ->
                let
                    shown : Snapshot.Snapshot
                    shown =
                        boardOf 1 True
                in
                apply [ board 1 True, Page.TabOpened "backlog", TestPage.boardLoaded { shown | schedulerNext = Just icons } ] TestPage.fresh
                    |> viewing
                    |> Query.find [ dataPiece "scheduler" ]
                    |> Query.has [ Selector.exactText "Next: al-g Icons" ]
        , describe "a press shows at once, marked, and is sent until docket takes it"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                before : Page.Model
                                before =
                                    apply [ board 1 (not row.on), Page.TabOpened "backlog" ] TestPage.fresh

                                pressed : Page.Model
                                pressed =
                                    apply [ Page.SchedulerPressed row.on ] before

                                taken : Page.Model
                                taken =
                                    apply [ landed 1 2 ] pressed
                            in
                            Expect.all
                                [ \_ -> Main.requestsFor before (Page.SchedulerPressed row.on) |> Expect.equal [ schedulerRequest "page-1" 1 row.on ]
                                , \_ -> switchShows { on = row.on, unsent = True, refused = Nothing } pressed
                                , \_ -> syncLine (Just "Sending 1 change…") pressed
                                , \_ -> Main.requestsFor (apply [ failed 1 ] pressed) Page.RetryTicked |> Expect.equal [ schedulerRequest "page-1" 1 row.on ]
                                , \_ -> switchShows { on = row.on, unsent = False, refused = Nothing } taken
                                , \_ -> syncLine Nothing taken
                                , \_ -> switchShows { on = row.on, unsent = False, refused = Nothing } (apply [ boardChanged 2 row.on ] taken)
                                , \_ -> switchShows { on = not row.on, unsent = False, refused = Nothing } (apply [ boardChanged 2 row.on, boardChanged 3 (not row.on) ] taken)
                                ]
                                ()
                )
                [ { name = "switching it on", on = True }
                , { name = "switching it off", on = False }
                ]
            )
        , test "a press not yet taken is shown over a board that does not show it" <|
            \_ ->
                apply [ board 1 False, Page.TabOpened "backlog", Page.SchedulerPressed True, boardChanged 2 False ] TestPage.fresh
                    |> switchShows { on = True, unsent = True, refused = Nothing }
        , test "of two presses the newer is shown, marked until both are taken, and is sent after the first" <|
            \_ ->
                let
                    twice : Page.Model
                    twice =
                        apply [ board 1 False, Page.TabOpened "backlog", Page.SchedulerPressed True, Page.SchedulerPressed False ] TestPage.fresh
                in
                twice
                    |> Expect.all
                        [ switchShows { on = False, unsent = True, refused = Nothing }
                        , \m -> Main.requestsFor m (landed 1 2) |> Expect.equal [ schedulerRequest "page-1" 2 False, Requests.boardRequest "page-1" 1 Nothing ]
                        , apply [ landed 1 2 ] >> switchShows { on = False, unsent = True, refused = Nothing }
                        ]
        , describe "another page's switch shows at the next board poll"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply [ board 1 False, Page.TabOpened "backlog", row.poll ] TestPage.fresh
                                |> switchShows { on = True, unsent = False, refused = Nothing }
                )
                [ { name = "in a changes reply", poll = boardChanged 2 True }
                , { name = "in a whole board at the page's seq", poll = board 1 True }
                ]
            )
        , describe "a press kept across a reload is shown as not yet sent and sent with its id"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            reloadAfter (Page.SchedulerPressed row.on) (apply [ board 1 (not row.on) ] TestPage.fresh)
                                |> Expect.all
                                    [ \m -> Main.requestsFor m Page.Started |> Expect.equal [ schedulerRequest "page-2" 1 row.on, Requests.boardRequest "page-2" 0 Nothing, Requests.backlogRequest "page-2" ]
                                    , apply [ board 1 (not row.on), Page.TabOpened "backlog" ] >> switchShows { on = row.on, unsent = True, refused = Nothing }
                                    ]
                )
                [ { name = "switching it on", on = True }
                , { name = "switching it off", on = False }
                ]
            )
        , describe "a press docket refuses is put back, and its reason is by the switch"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            row.page
                                |> apply [ Page.TabOpened "backlog" ]
                                |> Expect.all
                                    [ switchShows row.want
                                    , syncLine row.line
                                    , viewing >> Query.findAll [ dataPiece "notice" ] >> Query.count (Expect.equal 0)
                                    ]
                )
                [ { name = "switching it on"
                  , page = apply [ board 1 False, Page.SchedulerPressed True, refused "no such name" ] TestPage.fresh
                  , want = { on = False, unsent = False, refused = Just "Not applied: no such name" }
                  , line = Nothing
                  }
                , { name = "switching it off"
                  , page = apply [ board 1 True, Page.SchedulerPressed False, refused "no such name" ] TestPage.fresh
                  , want = { on = True, unsent = False, refused = Just "Not applied: no such name" }
                  , line = Nothing
                  }
                , { name = "and the reason stays through a change of the board"
                  , page = apply [ board 1 False, Page.SchedulerPressed True, refused "no such name", boardChanged 2 False ] TestPage.fresh
                  , want = { on = False, unsent = False, refused = Just "Not applied: no such name" }
                  , line = Nothing
                  }
                , { name = "of a press stored before a reload, refused before the page has a board"
                  , page = reloadAfter (Page.SchedulerPressed True) (apply [ board 1 False ] TestPage.fresh) |> apply [ refused "no such name", board 1 False ]
                  , want = { on = False, unsent = False, refused = Just "Not applied: no such name" }
                  , line = Nothing
                  }
                , { name = "until the next press of the switch"
                  , page = apply [ board 1 False, Page.SchedulerPressed True, refused "no such name", Page.SchedulerPressed True ] TestPage.fresh
                  , want = { on = True, unsent = True, refused = Nothing }
                  , line = Just "Sending 1 change…"
                  }
                ]
            )
        , describe "undo never takes a press of the switch back"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply (row.before ++ [ Page.ThreadsMsg Threads.UndoKeyed, Page.TabOpened "backlog" ]) TestPage.fresh
                                |> Expect.all
                                    [ switchShows { on = True, unsent = True, refused = Nothing }
                                    , syncLine (Just row.line)
                                    ]
                )
                [ { name = "with only the press to take back", before = [ board 1 False, Page.SchedulerPressed True ], line = "Sending 1 change…" }
                , { name = "taking back the pick waiting ahead of it", before = [ board 1 False, Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080"), Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090"), Page.SchedulerPressed True ], line = "Sending 2 changes…" }
                ]
            )
        , test "undo after a press takes back the pick before it" <|
            \_ ->
                apply [ board 1 False, Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080"), landed 1 2, Page.SchedulerPressed True, Page.ThreadsMsg Threads.UndoKeyed ] TestPage.fresh
                    |> (\m -> Main.requestsFor m (landed 2 3))
                    |> Expect.equal [ Requests.undoRequest "page-1" "page-1:3" "c1", Requests.boardRequest "page-1" 1 Nothing ]
        , describe "on a page restored from a report, the owner's press discards the saved changes and is sent"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Main.requestsFor (restored (apply [ board 1 False, Page.SchedulerPressed True, failed 1 ] TestPage.fresh)) (Page.SchedulerPressed row.on)
                                |> Expect.equal [ schedulerRequest "page-1" 1 row.on ]
                )
                [ { name = "switching it on", on = True }
                , { name = "switching it off", on = False }
                ]
            )
        , describe "the saved page keeps what the switch shows"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            case Decode.decodeValue Page.modelDecoder (Page.encodeModel (apply (Page.TabOpened "backlog" :: row.msgs) TestPage.fresh)) of
                                Ok decoded ->
                                    switchShows row.want decoded

                                Err error ->
                                    Expect.fail (Decode.errorToString error)
                )
                [ { name = "on by the board", msgs = [ board 1 True ], want = { on = True, unsent = False, refused = Nothing } }
                , { name = "a press not yet sent", msgs = [ board 1 False, Page.SchedulerPressed True ], want = { on = True, unsent = True, refused = Nothing } }
                , { name = "a press docket took that the board does not show yet", msgs = [ board 1 False, Page.SchedulerPressed True, landed 1 2 ], want = { on = True, unsent = False, refused = Nothing } }
                , { name = "docket's refusal", msgs = [ board 1 False, Page.SchedulerPressed True, refused "no such name" ], want = { on = False, unsent = False, refused = Just "Not applied: no such name" } }
                ]
            )
        ]


icons : Snapshot.Next
icons =
    { id = "al-g", title = "Icons" }


boardOf : Int -> Bool -> Snapshot.Snapshot
boardOf seq on =
    let
        base : Snapshot.Snapshot
        base =
            Fixtures.board
    in
    { base | seq = seq, schedulerOn = on }


board : Int -> Bool -> Page.Msg
board seq on =
    TestPage.boardLoaded (boardOf seq on)


boardChanged : Int -> Bool -> Page.Msg
boardChanged seq on =
    TestPage.boardChanged (boardOf seq on)


{-| A backlog read listing one project.
-}
listed : Page.Msg
listed =
    Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Ok { emptyBacklog | workspace = "/w", projects = [ alpha ] }))


alpha : Backlog.Project
alpha =
    { emptyProject | startAs = Just "alpha" }


landed : Int -> Int -> Page.Msg
landed n seq =
    TestPage.replyLanded ("page-1:" ++ String.fromInt n) seq


failed : Int -> Page.Msg
failed n =
    TestPage.replyFailed ("page-1:" ++ String.fromInt n)


refused : String -> Page.Msg
refused why =
    TestPage.replyRefused "page-1:1" why


schedulerRequest : String -> Int -> Bool -> Requests.Request
schedulerRequest page n on =
    { method = "POST"
    , url = "/api/scheduler"
    , headers = [ ( "Docket-Page", page ), ( "Docket-Change", "page-1:" ++ String.fromInt n ) ]
    , body = Just (Encode.object [ ( "on", Encode.bool on ) ])
    , timeout = Just 10000
    }


{-| The page reloaded after the message, finding what its writes added.
-}
reloadAfter : Page.Msg -> Page.Model -> Page.Model
reloadAfter msg model =
    let
        added : List Encode.Value
        added =
            SavedChanges.writes model.sync (apply [ msg ] model).sync
                |> List.filterMap (Decode.decodeValue (Decode.field "add" Decode.value) >> Result.toMaybe)
    in
    Main.init { flags | page = "page-2", unsent = Just (Encode.encode 0 (Encode.list identity added)) }
        |> Tuple.first


{-| A page that restored a report of the saved page.
-}
restored : Page.Model -> Page.Model
restored saved =
    Main.init { flags | page = "page-1", report = Just "r1" }
        |> Tuple.first
        |> apply [ Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just saved }) ]


{-| The switch says whether the scheduler is on over one button for the other
state, with the mark of a press not yet sent and docket's refusal as wanted.
-}
switchShows : { on : Bool, unsent : Bool, refused : Maybe String } -> Page.Model -> Expectation
switchShows want =
    let
        ( says, press ) =
            if want.on then
                ( "Scheduler on", "Stop the scheduler" )

            else
                ( "Scheduler off", "Start the scheduler" )

        mark : Maybe String
        mark =
            if want.unsent then
                Just "Not sent yet"

            else
                Nothing
    in
    viewing
        >> Query.find [ dataPiece "scheduler" ]
        >> Expect.all
            [ Query.find [ dataPart "state" ] >> Query.has [ Selector.exactText says ]
            , Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 1)
            , Query.find [ Selector.tag "button" ] >> Query.has [ Selector.exactText press ]
            , partReads "unsent" mark
            , partReads "refused" want.refused
            ]


partReads : String -> Maybe String -> Query.Single msg -> Expectation
partReads name want =
    case want of
        Just line ->
            Query.find [ dataPart name ] >> Query.has [ Selector.exactText line ]

        Nothing ->
            Query.findAll [ dataPart name ] >> Query.count (Expect.equal 0)


syncLine : Maybe String -> Page.Model -> Expectation
syncLine want model =
    case want of
        Just line ->
            viewing model
                |> Query.find [ dataPiece "sync" ]
                |> Query.has [ Selector.exactText line ]

        Nothing ->
            viewing model
                |> Query.findAll [ dataPiece "sync" ]
                |> Query.count (Expect.equal 0)
