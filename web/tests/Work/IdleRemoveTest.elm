module Work.IdleRemoveTest exposing (suite)

import Connection.SnapshotReads as SnapshotReads
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import Sessions.IdleFixtures exposing (eachAbout, headersMarked, idleAbout, idleBoard, idleFlagged, idleInTwo, idleRunning, idleStart, idleWith, idleWorkLine, nothingAbout, statusReads, workTabReads)
import Sessions.Removing as Removing
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, id, tag, text)
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (Child(..), childrenAre, dataPart, dataPiece)
import Threads.ThreadsFixtures exposing (decodedFrom, onWork, sentC1)
import Time
import Work.WorkSection as WorkSection


suite : Test
suite =
    describe "IdleRemove"
        [ idleOnWork
        ]


{-| Session s1 "Fix fonts" runs in project "shop", with docket on and no threads,
and docket flags it as idle since 10:42 UTC on the day of the page's last reply.
-}
idleOnWork : Test
idleOnWork =
    describe "an idle session on the Work tab"
        [ idleRemove
        , idleRemoved
        , idleQuestion
        ]


idleRemove : Test
idleRemove =
    describe "Remove under its line"
        [ test "a press sends RemovePressed for the session" <|
            \_ ->
                idleStart
                    |> idleAbout
                    |> Query.find [ dataPart "remove" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.RemovingMsg (Removing.RemovePressed "s1"))
        , describe "the question stands in the button's place, and its answers are wired"
            (List.map
                (\( answer, msg ) ->
                    test answer <|
                        \_ ->
                            idleAsked
                                |> idleAbout
                                |> Expect.all
                                    [ Query.find [ dataPart "remove-question" ] >> Query.has [ exactText "Remove Fix fonts from the docket?" ]
                                    , Query.hasNot [ dataPart "remove" ]
                                    , Query.find [ tag "button", containing [ exactText answer ] ]
                                        >> Event.simulate Event.click
                                        >> Event.expect msg
                                    ]
                )
                [ ( "Yes", Page.RemovingMsg (Removing.RemoveConfirmed "s1") ), ( "No", Page.RemovingMsg Removing.RemoveDeclined ) ]
            )
        , describe "the question and the Removed line call the session what its line does"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                asked : Page.Model
                                asked =
                                    idleWith [ { idleRunning | session = "s-1a2b3c4d5e", name = row.running } ]
                                        [ { idleFlagged | session = "s-1a2b3c4d5e", name = Nothing } ]
                                        |> apply [ Page.RemovingMsg (Removing.RemovePressed "s-1a2b3c4d5e") ]
                            in
                            asked
                                |> Expect.all
                                    [ idleAbout >> Query.find [ dataPart "remove-question" ] >> Query.has [ exactText ("Remove " ++ row.want ++ " from the docket?") ]
                                    , apply [ Page.RemovingMsg (Removing.RemoveConfirmed "s-1a2b3c4d5e") ]
                                        >> idleAbout
                                        >> Query.find [ dataPart "removed" ]
                                        >> Query.has [ exactText ("Removed " ++ row.want) ]
                                    ]
                )
                [ { name = "its name", running = "Fix fonts", want = "Fix fonts" }
                , { name = "the first 8 characters of its id when it has no name", running = "", want = "s-1a2b3c" }
                ]
            )
        , test "a press on either line of a session in two projects puts the question under both, each answering it" <|
            \_ ->
                let
                    asked : Page.Model
                    asked =
                        apply [ Page.RemovingMsg (Removing.RemovePressed "s1") ] idleInTwo

                    yes : Int -> Page.Model -> Expect.Expectation
                    yes index =
                        viewing
                            >> Query.findAll [ dataPart "about" ]
                            >> Query.index index
                            >> Query.find [ tag "button", containing [ exactText "Yes" ] ]
                            >> Event.simulate Event.click
                            >> Event.expect (Page.RemovingMsg (Removing.RemoveConfirmed "s1"))
                in
                asked
                    |> Expect.all
                        [ eachAbout 2 (Query.has [ dataPart "remove-question" ])
                        , yes 0
                        , yes 1
                        , apply [ Page.RemovingMsg (Removing.RemoveConfirmed "s1") ]
                            >> eachAbout 2 (Query.find [ dataPart "removed" ] >> Query.has [ exactText "Removed Fix fonts", exactText "Not sent yet" ])
                        ]
        ]


