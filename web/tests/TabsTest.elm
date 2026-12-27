module TabsTest exposing (suite)

{-| The Threads, Work, Backlog and Feed tabs: switching between them, what each shows,
the Work tab's count, and which one a report restores.
-}

import Api
import Backlog
import Board exposing (Status(..))
import Dict
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Piece
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, containing, exactText, tag, text)
import Time


suite : Test
suite =
    describe "the Threads, Work, Backlog and Feed tabs"
        [ switching
        , screens
        , noAgents
        , requests
        , links
        , backlogName
        , clicks
        , shared
        , keys
        , reports
        , waitingSessions
        , namesRoom
        ]


switching : Test
switching =
    describe "opening a tab"
        [ describe "changes the screen and the typing, and nothing else"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            row.from
                                |> apply row.msgs
                                |> Main.encodeModel
                                |> Expect.equal (Main.encodeModel row.want)
                )
                [ { name = "going to the backlog from a field ends the typing and keeps the focus and the typed answer"
                  , from = typingOnThreads
                  , msgs = [ toBacklog ]
                  , want = { typingOnThreads | screen = "backlog", typing = Nothing }
                  }
                , { name = "going to the backlog and back keeps the typed answer, the focused thread and the backlog read"
                  , from = typingOnThreads
                  , msgs = [ toBacklog, toThreads ]
                  , want = { typingOnThreads | typing = Nothing }
                  }
                , { name = "going to the threads and back closes a bead's priority choices"
                  , from = choosingOnBacklog
                  , msgs = [ toThreads, toBacklog ]
                  , want = { choosingOnBacklog | choosing = Nothing }
                  }
                , { name = "a tab press takes away the bead title box that shows"
                  , from = titleShownOnBacklog
                  , msgs = [ toThreads ]
                  , want = { titleShownOnBacklog | screen = "board", beadHover = Nothing }
                  }
                , { name = "opening the threads while they show changes nothing, and typing goes on"
                  , from = typingOnThreads
                  , msgs = [ toThreads ]
                  , want = typingOnThreads
                  }
                , { name = "opening the backlog while it shows changes nothing"
                  , from = onBacklog
                  , msgs = [ toBacklog ]
                  , want = onBacklog
                  }
                ]
            )
        , test "a group keeps its key when its first thread goes while the backlog shows" <|
            \_ ->
                opened "board"
                    |> apply
                        [ loadedBoard [ [ cardIn "c1" Open, cardIn "c2" Open ] ]
                        , toBacklog
                        , laterBoard [ [ cardIn "c2" Open ] ]
                        , toThreads
                        ]
                    |> .groupKeys
                    |> Expect.equal (Dict.fromList [ ( "c2", "c1" ) ])
        , test "a switch is recorded in the history" <|
            \_ ->
                opened "board"
                    |> apply [ toBacklog ]
                    |> Main.messages
                    |> Expect.equal [ toBacklog ]
        , test "a glide measured on the threads is not sent once the backlog shows" <|
            \_ ->
                typingOnThreads
                    |> apply [ toBacklog ]
                    |> Main.update (Main.GlideMeasured "c1" (Just 412))
                    |> Tuple.second
                    |> Expect.equal Cmd.none
        , test "the backlog tab draws the beads last read and no threads" <|
            \_ ->
                typingOnThreads
                    |> apply [ toBacklog ]
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ part "bead" ] >> Query.count (Expect.equal 1)
                        , Query.hasNot [ piece "lanes" ]
                        ]
        ]


screens : Test
screens =
    describe "what the threads and Work show of a board with a thread and two units"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        opened row.view
                            |> apply row.msgs
                            |> viewing
                            |> Expect.all
                                [ Query.findAll [ attribute (Html.Attributes.id "card-c1") ] >> Query.count (Expect.equal row.threads)
                                , Query.findAll [ piece "lanes" ] >> Query.count (Expect.equal row.threads)
                                , Query.findAll [ piece "work" ] >> Query.count (Expect.equal row.tree)
                                , Query.findAll [ piece "unit" ] >> Query.count (Expect.equal row.units)
                                ]
            )
            [ { name = "the landing page shows the thread and no project tree", view = "board", msgs = [ oneBlocked ], threads = 1, tree = 0, units = 0 }
            , { name = "Work shows the tree with both units and no thread", view = "work", msgs = [ oneBlocked ], threads = 0, tree = 1, units = 2 }
            , { name = "the Work tab pressed on the threads leaves them for the tree", view = "board", msgs = [ oneBlocked, toWork ], threads = 0, tree = 1, units = 2 }
            , { name = "a pressed notification leaves Work for the threads", view = "work", msgs = [ oneBlocked, toThreads ], threads = 1, tree = 0, units = 0 }
            ]
            ++ [ test "a folded project and an opened unit are as left after trips to the other tabs" <|
                    \_ ->
                        opened "work"
                            |> apply
                                [ boardWithUnits 1 [] [ blockedUnit, { blockedUnit | unit = "dk-2", project = "/work/q" } ]
                                , Main.UnitToggled "/work/p" "dk-1"
                                , Main.ProjectToggled "/work/q"
                                , toThreads
                                , toBacklog
                                , toWork
                                ]
                            |> viewing
                            |> Expect.all
                                [ Query.hasNot [ piece "lanes" ]
                                , Query.findAll [ part "details" ] >> Query.count (Expect.equal 1)
                                , Query.findAll [ piece "work-project" ]
                                    >> Expect.all
                                        [ Query.index 0 >> Query.has [ attribute (Html.Attributes.attribute "data-state" "unfolded") ]
                                        , Query.index 1 >> Query.has [ attribute (Html.Attributes.attribute "data-state" "folded") ]
                                        ]
                                ]
               ]
        )


