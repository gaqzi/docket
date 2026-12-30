module Threads.ThreadsOnlyTest exposing (suite)

{-| The Threads section shows only threads: a session has a stack while one of
its threads is open, parked, or answered and not yet sent, and at no other time.
-}

import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import Expect exposing (Expectation)
import Fixtures exposing (emptyBoard)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.RichText as RichText
import Main
import Page.Page as Page
import Sessions.Removing as Removing
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.PageOrder as PageOrder
import Time


suite : Test
suite =
    describe "Threads shows only threads"
        [ withoutThreads
        , coming
        , going
        , nothingWaits
        , removing
        , questions
        , flagged
        , saved
        ]


withoutThreads : Test
withoutThreads =
    describe "a session without threads has no stack, no project heading and no name on the tab"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        loaded row.running [ row.session, threaded ]
                            |> Expect.all
                                [ viewing >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                                , viewing >> Query.find [ dataPiece "stack" ] >> Query.find [ dataPart "session" ] >> Query.has [ Selector.exactText "s2" ]
                                , viewing >> Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 1)
                                , viewing >> Query.find [ dataPart "project" ] >> Query.has [ Selector.exactText "/w/docket" ]
                                , viewing >> Query.hasNot [ Selector.text "Fix fonts" ]
                                , summaryReads "1 stack: 1 open, 0 answered, 0 parked"
                                ]
            )
            [ { name = "flagged as idle", running = [ fontsRunning ], session = idle }
            , { name = "started by docket and busy", running = [ { fontsRunning | status = "busy" } ], session = started }
            , { name = "started by docket and landed", running = [ fontsRunning ], session = { started | landNote = Just "landed", closable = True } }
            , { name = "started by docket, its restart failed", running = [ fontsRunning ], session = { started | landNote = Just "restart failed: rex could not open the tab" } }
            , { name = "started by docket and ended", running = [], session = { started | ended = True } }
            , { name = "started by docket and replaced by s2", running = [], session = { started | replacedBy = Just "s2" } }
            ]
        )


coming : Test
coming =
    test "a session docket started gets its stack with its first thread, headed started by docket over its first prompt" <|
        \_ ->
            let
                before : Page.Model
                before =
                    loaded [] [ started ]
            in
            ( before, apply [ TestPage.boardChanged (boardOf 2 [] [ { started | cards = [ card Open "c2" ] } ]) ] before )
                |> Expect.all
                    [ Tuple.first >> viewing >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 0)
                    , Tuple.second
                        >> viewing
                        >> Query.find [ dataPiece "stack" ]
                        >> Expect.all
                            [ Query.has [ Selector.id "card-c2" ]
                            , Query.has [ Selector.exactText "started by docket" ]
                            , Query.has [ Selector.exactText "fix it" ]
                            ]
                    ]


going : Test
going =
    test "a session docket started loses its stack once docket takes the Send of its last thread" <|
        \_ ->
            let
                before : Page.Model
                before =
                    loaded [] [ { started | cards = [ card Answered "c2" ] } ]
            in
            before
                |> afterSend
                    (Expect.all
                        [ viewing >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 0)
                        , viewing >> Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 0)
                        ]
                    )


nothingWaits : Test
nothingWaits =
    test "with every running session idle and without threads the tab counts no stack, shows none, and Work says how many are idle" <|
        \_ ->
            loaded [ fontsRunning, { fontsRunning | session = "s3" } ] [ idle, { idle | session = "s3" } ]
                |> Expect.all
                    [ summaryReads "0 stacks: 0 open, 0 answered, 0 parked"
                    , viewing >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 0)
                    , viewing >> Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 0)
                    , viewing >> Query.find [ dataPiece "tabs" ] >> Query.find [ Selector.attribute (Html.Attributes.href "/work") ] >> Query.has [ Selector.exactText "Work (2 idle)" ]
                    ]