idleRemoved : Test
idleRemoved =
    describe "once removed"
        [ test "the line stays, unmarked, with Removed and Not sent yet in place of the messages and Remove, and no Message button" <|
            \_ ->
                idleYes
                    |> Expect.all
                        [ statusReads "idle" False
                        , idleWorkLine >> Query.hasNot [ dataPart "message-button" ]
                        , idleAbout >> Query.find [ dataPart "removed" ] >> Query.has [ exactText "Removed Fix fonts", exactText "Not sent yet" ]
                        , idleAbout >> Query.hasNot [ dataPart "last-prompt" ]
                        , idleAbout >> Query.hasNot [ dataPart "last-response" ]
                        , idleAbout >> Query.hasNot [ dataPart "remove" ]
                        , headersMarked [ "false" ]
                        , workTabReads "Work"
                        ]
        , test "Removed goes once the page has a board from after the remove, and the running session keeps its line" <|
            \_ ->
                idleYes
                    |> apply [ idleLanded, idleBoard 3 [ { idleRunning | takesMessages = False } ] [] [] ]
                    |> Expect.all
                        [ statusReads "idle" False
                        , nothingAbout
                        ]
        , test "the line of a session no process holds goes with Removed" <|
            \_ ->
                let
                    removed : Page.Model
                    removed =
                        idleWith [] [ idleFlagged ]
                            |> apply [ Page.RemovingMsg (Removing.RemovePressed "s1"), Page.RemovingMsg (Removing.RemoveConfirmed "s1") ]
                in
                removed
                    |> Expect.all
                        [ idleAbout >> Query.find [ dataPart "removed" ] >> Query.has [ exactText "Removed Fix fonts" ]
                        , apply [ idleLanded, idleBoard 3 [] [] [] ]
                            >> viewing
                            >> Query.findAll [ dataPiece "work-session" ]
                            >> Query.count (Expect.equal 0)
                        ]
        , test "a refused remove says why, keeps the mark, the messages and Remove away, and shows Message and the messages not picked up again" <|
            \_ ->
                let
                    written : Snapshot.Session
                    written =
                        { idleFlagged | messages = [ { batch = "b1", text = "Skip the docs", change = "" } ] }
                in
                idleWith [ idleRunning ] [ written ]
                    |> apply
                        [ Page.RemovingMsg (Removing.RemovePressed "s1")
                        , Page.RemovingMsg (Removing.RemoveConfirmed "s1")
                        , TestPage.replyRefused "page-1:1" "unknown session s1"
                        ]
                    |> Expect.all
                        [ idleAbout >> Query.find [ dataPart "removed" ] >> Query.has [ exactText "Removed Fix fonts", exactText "Not sent: unknown session s1" ]
                        , idleAbout >> Query.hasNot [ dataPart "last-prompt" ]
                        , idleAbout >> Query.hasNot [ dataPart "remove" ]
                        , statusReads "idle" False
                        , idleWorkLine >> Query.has [ dataPart "message-button" ]
                        , idleWorkLine >> Query.has [ dataPart "message-text" ]
                        ]
        , describe "a refused remove stays over later boards until the session posts a new ask"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            idleYes
                                |> apply (TestPage.replyRefused "page-1:1" "disk full" :: row.boards)
                                |> row.expect
                )
                [ { name = "stays over a newer board that still has the session idle"
                  , boards = [ idleBoard 2 [ idleRunning ] [ idleFlagged ] [] ]
                  , expect = idleAbout >> Query.find [ dataPart "removed" ] >> Query.has [ exactText "Removed Fix fonts", exactText "Not sent: disk full" ]
                  }
                , { name = "stays when the session goes on and is idle again"
                  , boards = [ idleBoard 2 [ { idleRunning | status = "busy" } ] [] [], idleBoard 3 [ idleRunning ] [ idleFlagged ] [] ]
                  , expect = idleAbout >> Query.find [ dataPart "removed" ] >> Query.has [ exactText "Removed Fix fonts", exactText "Not sent: disk full" ]
                  }
                , { name = "goes with a new ask, and the line is drawn as the board has it"
                  , boards = [ idleBoard 2 [ idleRunning ] [ { idleFlagged | idleSince = Nothing, cards = [ { sentC1 | status = Open } ] } ] [] ]
                  , expect = Expect.all [ statusReads "idle" False, nothingAbout ]
                  }
                ]
            )
        , describe "a refused remove goes once the session, gone on under a new id through /clear, posts a new ask"
            (let
                cleared : Snapshot.Running
                cleared =
                    { idleRunning | session = "s2", formerly = [ "s1" ] }

                asks : List Page.Msg
                asks =
                    [ idleBoard 2 [ { cleared | status = "busy" } ] [] []
                    , idleBoard 3 [ cleared ] [ { idleFlagged | session = "s2", idleSince = Nothing, cards = [ { sentC1 | status = Open } ] } ] []
                    ]

                idlesAgain : List Page.Msg
                idlesAgain =
                    asks ++ [ idleBoard 4 [ cleared ] [ { idleFlagged | session = "s2", cards = [ sentC1 ] } ] [] ]

                refused : Page.Msg
                refused =
                    TestPage.replyRefused "page-1:1" "disk full"

                removedOnStack : Page.Model
                removedOnStack =
                    apply
                        [ idleBoard 1 [ idleRunning ] [ idleWithThread ] []
                        , Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix 1798207140000))
                        , Page.RemovingMsg (Removing.RemovePressed "s1")
                        , Page.RemovingMsg (Removing.RemoveConfirmed "s1")
                        , refused
                        , Page.TabOpened "work"
                        ]
                        TestPage.fresh

                markedAndCounted : Page.Model -> Expect.Expectation
                markedAndCounted =
                    Expect.all
                        [ statusReads "idle since 10:42" True
                        , idleAbout >> Query.has [ dataPart "last-prompt" ]
                        , idleAbout >> Query.has [ dataPart "last-response" ]
                        , idleAbout >> Query.has [ dataPart "remove" ]
                        , idleAbout >> Query.hasNot [ dataPart "removed" ]
                        , headersMarked [ "true" ]
                        , workTabReads "Work (1 idle)"
                        ]
             in
             List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            row.from
                                |> apply row.boards
                                |> row.expect
                )
                [ { name = "pressed on Work, the line is drawn as the board has it at the new ask"
                  , from = apply [ refused ] idleYes
                  , boards = asks
                  , expect = Expect.all [ statusReads "idle" False, nothingAbout ]
                  }
                , { name = "pressed on Work, the session is marked and counted when it idles after the new ask"
                  , from = apply [ refused ] idleYes
                  , boards = idlesAgain
                  , expect = markedAndCounted
                  }
                , { name = "pressed on a stack, the session is marked and counted when it idles after the new ask"
                  , from = removedOnStack
                  , boards = idlesAgain
                  , expect = markedAndCounted
                  }
                ]
            )
        , test "a refused remove is gone after a reload, and the line is idle again with Remove" <|
            \_ ->
                let
                    held : List Encode.Value
                    held =
                        List.foldl TestPage.storageWrite
                            []
                            (Main.unsentWritesFor idleAsked (Page.RemovingMsg (Removing.RemoveConfirmed "s1"))
                                ++ Main.unsentWritesFor idleYes (TestPage.replyRefused "page-1:1" "disk full")
                            )
                in
                Main.init { flags | page = "page-2", view = "work", unsent = Just (Encode.encode 0 (Encode.list identity held)) }
                    |> Tuple.first
                    |> apply [ idleBoard 1 [ idleRunning ] [ idleFlagged ] [], Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix 1798207140000)) ]
                    |> Expect.all
                        [ statusReads "idle since 10:42" True
                        , idleAbout >> Query.hasNot [ dataPart "removed" ]
                        , idleAbout >> Query.has [ dataPart "remove" ]
                        ]
        , test "a removed session that goes on under a new id through /clear and goes idle is not marked or counted while the remove is pending, with Removed under its line" <|
            \_ ->
                let
                    cleared : Snapshot.Running
                    cleared =
                        { idleRunning | session = "s2", formerly = [ "s1" ] }
                in
                idleYes
                    |> apply
                        [ idleBoard 2 [ { cleared | status = "busy" } ] [] []
                        , idleBoard 3 [ cleared ] [ { idleFlagged | session = "s2" } ] []
                        ]
                    |> Expect.all
                        [ statusReads "idle" False
                        , idleAbout >> Query.find [ dataPart "removed" ] >> Query.has [ exactText "Removed Fix fonts", exactText "Not sent yet" ]
                        , idleAbout >> Query.hasNot [ dataPart "last-prompt" ]
                        , idleAbout >> Query.hasNot [ dataPart "remove" ]
                        , headersMarked [ "false" ]
                        , workTabReads "Work"
                        ]
        , refusedThenCleared
        , describe "a page decoded from a saved one keeps the line of a session no process holds under the project it was last shown in"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply
                                (idleBoard 1 [] [ row.session ] [ Fixtures.unitIn "docket" "s1" "dk-1" ]
                                    :: idleBoard 2 [] [ row.session ] []
                                    :: row.presses
                                )
                                onWork
                                |> decodedFrom
                                |> Expect.all
                                    [ viewing >> Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "name" ] >> Query.has [ exactText "docket" ]
                                    , idleAbout >> Query.has [ dataPart row.shows ]
                                    ]
                )
                [ { name = "an idle line", session = idleFlagged, presses = [], shows = "remove" }
                , { name = "a Removed line", session = idleFlagged, presses = [ Page.RemovingMsg (Removing.RemovePressed "s1"), Page.RemovingMsg (Removing.RemoveConfirmed "s1") ], shows = "removed" }
                , { name = "a landed line", session = landedClosable, presses = [], shows = "close" }
                ]
            )
        , test "a removed session that comes to wait in its terminal keeps its mark and is counted as blocked" <|
            \_ ->
                idleYes
                    |> apply [ idleBoard 2 [ { idleRunning | status = "waiting", waitingFor = "permission prompt" } ] [ idleFlagged ] [] ]
                    |> Expect.all
                        [ statusReads "waiting: permission prompt" True
                        , idleAbout >> Query.has [ dataPart "removed" ]
                        , headersMarked [ "true" ]
                        , workTabReads "Work (1 blocked)"
                        ]
        , test "over a reload before docket has the remove, Removed with Not sent yet still stands under the line" <|
            \_ ->
                let
                    held : List Encode.Value
                    held =
                        List.foldl TestPage.storageWrite [] (Main.unsentWritesFor idleAsked (Page.RemovingMsg (Removing.RemoveConfirmed "s1")))
                in
                Main.init { flags | page = "page-2", view = "work", unsent = Just (Encode.encode 0 (Encode.list identity held)) }
                    |> Tuple.first
                    |> apply [ idleBoard 1 [ idleRunning ] [ idleFlagged ] [] ]
                    |> idleAbout
                    |> Query.find [ dataPart "removed" ]
                    |> Query.has [ exactText "Removed Fix fonts", exactText "Not sent yet" ]
        , test "an open message box stays open with its text, and keeps the line when no process holds the session" <|
            \_ ->
                let
                    removed : Page.Model
                    removed =
                        idleStart
                            |> apply
                                [ Page.WorkSectionMsg (WorkSection.MessagePressed "s1" "shop")
                                , Page.WorkSectionMsg (WorkSection.MessageTyped "s1" "go on")
                                , Page.RemovingMsg (Removing.RemovePressed "s1")
                                , Page.RemovingMsg (Removing.RemoveConfirmed "s1")
                                ]

                    boxHeld : Page.Model -> Expect.Expectation
                    boxHeld =
                        viewing >> Query.find [ id "message-box-s1" ] >> Query.has [ attribute (Html.Attributes.value "go on") ]
                in
                removed
                    |> Expect.all
                        [ boxHeld
                        , idleAbout >> Query.has [ dataPart "removed" ]
                        , apply [ idleLanded, idleBoard 3 [] [] [] ] >> boxHeld
                        ]
        , describe "a remove pressed on a stack takes the mark, the messages and Remove off the Work tab and adds no Removed line"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            TestPage.fresh
                                |> apply
                                    [ idleBoard 1 row.running [ idleWithThread ] []
                                    , Page.RemovingMsg (Removing.RemovePressed "s1")
                                    , Page.RemovingMsg (Removing.RemoveConfirmed "s1")
                                    , Page.TabOpened "work"
                                    ]
                                |> apply row.boards
                                |> viewing
                                |> Expect.all
                                    [ Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal row.lines)
                                    , Query.hasNot [ dataPart "removed" ]
                                    , Query.hasNot [ dataPart "last-prompt" ]
                                    , Query.hasNot [ dataPart "remove" ]
                                    , Query.hasNot [ attribute (Html.Attributes.attribute "data-marked" "true") ]
                                    , Query.find [ dataPiece "tabs" ] >> Query.find [ attribute (Html.Attributes.href "/work") ] >> Query.has [ exactText "Work" ]
                                    ]
                )
                [ { name = "the running session keeps its plain line", running = [ idleRunning ], boards = [], lines = 1 }
                , { name = "a session no process holds gets no line", running = [], boards = [], lines = 0 }
                , { name = "a session that goes on under a new id through /clear has a plain line while the remove is pending"
                  , running = [ idleRunning ]
                  , boards =
                        [ idleBoard 2 [ { idleRunning | session = "s2", formerly = [ "s1" ], status = "busy" } ] [] []
                        , idleBoard 3 [ { idleRunning | session = "s2", formerly = [ "s1" ] } ] [ { idleFlagged | session = "s2" } ] []
                        ]
                  , lines = 1
                  }
                ]
            )
        ]