noAgents : Test
noAgents =
    describe "the line \"No agents at work\""
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        opened row.view
                            |> apply row.msgs
                            |> viewing
                            |> Query.findAll [ exactText "No agents at work" ]
                            |> Query.count (Expect.equal row.lines)
            )
            [ { name = "is not on Work before the first board arrives", view = "work", msgs = [], lines = 0 }
            , { name = "is not on Work when the first read of the board failed", view = "work", msgs = [ Main.BoardLoaded Nothing (Err Http.NetworkError) ], lines = 0 }
            , { name = "is on Work once a board with no units arrives", view = "work", msgs = [ boardWithUnits 1 [] [] ], lines = 1 }
            , { name = "is on Work once the board of an empty log arrives, at seq 0", view = "work", msgs = [ boardWithUnits 0 [] [] ], lines = 1 }
            , { name = "is not on Work while a unit is listed", view = "work", msgs = [ oneBlocked ], lines = 0 }
            , { name = "comes to Work when a later board drops the last unit", view = "work", msgs = [ oneBlocked, boardWithUnits 2 [] [] ], lines = 1 }
            , { name = "is not on Work while a running session with no unit is listed", view = "work", msgs = [ waitingRunning ], lines = 0 }
            , { name = "is not on the threads with no units", view = "board", msgs = [ boardWithUnits 1 [] [] ], lines = 0 }
            ]
        )


requests : Test
requests =
    describe "what opening a tab asks the server for"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        Main.requestsFor row.from row.msg
                            |> Expect.equal row.want
            )
            [ { name = "the backlog tab pressed on the threads reads the backlog"
              , from = opened "board"
              , msg = toBacklog
              , want = [ Api.backlogRequest "page-1" ]
              }
            , { name = "the backlog tab pressed on the backlog reads it too"
              , from = onBacklog
              , msg = toBacklog
              , want = [ Api.backlogRequest "page-1" ]
              }
            , { name = "the threads tab asks for nothing"
              , from = onBacklog
              , msg = toThreads
              , want = []
              }
            ]
        )


