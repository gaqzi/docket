module Page.TabsTest exposing (suite)

{-| The Threads, Work, Backlog and Feed sections: switching between them, what
each shows, the Work section's count, and which one a report restores.
-}

import Backlog.BacklogSection as BacklogSection
import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import Dict
import Expect exposing (Expectation)
import Fixtures exposing (emptyBacklog, emptyDetail, emptyItem, emptyProject, emptySession, emptyUnit)
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText
import Main
import Page.BeadTitles as BeadTitles
import Page.KeyList as KeyList
import Page.Page as Page
import Page.PageKeys as PageKeys
import Page.PageView as PageView
import Page.TopBar as TopBar
import Reports.Reporter as Reporter
import State.Snapshot as Snapshot exposing (Status(..))
import State.Snapshot.Backlog as Backlog
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, containing, exactText, tag, text)
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece, openAttribute)
import Threads.Threads as Threads
import Time
import Work.WorkSection as WorkSection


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
                                |> Page.encodeModel
                                |> Expect.equal (Page.encodeModel row.want)
                )
                [ { name = "going to the backlog from a field ends the typing and keeps the focus and the typed answer"
                  , from = typingOnThreads
                  , msgs = [ toBacklog ]
                  , want = { typingOnThreads | screen = "backlog", threads = (\threads -> { threads | typing = Nothing }) typingOnThreads.threads }
                  }
                , { name = "going to the backlog and back keeps the typed answer, the focused thread and the backlog read"
                  , from = typingOnThreads
                  , msgs = [ toBacklog, toThreads ]
                  , want = { typingOnThreads | threads = (\threads -> { threads | typing = Nothing }) typingOnThreads.threads }
                  }
                , { name = "going to the threads and back closes a bead's priority choices"
                  , from = choosingOnBacklog
                  , msgs = [ toThreads, toBacklog ]
                  , want = { choosingOnBacklog | backlogSection = (\tab -> { tab | choosing = Nothing }) choosingOnBacklog.backlogSection }
                  }
                , { name = "a tab press takes away the bead title box that shows"
                  , from = titleShownOnBacklog
                  , msgs = [ toThreads ]
                  , want = { titleShownOnBacklog | screen = "board", beadTitles = (\titles -> { titles | beadHover = Nothing }) titleShownOnBacklog.beadTitles }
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
                    |> .threads
                    |> .groupKeys
                    |> Expect.equal (Dict.fromList [ ( "c2", "c1" ) ])
        , test "a switch is recorded in the history" <|
            \_ ->
                opened "board"
                    |> apply [ toBacklog ]
                    |> Page.messages
                    |> Expect.equal [ "TabOpened" ]
        , test "a glide measured on the threads is not sent once the backlog shows" <|
            \_ ->
                typingOnThreads
                    |> apply [ toBacklog ]
                    |> Main.update (Page.ThreadsMsg (Threads.GlideMeasured "c1" (Just 412)))
                    |> Tuple.second
                    |> Expect.equal Cmd.none
        , test "the backlog tab draws the beads last read and no threads" <|
            \_ ->
                typingOnThreads
                    |> apply [ toBacklog ]
                    |> viewing
                    |> Expect.all
                        [ Query.findAll [ dataPart "bead" ] >> Query.count (Expect.equal 1)
                        , Query.hasNot [ dataPiece "lanes" ]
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
                                , Query.findAll [ dataPiece "lanes" ] >> Query.count (Expect.equal row.threads)
                                , Query.findAll [ dataPiece "work" ] >> Query.count (Expect.equal row.tree)
                                , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.equal row.units)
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
                                , Page.WorkSectionMsg (WorkSection.UnitToggled "/work/p" "dk-1")
                                , Page.WorkSectionMsg (WorkSection.ProjectToggled "/work/q")
                                , toThreads
                                , toBacklog
                                , toWork
                                ]
                            |> viewing
                            |> Expect.all
                                [ Query.hasNot [ dataPiece "lanes" ]
                                , Query.findAll [ dataPart "details" ] >> Query.count (Expect.equal 1)
                                , Query.findAll [ dataPiece "work-project" ]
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
            , { name = "is not on Work when the first read of the board failed", view = "work", msgs = [ TestPage.boardLoadedWith Nothing (Err Http.NetworkError) ], lines = 0 }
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
              , want = [ Requests.backlogRequest "page-1" ]
              }
            , { name = "the backlog tab pressed on the backlog reads it too"
              , from = onBacklog
              , msg = toBacklog
              , want = [ Requests.backlogRequest "page-1" ]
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
              , msgs = [ loadedBoard [ [ cardIn "c1" Open, cardIn "c2" Open ] ], Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080") ]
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
              , msgs = [ boardWithUnits 1 [ [ cardIn "c1" Open ] ] [ blockedUnit ], Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080") ]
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
        , describe "is restored from a saved page"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened "board"
                                |> apply row.msgs
                                |> Page.encodeModel
                                |> Decode.decodeValue Page.modelDecoder
                                |> Result.map (viewing >> backlogTabReads row.want)
                                |> Result.withDefault (Expect.fail "the saved page did not decode")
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
                                |> apply (Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" SnapshotReads.BoardUnchanged) :: busy ++ row.msgs)
                                |> viewing
                                |> Expect.all
                                    [ Query.children [ dataPiece "bar" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ dataPiece "bar" ]
                                        >> Expect.all
                                            [ Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                                            , Query.find [ dataPiece "tabs" ] >> Query.has [ exactText "Threads (1)" ]
                                            , Query.has [ dataPiece "report-button" ]
                                            , Query.has [ dataPart "keys-hint" ]
                                            ]
                                    , Query.findAll [ tag "h1" ] >> Query.count (Expect.equal 1)
                                    , Query.findAll [ dataPiece "tabs" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ dataPiece "sync" ] >> Query.has [ tag "button", text "Reload" ]
                                    , Query.find [ dataPiece "reload" ] >> Query.has [ tag "button", text "Reload" ]
                                    , Query.findAll [ dataPiece "report-button" ] >> Query.count (Expect.equal 1)
                                    , Query.findAll [ dataPiece "masthead" ] >> Query.count (Expect.equal row.masthead)
                                    , Query.findAll [ exactText "1 stack: 1 open, 0 answered, 0 parked" ] >> Query.count (Expect.equal row.masthead)
                                    , Query.findAll [ dataPiece "work" ] >> Query.count (Expect.equal row.work)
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
                                |> PageView.document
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
            , { tab = "the feed", to = Page.TabOpened "feed", list = { name = "the page's keys only", groups = 1, rows = pageKeys } }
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
                            |> apply [ toThreads, Page.KeyListMsg KeyList.KeyListToggled ]
                            |> viewing
                            |> Query.find [ dataPiece "key-list" ]
                            |> Query.findAll [ dataPart "group" ]
                            |> Query.count (Expect.equal 2)
               ]
        )


keysOn : { tab : String, to : Page.Msg, list : { name : String, groups : Int, rows : List ( String, String ) } } -> Test
keysOn { tab, to, list } =
    describe ("on " ++ tab)
        [ describe "a key that acts on threads does nothing once it shows"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                threads : Page.Model
                                threads =
                                    twoStacks |> apply [ Page.ThreadsMsg (Threads.CardFocused row.focused) ]

                                decoded : Page.Model -> Result Decode.Error Page.Msg
                                decoded model =
                                    Decode.decodeValue (PageKeys.cardKeyDecoder model) (keydown row.key row.shift)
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
                            Decode.decodeValue (PageKeys.keyDecoder (apply [ to ] twoStacks)) (keydown row.key False)
                                |> Expect.equal (Ok row.want)
                )
                [ { name = "~ opens the report box", key = "~", want = Page.ReporterMsg Reporter.ReportOpened }
                , { name = "? toggles the key list", key = "?", want = Page.KeyListMsg KeyList.KeyListToggled }
                , { name = "Esc asks to close", key = "Escape", want = Page.EscapePressed }
                ]
            )
        , test ("the key list holds " ++ list.name ++ ", with no thread group") <|
            \_ ->
                opened "board"
                    |> apply [ to, Page.KeyListMsg KeyList.KeyListToggled ]
                    |> viewing
                    |> Query.find [ dataPiece "key-list" ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "group" ] >> Query.count (Expect.equal list.groups)
                        , Query.hasNot [ exactText "On a thread" ]
                        , Query.findAll [ dataPart "row" ] >> Query.count (Expect.equal (List.length list.rows))
                        , Expect.all (List.map keyListed list.rows)
                        ]
        ]


keyListed : ( String, String ) -> Query.Single msg -> Expect.Expectation
keyListed ( key, meaning ) =
    Query.findAll [ dataPart "row", containing [ dataPiece "keycap", exactText key ], containing [ text meaning ] ]
        >> Query.count (Expect.equal 1)


pageKeys : List ( String, String )
pageKeys =
    [ ( "~", "report" ), ( "S-n", "start a session" ), ( "?", "keys" ), ( "Esc", "close" ) ]


reports : Test
reports =
    describe "a report restores the tab that showed when it was filed"
        [ describe "from its saved page"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                filed : Encode.Value
                                filed =
                                    opened row.view
                                        |> TestPage.filedPage { x = 0, y = 0 }
                            in
                            case Decode.decodeValue Page.reportDecoder filed of
                                Ok report ->
                                    Main.init { flags | page = "page-2", report = Just "r1" }
                                        |> Tuple.first
                                        |> apply [ Page.ReportLoaded (Ok report) ]
                                        |> viewing
                                        |> currentTab row.current

                                Err error ->
                                    Expect.fail (Decode.errorToString error)
                )
                [ { name = "filed on Work", view = "work", current = "/work" }
                , { name = "filed on the backlog", view = "backlog", current = "/backlog" }
                ]
            )
        , test "a report filed on the backlog ends with the last step taken, with none added for the tab" <|
            \_ ->
                opened "backlog"
                    |> apply [ Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "ui") ]
                    |> TestPage.filedPage { x = 0, y = 0 }
                    |> Decode.decodeValue (Decode.field "messages" (Decode.list (Decode.field "type" Decode.string)))
                    |> Expect.equal (Ok [ "BacklogLabelsTyped" ])
        ]