{-| Docket refuses the remove of s1, which has ended, and the session goes on
as s2 through /clear, flagged idle.
-}
refusedThenCleared : Test
refusedThenCleared =
    let
        cleared : Snapshot.Running
        cleared =
            { idleRunning | session = "s2", formerly = [ "s1" ] }

        goesOn : List Page.Msg
        goesOn =
            [ TestPage.replyRefused "page-1:1" "unknown session s1"
            , idleBoard 2 [ { cleared | status = "busy" } ] [] []
            , idleBoard 3 [ cleared ] [ { idleFlagged | session = "s2" } ] []
            ]

        fromWork : Page.Model
        fromWork =
            apply goesOn idleYes

        fromStack : Page.Model
        fromStack =
            apply
                [ idleBoard 1 [ idleRunning ] [ idleWithThread ] []
                , Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix 1798207140000))
                , Page.RemovingMsg (Removing.RemovePressed "s1")
                , Page.RemovingMsg (Removing.RemoveConfirmed "s1")
                , Page.TabOpened "work"
                ]
                TestPage.fresh
                |> apply goesOn
    in
    describe "a refused remove of the former id does not hide the session that goes on through /clear and goes idle"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        row.from
                            |> Expect.all
                                [ statusReads "idle since 10:42" True
                                , idleAbout
                                    >> childrenAre
                                        [ row.first
                                        , Holds (class "last-messages")
                                        , Empty
                                        , Empty
                                        , Empty
                                        , Holds (dataPart "remove")
                                        ]
                                , idleAbout >> Query.has [ dataPart "last-prompt" ]
                                , idleAbout >> Query.has [ dataPart "last-response" ]
                                , row.removedLine
                                , headersMarked [ "true" ]
                                , workTabReads "Work (1 idle)"
                                ]
            )
            [ { name = "pressed on Work: marked and counted, with the refusal under the line ahead of the messages and Remove"
              , from = fromWork
              , first = Holds (dataPart "removed")
              , removedLine = idleAbout >> Query.find [ dataPart "removed" ] >> Query.has [ exactText "Removed Fix fonts", exactText "Not sent: unknown session s1" ]
              }
            , { name = "pressed on a stack: marked and counted, with no Removed line"
              , from = fromStack
              , first = Empty
              , removedLine = viewing >> Query.hasNot [ dataPart "removed" ]
              }
            ]
            ++ [ test "Remove and Yes on the new id shows Removed with Not sent yet in place of the old refusal, the mark, the messages and Remove" <|
                    \_ ->
                        fromWork
                            |> apply [ Page.RemovingMsg (Removing.RemovePressed "s2"), Page.RemovingMsg (Removing.RemoveConfirmed "s2") ]
                            |> Expect.all
                                [ statusReads "idle" False
                                , idleAbout >> childrenAre [ Holds (dataPart "removed"), Empty, Empty, Empty, Empty, Empty ]
                                , idleAbout >> Query.find [ dataPart "removed" ] >> Query.has [ exactText "Removed Fix fonts", exactText "Not sent yet" ]
                                , idleAbout >> Query.hasNot [ exactText "Not sent: unknown session s1" ]
                                , headersMarked [ "false" ]
                                , workTabReads "Work"
                                ]
               , test "Remove and Yes on the new id, once docket takes it and a board passes it, leave no Removed line, the old refusal gone too" <|
                    \_ ->
                        fromWork
                            |> apply
                                [ Page.RemovingMsg (Removing.RemovePressed "s2")
                                , Page.RemovingMsg (Removing.RemoveConfirmed "s2")
                                , TestPage.replyLanded "page-1:2" 4
                                , idleBoard 5 [ cleared ] [] []
                                ]
                            |> Expect.all
                                [ statusReads "idle" False
                                , viewing >> Query.hasNot [ dataPart "removed" ]
                                , viewing >> Query.hasNot [ text "Not sent: unknown session s1" ]
                                ]
               ]
        )