links : Test
links =
    describe "the tabs"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        opened row.view
                            |> apply row.msgs
                            |> viewing
                            |> tabsRead row.threads row.work row.current
            )
            [ { name = "2 open and 1 parked thread over two sessions read Threads (3) on the backlog, with Backlog current"
              , view = "backlog"
              , msgs = [ loadedBoard [ [ cardIn "c1" Open, cardIn "c2" Later ], [ cardIn "c3" Open ] ] ]
              , threads = "Threads (3)"
              , work = "Work"
              , current = "/backlog"
              }
            , { name = "answered and sent threads are not counted, and Threads has no count and is current"
              , view = "board"
              , msgs = [ loadedBoard [ [ cardIn "c1" Answered, cardIn "c2" Sent ] ] ]
              , threads = "Threads"
              , work = "Work"
              , current = "/"
              }
            , { name = "a pick not yet sent counts as answered"
              , view = "board"
              , msgs = [ loadedBoard [ [ cardIn "c1" Open, cardIn "c2" Open ] ], Main.AnswerPressed "c1" "8080" ]
              , threads = "Threads (1)"
              , work = "Work"
              , current = "/"
              }
            , { name = "the count follows a new board while the backlog shows"
              , view = "board"
              , msgs = [ loadedBoard [ [ cardIn "c1" Open ] ], toBacklog, laterBoard [ [ cardIn "c1" Open, cardIn "c2" Open ] ] ]
              , threads = "Threads (2)"
              , work = "Work"
              , current = "/backlog"
              }
            , { name = "a unit blocked with no waiting thread reads Work (1 blocked) on the threads"
              , view = "board"
              , msgs = [ oneBlocked ]
              , threads = "Threads (1)"
              , work = "Work (1 blocked)"
              , current = "/"
              }
            , { name = "a unit blocked with no waiting thread reads Work (1 blocked) on Work, with Work current"
              , view = "work"
              , msgs = [ oneBlocked ]
              , threads = "Threads (1)"
              , work = "Work (1 blocked)"
              , current = "/work"
              }
            , { name = "a unit blocked with no waiting thread reads Work (1 blocked) on the backlog"
              , view = "backlog"
              , msgs = [ oneBlocked ]
              , threads = "Threads (1)"
              , work = "Work (1 blocked)"
              , current = "/backlog"
              }
            , { name = "the Work count follows a new board while the backlog shows"
              , view = "board"
              , msgs = [ loadedBoard [ [ cardIn "c1" Open ] ], toBacklog, boardWithUnits 2 [ [ cardIn "c1" Open ] ] [ { blockedUnit | session = "s2" } ] ]
              , threads = "Threads (1)"
              , work = "Work (1 blocked)"
              , current = "/backlog"
              }
            , { name = "the Work count goes when a new board has the unit working again"
              , view = "work"
              , msgs = [ oneBlocked, boardWithUnits 2 [ [ cardIn "c1" Open ] ] [ { blockedUnit | standing = "working", waitingOn = "" } ] ]
              , threads = "Threads (1)"
              , work = "Work"
              , current = "/work"
              }
            , { name = "a pick not yet sent leaves its session's unit waiting on docket"
              , view = "board"
              , msgs = [ boardWithUnits 1 [ [ cardIn "c1" Open ] ] [ blockedUnit ], Main.AnswerPressed "c1" "8080" ]
              , threads = "Threads"
              , work = "Work"
              , current = "/"
              }
            , { name = "a unit blocked in a waiting session with no waiting thread reads Work (1 blocked)"
              , view = "board"
              , msgs = [ waitingBlocked ]
              , threads = "Threads"
              , work = "Work (1 blocked)"
              , current = "/"
              }
            , { name = "a running session with no unit waiting in its terminal reads Work (1 blocked)"
              , view = "board"
              , msgs = [ waitingRunning ]
              , threads = "Threads"
              , work = "Work (1 blocked)"
              , current = "/"
              }
            , { name = "one idle session reads Work (1 idle) on the threads"
              , view = "board"
              , msgs = [ idleBeside [] ]
              , threads = "Threads"
              , work = "Work (1 idle)"
              , current = "/"
              }
            , { name = "an idle session beside one waiting in its terminal reads Work (1 blocked, 1 idle)"
              , view = "board"
              , msgs = [ idleBeside [ { s2 | status = "waiting", waitingFor = "permission prompt" } ] ]
              , threads = "Threads"
              , work = "Work (1 blocked, 1 idle)"
              , current = "/"
              }
            ]
        )


backlogName : Test
backlogName =
    describe "the Backlog tab's name"
        [ describe "counts the ready beads of every project once the backlog has answered"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.view
                                |> apply row.msgs
                                |> viewing
                                |> backlogTabReads row.want
                )
                [ { name = "ready epics and beads of two projects count on the threads", view = "board", msgs = [ threeReady ], want = "Backlog (3 ready)" }
                , { name = "they count the same on Work", view = "work", msgs = [ threeReady ], want = "Backlog (3 ready)" }
                , { name = "they count the same on the backlog", view = "backlog", msgs = [ threeReady ], want = "Backlog (3 ready)" }
                , { name = "beads that are not ready read 0 ready", view = "board", msgs = [ backlogArrives ], want = "Backlog (0 ready)" }
                , { name = "a backlog with no project reads 0 ready", view = "board", msgs = [ noProjects ], want = "Backlog (0 ready)" }
                , { name = "a failed bd ready in one project keeps the count of another's ready beads", view = "board", msgs = [ unreadyBesideTwoReady ], want = "Backlog (2 ready)" }
                , { name = "a failed first read leaves no count", view = "board", msgs = [ failedRead ], want = "Backlog" }
                , { name = "a failed later read keeps the count", view = "board", msgs = [ threeReady, failedRead ], want = "Backlog (3 ready)" }
                ]
            )
        , describe "is restored from a page snapshot"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened "board"
                                |> apply row.msgs
                                |> Main.encodeModel
                                |> Decode.decodeValue Main.modelDecoder
                                |> Result.map (viewing >> backlogTabReads row.want)
                                |> Result.withDefault (Expect.fail "the snapshot did not decode")
                )
                [ { name = "with its count", msgs = [ threeReady ], want = "Backlog (3 ready)" }
                , { name = "with 0 ready after an answer with no project", msgs = [ noProjects ], want = "Backlog (0 ready)" }
                , { name = "with no count before any answer", msgs = [], want = "Backlog" }
                ]
            )
        ]


