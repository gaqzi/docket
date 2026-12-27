module SchedulerTest exposing (suite)

{-| The scheduler's switch on the Backlog tab, driven through the page: where it
stands, what a press shows and sends, and what docket then says of it.
-}

import Api
import Backlog
import BacklogTab
import Board
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)


suite : Test
suite =
    describe "the scheduler's switch"
        [ describe "stands on the Backlog tab once the page has a board"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply row.msgs Fixtures.fresh
                                |> viewOf
                                |> Query.findAll [ dataPiece "scheduler" ]
                                |> Query.count (Expect.equal row.count)
                )
                [ { name = "is there on an empty log's board", msgs = [ Main.TabOpened "backlog", Main.BoardLoaded Nothing (Ok (boardOf 0 False)) ], count = 1 }
                , { name = "is not there before a board, though the backlog is listed", msgs = [ Main.TabOpened "backlog", listed ], count = 0 }
                , { name = "is not there on Threads", msgs = [ board 1 False, listed ], count = 0 }
                , { name = "is not there on Work", msgs = [ board 1 False, listed, Main.TabOpened "work" ], count = 0 }
                ]
            )
        , test "stands below the \"Start work on selected\" button and above the projects" <|
            \_ ->
                apply [ board 1 False, Main.TabOpened "backlog", listed ] Fixtures.fresh
                    |> viewOf
                    |> Query.children []
                    |> Expect.all
                        [ Query.index -3 >> Query.has [ Selector.id "start-selected" ]
                        , Query.index -2 >> Query.has [ dataPiece "scheduler" ]
                        , Query.index -1 >> Query.has [ dataPiece "backlog-project" ]
                        ]
        , test "is the first thing on the tab when no project is listed" <|
            \_ ->
                apply [ board 1 False, Main.TabOpened "backlog" ] Fixtures.fresh
                    |> viewOf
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
                            apply [ board 1 row.on, Main.TabOpened "backlog" ] Fixtures.fresh
                                |> Expect.all
                                    [ switchShows { on = row.on, unsent = False, refused = Nothing }
                                    , viewOf
                                        >> Query.find [ dataPiece "scheduler" ]
                                        >> Query.find [ Selector.tag "button" ]
                                        >> Event.simulate Event.click
                                        >> Event.expect (Main.SchedulerPressed (not row.on))
                                    ]
                )
                [ { name = "while it is off", on = False }
                , { name = "while it is on", on = True }
                ]
            )
        , describe "a press shows at once, marked, and is sent until docket takes it"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                before : Main.Model
                                before =
                                    apply [ board 1 (not row.on), Main.TabOpened "backlog" ] Fixtures.fresh

                                pressed : Main.Model
                                pressed =
                                    apply [ Main.SchedulerPressed row.on ] before

                                taken : Main.Model
                                taken =
                                    apply [ landed 1 2 ] pressed
                            in
                            Expect.all
                                [ \_ -> Main.requestsFor before (Main.SchedulerPressed row.on) |> Expect.equal [ schedulerRequest "page-1" 1 row.on ]
                                , \_ -> switchShows { on = row.on, unsent = True, refused = Nothing } pressed
                                , \_ -> syncLine (Just "Sending 1 change…") pressed
                                , \_ -> Main.requestsFor (apply [ failed 1 ] pressed) Main.RetryTicked |> Expect.equal [ schedulerRequest "page-1" 1 row.on ]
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
                apply [ board 1 False, Main.TabOpened "backlog", Main.SchedulerPressed True, boardChanged 2 False ] Fixtures.fresh
                    |> switchShows { on = True, unsent = True, refused = Nothing }
        , test "of two presses the newer is shown, marked until both are taken, and is sent after the first" <|
            \_ ->
                let
                    twice : Main.Model
                    twice =
                        apply [ board 1 False, Main.TabOpened "backlog", Main.SchedulerPressed True, Main.SchedulerPressed False ] Fixtures.fresh
                in
                twice
                    |> Expect.all
                        [ switchShows { on = False, unsent = True, refused = Nothing }
                        , \m -> Main.requestsFor m (landed 1 2) |> Expect.equal [ schedulerRequest "page-1" 2 False, Api.boardRequest "page-1" 1 Nothing ]
                        , apply [ landed 1 2 ] >> switchShows { on = False, unsent = True, refused = Nothing }
                        ]
        , describe "another page's switch shows at the next board poll"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply [ board 1 False, Main.TabOpened "backlog", row.poll ] Fixtures.fresh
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
                            reloadAfter (Main.SchedulerPressed row.on) (apply [ board 1 (not row.on) ] Fixtures.fresh)
                                |> Expect.all
                                    [ \m -> Main.requestsFor m Main.Started |> Expect.equal [ schedulerRequest "page-2" 1 row.on, Api.boardRequest "page-2" 0 Nothing, Api.backlogRequest "page-2" ]
                                    , apply [ board 1 (not row.on), Main.TabOpened "backlog" ] >> switchShows { on = row.on, unsent = True, refused = Nothing }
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
                                |> apply [ Main.TabOpened "backlog" ]
                                |> Expect.all
                                    [ switchShows row.want
                                    , syncLine row.line
                                    , viewOf >> Query.findAll [ dataPiece "notice" ] >> Query.count (Expect.equal 0)
                                    ]
                )
                [ { name = "switching it on"
                  , page = apply [ board 1 False, Main.SchedulerPressed True, refused "no such name" ] Fixtures.fresh
                  , want = { on = False, unsent = False, refused = Just "Not applied: no such name" }
                  , line = Nothing
                  }
                , { name = "switching it off"
                  , page = apply [ board 1 True, Main.SchedulerPressed False, refused "no such name" ] Fixtures.fresh
                  , want = { on = True, unsent = False, refused = Just "Not applied: no such name" }
                  , line = Nothing
                  }
                , { name = "and the reason stays through a change of the board"
                  , page = apply [ board 1 False, Main.SchedulerPressed True, refused "no such name", boardChanged 2 False ] Fixtures.fresh
                  , want = { on = False, unsent = False, refused = Just "Not applied: no such name" }
                  , line = Nothing
                  }
                , { name = "of a press stored before a reload, refused before the page has a board"
                  , page = reloadAfter (Main.SchedulerPressed True) (apply [ board 1 False ] Fixtures.fresh) |> apply [ refused "no such name", board 1 False ]
                  , want = { on = False, unsent = False, refused = Just "Not applied: no such name" }
                  , line = Nothing
                  }
                , { name = "until the next press of the switch"
                  , page = apply [ board 1 False, Main.SchedulerPressed True, refused "no such name", Main.SchedulerPressed True ] Fixtures.fresh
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
                            apply (row.before ++ [ Main.UndoKeyed, Main.TabOpened "backlog" ]) Fixtures.fresh
                                |> Expect.all
                                    [ switchShows { on = True, unsent = True, refused = Nothing }
                                    , syncLine (Just row.line)
                                    ]
                )
                [ { name = "with only the press to take back", before = [ board 1 False, Main.SchedulerPressed True ], line = "Sending 1 change…" }
                , { name = "taking back the pick waiting ahead of it", before = [ board 1 False, Main.AnswerPressed "c1" "8080", Main.AnswerPressed "c1" "9090", Main.SchedulerPressed True ], line = "Sending 2 changes…" }
                ]
            )
        , test "undo after a press takes back the pick before it" <|
            \_ ->
                apply [ board 1 False, Main.AnswerPressed "c1" "8080", landed 1 2, Main.SchedulerPressed True, Main.UndoKeyed ] Fixtures.fresh
                    |> (\m -> Main.requestsFor m (landed 2 3))
                    |> Expect.equal [ Api.undoRequest "page-1" "page-1:3" "c1", Api.boardRequest "page-1" 1 Nothing ]
        , describe "on a page restored from a report, the owner's press discards the saved changes and is sent"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Main.requestsFor (restored (apply [ board 1 False, Main.SchedulerPressed True, failed 1 ] Fixtures.fresh)) (Main.SchedulerPressed row.on)
                                |> Expect.equal [ schedulerRequest "page-1" 1 row.on ]
                )
                [ { name = "switching it on", on = True }
                , { name = "switching it off", on = False }
                ]
            )
        , describe "the page's snapshot keeps what the switch shows"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            case Decode.decodeValue Main.modelDecoder (Main.encodeModel (apply (Main.TabOpened "backlog" :: row.msgs) Fixtures.fresh)) of
                                Ok decoded ->
                                    switchShows row.want decoded

                                Err error ->
                                    Expect.fail (Decode.errorToString error)
                )
                [ { name = "on by the board", msgs = [ board 1 True ], want = { on = True, unsent = False, refused = Nothing } }
                , { name = "a press not yet sent", msgs = [ board 1 False, Main.SchedulerPressed True ], want = { on = True, unsent = True, refused = Nothing } }
                , { name = "a press docket took that the board does not show yet", msgs = [ board 1 False, Main.SchedulerPressed True, landed 1 2 ], want = { on = True, unsent = False, refused = Nothing } }
                , { name = "docket's refusal", msgs = [ board 1 False, Main.SchedulerPressed True, refused "no such name" ], want = { on = False, unsent = False, refused = Just "Not applied: no such name" } }
                ]
            )
        ]