idleQuestion : Test
idleQuestion =
    describe "the question about removing it"
        [ test "stays over a board that still has the session idle" <|
            \_ ->
                idleAsked
                    |> apply [ idleBoard 2 [ idleRunning ] [ idleFlagged ] [] ]
                    |> idleAbout
                    |> Query.has [ dataPart "remove-question" ]
        , describe "goes on No or Escape, with Remove back and nothing removed"
            (List.map
                (\( name, msg ) ->
                    test name <|
                        \_ ->
                            idleAsked
                                |> apply [ msg ]
                                |> idleAbout
                                |> Expect.all
                                    [ Query.has [ dataPart "remove" ]
                                    , Query.hasNot [ dataPart "remove-question" ]
                                    , Query.hasNot [ dataPart "removed" ]
                                    ]
                )
                [ ( "No", Page.RemovingMsg Removing.RemoveDeclined ), ( "Escape", Page.EscapePressed ) ]
            )
        , describe "stays over later boards whose line still offers Remove for a landing"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            idleWith row.running [ row.asked ]
                                |> apply (Page.RemovingMsg (Removing.RemovePressed "s1") :: row.boards)
                                |> idleAbout
                                |> Query.find [ dataPart "remove-question" ]
                                |> Query.has [ exactText "Remove Fix fonts from the docket?" ]
                )
                [ { name = "asked with a landing note, the tab now only closable"
                  , running = [ idleRunning ]
                  , asked = landedClosable
                  , boards = [ idleBoard 2 [ idleRunning ] [ { landedClosable | landNote = Nothing } ] [] ]
                  }
                , { name = "asked on a landing line, which is then marked idle for a failed restart and goes busy"
                  , running = [ idleRunning ]
                  , asked = landingAsked
                  , boards =
                        [ idleBoard 2 [ idleRunning ] [ idleRestartFailed ] []
                        , idleBoard 3 [ { idleRunning | status = "busy" } ] [ { idleRestartFailed | idleSince = Nothing } ] []
                        ]
                  }
                , { name = "asked while no process held the session"
                  , running = []
                  , asked = landedClosable
                  , boards = [ idleBoard 2 [] [ landedClosable ] [] ]
                  }
                , { name = "asked of a landed session which had already ended, its tab still closable"
                  , running = []
                  , asked = { landedClosable | ended = True }
                  , boards = [ idleBoard 2 [] [ { landedClosable | ended = True } ] [], idleBoard 3 [] [ { landedClosable | ended = True } ] [] ]
                  }
                ]
            )
        , describe "asked while idle, stays while the mark does, though the session's process goes or it ends"
            (List.map
                (\row ->
                    test ("on its Work line, " ++ row.name) <|
                        \_ ->
                            onWork
                                |> apply
                                    [ idleBoard 1 [ idleRunning ] [ idleFlagged ] []
                                    , Page.RemovingMsg (Removing.RemovePressed "s1")
                                    , idleBoard 2 row.running [ row.then_ ] []
                                    ]
                                |> askedOn "work-session"
                )
                [ { name = "when no process is seen holding it", running = [], then_ = idleFlagged }
                , { name = "when the board has it ended", running = [ idleRunning ], then_ = { idleFlagged | ended = True } }
                ]
            )
        , describe "asked on the stack of a busy session with threads, stays when the session is over"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            apply
                                [ idleBoard 1 [ { idleRunning | status = "busy" } ] [ busyWithThread ] []
                                , Page.RemovingMsg (Removing.RemovePressed "s1")
                                , idleBoard 2 row.running [ row.then_ ] []
                                ]
                                TestPage.fresh
                                |> askedOn "stack"
                )
                [ { name = "its process gone", running = [], then_ = busyWithThread }
                , { name = "ended", running = [ { idleRunning | status = "busy" } ], then_ = { busyWithThread | ended = True } }
                ]
            )
        , describe "goes when its mark goes or the session ends, though Remove is still offered"
            (List.map
                (\row ->
                    test ("on its Work line, " ++ row.name) <|
                        \_ ->
                            onWork
                                |> apply
                                    [ idleBoard 1 [ idleRunning ] [ row.asked ] []
                                    , Page.RemovingMsg (Removing.RemovePressed "s1")
                                    , idleBoard 2 row.running [ row.then_ ] []
                                    ]
                                |> idleAbout
                                |> Expect.all
                                    [ Query.has [ dataPart "remove" ]
                                    , Query.hasNot [ dataPart "remove-question" ]
                                    ]
                )
                [ { name = "asked while idle, the session now landing", asked = idleFlagged, running = [ idleRunning ], then_ = landingAsked }
                , { name = "asked while idle after a failed restart, the session now busy", asked = idleRestartFailed, running = [ { idleRunning | status = "busy" } ], then_ = { idleRestartFailed | idleSince = Nothing } }
                , { name = "asked of a landed session whose process then goes, its tab still closable", asked = landedClosable, running = [], then_ = landedClosable }
                , { name = "asked of a landed session which the board then has ended, its tab still closable", asked = landedClosable, running = [ idleRunning ], then_ = { landedClosable | ended = True } }
                ]
            )
        , test "asked while idle and saved with the page, goes on the restored page when the mark goes" <|
            \_ ->
                idleWith [ idleRunning ] [ idleRestartFailed ]
                    |> apply [ Page.RemovingMsg (Removing.RemovePressed "s1") ]
                    |> decodedFrom
                    |> apply [ idleBoard 2 [ { idleRunning | status = "busy" } ] [ { idleRestartFailed | idleSince = Nothing } ] [] ]
                    |> idleAbout
                    |> Expect.all
                        [ Query.has [ dataPart "remove" ]
                        , Query.hasNot [ dataPart "remove-question" ]
                        ]
        , describe "saved without how it was asked, or with a value that is not known, stays on the restored page over a refresh and goes when the mark goes"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                restored : Page.Model
                                restored =
                                    idleWith [ idleRunning ] [ idleRestartFailed ]
                                        |> apply [ Page.RemovingMsg (Removing.RemovePressed "s1") ]
                                        |> decodedWithHowAsked row.saved
                                        |> apply [ idleBoard 2 [ idleRunning ] [ idleRestartFailed ] [] ]
                            in
                            restored
                                |> Expect.all
                                    [ askedOn "work-session"
                                    , apply [ idleBoard 3 [ { idleRunning | status = "busy" } ] [ { idleRestartFailed | idleSince = Nothing } ] [] ]
                                        >> idleAbout
                                        >> Expect.all
                                            [ Query.has [ dataPart "remove" ]
                                            , Query.hasNot [ dataPart "remove-question" ]
                                            ]
                                    ]
                )
                [ { name = "no field", saved = [] }
                , { name = "a value that is not known", saved = [ ( "removingAsked", Encode.string "unheard-of" ) ] }
                ]
            )
        , test "asked on the stack of a busy session with a thread and saved without how, opens with the page and stays over the next board" <|
            \_ ->
                let
                    busy : Page.Msg
                    busy =
                        idleBoard 2 [ { idleRunning | status = "busy" } ] [ busyWithThread ] []

                    restored : Page.Model
                    restored =
                        apply [ busy, Page.RemovingMsg (Removing.RemovePressed "s1") ] TestPage.fresh
                            |> decodedWithHowAsked []
                in
                restored
                    |> Expect.all
                        [ askedOn "stack"
                        , apply [ busy ] >> askedOn "stack"
                        ]
        , describe "asked for a landing note, goes with the offer, and is not asked when Remove is offered again"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            idleWith [ idleRunning ] [ landingAsked ]
                                |> apply
                                    [ Page.RemovingMsg (Removing.RemovePressed "s1")
                                    , idleBoard 2 [ idleRunning ] [ row.then_ ] []
                                    , idleBoard 3 [ idleRunning ] [ landingAsked ] []
                                    ]
                                |> idleAbout
                                |> Expect.all
                                    [ Query.has [ dataPart "remove" ]
                                    , Query.hasNot [ dataPart "remove-question" ]
                                    ]
                )
                [ { name = "after the note is gone", then_ = { landingAsked | landing = False, landNote = Nothing } }
                , { name = "after the session posts a thread", then_ = { landingAsked | cards = [ { sentC1 | status = Open } ] } }
                ]
            )
        , describe "goes, and is not asked when the session is idle again"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            idleAsked
                                |> apply [ idleBoard 2 row.running row.sessions [], idleBoard 3 [ idleRunning ] [ idleFlagged ] [] ]
                                |> idleAbout
                                |> Expect.all
                                    [ Query.has [ dataPart "remove" ]
                                    , Query.hasNot [ dataPart "remove-question" ]
                                    ]
                )
                [ { name = "after it goes on and the board no longer holds it", running = [ { idleRunning | status = "busy" } ], sessions = [] }
                , { name = "after it goes on and the board still holds it for a sent thread", running = [ { idleRunning | status = "busy" } ], sessions = [ { idleFlagged | idleSince = Nothing, cards = [ sentC1 ] } ] }
                , { name = "after it comes to wait in its terminal with the flag still held", running = [ { idleRunning | status = "waiting", waitingFor = "permission prompt" } ], sessions = [ idleFlagged ] }
                ]
            )
        ]