clicks : Test
clicks =
    describe "clicking a tab"
        [ describe "a plain click opens the tab without following the link"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.view
                                |> viewing
                                |> clicked row.href plainClick
                                |> Expect.all
                                    [ Event.expect row.want
                                    , Event.expectPreventDefault
                                    ]
                )
                [ { name = "Backlog, from the threads", view = "board", href = "/backlog", want = toBacklog }
                , { name = "Work, from the threads", view = "board", href = "/work", want = toWork }
                , { name = "Threads, from Work", view = "work", href = "/", want = toThreads }
                , { name = "Threads, from the backlog", view = "backlog", href = "/", want = toThreads }
                , { name = "the current tab, which would otherwise reload the page", view = "board", href = "/", want = toThreads }
                ]
            )
        , describe "any other click is left to the browser"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened "board"
                                |> viewing
                                |> clicked "/backlog" row.click
                                |> Event.toResult
                                |> Expect.err
                )
                [ { name = "with Ctrl held", click = { plainClick | ctrl = True } }
                , { name = "with Meta held", click = { plainClick | meta = True } }
                , { name = "with Shift held", click = { plainClick | shift = True } }
                , { name = "with Alt held", click = { plainClick | alt = True } }
                , { name = "with the middle button", click = { plainClick | button = 1 } }
                ]
            )
        ]


shared : Test
shared =
    describe "the page around the tabs"
        [ describe "shows the bar with its heading, tabs, Report button and keys hint, the connection line and newer page's bar, each with its Reload, on all three, the stack counts on the threads only and the Work section on Work only"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened "board"
                                |> apply (Main.PageServed "build-2" Main.BoardUnchanged :: busy ++ row.msgs)
                                |> viewing
                                |> Expect.all
                                    [ Query.children [ piece "bar" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ piece "bar" ]
                                        >> Expect.all
                                            [ Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                                            , Query.find [ piece "tabs" ] >> Query.has [ exactText "Threads (1)" ]
                                            , Query.has [ piece "report-button" ]
                                            , Query.has [ part "keys-hint" ]
                                            ]
                                    , Query.findAll [ tag "h1" ] >> Query.count (Expect.equal 1)
                                    , Query.findAll [ piece "tabs" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ piece "sync" ] >> Query.has [ tag "button", text "Reload" ]
                                    , Query.find [ piece "reload" ] >> Query.has [ tag "button", text "Reload" ]
                                    , Query.findAll [ piece "report-button" ] >> Query.count (Expect.equal 1)
                                    , Query.findAll [ piece "masthead" ] >> Query.count (Expect.equal row.masthead)
                                    , Query.findAll [ exactText "1 stack: 1 open, 0 answered, 0 parked" ] >> Query.count (Expect.equal row.masthead)
                                    , Query.findAll [ piece "work" ] >> Query.count (Expect.equal row.work)
                                    ]
                )
                [ { name = "the threads", msgs = [], masthead = 1, work = 0 }
                , { name = "Work", msgs = [ toWork ], masthead = 0, work = 1 }
                , { name = "the backlog", msgs = [ toBacklog ], masthead = 0, work = 0 }
                ]
            )
        , describe "the browser title counts the blocked unit the same on every tab"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.view
                                |> apply [ oneBlocked ]
                                |> Main.document
                                |> .title
                                |> Expect.equal "(1, 1 blocked) docket"
                )
                [ { name = "the threads", view = "board" }
                , { name = "Work", view = "work" }
                , { name = "the backlog", view = "backlog" }
                ]
            )
        ]


keys : Test
keys =
    describe "keys on the tabs that show no thread"
        (List.map keysOn
            [ { tab = "Work", to = toWork, list = { name = "the page's keys only", groups = 1, rows = pageKeys } }
            , { tab = "the feed", to = Main.TabOpened "feed", list = { name = "the page's keys only", groups = 1, rows = pageKeys } }
            , { tab = "the backlog"
              , to = toBacklog
              , list =
                    { name = "the page's keys and a bead's p, j and k"
                    , groups = 2
                    , rows = [ ( "j", "next bead" ), ( "k", "previous bead" ), ( "p", "priority" ) ] ++ pageKeys
                    }
              }
            ]
            ++ [ test "the key list on the threads shows both groups" <|
                    \_ ->
                        opened "backlog"
                            |> apply [ toThreads, Main.KeyListToggled ]
                            |> viewing
                            |> Query.find [ piece "key-list" ]
                            |> Query.findAll [ part "group" ]
                            |> Query.count (Expect.equal 2)
               ]
        )


