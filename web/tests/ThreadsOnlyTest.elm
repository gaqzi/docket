module ThreadsOnlyTest exposing (suite)

{-| The Threads tab shows only threads: a session has a stack while one of its
threads is open, parked, or answered and not yet sent, and at no other time.
-}

import Api
import Board exposing (Status(..))
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Layout
import Main
import RichText
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector)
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
                                [ view >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                                , view >> Query.find [ dataPiece "stack" ] >> Query.find [ dataPart "session" ] >> Query.has [ Selector.exactText "s2" ]
                                , view >> Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 1)
                                , view >> Query.find [ dataPart "project" ] >> Query.has [ Selector.exactText "/w/docket" ]
                                , view >> Query.hasNot [ Selector.text "Fix fonts" ]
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
                before : Main.Model
                before =
                    loaded [] [ started ]
            in
            ( before, apply [ Main.BoardChanged Nothing (boardOf 2 [] [ { started | cards = [ card Open "c2" ] } ]) ] before )
                |> Expect.all
                    [ Tuple.first >> view >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 0)
                    , Tuple.second
                        >> view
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
                before : Main.Model
                before =
                    loaded [] [ { started | cards = [ card Answered "c2" ] } ]
            in
            before
                |> afterSend
                    (Expect.all
                        [ view >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 0)
                        , view >> Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 0)
                        ]
                    )


nothingWaits : Test
nothingWaits =
    test "with every running session idle and without threads the tab counts no stack, shows none, and Work says how many are idle" <|
        \_ ->
            loaded [ fontsRunning, { fontsRunning | session = "s3" } ] [ idle, { idle | session = "s3" } ]
                |> Expect.all
                    [ summaryReads "0 stacks: 0 open, 0 answered, 0 parked"
                    , view >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 0)
                    , view >> Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 0)
                    , view >> Query.find [ dataPiece "tabs" ] >> Query.find [ Selector.attribute (Html.Attributes.href "/work") ] >> Query.has [ Selector.exactText "Work (2 idle)" ]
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
                                |> apply (after ++ [ Main.TabOpened "board" ])
                                |> view
                                |> Query.findAll [ dataPart "removed" ]
                                |> Query.count (Expect.equal 0)
                )
                [ ( "while the remove is not yet sent", [] )
                , ( "when docket refuses it", [ Main.ChangeReplied "page-1:1" (Sync.Refused "disk full") ] )
                ]
            )
        , test "without threads posts a remove that names no card" <|
            \_ ->
                let
                    asked : Main.Model
                    asked =
                        loaded [ fontsRunning ] [ idle ]
                            |> apply [ Main.TabOpened "work", Main.RemovePressed "s1" ]
                in
                Main.requestsFor asked (Main.RemoveConfirmed "s1")
                    |> Fixtures.sameRequests [ Api.removeRequest "page-1" "page-1:1" "s1" [] ]
        , test "with a thread gets its Removed line on Threads in the stack's place" <|
            \_ ->
                removedOnWork { idle | idleSince = Nothing, cards = [ card Open "c1" ] }
                    |> apply [ Main.TabOpened "board" ]
                    |> Expect.all
                        [ view >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 0)
                        , view >> Query.find [ dataPart "removed" ] >> Query.has [ Selector.exactText "Removed Fix fonts", Selector.exactText "Not sent yet" ]
                        ]
        , test "once docket took the Send of its last thread, before the next board, gets no Removed line on Threads" <|
            \_ ->
                loaded [ fontsRunning ] [ { started | landNote = Just "restart failed: rex could not open the tab", cards = [ card Answered "c1" ] } ]
                    |> afterSend
                        (apply [ Main.TabOpened "work", Main.RemovePressed "s1", Main.RemoveConfirmed "s1", Main.TabOpened "board" ]
                            >> Expect.all
                                [ view >> Query.findAll [ dataPart "removed" ] >> Query.count (Expect.equal 0)
                                , view >> Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 0)
                                ]
                        )
        ]


questions : Test
questions =
    describe "the question about removing a session"
        [ test "asked on a stack is not on the Work line once the last thread is withdrawn and the session flagged idle" <|
            \_ ->
                askedThenWithdrawn
                    |> apply [ Main.BoardChanged Nothing (boardOf 3 [ fontsRunning ] [ idle ]), Main.TabOpened "work" ]
                    |> view
                    |> Query.findAll [ dataPart "remove-question" ]
                    |> Query.count (Expect.equal 0)
        , test "asked on a stack is not on the next stack, which comes with a new thread after the last one was withdrawn" <|
            \_ ->
                askedThenWithdrawn
                    |> apply [ Main.BoardChanged Nothing (boardOf 3 [ fontsRunning ] [ { quiet | cards = [ card Withdrawn "c1", card Open "c2" ] } ]) ]
                    |> view
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.has [ Selector.id "card-c2" ]
                        , Query.findAll [ dataPart "remove-question" ] >> Query.count (Expect.equal 0)
                        ]
        , test "asked on a stack is not on the next stack after the owner's Send took the last thread" <|
            \_ ->
                loaded [ fontsRunning ] [ { quiet | cards = [ card Answered "c1" ] } ]
                    |> apply [ Main.RemovePressed "s1" ]
                    |> afterSend
                        (apply [ Main.BoardChanged Nothing (boardOf 2 [ fontsRunning ] [ { quiet | cards = [ card Sent "c1", card Open "c2" ] } ]) ]
                            >> view
                            >> Query.find [ dataPiece "stack" ]
                            >> Expect.all
                                [ Query.has [ Selector.id "card-c2" ]
                                , Query.findAll [ dataPart "remove-question" ] >> Query.count (Expect.equal 0)
                                ]
                        )
        , test "asked on the Work line of a session without threads stays over a changes reply" <|
            \_ ->
                loaded [ fontsRunning ] [ idle ]
                    |> apply [ Main.TabOpened "work", Main.RemovePressed "s1", Main.BoardChanged Nothing (boardOf 2 [ fontsRunning ] [ idle ]) ]
                    |> view
                    |> Query.find [ dataPart "remove-question" ]
                    |> Query.has [ Selector.exactText "Remove Fix fonts from the docket?" ]
        ]