removing : Test
removing =
    describe "a session removed on the Work tab"
        [ describe "without threads gets no Removed line on Threads"
            (List.map
                (\( name, after ) ->
                    test name <|
                        \_ ->
                            removedOnWork idle
                                |> apply (after ++ [ Page.TabOpened "board" ])
                                |> viewing
                                |> Query.findAll [ dataPart "removed" ]
                                |> Query.count (Expect.equal 0)
                )
                [ ( "while the remove is not yet sent", [] )
                , ( "when docket refuses it", [ TestPage.replyRefused "page-1:1" "disk full" ] )
                ]
            )
        , test "without threads posts a remove that names no card" <|
            \_ ->
                let
                    asked : Page.Model
                    asked =
                        loaded [ fontsRunning ] [ idle ]
                            |> apply [ Page.TabOpened "work", Page.RemovingMsg (Removing.RemovePressed "s1") ]
                in
                Main.requestsFor asked (Page.RemovingMsg (Removing.RemoveConfirmed "s1"))
                    |> TestPage.sameRequests [ Requests.removeRequest "page-1" "page-1:1" "s1" [] ]
        , test "with a thread gets its Removed line on Threads in the stack's place" <|
            \_ ->
                removedOnWork { idle | idleSince = Nothing, cards = [ card Open "c1" ] }
                    |> apply [ Page.TabOpened "board" ]
                    |> Expect.all
                        [ viewing >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 0)
                        , viewing >> Query.find [ dataPart "removed" ] >> Query.has [ Selector.exactText "Removed Fix fonts", Selector.exactText "Not sent yet" ]
                        ]
        , test "once docket took the Send of its last thread, before the next board, gets no Removed line on Threads" <|
            \_ ->
                loaded [ fontsRunning ] [ { started | landNote = Just "restart failed: rex could not open the tab", cards = [ card Answered "c1" ] } ]
                    |> afterSend
                        (apply [ Page.TabOpened "work", Page.RemovingMsg (Removing.RemovePressed "s1"), Page.RemovingMsg (Removing.RemoveConfirmed "s1"), Page.TabOpened "board" ]
                            >> Expect.all
                                [ viewing >> Query.findAll [ dataPart "removed" ] >> Query.count (Expect.equal 0)
                                , viewing >> Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 0)
                                ]
                        )
        ]


questions : Test
questions =
    describe "the question about removing a session"
        [ test "asked on a stack is not on the Work line once the last thread is withdrawn and the session flagged idle" <|
            \_ ->
                askedThenWithdrawn
                    |> apply [ TestPage.boardChanged (boardOf 3 [ fontsRunning ] [ idle ]), Page.TabOpened "work" ]
                    |> viewing
                    |> Query.findAll [ dataPart "remove-question" ]
                    |> Query.count (Expect.equal 0)
        , test "asked on a stack is not on the next stack, which comes with a new thread after the last one was withdrawn" <|
            \_ ->
                askedThenWithdrawn
                    |> apply [ TestPage.boardChanged (boardOf 3 [ fontsRunning ] [ { quiet | cards = [ card Withdrawn "c1", card Open "c2" ] } ]) ]
                    |> viewing
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.has [ Selector.id "card-c2" ]
                        , Query.findAll [ dataPart "remove-question" ] >> Query.count (Expect.equal 0)
                        ]
        , test "asked on a stack is not on the next stack after the owner's Send took the last thread" <|
            \_ ->
                loaded [ fontsRunning ] [ { quiet | cards = [ card Answered "c1" ] } ]
                    |> apply [ Page.RemovingMsg (Removing.RemovePressed "s1") ]
                    |> afterSend
                        (apply [ TestPage.boardChanged (boardOf 2 [ fontsRunning ] [ { quiet | cards = [ card Sent "c1", card Open "c2" ] } ]) ]
                            >> viewing
                            >> Query.find [ dataPiece "stack" ]
                            >> Expect.all
                                [ Query.has [ Selector.id "card-c2" ]
                                , Query.findAll [ dataPart "remove-question" ] >> Query.count (Expect.equal 0)
                                ]
                        )
        , test "asked on the Work line of a session without threads stays over a changes reply" <|
            \_ ->
                loaded [ fontsRunning ] [ idle ]
                    |> apply [ Page.TabOpened "work", Page.RemovingMsg (Removing.RemovePressed "s1"), TestPage.boardChanged (boardOf 2 [ fontsRunning ] [ idle ]) ]
                    |> viewing
                    |> Query.find [ dataPart "remove-question" ]
                    |> Query.has [ Selector.exactText "Remove Fix fonts from the docket?" ]
        ]


flagged : Test
flagged =
    test "the stack of a session with a thread shows no idle flag and neither message, though the session is flagged idle" <|
        \_ ->
            loaded [] [ { idle | cards = [ card Open "c1" ] } ]
                |> viewing
                |> Query.find [ dataPiece "stack" ]
                |> Expect.all
                    [ Query.has [ Selector.id "card-c1" ]
                    , Query.hasNot [ Selector.text "idle since" ]
                    , Query.findAll [ dataPart "last-prompt" ] >> Query.count (Expect.equal 0)
                    , Query.findAll [ dataPart "last-response" ] >> Query.count (Expect.equal 0)
                    ]