keysOn : { tab : String, to : Main.Msg, list : { name : String, groups : Int, rows : List ( String, String ) } } -> Test
keysOn { tab, to, list } =
    describe ("on " ++ tab)
        [ describe "a key that acts on threads does nothing once it shows"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                threads : Main.Model
                                threads =
                                    twoStacks |> apply [ Main.CardFocused row.focused ]

                                decoded : Main.Model -> Result Decode.Error Main.Msg
                                decoded model =
                                    Decode.decodeValue (Main.cardKeyDecoder model) (keydown row.key row.shift)
                            in
                            ( Result.toMaybe (decoded threads) /= Nothing
                            , Result.toMaybe (decoded (apply [ to ] threads))
                            )
                                |> Expect.equal ( True, Nothing )
                )
                [ { name = "S-s sends no stack", focused = "c2", key = "S", shift = True }
                , { name = "a answers nothing", focused = "c1", key = "a", shift = False }
                , { name = "u undoes nothing", focused = "c1", key = "u", shift = False }
                , { name = "j moves no focus", focused = "c1", key = "j", shift = False }
                , { name = "k moves no focus", focused = "c2", key = "k", shift = False }
                , { name = "l moves no focus", focused = "c1", key = "l", shift = False }
                , { name = "h moves no focus", focused = "c2", key = "h", shift = False }
                , { name = "t opens no field", focused = "c1", key = "t", shift = False }
                , { name = "S-d opens no details", focused = "c1", key = "D", shift = True }
                , { name = "S-a opens no option details", focused = "c1", key = "A", shift = True }
                ]
            )
        , describe "a page key still works"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Decode.decodeValue (Main.keyDecoder (apply [ to ] twoStacks)) (keydown row.key False)
                                |> Expect.equal (Ok row.want)
                )
                [ { name = "~ opens the report box", key = "~", want = Main.ReportOpened }
                , { name = "? toggles the key list", key = "?", want = Main.KeyListToggled }
                , { name = "Esc asks to close", key = "Escape", want = Main.EscapePressed }
                ]
            )
        , test ("the key list holds " ++ list.name ++ ", with no thread group") <|
            \_ ->
                opened "board"
                    |> apply [ to, Main.KeyListToggled ]
                    |> viewing
                    |> Query.find [ piece "key-list" ]
                    |> Expect.all
                        [ Query.findAll [ part "group" ] >> Query.count (Expect.equal list.groups)
                        , Query.hasNot [ exactText "On a thread" ]
                        , Query.findAll [ part "row" ] >> Query.count (Expect.equal (List.length list.rows))
                        , Expect.all (List.map keyListed list.rows)
                        ]
        ]


keyListed : ( String, String ) -> Query.Single msg -> Expect.Expectation
keyListed ( key, meaning ) =
    Query.findAll [ part "row", containing [ piece "keycap", exactText key ], containing [ text meaning ] ]
        >> Query.count (Expect.equal 1)


pageKeys : List ( String, String )
pageKeys =
    [ ( "~", "report" ), ( "?", "keys" ), ( "Esc", "close" ) ]


{-| Each report is filed after the board last emptied, so its messages hold
neither the page's start nor a switch of tab.
-}
reports : Test
reports =
    describe "a report restores the tab that showed when it was filed"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        let
                            filed : Encode.Value
                            filed =
                                opened row.view
                                    |> apply (row.msgs ++ [ loadedBoard [] ])
                                    |> Fixtures.filedPage { x = 0, y = 0 }
                                    |> row.stored
                        in
                        case Decode.decodeValue Main.reportDecoder filed of
                            Ok report ->
                                Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
                                    |> Tuple.first
                                    |> apply [ Main.ReportLoaded (Ok report) ]
                                    |> viewing
                                    |> currentTab row.current

                            Err error ->
                                Expect.fail (Decode.errorToString error)
            )
            [ { name = "filed on Work, restored with its page", view = "work", msgs = [], stored = identity, current = "/work" }
            , { name = "filed on Work, restored by replaying its messages", view = "work", msgs = [], stored = withoutPage, current = "/work" }
            , { name = "filed after switching to Work, restored by replaying its messages", view = "board", msgs = [ toWork ], stored = withoutPage, current = "/work" }
            , { name = "filed on the backlog, restored with its page", view = "backlog", msgs = [], stored = identity, current = "/backlog" }
            , { name = "filed on the backlog, restored by replaying its messages", view = "backlog", msgs = [], stored = withoutPage, current = "/backlog" }
            , { name = "filed after switching to the backlog, restored by replaying its messages", view = "board", msgs = [ toBacklog ], stored = withoutPage, current = "/backlog" }
            , { name = "filed after switching to the threads, restored by replaying its messages", view = "backlog", msgs = [ toThreads ], stored = withoutPage, current = "/" }
            ]
        )


waitingSessions : Test
waitingSessions =
    describe "a waiting session across the tabs"
        [ test "its flag is not drawn on the backlog, and a message opened on the threads stays open there after a board that still has it waiting" <|
            \_ ->
                let
                    away : Main.Model
                    away =
                        messageOpened
                            |> apply [ toBacklog, boardAfter 1 waitingBoard ]
                in
                away
                    |> Expect.all
                        [ viewing >> Query.hasNot [ part "waiting-for" ]
                        , apply [ toThreads ] >> viewing >> messageIsOpen
                        ]
        , test "a wait that ends while the backlog shows and starts again is drawn folded on the threads" <|
            \_ ->
                messageOpened
                    |> apply
                        [ toBacklog
                        , boardAfter 1 (boardOf [ [ cardIn "c1" Open ] ])
                        , boardAfter 2 waitingBoard
                        , toThreads
                        ]
                    |> viewing
                    |> Expect.all
                        [ Query.has [ tag "details" ]
                        , Query.hasNot [ openAttribute ]
                        ]
        , describe "a report filed on the backlog with a message opened on the threads restores on the backlog, the message still open on the threads"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                filed : Encode.Value
                                filed =
                                    messageOpened
                                        |> apply [ toBacklog ]
                                        |> Fixtures.filedPage { x = 0, y = 0 }
                                        |> row.stored
                            in
                            case Decode.decodeValue Main.reportDecoder filed of
                                Ok report ->
                                    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
                                        |> Tuple.first
                                        |> apply [ Main.ReportLoaded (Ok report) ]
                                        |> Expect.all
                                            [ viewing >> currentTab "/backlog"
                                            , apply [ toThreads ] >> viewing >> messageIsOpen
                                            ]

                                Err error ->
                                    Expect.fail (Decode.errorToString error)
                )
                [ { name = "restored with its page", stored = identity }
                , { name = "restored by replaying its messages", stored = withoutPage }
                ]
            )
        ]