waitingSessions : Test
waitingSessions =
    describe "a waiting session across the tabs"
        [ test "its flag is not drawn on the backlog, and a message opened on the threads stays open there after a board that still has it waiting" <|
            \_ ->
                let
                    away : Page.Model
                    away =
                        messageOpened
                            |> apply [ toBacklog, boardAfter 1 waitingBoard ]
                in
                away
                    |> Expect.all
                        [ viewing >> Query.hasNot [ dataPart "waiting-for" ]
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
        , test "a report filed on the backlog with a message opened on the threads restores on the backlog, the message still open on the threads" <|
            \_ ->
                let
                    filed : Encode.Value
                    filed =
                        messageOpened
                            |> apply [ toBacklog ]
                            |> TestPage.filedPage { x = 0, y = 0 }
                in
                case Decode.decodeValue Page.reportDecoder filed of
                    Ok report ->
                        Main.init { flags | page = "page-2", report = Just "r1" }
                            |> Tuple.first
                            |> apply [ Page.ReportLoaded (Ok report) ]
                            |> Expect.all
                                [ viewing >> currentTab "/backlog"
                                , apply [ toThreads ] >> viewing >> messageIsOpen
                                ]

                    Err error ->
                        Expect.fail (Decode.errorToString error)
        ]


namesRoom : Test
namesRoom =
    describe "the room the tabs say their names take"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        TopBar.tabs { current = "board", waiting = Just row.waiting, blocked = 0, idle = 0, ready = Just row.ready, unread = row.unread, onOpen = identity }
                            |> Query.fromHtml
                            |> Query.has [ attribute (Html.Attributes.attribute "data-names" row.want) ]
            )
            [ { name = "names of 40 characters together are short", waiting = 0, ready = 100, unread = 0, want = "short" }
            , { name = "names of 41 characters together are full", waiting = 0, ready = 1000, unread = 0, want = "full" }
            , { name = "names of 50 characters together are still full", waiting = 1, ready = 10000, unread = 1, want = "full" }
            , { name = "names of 51 characters together are long", waiting = 10, ready = 10000, unread = 1, want = "long" }
            ]
        )