saved : Test
saved =
    test "a report saved with stacks without threads opens and shows only the stack with a thread" <|
        \_ ->
            let
                old : PageOrder.PageOrder
                old =
                    [ ( "/w/shop", [ ( "s1", [] ), ( "s3", [] ) ] )
                    , ( "/w/docket", [ ( "s2", [ { source = threadSource, set = "c9", ids = [ "c9" ], follows = Nothing } ] ) ] )
                    ]

                page : Result Decode.Error Page.Model
                page =
                    loaded [] [ started, { idle | session = "s3" }, threaded ]
                        |> Page.encodeModel
                        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                        |> Result.map
                            (List.filter (\( name, _ ) -> name /= "layout")
                                >> (::) ( "layout", PageOrder.encode old )
                                >> Encode.object
                            )
                        |> Result.andThen (Decode.decodeValue Page.modelDecoder)
            in
            case page of
                Ok model ->
                    Main.init { flags | page = "page-2", report = Just "r1" }
                        |> Tuple.first
                        |> apply [ Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just model }) ]
                        |> Expect.all
                            [ viewing >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                            , viewing >> Query.find [ dataPiece "stack" ] >> Query.has [ Selector.id "card-c9" ]
                            , viewing >> Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 1)
                            ]

                Err why ->
                    Expect.fail (Decode.errorToString why)



-- THE SNAPSHOT


{-| s1 "Fix fonts" in "/w/shop", without threads.
-}
quiet : Snapshot.Session
quiet =
    let
        base : Snapshot.Session
        base =
            Fixtures.session []
    in
    { base | project = "/w/shop", name = Just "Fix fonts" }


{-| s1 flagged as idle since 10:42 UTC on the day of the page's last reply.
-}
idle : Snapshot.Session
idle =
    { quiet
        | idleSince = Just (Time.millisToPosix 1798195320000)
        , lastPrompt = Just "Make the headings smaller"
        , lastMessageDoc = [ RichText.Paragraph [ RichText.Text "Done." ] ]
    }


started : Snapshot.Session
started =
    { quiet | firstPrompt = Just "fix it" }


{-| s2 in "/w/docket" with the open thread c9.
-}
threaded : Snapshot.Session
threaded =
    let
        base : Snapshot.Session
        base =
            Fixtures.session [ card Open "c9" ]
    in
    { base | session = "s2", project = "/w/docket" }


threadSource : String
threadSource =
    Fixtures.card.source


card : Status -> String -> Snapshot.Card
card status cardId =
    let
        base : Snapshot.Card
        base =
            Fixtures.card
    in
    { base | id = cardId, status = status }


fontsRunning : Snapshot.Running
fontsRunning =
    let
        base : Snapshot.Running
        base =
            Fixtures.running "s1"
    in
    { base | name = "Fix fonts", project = "shop" }


boardOf : Int -> List Snapshot.Running -> List Snapshot.Session -> Snapshot.Snapshot
boardOf seq running sessions =
    { emptyBoard | seq = seq, running = running, sessions = sessions }



-- THE PAGE


loaded : List Snapshot.Running -> List Snapshot.Session -> Page.Model
loaded running sessions =
    apply
        [ Page.SnapshotReadsMsg (SnapshotReads.ClockRead 0)
        , TestPage.boardLoaded (boardOf 1 running sessions)
        , Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix 1798207140000))
        ]
        TestPage.fresh


{-| The page after the owner pressed "Remove" on the stack of s1, whose only
thread c1 was then withdrawn.
-}
askedThenWithdrawn : Page.Model
askedThenWithdrawn =
    loaded [ fontsRunning ] [ { quiet | cards = [ card Open "c1" ] } ]
        |> apply [ Page.RemovingMsg (Removing.RemovePressed "s1"), TestPage.boardChanged (boardOf 2 [ fontsRunning ] [ { quiet | cards = [ card Withdrawn "c1" ] } ]) ]


{-| Checks the page once the owner pressed "Send 1 answer" on its stack and
docket took it as seq 2.
-}
afterSend : (Page.Model -> Expectation) -> Page.Model -> Expectation
afterSend check model =
    model
        |> viewing
        |> Query.find [ dataPiece "stack" ]
        |> Query.find [ Selector.tag "button", Selector.containing [ Selector.exactText "Send 1 answer" ] ]
        |> Event.simulate Event.click
        |> Event.toResult
        |> Result.map (\send -> check (apply [ send, TestPage.replyLanded "page-1:1" 2 ] model))
        |> Result.withDefault (Expect.fail "the stack has no Send 1 answer")


{-| The page on its Work section after the owner removed s1 there.
-}
removedOnWork : Snapshot.Session -> Page.Model
removedOnWork session =
    loaded [ fontsRunning ] [ session ]
        |> apply [ Page.TabOpened "work", Page.RemovingMsg (Removing.RemovePressed "s1"), Page.RemovingMsg (Removing.RemoveConfirmed "s1") ]


summaryReads : String -> Page.Model -> Expectation
summaryReads words =
    viewing >> Query.find [ dataPiece "masthead" ] >> Query.find [ dataPart "summary" ] >> Query.has [ Selector.exactText words ]