namesRoom : Test
namesRoom =
    describe "the room the tabs say their names take"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        Piece.tabs { current = "board", waiting = Just row.waiting, blocked = 1, idle = 0, ready = Just 1, unread = row.unread, onOpen = identity }
                            |> Query.fromHtml
                            |> Query.has [ attribute (Html.Attributes.attribute "data-names" row.want) ]
            )
            [ { name = "names of 48 characters together are short", waiting = 1, unread = 0, want = "short" }
            , { name = "names of 49 characters together are full", waiting = 10, unread = 0, want = "full" }
            , { name = "names of 52 characters together are still full", waiting = 1, unread = 1, want = "full" }
            , { name = "names of 53 characters together are long", waiting = 10, unread = 1, want = "long" }
            ]
        )


{-| The threads, with the waiting session's message opened by the owner.
-}
messageOpened : Main.Model
messageOpened =
    opened "board"
        |> apply [ boardAfter 0 waitingBoard, Main.WaitingToggled "s1" True ]


{-| One session with a thread, waiting with a message long enough to fold.
-}
waitingBoard : Board.Board
waitingBoard =
    asWaiting (boardOf [ [ cardIn "c1" Open ] ])


{-| Session s1 is waiting and its only thread is sent; dk-1, under it, is
blocked on the owner.
-}
waitingBlocked : Main.Msg
waitingBlocked =
    let
        board : Board.Board
        board =
            asWaiting (boardOf [ [ cardIn "c1" Sent ] ])
    in
    Main.BoardLoaded Nothing (Ok { board | units = [ blockedUnit ] })


{-| The board with every session waiting with a message long enough to fold.
-}
asWaiting : Board.Board -> Board.Board
asWaiting board =
    let
        waiting : Board.Waiting
        waiting =
            { waitingFor = "permission prompt"
            , message = "I'll run the migration now.\n\nBack up first."
            , messageDoc =
                [ RichText.Paragraph [ RichText.Text "I'll run the migration now." ]
                , RichText.Paragraph [ RichText.Text "Back up first." ]
                ]
            }
    in
    { board | sessions = List.map (\session -> { session | waiting = Just waiting }) board.sessions }


messageIsOpen : Query.Single msg -> Expectation
messageIsOpen =
    Query.findAll [ tag "details", openAttribute ]
        >> Query.count (Expect.equal 1)


openAttribute : Selector
openAttribute =
    attribute (Html.Attributes.attribute "open" "")


toThreads : Main.Msg
toThreads =
    Main.TabOpened "board"


toWork : Main.Msg
toWork =
    Main.TabOpened "work"


toBacklog : Main.Msg
toBacklog =
    Main.TabOpened "backlog"


opened : String -> Main.Model
opened view =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = view, unsent = Nothing, touch = False, connection = Fixtures.connection } |> Tuple.first


onBacklog : Main.Model
onBacklog =
    opened "backlog" |> apply [ backlogArrives ]


choosingOnBacklog : Main.Model
choosingOnBacklog =
    onBacklog |> apply [ Main.ChoicesOpened { project = "/w/alpha", id = "al-1" } ]


{-| The backlog with the pointer on al-1's id and its title read.
-}
titleShownOnBacklog : Main.Model
titleShownOnBacklog =
    onBacklog
        |> apply
            [ Main.BeadHovered "al-1" "/w/alpha" { left = 110, bottom = 236 }
            , Main.BeadTitled "al-1" (Ok { id = "al-1", title = "Fix the login", status = "open", description = Nothing, design = Nothing, acceptanceCriteria = Nothing, notes = Nothing, labels = [] })
            ]


typingOnThreads : Main.Model
typingOnThreads =
    opened "board"
        |> apply
            [ loadedBoard [ [ cardIn "c1" Open ] ]
            , backlogArrives
            , Main.TypedChanged "c1" "4747"
            , Main.FieldFocused "c1"
            ]