{-| The threads, with the waiting session's message opened by the owner.
-}
messageOpened : Page.Model
messageOpened =
    opened "board"
        |> apply [ boardAfter 0 waitingBoard, Page.ThreadsMsg (Threads.WaitingToggled "s1" True) ]


{-| One session with a thread, waiting with a message long enough to fold.
-}
waitingBoard : Snapshot.Snapshot
waitingBoard =
    asWaiting (boardOf [ [ cardIn "c1" Open ] ])


{-| Session s1 is waiting and its only thread is sent; dk-1, under it, is
blocked on the owner.
-}
waitingBlocked : Page.Msg
waitingBlocked =
    let
        board : Snapshot.Snapshot
        board =
            asWaiting (boardOf [ [ cardIn "c1" Sent ] ])
    in
    TestPage.boardLoaded { board | units = [ blockedUnit ] }


{-| The snapshot with every session waiting with a message long enough to fold.
-}
asWaiting : Snapshot.Snapshot -> Snapshot.Snapshot
asWaiting board =
    let
        waiting : Snapshot.Waiting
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


toThreads : Page.Msg
toThreads =
    Page.TabOpened "board"


toWork : Page.Msg
toWork =
    Page.TabOpened "work"


toBacklog : Page.Msg
toBacklog =
    Page.TabOpened "backlog"


opened : String -> Page.Model
opened view =
    Main.init { flags | page = "page-1", view = view } |> Tuple.first