boardOf : Int -> Bool -> Board.Board
boardOf seq on =
    let
        base : Board.Board
        base =
            Fixtures.board
    in
    { base | seq = seq, schedulerOn = on }


board : Int -> Bool -> Main.Msg
board seq on =
    Main.BoardLoaded Nothing (Ok (boardOf seq on))


boardChanged : Int -> Bool -> Main.Msg
boardChanged seq on =
    Main.BoardChanged Nothing (boardOf seq on)


{-| A backlog read listing one project.
-}
listed : Main.Msg
listed =
    Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Ok { seq = 0, reportBeads = [], workspace = "/w", projects = [ alpha ] }))


alpha : Backlog.Project
alpha =
    { project = "/w/alpha", name = "alpha", startAs = Just "alpha", beads = [], error = Nothing, readyError = Nothing }


landed : Int -> Int -> Main.Msg
landed n seq =
    Main.ChangeReplied ("page-1:" ++ String.fromInt n) (Sync.Landed seq)


failed : Int -> Main.Msg
failed n =
    Main.ChangeReplied ("page-1:" ++ String.fromInt n) Sync.Failed


refused : String -> Main.Msg
refused why =
    Main.ChangeReplied "page-1:1" (Sync.Refused why)


schedulerRequest : String -> Int -> Bool -> Api.Request
schedulerRequest page n on =
    { method = "POST"
    , url = "/api/scheduler"
    , headers = [ ( "Docket-Page", page ), ( "Docket-Change", "page-1:" ++ String.fromInt n ) ]
    , body = Just (Encode.object [ ( "on", Encode.bool on ) ])
    , timeout = Just 10000
    }


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