{-| Two threads in a session each; c1 has a detail for its first option.
-}
twoStacks : Main.Model
twoStacks =
    let
        card : Board.Card
        card =
            cardIn "c1" Open

        detailed : Board.Card
        detailed =
            { card | details = [ { title = "Today", body = "We use 8080.", bodyDoc = RichText.fromText "We use 8080.", option = Just "8080" } ] }
    in
    opened "board"
        |> apply [ loadedBoard [ [ detailed ], [ cardIn "c2" Answered ] ] ]


{-| A board with a thread and a unit of work, then two polls that failed.
-}
busy : List Main.Msg
busy =
    let
        board : Board.Board
        board =
            boardOf [ [ cardIn "c1" Open ] ]
    in
    [ Main.BoardLoaded Nothing (Ok { board | units = [ blockedUnit ] })
    , Main.BoardLoaded Nothing (Err Http.NetworkError)
    , Main.BoardLoaded Nothing (Err Http.NetworkError)
    ]


{-| Session s1 has an open thread; dk-1 is blocked on the owner and dk-2 works,
both under session s2, which has none.
-}
oneBlocked : Main.Msg
oneBlocked =
    boardWithUnits 1
        [ [ cardIn "c1" Open ] ]
        [ { blockedUnit | session = "s2" }
        , { blockedUnit | unit = "dk-2", standing = "working", waitingOn = "", session = "s2" }
        ]


waitingRunning : Main.Msg
waitingRunning =
    let
        board : Board.Board
        board =
            boardOf []

        running : Board.Running
        running =
            Fixtures.running "s3"
    in
    Main.BoardLoaded Nothing (Ok { board | running = [ { running | status = "waiting" } ] })


{-| A board with session s1 idle, and beside it these running sessions.
-}
idleBeside : List Board.Running -> Main.Msg
idleBeside running =
    let
        board : Board.Board
        board =
            boardOf []
    in
    Main.BoardLoaded Nothing (Ok { board | sessions = [ idleSession ], running = Fixtures.running "s1" :: running })


idleSession : Board.Session
idleSession =
    let
        base : Board.Session
        base =
            Fixtures.session []
    in
    { base | session = "s1", idleSince = Just (Time.millisToPosix 1798194120000) }


s2 : Board.Running
s2 =
    Fixtures.running "s2"


boardWithUnits : Int -> List (List Board.Card) -> List Board.Unit -> Main.Msg
boardWithUnits seq stacks units =
    let
        board : Board.Board
        board =
            boardOf stacks
    in
    Main.BoardLoaded Nothing (Ok { board | seq = seq, units = units })


backlogArrives : Main.Msg
backlogArrives =
    """{"projects":[{"project":"/w/alpha","name":"alpha","beads":[
        {"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"task","labels":[],"ready":false}
    ]}]}"""
        |> Decode.decodeString Backlog.decoder
        |> Result.mapError Decode.errorToString
        |> Main.BacklogLoaded


{-| A ready epic and a ready bead with one that is not in alpha, and a ready
bead in beta.
-}
threeReady : Main.Msg
threeReady =
    Main.BacklogLoaded
        (Ok
            { seq = 0
            , reportBeads = []
            , workspace = ""
            , projects =
                [ { project = "/w/alpha"
                  , name = "alpha"
                  , startAs = Nothing
                  , beads =
                        [ { backlogBead | id = "al-e", kind = "epic", ready = True }
                        , { backlogBead | id = "al-e.1", parent = Just "al-e", ready = True }
                        , { backlogBead | id = "al-2" }
                        ]
                  , error = Nothing
                  , readyError = Nothing
                  }
                , { project = "/w/beta", name = "beta", startAs = Nothing, beads = [ { backlogBead | id = "be-1", ready = True } ], error = Nothing, readyError = Nothing }
                ]
            }
        )


{-| bd ready failed in alpha, and beta has two ready beads.
-}
unreadyBesideTwoReady : Main.Msg
unreadyBesideTwoReady =
    Main.BacklogLoaded
        (Ok
            { seq = 0
            , reportBeads = []
            , workspace = ""
            , projects =
                [ { project = "/w/alpha"
                  , name = "alpha"
                  , startAs = Nothing
                  , beads = [ backlogBead ]
                  , error = Nothing
                  , readyError = Just "bd could not tell which beads are ready: Error: database is locked"
                  }
                , { project = "/w/beta"
                  , name = "beta"
                  , startAs = Nothing
                  , beads = [ { backlogBead | id = "be-1", ready = True }, { backlogBead | id = "be-2", ready = True } ]
                  , error = Nothing
                  , readyError = Nothing
                  }
                ]
            }
        )


backlogBead : Backlog.Item
backlogBead =
    { id = "al-1"
    , title = "Fix the login"
    , status = "open"
    , priority = 1
    , kind = "task"
    , parent = Nothing
    , labels = []
    , ready = False
    }


noProjects : Main.Msg
noProjects =
    Main.BacklogLoaded (Ok { seq = 0, reportBeads = [], workspace = "", projects = [] })


failedRead : Main.Msg
failedRead =
    Main.BacklogLoaded (Err "Cannot reach the server")