onBacklog : Page.Model
onBacklog =
    opened "backlog" |> apply [ backlogArrives ]


choosingOnBacklog : Page.Model
choosingOnBacklog =
    onBacklog |> apply [ Page.BacklogSectionMsg (BacklogSection.ChoicesOpened { project = "/w/alpha", id = "al-1" }) ]


{-| The backlog with the pointer on al-1's id and its title read.
-}
titleShownOnBacklog : Page.Model
titleShownOnBacklog =
    onBacklog
        |> apply
            [ Page.BeadTitlesMsg (BeadTitles.BeadHovered "al-1" "/w/alpha" { left = 110, bottom = 236 })
            , Page.BeadTitlesMsg (BeadTitles.BeadTitled "al-1" (Ok { id = "al-1", title = "Fix the login", status = "open", description = Nothing, design = Nothing, acceptanceCriteria = Nothing, notes = Nothing, labels = [] }))
            ]


typingOnThreads : Page.Model
typingOnThreads =
    opened "board"
        |> apply
            [ loadedBoard [ [ cardIn "c1" Open ] ]
            , backlogArrives
            , Page.ThreadsMsg (Threads.TypedChanged "c1" "4747")
            , Page.ThreadsMsg (Threads.FieldFocused "c1")
            ]


{-| Two threads in a session each; c1 has a detail for its first option.
-}
twoStacks : Page.Model
twoStacks =
    let
        card : Snapshot.Card
        card =
            cardIn "c1" Open

        detailed : Snapshot.Card
        detailed =
            { card | details = [ { emptyDetail | body = "We use 8080.", bodyDoc = RichText.fromText "We use 8080.", option = Just "8080" } ] }
    in
    opened "board"
        |> apply [ loadedBoard [ [ detailed ], [ cardIn "c2" Answered ] ] ]


{-| A snapshot with a thread and a unit of work, then two polls that failed.
-}
busy : List Page.Msg
busy =
    let
        board : Snapshot.Snapshot
        board =
            boardOf [ [ cardIn "c1" Open ] ]
    in
    [ TestPage.boardLoaded { board | units = [ blockedUnit ] }
    , TestPage.boardLoadedWith Nothing (Err Http.NetworkError)
    , TestPage.boardLoadedWith Nothing (Err Http.NetworkError)
    ]


{-| Session s1 has an open thread; dk-1 is blocked on the owner and dk-2 works,
both under session s2, which has none.
-}
oneBlocked : Page.Msg
oneBlocked =
    boardWithUnits 1
        [ [ cardIn "c1" Open ] ]
        [ { blockedUnit | session = "s2" }
        , { blockedUnit | unit = "dk-2", standing = "working", waitingOn = "", session = "s2" }
        ]


waitingRunning : Page.Msg
waitingRunning =
    let
        board : Snapshot.Snapshot
        board =
            boardOf []

        running : Snapshot.Running
        running =
            Fixtures.running "s3"
    in
    TestPage.boardLoaded { board | running = [ { running | status = "waiting" } ] }


{-| A snapshot with session s1 idle, and beside it these running sessions.
-}
idleBeside : List Snapshot.Running -> Page.Msg
idleBeside running =
    let
        board : Snapshot.Snapshot
        board =
            boardOf []
    in
    TestPage.boardLoaded { board | sessions = [ idleSession ], running = Fixtures.running "s1" :: running }


idleSession : Snapshot.Session
idleSession =
    let
        base : Snapshot.Session
        base =
            Fixtures.session []
    in
    { base | session = "s1", idleSince = Just (Time.millisToPosix 1798194120000) }


s2 : Snapshot.Running
s2 =
    Fixtures.running "s2"


boardWithUnits : Int -> List (List Snapshot.Card) -> List Snapshot.Unit -> Page.Msg
boardWithUnits seq stacks units =
    let
        board : Snapshot.Snapshot
        board =
            boardOf stacks
    in
    TestPage.boardLoaded { board | seq = seq, units = units }


backlogArrives : Page.Msg
backlogArrives =
    """{"projects":[{"project":"/w/alpha","name":"alpha","beads":[
        {"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"task","labels":[],"ready":false}
    ]}]}"""
        |> Decode.decodeString Backlog.decoder
        |> Result.mapError Decode.errorToString
        |> BacklogSection.BacklogLoaded
        |> Page.BacklogSectionMsg