flagged : Test
flagged =
    test "the stack of a session with a thread shows no idle flag and neither message, though the session is flagged idle" <|
        \_ ->
            loaded [] [ { idle | cards = [ card Open "c1" ] } ]
                |> view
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
                old : Layout.Layout
                old =
                    [ ( "/w/shop", [ ( "s1", [] ), ( "s3", [] ) ] )
                    , ( "/w/docket", [ ( "s2", [ ( threadSource, [ "c9" ] ) ] ) ] )
                    ]

                page : Result Decode.Error Main.Model
                page =
                    loaded [] [ started, { idle | session = "s3" }, threaded ]
                        |> Main.encodeModel
                        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                        |> Result.map
                            (List.filter (\( name, _ ) -> name /= "layout")
                                >> (::) ( "layout", Layout.encode old )
                                >> Encode.object
                            )
                        |> Result.andThen (Decode.decodeValue Main.modelDecoder)
            in
            case page of
                Ok model ->
                    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
                        |> Tuple.first
                        |> apply [ Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just model }) ]
                        |> Expect.all
                            [ view >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                            , view >> Query.find [ dataPiece "stack" ] >> Query.has [ Selector.id "card-c9" ]
                            , view >> Query.findAll [ dataPart "project" ] >> Query.count (Expect.equal 1)
                            ]

                Err why ->
                    Expect.fail (Decode.errorToString why)



-- THE BOARD


{-| s1 "Fix fonts" in "/w/shop", without threads.
-}
quiet : Board.Session
quiet =
    let
        base : Board.Session
        base =
            Fixtures.session []
    in
    { base | project = "/w/shop", name = Just "Fix fonts" }


{-| s1 flagged as idle since 10:42 UTC on the day of the page's last reply.
-}
idle : Board.Session
idle =
    { quiet
        | idleSince = Just (Time.millisToPosix 1798195320000)
        , lastPrompt = Just "Make the headings smaller"
        , lastMessageDoc = [ RichText.Paragraph [ RichText.Text "Done." ] ]
    }


started : Board.Session
started =
    { quiet | firstPrompt = Just "fix it" }


{-| s2 in "/w/docket" with the open thread c9.
-}
threaded : Board.Session
threaded =
    let
        base : Board.Session
        base =
            Fixtures.session [ card Open "c9" ]
    in
    { base | session = "s2", project = "/w/docket" }


threadSource : String
threadSource =
    Fixtures.card.source


card : Status -> String -> Board.Card
card status cardId =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base | id = cardId, status = status }


fontsRunning : Board.Running
fontsRunning =
    let
        base : Board.Running
        base =
            Fixtures.running "s1"
    in
    { base | name = "Fix fonts", project = "shop" }


boardOf : Int -> List Board.Running -> List Board.Session -> Board.Board
boardOf seq running sessions =
    { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = running, prefixes = [], units = [], sessions = sessions }



-- THE PAGE


loaded : List Board.Running -> List Board.Session -> Main.Model
loaded running sessions =
    apply
        [ Main.ClockRead 0
        , Main.BoardLoaded Nothing (Ok (boardOf 1 running sessions))
        , Main.ReplyTimed (Time.millisToPosix 1798207140000)
        ]
        Fixtures.fresh


{-| The page after the owner pressed "Remove" on the stack of s1, whose only
thread c1 was then withdrawn.
-}
askedThenWithdrawn : Main.Model
askedThenWithdrawn =
    loaded [ fontsRunning ] [ { quiet | cards = [ card Open "c1" ] } ]
        |> apply [ Main.RemovePressed "s1", Main.BoardChanged Nothing (boardOf 2 [ fontsRunning ] [ { quiet | cards = [ card Withdrawn "c1" ] } ]) ]


{-| Checks the page once the owner pressed "Send 1 answer" on its stack and
docket took it as seq 2.
-}
afterSend : (Main.Model -> Expectation) -> Main.Model -> Expectation
afterSend check model =
    model
        |> view
        |> Query.find [ dataPiece "stack" ]
        |> Query.find [ Selector.tag "button", Selector.containing [ Selector.exactText "Send 1 answer" ] ]
        |> Event.simulate Event.click
        |> Event.toResult
        |> Result.map (\send -> check (apply [ send, Main.ChangeReplied "page-1:1" (Sync.Landed 2) ] model))
        |> Result.withDefault (Expect.fail "the stack has no Send 1 answer")


{-| The page on its Work tab after the owner removed s1 there.
-}
removedOnWork : Board.Session -> Main.Model
removedOnWork session =
    loaded [ fontsRunning ] [ session ]
        |> apply [ Main.TabOpened "work", Main.RemovePressed "s1", Main.RemoveConfirmed "s1" ]


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


view : Main.Model -> Query.Single Main.Msg
view =
    Main.view >> Query.fromHtml


summaryReads : String -> Main.Model -> Expectation
summaryReads words =
    view >> Query.find [ dataPiece "masthead" ] >> Query.find [ dataPart "summary" ] >> Query.has [ Selector.exactText words ]


dataPiece : String -> Selector
dataPiece name =
    Selector.attribute (Html.Attributes.attribute "data-piece" name)


dataPart : String -> Selector
dataPart name =
    Selector.attribute (Html.Attributes.attribute "data-part" name)