backlogTabReads : String -> Query.Single msg -> Expectation
backlogTabReads name =
    Query.find [ piece "tabs" ]
        >> Query.find [ tag "a", attribute (Html.Attributes.href "/backlog") ]
        >> Query.has [ exactText name ]


loadedBoard : List (List Board.Card) -> Main.Msg
loadedBoard stacks =
    Main.BoardLoaded Nothing (Ok (boardOf stacks))


laterBoard : List (List Board.Card) -> Main.Msg
laterBoard stacks =
    boardAfter 1 (boardOf stacks)


{-| The board as loaded that many changes after its first.
-}
boardAfter : Int -> Board.Board -> Main.Msg
boardAfter changes board =
    Main.BoardLoaded Nothing (Ok { board | seq = board.seq + changes })


{-| A board with one session for each list of cards.
-}
boardOf : List (List Board.Card) -> Board.Board
boardOf stacks =
    let
        board : Board.Board
        board =
            Fixtures.board
    in
    { board
        | sessions =
            List.indexedMap
                (\place cards -> { session = "s" ++ String.fromInt (place + 1), project = "/work/p", cards = cards, waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] })
                stacks
    }


cardIn : String -> Status -> Board.Card
cardIn id status =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card | id = id, status = status }


blockedUnit : Board.Unit
blockedUnit =
    { unit = "dk-1"
    , project = "/work/p"
    , title = "A title"
    , standing = "blocked"
    , step = "a step"
    , waitingOn = "human"
    , until = ""
    , why = "a why"
    , stopped = False
    , branch = ""
    , land = ""
    , leftovers = []
    , session = "s1"
    , sessionName = ""
    , progress = Nothing
    }


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


viewing : Main.Model -> Query.Single Main.Msg
viewing m =
    Main.view m |> Query.fromHtml


tabsRead : String -> String -> String -> Query.Single msg -> Expectation
tabsRead threads work current =
    Expect.all
        [ Query.find [ piece "tabs" ]
            >> Query.findAll [ tag "a" ]
            >> Expect.all
                [ Query.count (Expect.equal 4)
                , Query.index 0 >> Query.has [ attribute (Html.Attributes.href "/"), exactText threads ]
                , Query.index 1 >> Query.has [ attribute (Html.Attributes.href "/work"), exactText work ]
                , Query.index 2 >> Query.has [ attribute (Html.Attributes.href "/backlog"), exactText "Backlog" ]
                , Query.index 3 >> Query.has [ attribute (Html.Attributes.href "/feed"), exactText "Feed" ]
                ]
        , currentTab current
        ]


{-| The tab with that address is marked as the current one, and only it.
-}
currentTab : String -> Query.Single msg -> Expectation
currentTab current =
    Query.find [ piece "tabs" ]
        >> Query.findAll [ tag "a" ]
        >> Expect.all
            (List.indexedMap
                (\place href ->
                    Query.index place
                        >> (if href == current then
                                Query.has [ attribute (Html.Attributes.href href), ariaCurrent ]

                            else
                                Query.hasNot [ ariaCurrent ]
                           )
                )
                [ "/", "/work", "/backlog", "/feed" ]
            )


ariaCurrent : Selector
ariaCurrent =
    attribute (Html.Attributes.attribute "aria-current" "page")


type alias Click =
    { button : Int, ctrl : Bool, meta : Bool, shift : Bool, alt : Bool }


plainClick : Click
plainClick =
    { button = 0, ctrl = False, meta = False, shift = False, alt = False }


clicked : String -> Click -> Query.Single Main.Msg -> Event.Event Main.Msg
clicked href click =
    Query.find [ piece "tabs" ]
        >> Query.find [ tag "a", attribute (Html.Attributes.href href) ]
        >> Event.simulate
            (Event.custom "click"
                (Encode.object
                    [ ( "button", Encode.int click.button )
                    , ( "ctrlKey", Encode.bool click.ctrl )
                    , ( "metaKey", Encode.bool click.meta )
                    , ( "shiftKey", Encode.bool click.shift )
                    , ( "altKey", Encode.bool click.alt )
                    ]
                )
            )


keydown : String -> Bool -> Encode.Value
keydown key shift =
    Encode.object
        [ ( "key", Encode.string key )
        , ( "ctrlKey", Encode.bool False )
        , ( "altKey", Encode.bool False )
        , ( "metaKey", Encode.bool False )
        , ( "shiftKey", Encode.bool shift )
        , ( "repeat", Encode.bool False )
        , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
        ]


{-| The stored page without its snapshot, as a report that is replayed.
-}
withoutPage : Encode.Value -> Encode.Value
withoutPage page =
    Decode.decodeValue (Decode.keyValuePairs Decode.value) page
        |> Result.withDefault []
        |> List.filter (\( name, _ ) -> name /= "model" && name /= "restoreFrom")
        |> Encode.object


piece : String -> Selector
piece name =
    attribute (Html.Attributes.attribute "data-piece" name)


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