{-| A ready epic and a ready bead with one that is not in alpha, and a ready
bead in beta.
-}
threeReady : Page.Msg
threeReady =
    Page.BacklogSectionMsg
        (BacklogSection.BacklogLoaded
            (Ok
                { emptyBacklog
                    | projects =
                        [ { emptyProject
                            | beads =
                                [ { emptyItem | id = "al-e", kind = "epic", ready = True }
                                , { emptyItem | id = "al-e.1", parent = Just "al-e", ready = True }
                                , { emptyItem | id = "al-2", ready = False }
                                ]
                          }
                        , { emptyProject | project = "/w/beta", name = "beta", beads = [ { emptyItem | id = "be-1", ready = True } ] }
                        ]
                }
            )
        )


{-| bd ready failed in alpha, and beta has two ready beads.
-}
unreadyBesideTwoReady : Page.Msg
unreadyBesideTwoReady =
    Page.BacklogSectionMsg
        (BacklogSection.BacklogLoaded
            (Ok
                { emptyBacklog
                    | projects =
                        [ { emptyProject
                            | beads = [ { emptyItem | ready = False } ]
                            , readyError = Just "bd could not tell which beads are ready: Error: database is locked"
                          }
                        , { emptyProject
                            | project = "/w/beta"
                            , name = "beta"
                            , beads = [ { emptyItem | id = "be-1", ready = True }, { emptyItem | id = "be-2", ready = True } ]
                          }
                        ]
                }
            )
        )


noProjects : Page.Msg
noProjects =
    Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Ok emptyBacklog))


failedRead : Page.Msg
failedRead =
    Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Err "Cannot reach the server"))


backlogTabReads : String -> Query.Single msg -> Expectation
backlogTabReads name =
    Query.find [ dataPiece "tabs" ]
        >> Query.find [ tag "a", attribute (Html.Attributes.href "/backlog") ]
        >> Query.has [ exactText name ]


loadedBoard : List (List Snapshot.Card) -> Page.Msg
loadedBoard stacks =
    TestPage.boardLoaded (boardOf stacks)


laterBoard : List (List Snapshot.Card) -> Page.Msg
laterBoard stacks =
    boardAfter 1 (boardOf stacks)


{-| The snapshot as loaded that many changes after its first.
-}
boardAfter : Int -> Snapshot.Snapshot -> Page.Msg
boardAfter changes board =
    TestPage.boardLoaded { board | seq = board.seq + changes }


{-| A snapshot with one session for each list of cards.
-}
boardOf : List (List Snapshot.Card) -> Snapshot.Snapshot
boardOf stacks =
    let
        board : Snapshot.Snapshot
        board =
            Fixtures.board
    in
    { board
        | sessions =
            List.indexedMap
                (\place cards -> { emptySession | session = "s" ++ String.fromInt (place + 1), cards = cards })
                stacks
    }


cardIn : String -> Status -> Snapshot.Card
cardIn id status =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { card | id = id, status = status }


blockedUnit : Snapshot.Unit
blockedUnit =
    { emptyUnit
        | unit = "dk-1"
        , project = "/work/p"
        , standing = "blocked"
        , waitingOn = "human"
        , why = "a why"
        , session = "s1"
    }


tabsRead : String -> String -> String -> Query.Single msg -> Expectation
tabsRead threads work current =
    Expect.all
        [ Query.find [ dataPiece "tabs" ]
            >> Query.findAll [ tag "a" ]
            >> Expect.all
                [ Query.count (Expect.equal 5)
                , Query.index 0 >> Query.has [ attribute (Html.Attributes.href "/"), exactText threads ]
                , Query.index 1 >> Query.has [ attribute (Html.Attributes.href "/work"), exactText work ]
                , Query.index 2 >> Query.has [ attribute (Html.Attributes.href "/backlog"), exactText "Backlog" ]
                , Query.index 3 >> Query.has [ attribute (Html.Attributes.href "/feed"), exactText "Feed" ]
                , Query.index 4 >> Query.has [ attribute (Html.Attributes.href "/trends"), exactText "Trends" ]
                ]
        , currentTab current
        ]


{-| The section link with that address is marked as the current one, and
only it.
-}
currentTab : String -> Query.Single msg -> Expectation
currentTab current =
    Query.find [ dataPiece "tabs" ]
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
                [ "/", "/work", "/backlog", "/feed", "/trends" ]
            )


ariaCurrent : Selector
ariaCurrent =
    attribute (Html.Attributes.attribute "aria-current" "page")


type alias Click =
    { button : Int, ctrl : Bool, meta : Bool, shift : Bool, alt : Bool }


plainClick : Click
plainClick =
    { button = 0, ctrl = False, meta = False, shift = False, alt = False }


clicked : String -> Click -> Query.Single Page.Msg -> Event.Event Page.Msg
clicked href click =
    Query.find [ dataPiece "tabs" ]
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