{-| The page reloaded after the message, finding what its writes added.
-}
reloadAfter : Main.Msg -> Main.Model -> Main.Model
reloadAfter msg model =
    let
        added : List Encode.Value
        added =
            Sync.writes model.sync (apply [ msg ] model).sync
                |> List.filterMap (Decode.decodeValue (Decode.field "add" Decode.value) >> Result.toMaybe)
    in
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Just (Encode.encode 0 (Encode.list identity added)), touch = False, connection = Fixtures.connection }
        |> Tuple.first


{-| A page that restored a report of the saved page.
-}
restored : Main.Model -> Main.Model
restored saved =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> apply [ Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just saved }) ]


viewOf : Main.Model -> Query.Single Main.Msg
viewOf model =
    Main.view model |> Query.fromHtml


{-| The switch says whether the scheduler is on over one button for the other
state, with the mark of a press not yet sent and docket's refusal as wanted.
-}
switchShows : { on : Bool, unsent : Bool, refused : Maybe String } -> Main.Model -> Expectation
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
    viewOf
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


syncLine : Maybe String -> Main.Model -> Expectation
syncLine want model =
    case want of
        Just line ->
            viewOf model
                |> Query.find [ dataPiece "sync" ]
                |> Query.has [ Selector.exactText line ]

        Nothing ->
            viewOf model
                |> Query.findAll [ dataPiece "sync" ]
                |> Query.count (Expect.equal 0)


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)