{-| The page decoded from what this one saves, with these fields in the place of
how its question about removing was asked.
-}
decodedWithHowAsked : List ( String, Encode.Value ) -> Page.Model -> Page.Model
decodedWithHowAsked saved m =
    Page.encodeModel m
        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
        |> Result.map (List.filter (\( name, _ ) -> name /= "removingAsked") >> (\kept -> Encode.object (kept ++ saved)))
        |> Result.andThen (Decode.decodeValue Page.modelDecoder)
        |> Result.withDefault TestPage.fresh


{-| The work line or stack of the one session asks about removing it.
-}
askedOn : String -> Page.Model -> Expect.Expectation
askedOn piece =
    viewing
        >> Query.find [ dataPiece piece ]
        >> Query.find [ dataPart "remove-question" ]
        >> Query.has [ exactText "Remove Fix fonts from the docket?" ]


{-| s1 flagged idle and with an open thread, so that it has a stack too.
-}
idleWithThread : Snapshot.Session
idleWithThread =
    { idleFlagged | cards = [ { sentC1 | status = Open } ] }


{-| s1 with an open thread, not idle.
-}
busyWithThread : Snapshot.Session
busyWithThread =
    { idleFlagged | idleSince = Nothing, cards = [ { sentC1 | status = Open } ] }


{-| s1 not idle: asked for its hand-off.
-}
landingAsked : Snapshot.Session
landingAsked =
    { idleFlagged | idleSince = Nothing, firstPrompt = Just "fix it", landing = True, landNote = Just "waiting for hand-off" }


{-| s1 idle, its restart failed.
-}
idleRestartFailed : Snapshot.Session
idleRestartFailed =
    { idleFlagged | firstPrompt = Just "fix it", landNote = Just "restart failed: rex could not open the tab: no such folder" }


{-| s1 landed, not idle, with its tab left open.
-}
landedClosable : Snapshot.Session
landedClosable =
    { landingAsked | landing = False, landNote = Just "landed", closable = True }


idleAsked : Page.Model
idleAsked =
    apply [ Page.RemovingMsg (Removing.RemovePressed "s1") ] idleStart


idleYes : Page.Model
idleYes =
    apply [ Page.RemovingMsg (Removing.RemoveConfirmed "s1") ] idleAsked


idleLanded : Page.Msg
idleLanded =
    TestPage.replyLanded "page-1:1" 2
