module MainTest exposing (suite)

import Api
import Board exposing (Status(..))
import Dict
import Expect
import Fixtures exposing (Child(..), childrenAre)
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Outbox
import Piece
import RichText
import Set
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector as Selector exposing (Selector, attribute, class, containing, disabled, exactText, id, tag, text)
import Time


suite : Test
suite =
    describe "Main"
        [ earlierCards
        , idleOnWork
        , test "a new ask shows within 3 seconds: the poll interval is at most 1.5 s, two polls" <|
            \_ ->
                Main.pollInterval
                    |> Expect.atMost 1500
        , test "the style-guide view draws the guide, only the report buttons of its Bar and Reporter samples, and its board sample and the lanes sample's two boards hold the project headings" <|
            \_ ->
                Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "style-guide", unsent = Nothing, touch = False, connection = Fixtures.connection }
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ class "guide" ]
                        , Query.findAll [ id "report-button" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 3)
                        , Query.findAll [ attribute (Html.Attributes.attribute "data-piece" "board") ]
                            >> Query.index 0
                            >> Query.find [ tag "h2" ]
                            >> Query.has [ exactText "docket" ]
                        ]
        , test "the board screen's document title is the title made from its board" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card, { card | id = "c2" } ] ] })) model
                    |> Tuple.first
                    |> Main.document
                    |> .title
                    |> Expect.equal "(2) docket"
        , test "the style-guide screen's document title is docket whatever the board holds" <|
            \_ ->
                Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "style-guide", unsent = Nothing, touch = False, connection = Fixtures.connection }
                    |> Tuple.first
                    |> (\m -> { m | board = { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card ] ] } })
                    |> Main.document
                    |> .title
                    |> Expect.equal "docket"
        , test "the board view draws no style-guide figure" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Expect.all
                        [ Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 0)
                        , Query.has [ id "report-button" ]
                        ]
        , test "the report button is the reporter piece" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ id "report-button" ]
                    |> Query.has [ dataPiece "report-button" ]
        , test "on the mockup board the Report button reads Report, then the ~ keycap of class k" <|
            \_ ->
                pageOf (summaryLoaded mockupSessions)
                    |> Query.find [ id "report-button" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ text "Report" ]
                        , Query.index 1 >> Query.has [ keycapOf "~", class "k" ]
                        ]
        , test "the report box is the reporter piece, empty then with text" <|
            \_ ->
                Expect.all
                    [ \_ -> reporterView identity |> Query.find [ id "report-box" ] |> Query.has [ dataPiece "report-box", dataState "empty" ]
                    , \_ -> reporterViewAfter [ Main.ReportTyped "it broke" ] |> Query.find [ id "report-box" ] |> Query.has [ dataPiece "report-box", dataState "with text" ]
                    , \_ ->
                        reporterView identity
                            |> Expect.all
                                [ Query.has [ id "report-text" ]
                                , Query.has [ id "report-files" ]
                                , Query.has [ id "report-send" ]
                                , Query.has [ id "report-cancel" ]
                                ]
                    ]
                    ()
        , test "the notice is the notice piece" <|
            \_ ->
                viewAfter [ Main.ReportOpened, Main.ReportTyped "it broke", Main.ReportScrolled { x = 0, y = 0 }, Main.ReportReplied "page-1:1" (Outbox.Filed "r1") ]
                    |> Query.find [ id "report-notice" ]
                    |> Expect.all
                        [ Query.has [ dataPiece "notice" ]
                        , Query.has [ exactText "Filed r1" ]
                        ]
        , test "a card shows its question, recommendation and why" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Expect.all
                        [ Query.has [ text "Which port?" ]
                        , Query.has [ text "Use 8080" ]
                        , Query.has [ text "It is free on every machine." ]
                        ]
        , test "the first option is labelled suggested and the others by their text" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Expect.all
                        [ Query.has [ tag "button", text "8080 (suggested)" ]
                        , Query.has [ tag "button", text "9090" ]
                        ]
        , test "a source shows its briefing" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ dataPart "briefing" ]
                    |> Query.has [ text "story-1", text "the server story; the docs carry on" ]
        , test "a briefing's line break ends its first line, and the rest is folded under it" <|
            \_ ->
                viewOf [ session [ { card | briefingDoc = RichText.fromText "Where it stands.\nWhat waits on it." } ] ]
                    |> Query.find [ dataPart "briefing" ]
                    |> Expect.all
                        [ Query.find [ dataPart "first-line" ] >> Query.has [ text "Where it stands." ]
                        , Query.find [ dataPart "rest" ] >> Query.has [ text "What waits on it." ]
                        , Query.findAll [ tag "br" ] >> Query.count (Expect.equal 0)
                        ]
        , test "a detail is a details element with its title as summary, closed at first" <|
            \_ ->
                viewOf [ session [ { card | details = [ { title = "Today", body = "We log everything at info.", bodyDoc = RichText.fromText "We log everything at info.", option = Nothing } ] } ] ]
                    |> Query.find [ tag "details" ]
                    |> Expect.all
                        [ Query.has [ tag "summary", text "Today" ]
                        , Query.has [ text "We log everything at info." ]
                        , Query.hasNot [ attribute (Html.Attributes.attribute "open" "") ]
                        ]
        , test "sources are listed in the order their first ask arrived, with their cards" <|
            \_ ->
                let
                    cards : List Board.Card
                    cards =
                        [ { card | id = "c1", source = "story-2" }
                        , { card | id = "c2", source = "story-1" }
                        , { card | id = "c3", source = "story-2" }
                        ]
                in
                viewOf [ session cards ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "source" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPart "source" ] >> Query.index 0 >> Query.has [ text "story-2" ]
                        , Query.findAll [ dataPart "source" ] >> Query.index 1 >> Query.has [ text "story-1" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.count (Expect.equal 3)
                        , Query.findAll [ dataPiece "card" ] >> Query.index 0 >> Query.has [ id "card-c1" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 1 >> Query.has [ id "card-c3" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 2 >> Query.has [ id "card-c2" ]
                        ]
        , test "each source group holds its own cards and not another source's" <|
            \_ ->
                let
                    cards : List Board.Card
                    cards =
                        [ { card | id = "c1", source = "story-2" }
                        , { card | id = "c2", source = "story-1" }
                        , { card | id = "c3", source = "story-2" }
                        ]
                in
                viewOf [ session cards ]
                    |> Query.findAll [ dataPart "source" ]
                    |> Expect.all
                        [ Query.index 0
                            >> Expect.all
                                [ Query.has [ text "story-2" ]
                                , Query.has [ id "card-c1" ]
                                , Query.has [ id "card-c3" ]
                                , Query.hasNot [ id "card-c2" ]
                                ]
                        , Query.index 1
                            >> Expect.all
                                [ Query.has [ text "story-1" ]
                                , Query.has [ id "card-c2" ]
                                , Query.hasNot [ id "card-c1" ]
                                , Query.hasNot [ id "card-c3" ]
                                ]
                        ]
        , test "a sent card is not shown" <|
            \_ ->
                viewOf [ session [ { card | status = Sent, answer = "9090" }, { card | id = "c2" } ] ]
                    |> Expect.all
                        [ Query.hasNot [ id "card-c1" ]
                        , Query.has [ id "card-c2" ]
                        ]
        , test "a withdrawn card is not shown" <|
            \_ ->
                viewOf [ session [ { card | status = Withdrawn }, { card | id = "c2" } ] ]
                    |> Expect.all
                        [ Query.hasNot [ id "card-c1" ]
                        , Query.has [ id "card-c2" ]
                        ]
        , test "a project whose sessions hold only withdrawn cards is not listed" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", status = Withdrawn } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                        , Query.hasNot [ text "/work/shop" ]
                        , Query.has [ text "/work/blog" ]
                        ]
        , test "a withdrawn card leaves a stack's count" <|
            \_ ->
                viewOf [ session [ { card | status = Withdrawn }, { card | id = "c2" }, { card | id = "c3" } ] ]
                    |> Query.find [ dataPart "count" ]
                    |> Fixtures.countReads "0/2"
        , test "a board that brings the focused card withdrawn clears focus, typing and its typed text" <|
            \_ ->
                typingInC1
                    |> loaded [ session [ { card | status = Withdrawn }, { card | id = "c2" } ] ]
                    |> Expect.all
                        [ .focused >> Expect.equal Nothing
                        , .typing >> Expect.equal Nothing
                        , .typed >> Dict.get "c1" >> Expect.equal Nothing
                        ]
        , test "a board that withdraws another card leaves focus, typing and typed text" <|
            \_ ->
                typingInC1
                    |> loaded [ session [ card, { card | id = "c2", status = Withdrawn } ] ]
                    |> Expect.all
                        [ .focused >> Expect.equal (Just "c1")
                        , .typing >> Expect.equal (Just "c1")
                        , .typed >> Dict.get "c1" >> Expect.equal (Just "80")
                        ]
        , test "an answered card shows the Answered label and not the text answered: " <|
            \_ ->
                viewOf [ session [ { card | status = Answered, answer = "9090" } ] ]
                    |> Query.find [ id "card-c1" ]
                    |> Expect.all
                        [ Query.has [ class "answered-label", text "Answered" ]
                        , Query.hasNot [ text "answered: " ]
                        ]
        , test "a later card shows the parked tag and not the text later" <|
            \_ ->
                viewOf [ session [ { card | status = Later } ] ]
                    |> Query.find [ id "card-c1" ]
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-state" "parked") ]
                        , Query.has [ attribute (Html.Attributes.attribute "data-part" "tag"), exactText "parked" ]
                        , Query.hasNot [ class "status" ]
                        ]
        , test "an open card shows neither the Answered label nor the parked tag" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ id "card-c1" ]
                    |> Expect.all
                        [ Query.hasNot [ class "answered-label" ]
                        , Query.hasNot [ attribute (Html.Attributes.attribute "data-part" "tag"), exactText "parked" ]
                        ]
        , test "a typed answer shows as the chip Typed with the text and a tick" <|
            \_ ->
                viewOf [ session [ { card | status = Answered, answer = "no, drop it" } ] ]
                    |> Query.find [ class "chip-typed" ]
                    |> Query.has [ text "Typed", text "no, drop it ✓" ]
        , test "an answer equal to an option shows that option picked" <|
            \_ ->
                viewOf [ session [ { card | status = Answered, answer = "9090" } ] ]
                    |> Query.find [ class "option-picked" ]
                    |> Query.has [ exactText "9090 ✓" ]
        , test "each card shows its position among its session's shown cards, in screen order, counted from 1" <|
            \_ ->
                viewOf
                    [ session
                        [ { card | id = "c1", source = "story-2" }
                        , { card | id = "c2", source = "story-1", status = Sent, answer = "8080" }
                        , { card | id = "c3", source = "story-1" }
                        , { card | id = "c4", source = "story-2" }
                        ]
                    , sessionIn "s2" "/work/p" [ { card | id = "c5", source = "story-1" } ]
                    ]
                    |> Expect.all
                        [ positionOf "c1" "1"
                        , positionOf "c4" "2"
                        , positionOf "c3" "3"
                        , positionOf "c5" "1"
                        ]
        , test "a card that arrived later and sorts first in the board still counts after the cards kept shown" <|
            \_ ->
                shownThen
                    [ session [ { card | id = "c3", source = "build" } ] ]
                    [ session [ { card | id = "c1", source = "a" }, { card | id = "c3", source = "build" } ] ]
                    |> Main.view
                    |> Query.fromHtml
                    |> Expect.all
                        [ positionOf "c3" "1"
                        , positionOf "c1" "2"
                        ]
        , test "a model kept in a report comes back with the order it was drawn in, not today's" <|
            \_ ->
                let
                    kept : Main.Model
                    kept =
                        shownThen
                            [ sessionIn "s1" "/work/shop" [ { card | id = "c3" } ] ]
                            [ sessionIn "s2" "/work/till" [ { card | id = "c1" } ], sessionIn "s1" "/work/shop" [ { card | id = "c3" } ] ]
                in
                Decode.decodeValue Main.modelDecoder (Main.encodeModel kept)
                    |> Result.map (\restored -> List.map Tuple.first restored.layout)
                    |> Expect.equal (Ok [ "/work/shop", "/work/till" ])
        , test "a page saved without a layout decodes with its cards shown" <|
            \_ ->
                startBoardOf [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c3" ] ]
                    |> Main.encodeModel
                    |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                    |> Result.map (List.filter (\( name, _ ) -> name /= "layout") >> Encode.object)
                    |> Result.andThen (Decode.decodeValue Main.modelDecoder)
                    |> Result.withDefault model
                    |> pageOf
                    |> cardsDrawn [ "c1", "c3" ]
        , test "the park button on a card sends LaterPressed" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ tag "button", containing [ text "park" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.LaterPressed "c1")
        , describe "empty slots"
            [ describe "keep what comes after them where it is"
                (List.map
                    (\row ->
                        test row.name <|
                            \_ ->
                                pageOf row.page
                                    |> row.list
                                    |> childrenAre row.want
                    )
                    [ { name = "a lane that left while a card is focused leaves an empty node before the next lane"
                      , page =
                            focusedOnC3 [ sessionIn "s1" "/work/cafe" [ cardNamed "c1" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ dataPiece "lanes" ]
                      , want = [ Empty, Holds (dataPiece "board") ]
                      }
                    , { name = "a stack that left while a card is focused leaves an empty node before the next stack"
                      , page =
                            focusedOnC3 [ sessionIn "s1" "/work/shop" [ cardNamed "c1" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ class "board-stacks" ]
                      , want = [ Empty, Holds (dataPiece "stack") ]
                      }
                    , { name = "a flag and a source that left while a card is focused leave empty nodes before the next source"
                      , page =
                            focusedOnC3 [ flagged (sessionIn "s3" "/work/shop" [ { card | id = "c1", source = "build" }, cardNamed "c3" ]) ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ dataPiece "stack" ]
                      , want = [ Holds (class "shead"), Empty, Empty, Empty, Holds (dataPart "source"), Holds (dataPiece "send"), Holds (dataPart "remove") ]
                      }
                    , { name = "a card that left while a card is focused leaves an empty node before the next card"
                      , page =
                            focusedOnC3 [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ dataPart "source" ]
                      , want = [ Holds (dataPart "briefing"), Empty, Holds (id "card-c3") ]
                      }
                    , { name = "the focused card and the card before it, taken by one update, leave two empty nodes before the next card"
                      , page =
                            startBoardOf [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c2", cardNamed "c3" ] ]
                                |> appliedTo2 [ Main.CardFocused "c2" ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ dataPart "source" ]
                      , want = [ Holds (dataPart "briefing"), Empty, Empty, Holds (id "card-c3") ]
                      }
                    , { name = "a card that left while no card is focused leaves no empty node"
                      , page =
                            startBoardOf [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                      , list = Query.find [ dataPart "source" ]
                      , want = [ Holds (dataPart "briefing"), Holds (id "card-c3") ]
                      }
                    , { name = "a page decoded from a saved model draws its cards with no empty nodes"
                      , page =
                            focusedOnC3 [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                                |> decodedFrom
                      , list = Query.find [ dataPart "source" ]
                      , want = [ Holds (dataPart "briefing"), Holds (id "card-c3") ]
                      }
                    ]
                )
            , test "the empty slots left while c3 was focused are gone after a board update with no card focused" <|
                \_ ->
                    let
                        left : Main.Model
                        left =
                            focusedOnC3 [ sessionIn "s3" "/work/shop" [ cardNamed "c1", cardNamed "c2", cardNamed "c3" ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]

                        unfocused : Main.Model
                        unfocused =
                            left |> appliedTo2 [ Main.CardFocused "gone", Main.NoOp ]

                        updated : Main.Model
                        updated =
                            unfocused
                                |> appliedTo2 [ boardAt 3 [ sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ] ]
                    in
                    ( pageOf unfocused, pageOf updated )
                        |> Expect.all
                            [ Tuple.first
                                >> Query.find [ dataPart "source" ]
                                >> childrenAre [ Holds (dataPart "briefing"), Empty, Empty, Holds (id "card-c3") ]
                            , Tuple.second
                                >> Query.find [ dataPart "source" ]
                                >> childrenAre [ Holds (dataPart "briefing"), Holds (id "card-c3") ]
                            ]
            , test "the empty slots left while c3 was focused are gone after a board update that follows c3's clicked Send landing" <|
                \_ ->
                    let
                        answeredC3 : Board.Card
                        answeredC3 =
                            { answeredC1 | id = "c3" }

                        parkedC4 : Board.Card
                        parkedC4 =
                            { card | id = "c4", status = Later }

                        landed : Main.Model
                        landed =
                            focusedOnC3 [ sessionIn "s3" "/work/shop" [ cardNamed "c1", answeredC3, parkedC4 ] ]
                                |> loaded [ sessionIn "s3" "/work/shop" [ answeredC3, parkedC4 ] ]
                                |> appliedTo2 [ Main.SendPressed "s3", Main.ChangeReplied "page-1:1" (Sync.Landed 3) ]

                        updated : Main.Model
                        updated =
                            landed
                                |> appliedTo2
                                    [ Main.BoardChanged Nothing
                                        { notifications = Nothing
                                        , reports = []
                                        , schedulerOn = False
                                        , schedulerRuns = []
                                        , feed = []
                                        , undo = Nothing
                                        , seq = 3
                                        , home = ""
                                        , running = []
                                        , prefixes = []
                                        , units = []
                                        , sessions = [ sessionIn "s3" "/work/shop" [ { answeredC3 | status = Sent } ] ]
                                        }
                                    ]
                    in
                    ( pageOf landed, pageOf updated )
                        |> Expect.all
                            [ Tuple.first
                                >> Query.find [ dataPart "source" ]
                                >> childrenAre [ Holds (dataPart "briefing"), Empty, Empty, Holds (id "card-c4") ]
                            , Tuple.second
                                >> Query.find [ dataPart "source" ]
                                >> childrenAre [ Holds (dataPart "briefing"), Holds (id "card-c4") ]
                            ]
            ]
        , describe "after the owner's Send, cards are drawn in the order the keyboard goes, on the page and on one restored from it"
            (List.map orderRow
                [ { name = "a stack that a confirmed Send emptied, and a new card brought back, is drawn and kept last"
                  , before = [ sessionIn "s1" "/work/shop" [ answeredC1 ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        appliedTo2
                            [ Main.SendKeyed "s1"
                            , Main.ChangeReplied "page-1:1" (Sync.Landed 2)
                            , boardAt 3 [ sessionIn "s1" "/work/shop" [ sentC1, cardNamed "c4" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            ]
                  , want = [ "c3", "c4" ]
                  , startsAt = "c3"
                  }
                , { name = "a lane that a confirmed Send emptied, and a new card brought back, is drawn and kept last"
                  , before = [ sessionIn "s1" "/work/cafe" [ answeredC1 ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        appliedTo2
                            [ Main.SendKeyed "s1"
                            , Main.ChangeReplied "page-1:1" (Sync.Landed 2)
                            , boardAt 3 [ sessionIn "s1" "/work/cafe" [ sentC1, cardNamed "c4" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            ]
                  , want = [ "c3", "c4" ]
                  , startsAt = "c3"
                  }
                , { name = "a source that a confirmed Send emptied, and a new card brought back, is drawn and kept last in its stack"
                  , before = [ sessionIn "s1" "/work/shop" [ { answeredC1 | source = "build" }, { card | id = "c2", source = "lint" } ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        appliedTo2
                            [ Main.SendKeyed "s1"
                            , Main.ChangeReplied "page-1:1" (Sync.Landed 2)
                            , boardAt 3 [ sessionIn "s1" "/work/shop" [ { sentC1 | source = "build" }, { card | id = "c2", source = "lint" }, { card | id = "c4", source = "build" } ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            ]
                  , want = [ "c2", "c4", "c3" ]
                  , startsAt = "c2"
                  }
                , { name = "a new card of a source whose other card a confirmed Send took is drawn and kept after the card that stayed"
                  , before = [ sessionIn "s1" "/work/shop" [ answeredC1, cardNamed "c2" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        appliedTo2
                            [ Main.SendKeyed "s1"
                            , Main.ChangeReplied "page-1:1" (Sync.Landed 2)
                            , boardAt 3 [ sessionIn "s1" "/work/shop" [ sentC1, cardNamed "c2", cardNamed "c4" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            ]
                  , want = [ "c2", "c4", "c3" ]
                  , startsAt = "c2"
                  }
                , { name = "a Send refused after a new card arrived while it was pending leaves every card where it was"
                  , before = [ sessionIn "s1" "/work/shop" [ answeredC1 ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        appliedTo2
                            [ Main.SendKeyed "s1"
                            , boardAt 3 [ sessionIn "s1" "/work/shop" [ answeredC1, cardNamed "c4" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            , Main.ChangeReplied "page-1:1" (Sync.Refused "no")
                            ]
                  , want = [ "c1", "c4", "c3" ]
                  , startsAt = "c4"
                  }
                , { name = "a sent card that an older board shows again with a new card is drawn and kept last, ahead of the new one"
                  , before = [ sessionIn "s1" "/work/shop" [ answeredC1 ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        appliedTo2
                            [ Main.SendKeyed "s1"
                            , Main.ChangeReplied "page-1:1" (Sync.Landed 3)
                            , boardAt 2 [ sessionIn "s1" "/work/shop" [ answeredC1, cardNamed "c4" ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                            ]
                  , want = [ "c3", "c1", "c4" ]
                  , startsAt = "c3"
                  }
                , { name = "a sent card that an older board shows again, without the card that stayed in its source, is drawn and kept after the other source"
                  , before = [ sessionIn "s1" "/work/shop" [ { answeredC1 | source = "build" }, { card | id = "c2", source = "lint" }, { card | id = "c3", source = "build" } ] ]
                  , steps =
                        appliedTo2
                            [ Main.SendKeyed "s1"
                            , Main.ChangeReplied "page-1:1" (Sync.Landed 3)
                            , boardAt 2 [ sessionIn "s1" "/work/shop" [ { answeredC1 | source = "build" }, { card | id = "c2", source = "lint" } ] ]
                            ]
                  , want = [ "c2", "c1" ]
                  , startsAt = "c2"
                  }
                , { name = "a sent card that shows again when a restored page drops its saved changes is drawn and kept last"
                  , before = [ sessionIn "s1" "/work/shop" [ answeredC1 ], sessionIn "s3" "/work/shop" [ cardNamed "c3" ] ]
                  , steps =
                        appliedTo2 [ Main.SendKeyed "s1", Main.ChangeReplied "page-1:1" (Sync.Landed 2) ]
                            >> (\sent -> appliedTo2 [ Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = Just (decodedFrom sent) }), Main.UndoKeyed ] model)
                  , want = [ "c3", "c1" ]
                  , startsAt = "c3"
                  }
                ]
            )
        , describe "focus"
            [ test "CardFocused sets focused and leaves typing empty" <|
                \_ ->
                    appliedTo [ Main.CardFocused "c2" ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c2"), typingOf >> Expect.equal Nothing ]
            , test "FieldFocused sets focused and typing to the card" <|
                \_ ->
                    appliedTo [ Main.FieldFocused "c1" ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c1"), typingOf >> Expect.equal (Just "c1") ]
            , test "CardFocused on another card ends typing and moves focus" <|
                \_ ->
                    appliedTo [ Main.FieldFocused "c1", Main.CardFocused "c2" ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c2"), typingOf >> Expect.equal Nothing ]
            , test "CardFocused on the card being typed in keeps typing" <|
                \_ ->
                    appliedTo [ Main.FieldFocused "c1", Main.CardFocused "c1" ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c1"), typingOf >> Expect.equal (Just "c1") ]
            , test "FieldBlurred ends typing and keeps focus" <|
                \_ ->
                    appliedTo [ Main.FieldFocused "c1", Main.FieldBlurred "c1" ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c1"), typingOf >> Expect.equal Nothing ]
            , test "FieldBlurred of a card that is not being typed in changes nothing" <|
                \_ ->
                    appliedTo [ Main.FieldFocused "c1", Main.FieldBlurred "c2" ]
                        |> Expect.all [ focusOf >> Expect.equal (Just "c1"), typingOf >> Expect.equal (Just "c1") ]
            , test "a fresh page is focused nowhere and typing nowhere" <|
                \_ ->
                    appliedTo []
                        |> Expect.all [ focusOf >> Expect.equal Nothing, typingOf >> Expect.equal Nothing ]
            , test "the focus messages make no request" <|
                \_ ->
                    [ Main.CardFocused "c1", Main.FieldFocused "c1", Main.FieldBlurred "c1" ]
                        |> List.map (Main.requestsFor withBoard)
                        |> Expect.equal [ [], [], [] ]
            , describe "placeOf"
                (List.map
                    (\{ name, msgs, cardId, want } ->
                        test name <|
                            \_ ->
                                Main.placeOf (appliedTo msgs) (cardNamed cardId)
                                    |> Expect.equal want
                    )
                    [ { name = "the focused card is focused", msgs = [ Main.CardFocused "c1" ], cardId = "c1", want = Piece.Focused }
                    , { name = "another card stays without a place, even with an unsent draft", msgs = [ Main.TypedChanged "c2" "retry", Main.CardFocused "c1" ], cardId = "c2", want = Piece.NoPlace }
                    , { name = "the card being typed in is typing, with its typed text", msgs = [ Main.TypedChanged "c1" "retry", Main.FieldFocused "c1" ], cardId = "c1", want = Piece.Typing "retry" }
                    , { name = "a typing card with no typed text types the empty text", msgs = [ Main.TypedChanged "c1" "retry", Main.FieldFocused "c2" ], cardId = "c2", want = Piece.Typing "" }
                    , { name = "a card left after typing is focused", msgs = [ Main.FieldFocused "c1", Main.FieldBlurred "c1" ], cardId = "c1", want = Piece.Focused }
                    ]
                )
            , describe "start here"
                [ test "the first open card is where to start" <|
                    \_ ->
                        startBoard [ { card | id = "c1", status = Answered, answer = "8080" }, { card | id = "c2" }, { card | id = "c3" } ]
                            |> placesOf [ "c1", "c2", "c3" ]
                            |> Expect.equal [ Piece.NoPlace, Piece.StartHere, Piece.NoPlace ]
                , test "no card is where to start once a card is focused" <|
                    \_ ->
                        startBoard [ { card | id = "c1", status = Answered, answer = "8080" }, { card | id = "c2" }, { card | id = "c3" } ]
                            |> Main.update (Main.CardFocused "c3")
                            |> Tuple.first
                            |> placesOf [ "c1", "c2", "c3" ]
                            |> Expect.equal [ Piece.NoPlace, Piece.NoPlace, Piece.Focused ]
                , test "no card is where to start once a field is focused" <|
                    \_ ->
                        startBoard [ { card | id = "c1" }, { card | id = "c2" } ]
                            |> Main.update (Main.FieldFocused "c2")
                            |> Tuple.first
                            |> placesOf [ "c1", "c2" ]
                            |> Expect.equal [ Piece.NoPlace, Piece.Typing "" ]
                , test "with nothing open no card is where to start" <|
                    \_ ->
                        startBoard [ { card | id = "c1", status = Answered, answer = "8080" }, { card | id = "c2", status = Later } ]
                            |> placesOf [ "c1", "c2" ]
                            |> Expect.equal [ Piece.NoPlace, Piece.NoPlace ]
                , test "a sent card is not where to start" <|
                    \_ ->
                        startBoard [ { card | id = "c1", status = Sent, answer = "8080" }, { card | id = "c2" } ]
                            |> placesOf [ "c1", "c2" ]
                            |> Expect.equal [ Piece.NoPlace, Piece.StartHere ]
                , test "a sent card does not set the source order the page draws" <|
                    \_ ->
                        startBoard
                            [ { card | id = "c1", source = "b", status = Sent, answer = "8080" }
                            , { card | id = "c2", source = "a" }
                            , { card | id = "c3", source = "b" }
                            ]
                            |> placesOf [ "c1", "c2", "c3" ]
                            |> Expect.equal [ Piece.NoPlace, Piece.StartHere, Piece.NoPlace ]
                , test "a first stack with nothing open leaves the start to the next stack's first open card" <|
                    \_ ->
                        startBoardOf
                            [ sessionIn "s1" "/work/shop" [ { card | id = "c1", status = Answered, answer = "8080" }, { card | id = "c2", status = Later } ]
                            , sessionIn "s2" "/work/shop" [ { card | id = "c5", source = "story-2", question = "Keep the logs?" } ]
                            ]
                            |> placesOf [ "c1", "c2", "c5" ]
                            |> Expect.equal [ Piece.NoPlace, Piece.NoPlace, Piece.StartHere ]
                , test "projects are taken by first appearance, not by name" <|
                    \_ ->
                        startBoardOf
                            [ sessionIn "s1" "/work/zed" [ { card | id = "c1" } ]
                            , sessionIn "s2" "/work/alpha" [ { card | id = "c2" } ]
                            ]
                            |> placesOf [ "c1", "c2" ]
                            |> Expect.equal [ Piece.StartHere, Piece.NoPlace ]
                , test "a session's later source group follows the earlier one" <|
                    \_ ->
                        startBoard
                            [ { card | id = "c1", source = "a", status = Answered, answer = "8080" }
                            , { card | id = "c2", source = "b" }
                            , { card | id = "c3", source = "a" }
                            ]
                            |> placesOf [ "c1", "c2", "c3" ]
                            |> Expect.equal [ Piece.NoPlace, Piece.NoPlace, Piece.StartHere ]
                , test "a lane that comes ahead in the board but after the shown lane does not take the start" <|
                    \_ ->
                        shownThen
                            [ sessionIn "s1" "/work/shop" [ { card | id = "c3" } ] ]
                            [ sessionIn "s2" "/work/till" [ { card | id = "c1" } ], sessionIn "s1" "/work/shop" [ { card | id = "c3" } ] ]
                            |> placesOf [ "c1", "c3" ]
                            |> Expect.equal [ Piece.NoPlace, Piece.StartHere ]
                , test "a source group that comes ahead in the board but after the shown group does not take the start" <|
                    \_ ->
                        shownThen
                            [ sessionIn "s1" "/work/shop" [ { card | id = "c3", source = "b" } ] ]
                            [ sessionIn "s1" "/work/shop" [ { card | id = "c1", source = "a" }, { card | id = "c3", source = "b" } ] ]
                            |> placesOf [ "c1", "c3" ]
                            |> Expect.equal [ Piece.NoPlace, Piece.StartHere ]
                , test "exactly one card on the page shows the Start here tag" <|
                    \_ ->
                        focusView [] threeCards
                            |> Query.findAll [ dataPart "tag", exactText "Start here" ]
                            |> Query.count (Expect.equal 1)
                , test "no card shows the Start here tag once a card is focused" <|
                    \_ ->
                        focusView [ Main.CardFocused "c2" ] threeCards
                            |> Query.findAll [ dataPart "tag", exactText "Start here" ]
                            |> Query.count (Expect.equal 0)
                ]
            , test "an answered card keeps its answer state and gets the place" <|
                \_ ->
                    focusView [ Main.CardFocused "c1" ] [ { card | status = Answered, answer = "9090" } ]
                        |> Query.find [ id "card-c1" ]
                        |> Expect.all
                            [ Query.has [ attribute (Html.Attributes.attribute "data-state" "answered, picked") ]
                            , Query.has [ attribute (Html.Attributes.attribute "data-place" "focused") ]
                            ]
            , test "a parked card keeps its answer state and gets the place" <|
                \_ ->
                    focusView [ Main.CardFocused "c1" ] [ { card | status = Later } ]
                        |> Query.find [ id "card-c1" ]
                        |> Expect.all
                            [ Query.has [ attribute (Html.Attributes.attribute "data-state" "parked") ]
                            , Query.has [ attribute (Html.Attributes.attribute "data-place" "focused") ]
                            ]
            , test "the focused card is data-place focused and the others none" <|
                \_ ->
                    focusView [ Main.CardFocused "c2" ] threeCards
                        |> Expect.all
                            [ placeOn "c1" "none"
                            , placeOn "c2" "focused"
                            , placeOn "c3" "none"
                            ]
            , test "the card being typed in is data-place typing and shows the tag Typing" <|
                \_ ->
                    focusView [ Main.FieldFocused "c1" ] threeCards
                        |> Expect.all
                            [ placeOn "c1" "typing"
                            , Query.find [ id "card-c1" ] >> Query.has [ dataPart "tag", text "Typing" ]
                            , Query.find [ id "card-c2" ] >> Query.hasNot [ dataPart "tag" ]
                            ]
            , test "the stack of the focused card is active and shows the label active" <|
                \_ ->
                    focusView [ Main.CardFocused "c2" ] threeCards
                        |> Expect.all
                            [ stackOfSession "s1" >> Query.has [ dataState "active", dataPart "active-label", text "active" ]
                            , stackOfSession "s3" >> Query.has [ dataState "inactive" ]
                            , stackOfSession "s3" >> Query.hasNot [ dataPart "active-label" ]
                            ]
            , test "no stack is active before a card is focused" <|
                \_ ->
                    focusView [] threeCards
                        |> Expect.all
                            [ stackOfSession "s1" >> Query.has [ dataState "inactive" ]
                            , stackOfSession "s3" >> Query.has [ dataState "inactive" ]
                            , Query.hasNot [ dataPart "active-label" ]
                            ]
            , test "a card that was sent no longer makes its session's stack active" <|
                \_ ->
                    focusView [ Main.CardFocused "c1" ]
                        [ { card | id = "c1", status = Sent, answer = "8080" }
                        , { card | id = "c2" }
                        , { card | id = "c3" }
                        ]
                        |> Expect.all
                            [ stackOfSession "s1" >> Query.has [ dataState "inactive" ]
                            , Query.hasNot [ dataPart "active-label" ]
                            ]
            , test "focusin on a card sends CardFocused with its id" <|
                \_ ->
                    focusView [] threeCards
                        |> Query.find [ id "card-c2" ]
                        |> Event.simulate (Event.custom "focusin" (Encode.object []))
                        |> Event.expect (Main.CardFocused "c2")
            , test "a click on a card's typed chip sends ChipPressed with its id" <|
                \_ ->
                    focusView [] [ { card | status = Answered, answer = "Ledger" } ]
                        |> Query.find [ id "card-c1" ]
                        |> Query.find [ class "chip-typed" ]
                        |> Event.simulate Event.click
                        |> Event.expect (Main.ChipPressed "c1")
            , test "focus on a card's field sends FieldFocused with its id" <|
                \_ ->
                    focusView [] threeCards
                        |> Query.find [ id "card-c3" ]
                        |> Query.find [ tag "textarea" ]
                        |> Event.simulate (Event.custom "focus" (Encode.object []))
                        |> Event.expect (Main.FieldFocused "c3")
            , test "blur on a card's field sends FieldBlurred with its id" <|
                \_ ->
                    focusView [] threeCards
                        |> Query.find [ id "card-c3" ]
                        |> Query.find [ tag "textarea" ]
                        |> Event.simulate (Event.custom "blur" (Encode.object []))
                        |> Event.expect (Main.FieldBlurred "c3")
            ]
        , describe "answerOf"
            (List.map
                (\( name, c, want ) ->
                    test name <|
                        \_ -> Main.answerOf c |> Expect.equal want
                )
                [ ( "an open card is open", card, Piece.Open )
                , ( "a later card is parked", { card | status = Later }, Piece.Parked )
                , ( "an answer equal to an option is picked", { card | status = Answered, answer = "9090" }, Piece.Picked "9090" )
                , ( "an answer that is no option is typed", { card | status = Answered, answer = "no, drop it" }, Piece.Typed "no, drop it" )
                ]
            )
        , test "the send button reads Send 0 answers and is disabled when nothing is answered" <|
            \_ ->
                viewOf [ session [ card, { card | id = "c2", status = Later } ] ]
                    |> Query.find [ dataPiece "send" ]
                    |> Expect.all
                        [ Query.has [ dataState "nothing answered" ]
                        , Query.has [ text "Send 0 answers" ]
                        , Query.find [ tag "button" ] >> Query.has [ disabled True ]
                        ]
        , test "the send button reads Send 1 answer and is enabled with one answered card" <|
            \_ ->
                viewOf [ session [ { card | status = Answered, answer = "8080" }, { card | id = "c2" } ] ]
                    |> Query.find [ dataPiece "send" ]
                    |> Expect.all
                        [ Query.has [ dataState "with answers" ]
                        , Query.has [ text "Send 1 answer" ]
                        , Query.find [ tag "button" ] >> Query.has [ disabled False ]
                        ]
        , test "the send button reads Send 2 answers with two answered cards, not counting sent ones" <|
            \_ ->
                viewOf
                    [ session
                        [ { card | status = Answered, answer = "8080" }
                        , { card | id = "c2", status = Answered, answer = "x" }
                        , { card | id = "c3", status = Sent, answer = "y" }
                        ]
                    ]
                    |> Query.find [ dataPiece "send" ]
                    |> Query.has [ text "Send 2 answers" ]
        , test "pressing an option button produces the message that answers the card with the option" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ tag "button", containing [ text "8080" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.AnswerPressed "c1" "8080")
        , test "pressing Send produces the message that sends the session" <|
            \_ ->
                viewOf [ session [ { card | status = Answered, answer = "8080" } ] ]
                    |> Query.find [ dataPiece "send" ]
                    |> Query.find [ tag "button" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.SendPressed "s1")
        , test "typing in a card's field produces the message that changes its text" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ tag "textarea" ]
                    |> Event.simulate (Event.input "no, drop it")
                    |> Event.expect (Main.TypedChanged "c1" "no, drop it")
        , test "pressing Enter in a card's field produces the message that keys in the typed answer" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ tag "textarea" ]
                    |> Event.simulate (Event.custom "keydown" (Encode.object [ ( "key", Encode.string "Enter" ), ( "shiftKey", Encode.bool False ) ]))
                    |> Event.expect (Main.TypedKeyed "c1")
        , test "pressing Use produces the message that uses the typed answer" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ tag "button", containing [ text "Use" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.TypedUsed "c1")
        , test "using a typed answer makes the answer request with the typed text" <|
            \_ ->
                Main.requestsFor (typed "c1" "no, drop it") (Main.TypedUsed "c1")
                    |> Expect.equal [ Api.answerRequest "page-1" "page-1:1" "c1" "no, drop it" ]
        , test "using a typed answer clears the field" <|
            \_ ->
                typed "c1" "no, drop it"
                    |> Main.update (Main.TypedUsed "c1")
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ tag "textarea" ]
                    |> Query.has [ attribute (Html.Attributes.value "") ]
        , test "the field shows what was typed until it is used" <|
            \_ ->
                typed "c1" "no, drop it"
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ tag "textarea" ]
                    |> Query.has [ attribute (Html.Attributes.value "no, drop it") ]
        , test "using a blank typed answer makes no request" <|
            \_ ->
                Main.requestsFor (typed "c1" "   ") (Main.TypedUsed "c1")
                    |> Expect.equal []
        , test "using an empty field makes no request" <|
            \_ ->
                Main.requestsFor withBoard (Main.TypedUsed "c1")
                    |> Expect.equal []
        , test "pressing an option makes the answer request with the page id the page started with" <|
            \_ ->
                Main.requestsFor model (Main.AnswerPressed "c1" "9090")
                    |> Expect.equal [ Api.answerRequest "page-1" "page-1:1" "c1" "9090" ]
        , test "pressing later makes the later request with the page id" <|
            \_ ->
                Main.requestsFor model (Main.LaterPressed "c2")
                    |> Expect.equal [ Api.laterRequest "page-1" "page-1:1" "c2" ]
        , test "pressing Send makes the send request with the page id" <|
            \_ ->
                let
                    answeredBoard : Board.Board
                    answeredBoard =
                        { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ { card | status = Answered, answer = "8080" } ] ] }

                    withAnswer : Main.Model
                    withAnswer =
                        Main.update (Main.BoardLoaded Nothing (Ok answeredBoard)) model
                            |> Tuple.first
                in
                Main.requestsFor withAnswer (Main.SendPressed "s1")
                    |> Expect.equal [ Api.sendRequest "page-1" "page-1:1" "s1" ]
        , test "each session is a stack in the inactive state with its session name" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.has [ dataState "inactive" ]
                        , Query.find [ dataPart "session" ] >> Query.has [ exactText "s1" ]
                        ]
        , test "a stack shows a source with its briefing line for each source" <|
            \_ ->
                viewOf [ session [ card, { card | id = "c2", source = "story-2", briefingDoc = RichText.fromText "the README" } ] ]
                    |> Query.findAll [ dataPart "source" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ text "story-1", text "the server story; the docs carry on" ]
                        , Query.index 1 >> Query.has [ text "story-2", text "the README" ]
                        ]
        , test "a stack counts its answered cards over all its cards, a parked card counting as left" <|
            \_ ->
                viewOf
                    [ session
                        [ { card | status = Answered, answer = "8080" }
                        , { card | id = "c2", status = Later }
                        , { card | id = "c3" }
                        ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c4" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "count" ] >> Query.index 0 >> Fixtures.countReads "1/3"
                        , Query.findAll [ dataPart "count" ] >> Query.index 1 >> Fixtures.countReads "0/1"
                        ]
        , test "the board's Work section is the work piece holding a project, a session and one unit piece per unit, in the board's order" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ workUnit "dk-1", workUnit "dk-2" ], sessions = [] })) onWork
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ dataPiece "work" ]
                    |> Expect.all
                        [ Query.has [ dataState "default", id "work" ]
                        , Query.findAll [ dataPiece "work-project" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "name" ] >> Query.has [ exactText "/work/p" ]
                        , Query.find [ dataPiece "work-session" ] >> Query.find [ dataPart "label" ] >> Query.has [ exactText "no session" ]
                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "unit" ] >> Query.index 0 >> Query.has [ dataState "working", text "dk-1" ]
                        , Query.findAll [ dataPiece "unit" ] >> Query.index 1 >> Query.has [ text "dk-2" ]
                        ]
        , test "the Work section groups units by project, then by the session their record names, labelled by its name" <|
            \_ ->
                Main.update
                    (Main.BoardLoaded Nothing
                        (Ok
                            { notifications = Nothing
                            , reports = []
                            , schedulerOn = False
                            , schedulerRuns = []
                            , feed = []
                            , undo = Nothing
                            , seq = 1
                            , home = ""
                            , running = []
                            , prefixes = []
                            , units =
                                [ unitOf "dk-1" "docket" "s-1a2b3c4d5e" "Docket dispatch"
                                , unitOf "dk-2" "docket" "s-9f8e7d6c5b" ""
                                , unitOf "dk-3" "blog" "s-1a2b3c4d5e" "Docket dispatch"
                                ]
                            , sessions = []
                            }
                        )
                    )
                    onWork
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ id "work" ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "work-project" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "work-project" ] >> Query.index 0 >> Query.find [ dataPart "name" ] >> Query.has [ exactText "blog" ]
                        , Query.findAll [ dataPiece "work-project" ] >> Query.index 1 >> Query.find [ dataPart "name" ] >> Query.has [ exactText "docket" ]
                        , Query.findAll [ dataPiece "work-project" ] >> Query.index 1 >> Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "work-session" ] >> Query.index 1 >> Query.find [ dataPart "label" ] >> Query.has [ exactText "Docket dispatch" ]
                        , Query.findAll [ dataPiece "work-session" ] >> Query.index 2 >> Query.find [ dataPart "label" ] >> Query.has [ exactText "s-9f8e7d" ]
                        ]
        , test "a session's line says how many of its open and parked asks wait on the owner" <|
            \_ ->
                Main.update
                    (Main.BoardLoaded Nothing
                        (Ok
                            { notifications = Nothing
                            , reports = []
                            , schedulerOn = False
                            , schedulerRuns = []
                            , feed = []
                            , undo = Nothing
                            , seq = 1
                            , home = ""
                            , running = []
                            , prefixes = []
                            , units = [ unitOf "dk-1" "/work/p" "s1" "Docket dispatch" ]
                            , sessions =
                                [ session [ card, { card | id = "c2", status = Later }, { card | id = "c3", status = Answered, answer = "8080" } ] ]
                            }
                        )
                    )
                    onWork
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ dataPiece "work-session" ]
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.has [ exactText "2 threads waiting" ]
        , test "Work lists every running session in its project, with its status, threads, units and mark" <|
            \_ ->
                onWork
                    |> Main.update (runningLoaded [ dispatching, planning, fixing ])
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ id "work" ]
                    |> Query.findAll [ dataPiece "work-project" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0
                            >> Expect.all
                                [ Query.find [ dataPart "name" ] >> Query.has [ exactText "docket" ]
                                , Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 2)
                                , Query.findAll [ dataPiece "work-session" ]
                                    >> Query.index 0
                                    >> Expect.all
                                        [ Query.find [ dataPart "label" ] >> Query.has [ exactText "Docket dispatch" ]
                                        , Query.find [ dataPart "status" ] >> Query.has [ exactText "busy" ]
                                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.equal 1)
                                        , Query.hasNot [ exactText "without docket" ]
                                        ]
                                , Query.findAll [ dataPiece "work-session" ]
                                    >> Query.index 1
                                    >> Expect.all
                                        [ Query.find [ dataPart "label" ] >> Query.has [ exactText "Plan the backlog" ]
                                        , Query.find [ dataPart "status" ] >> Query.has [ exactText "idle" ]
                                        , Query.find [ dataPart "waiting" ] >> Query.has [ exactText "2 threads waiting" ]
                                        , Query.findAll [ dataPiece "unit" ] >> Query.count (Expect.equal 0)
                                        , Query.hasNot [ exactText "without docket" ]
                                        ]
                                ]
                        , Query.index 1
                            >> Expect.all
                                [ Query.find [ dataPart "name" ] >> Query.has [ exactText "shop" ]
                                , Query.find [ dataPart "label" ] >> Query.has [ exactText "Fix fonts" ]
                                , Query.find [ dataPart "status" ] >> Query.has [ exactText "idle" ]
                                , Query.find [ dataPart "no-docket" ] >> Query.has [ exactText "without docket" ]
                                ]
                        ]
        , test "a session waiting in its terminal marks its project's header and no other" <|
            \_ ->
                onWork
                    |> Main.update (runningLoaded [ planning, { fixing | status = "waiting", waitingFor = "permission prompt" }, tidying ])
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.findAll [ dataPiece "work-project" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.find [ dataPart "header" ] >> Query.has [ attribute (Html.Attributes.attribute "data-blocked" "false") ]
                        , Query.index 1 >> Query.find [ dataPart "header" ] >> Query.has [ attribute (Html.Attributes.attribute "data-blocked" "true") ]
                        ]
        , test "a board that differs only in the running sessions drops the ended one from Work" <|
            \_ ->
                onWork
                    |> Main.update (runningLoaded [ planning, fixing ])
                    |> Tuple.first
                    |> Main.update (runningLoaded [ fixing ])
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ id "work" ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 2)
                        , Query.has [ text "Fix fonts" ]
                        , Query.hasNot [ text "Plan the backlog" ]
                        ]
        , test "the threads of an ended session stay on Threads" <|
            \_ ->
                Fixtures.fresh
                    |> Main.update (runningLoaded [ planning ])
                    |> Tuple.first
                    |> Main.update (runningLoaded [])
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPiece "card" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "card" ] >> Query.index 0 >> Query.has [ id "card-c1" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 1 >> Query.has [ id "card-c2" ]
                        ]
        , test "a session removed on Threads keeps its Work line" <|
            \_ ->
                onWork
                    |> Main.update (runningLoaded [ planning ])
                    |> Tuple.first
                    |> Main.update (Main.RemovePressed "s2")
                    |> Tuple.first
                    |> Main.update (Main.RemoveConfirmed "s2")
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.findAll [ dataPiece "work-session", containing [ dataPart "label", exactText "Plan the backlog" ] ]
                    |> Query.count (Expect.equal 1)
        , describe "a unit's progress on the Work tab counts to the last board reply"
            (let
                at : Int -> Time.Posix
                at minutes =
                    -- minutes after 2026-12-26T00:00:00Z
                    Time.millisToPosix (1798243200000 + minutes * 60000)

                dispatch : Board.Unit
                dispatch =
                    { unit | progress = Just { stories = 4, storiesDone = 1, lastStep = "dk-9.2", started = at (7 * 60), timedTo = at (10 * 60), worked = 7200, waited = 1500, storyTimes = [] } }

                dispatchLoaded : List Main.Msg
                dispatchLoaded =
                    [ Main.ClockRead 0
                    , Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ dispatch ], sessions = [] })
                    ]
             in
             List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            List.foldl (\msg m -> Main.update msg m |> Tuple.first) onWork (dispatchLoaded ++ row.msgs)
                                |> Main.view
                                |> Query.fromHtml
                                |> Query.find [ id "work" ]
                                |> Query.find [ dataPart "progress" ]
                                |> Query.has [ exactText row.want ]
                )
                [ { name = "the first reply", msgs = [ Main.ReplyTimed (at (10 * 60 + 10)) ], want = "dk-9.2 · 1 of 4 stories done · 2 h 10 min worked · 25 min waiting on you · no estimate until the next story is done" }
                , { name = "a later reply of an unchanged board moves it on", msgs = [ Main.ReplyTimed (at (10 * 60 + 10)), Main.BoardUnchanged, Main.ReplyTimed (at (10 * 60 + 20)) ], want = "dk-9.2 · 1 of 4 stories done · 2 h 20 min worked · 25 min waiting on you · no estimate until the next story is done" }
                , { name = "a tick with no reply does not", msgs = [ Main.ReplyTimed (at (10 * 60 + 10)), Main.Tick (at (10 * 60 + 30)) ], want = "dk-9.2 · 1 of 4 stories done · 2 h 10 min worked · 25 min waiting on you · no estimate until the next story is done" }
                ]
            )
        , test "clicking a unit's line sends UnitToggled with its project and unit" <|
            \_ ->
                closedWorkOf unit
                    |> Query.find [ dataPiece "unit" ]
                    |> Query.find [ class "unit-line" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.UnitToggled "docket" "dk-9")
        , test "clicking a unit's id sends BeadOpened with the id and the unit's project name" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [ "dk" ], units = [ unit ], sessions = [] })) onWork
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ id "work" ]
                    |> Query.find [ dataPiece "unit" ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.BeadOpened "dk-9" "docket")
        , test "pointing at a unit's id sends BeadHovered with the id, the unit's project name and the anchor" <|
            \_ ->
                workBeadLink
                    |> Event.simulate (Event.custom "mouseenter" unitEnterEvent)
                    |> Event.expect (Main.BeadHovered "dk-9" "docket" { left = 10, bottom = 36 })
        , test "moving off a unit's id sends BeadHoverEnded" <|
            \_ ->
                workBeadLink
                    |> Event.simulate (Event.custom "mouseleave" (Encode.object []))
                    |> Event.expect Main.BeadHoverEnded
        , test "a unit's details are hidden until its line is toggled, and hidden again by a second toggle" <|
            \_ ->
                let
                    toggled : Main.Msg
                    toggled =
                        Main.UnitToggled "docket" "dk-9"

                    detailsCount : Main.Model -> Expect.Expectation
                    detailsCount m =
                        Main.view m |> Query.fromHtml |> Query.findAll [ dataPart "details" ] |> Query.count (Expect.equal 0)

                    openCount : Main.Model -> Expect.Expectation
                    openCount m =
                        Main.view m |> Query.fromHtml |> Query.findAll [ dataPart "details" ] |> Query.count (Expect.equal 1)

                    withUnit : Main.Model
                    withUnit =
                        Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ unit ], sessions = [] })) onWork |> Tuple.first
                in
                Expect.all
                    [ detailsCount
                    , \m -> Main.update toggled m |> Tuple.first |> openCount
                    , \m -> Main.update toggled m |> Tuple.first |> Main.update toggled |> Tuple.first |> detailsCount
                    ]
                    withUnit
        , test "toggling one unit leaves another's details hidden" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ unit, { unit | unit = "dk-10" } ], sessions = [] })) onWork
                    |> Tuple.first
                    |> Main.update (Main.UnitToggled "docket" "dk-9")
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.findAll [ dataPart "details" ]
                    |> Query.count (Expect.equal 1)
        , test "toggling a unit issues no request" <|
            \_ ->
                Main.requestsFor onWork (Main.UnitToggled "docket" "dk-9")
                    |> Expect.equal []
        , test "a unit opened stays open when a later board is polled in" <|
            \_ ->
                let
                    first : Board.Unit
                    first =
                        { unit | unit = "dk-1", step = "reading" }

                    second : Board.Unit
                    second =
                        { unit | unit = "dk-2", step = "writing" }
                in
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ first, second ], sessions = [] })) onWork
                    |> Tuple.first
                    |> Main.update (Main.UnitToggled "docket" "dk-2")
                    |> Tuple.first
                    |> Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [], units = [ { first | step = "styling the view" }, second ], sessions = [] }))
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.findAll [ dataPart "details" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPart "details" ] >> Query.has [ dataPart "step", exactText "writing" ]
                        , Query.hasNot [ text "styling the view" ]
                        ]
        , test "the open units survive encodeModel and modelDecoder" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ unit ], sessions = [] })) onWork
                    |> Tuple.first
                    |> Main.update (Main.UnitToggled "docket" "dk-9")
                    |> Tuple.first
                    |> Main.encodeModel
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (Main.view >> Query.fromHtml >> Query.findAll [ dataPart "details" ] >> Query.count (Expect.equal 1))
                    |> Result.withDefault (Expect.fail "the model did not decode")
        , test "a saved model without openUnits decodes with every unit closed" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ unit ], sessions = [] })) onWork
                    |> Tuple.first
                    |> Main.encodeModel
                    |> Decode.decodeValue (Decode.dict Decode.value)
                    |> Result.map (Dict.remove "openUnits" >> Encode.dict identity identity)
                    |> Result.andThen (Decode.decodeValue Main.modelDecoder)
                    |> Result.map (Main.view >> Query.fromHtml >> Query.findAll [ dataPart "details" ] >> Query.count (Expect.equal 0))
                    |> Result.withDefault (Expect.fail "the model did not decode")
        , test "each session's line on the Work tab has an id of its project and the session's current id" <|
            \_ ->
                let
                    running : Board.Running
                    running =
                        Fixtures.running "S1"

                    board : Board.Board
                    board =
                        { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [ { running | formerly = [ "S0" ] } ], prefixes = [], units = [ unitOf "al-1" "alpha" "S0" "", unitOf "be-1" "beta" "S1" "" ], sessions = [] }
                in
                onWork
                    |> Main.update (Main.BoardLoaded Nothing (Ok board))
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.findAll [ id "work-line/alpha/S1", dataPiece "work-session", containing [ exactText "al-1" ] ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ id "work-line/beta/S1", dataPiece "work-session", containing [ exactText "be-1" ] ] >> Query.count (Expect.equal 1)
                        ]
        , test "a press on a bead's session jumps to that session's line under its project" <|
            \_ ->
                Main.stackToScroll (Main.WorkSessionPressed "alpha" "S1")
                    |> Expect.equal (Just ( "work-line/alpha/S1", Main.Jump ))
        , test "clicking a project's header sends ProjectToggled with its name" <|
            \_ ->
                closedWorkOf unit
                    |> Query.find [ dataPiece "work-project" ]
                    |> Query.find [ dataPart "header" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.ProjectToggled "docket")
        , test "a project is unfolded until toggled, folded by one toggle and unfolded by a second" <|
            \_ ->
                let
                    toggled : Main.Msg
                    toggled =
                        Main.ProjectToggled "docket"

                    unfolded : Main.Model -> Expect.Expectation
                    unfolded m =
                        Main.view m |> Query.fromHtml |> Query.findAll [ dataPiece "work-session" ] |> Query.count (Expect.equal 1)

                    folded : Main.Model -> Expect.Expectation
                    folded m =
                        Main.view m |> Query.fromHtml |> Query.findAll [ dataPiece "work-session" ] |> Query.count (Expect.equal 0)

                    withUnit : Main.Model
                    withUnit =
                        Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ unit ], sessions = [] })) onWork |> Tuple.first
                in
                Expect.all
                    [ unfolded
                    , \m -> Main.update toggled m |> Tuple.first |> folded
                    , \m -> Main.update toggled m |> Tuple.first |> Main.update toggled |> Tuple.first |> unfolded
                    ]
                    withUnit
        , test "toggling a project issues no request" <|
            \_ ->
                Main.requestsFor onWork (Main.ProjectToggled "docket")
                    |> Expect.equal []
        , test "a folded project stays folded with its summary following a polled board, and another project stays unfolded" <|
            \_ ->
                let
                    board : Int -> String -> Result Http.Error Board.Board
                    board seq standing =
                        Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [ { unit | standing = standing }, { unit | unit = "dk-1", project = "blog" } ], sessions = [] }
                in
                Main.update (Main.BoardLoaded Nothing (board 1 "working")) onWork
                    |> Tuple.first
                    |> Main.update (Main.ProjectToggled "docket")
                    |> Tuple.first
                    |> Main.update (Main.BoardLoaded Nothing (board 2 "done"))
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.findAll [ dataPiece "work-project" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ dataState "unfolded" ]
                        , Query.index 1 >> Query.has [ dataState "folded" ]
                        , Query.index 1 >> Query.find [ dataPart "summary" ] >> Query.has [ exactText "✓1" ]
                        , Query.index 1 >> Query.findAll [ dataPiece "work-session" ] >> Query.count (Expect.equal 0)
                        ]
        , test "a folded project's header sums the asks waiting of all its sessions" <|
            \_ ->
                Main.update
                    (Main.BoardLoaded Nothing
                        (Ok
                            { notifications = Nothing
                            , reports = []
                            , schedulerOn = False
                            , schedulerRuns = []
                            , feed = []
                            , undo = Nothing
                            , seq = 1
                            , home = ""
                            , running = []
                            , prefixes = []
                            , units = [ unitOf "dk-1" "docket" "s1" "One", unitOf "dk-2" "docket" "s2" "Two" ]
                            , sessions =
                                [ sessionIn "s1" "docket" [ card, { card | id = "c2", status = Later } ]
                                , sessionIn "s2" "docket" [ { card | id = "c3" } ]
                                ]
                            }
                        )
                    )
                    onWork
                    |> Tuple.first
                    |> Main.update (Main.ProjectToggled "docket")
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ dataPiece "work-project" ]
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.has [ exactText "3 threads waiting" ]
        , test "units opened before a fold show their details again after the project is unfolded" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ { unit | unit = "dk-1" }, { unit | unit = "dk-2", branch = "worktree-dk-2" } ], sessions = [] })) onWork
                    |> Tuple.first
                    |> Main.update (Main.UnitToggled "docket" "dk-2")
                    |> Tuple.first
                    |> Main.update (Main.ProjectToggled "docket")
                    |> Tuple.first
                    |> Main.update (Main.ProjectToggled "docket")
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.findAll [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.index 1 >> Expect.all [ Query.find [ dataPart "id" ] >> Query.has [ exactText "dk-2" ], Query.find [ dataPart "details" ] >> Query.find [ dataPart "branch" ] >> Query.has [ exactText "worktree-dk-2" ] ]
                        , Query.index 0 >> Query.hasNot [ dataPart "details" ]
                        ]
        , test "the folded projects survive encodeModel and modelDecoder" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ unit ], sessions = [] })) onWork
                    |> Tuple.first
                    |> Main.update (Main.ProjectToggled "docket")
                    |> Tuple.first
                    |> Main.encodeModel
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (Main.view >> Query.fromHtml >> Query.find [ dataPiece "work-project" ] >> Query.has [ dataState "folded" ])
                    |> Result.withDefault (Expect.fail "the model did not decode")
        , test "the snapshot lists the folded projects only when something is folded" <|
            \_ ->
                let
                    foldedKey : Main.Model -> Result Decode.Error (Maybe (List String))
                    foldedKey m =
                        Main.encodeModel m |> Decode.decodeValue (Decode.maybe (Decode.field "foldedProjects" (Decode.list Decode.string)))
                in
                Expect.all
                    [ \m -> foldedKey m |> Expect.equal (Ok Nothing)
                    , \m -> Main.update (Main.ProjectToggled "docket") m |> Tuple.first |> foldedKey |> Expect.equal (Ok (Just [ "docket" ]))
                    , \m -> Main.update (Main.ProjectToggled "docket") m |> Tuple.first |> Main.update (Main.ProjectToggled "docket") |> Tuple.first |> foldedKey |> Expect.equal (Ok Nothing)
                    ]
                    onWork
        , test "a saved model without foldedProjects decodes with every project unfolded" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ unit ], sessions = [] })) onWork
                    |> Tuple.first
                    |> Main.update (Main.ProjectToggled "docket")
                    |> Tuple.first
                    |> Main.encodeModel
                    |> Decode.decodeValue (Decode.dict Decode.value)
                    |> Result.map (Dict.remove "foldedProjects" >> Encode.dict identity identity)
                    |> Result.andThen (Decode.decodeValue Main.modelDecoder)
                    |> Result.map (Main.view >> Query.fromHtml >> Query.find [ dataPiece "work-project" ] >> Query.has [ dataState "unfolded" ])
                    |> Result.withDefault (Expect.fail "the model did not decode")
        , test "a sent card leaves a stack's count" <|
            \_ ->
                viewOf
                    [ session
                        [ { card | status = Sent, answer = "8080" }
                        , { card | id = "c2" }
                        , { card | id = "c3" }
                        ]
                    ]
                    |> Query.find [ dataPart "count" ]
                    |> Fixtures.countReads "0/2"
        , test "a project is one board heading with its sessions' stacks inside it" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "board" ] >> Query.count (Expect.equal 1)
                        , Query.find [ dataPiece "board" ] >> Query.find [ dataPart "project" ] >> Query.has [ tag "h2", exactText "/work/shop" ]
                        , Query.find [ dataPiece "board" ] >> Query.find [ class "board-stacks" ] >> Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 2)
                        ]
        , test "projects are headed once each in order of first appearance, with their sessions' cards grouped under them" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", source = "story-1" } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2", source = "post-7" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3", source = "story-4" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "board" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "board" ] >> Query.index 0 >> Query.has [ dataPart "project", text "/work/shop", id "card-c1", id "card-c3" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 0 >> Query.hasNot [ id "card-c2" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 1 >> Query.has [ dataPart "project", text "/work/blog", id "card-c2" ]
                        , Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ tag "h2" ] >> Query.index 0 >> Query.has [ text "/work/shop" ]
                        , Query.findAll [ tag "h2" ] >> Query.index 1 >> Query.has [ text "/work/blog" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 0 >> Query.has [ id "card-c1" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 1 >> Query.has [ id "card-c3" ]
                        , Query.findAll [ dataPiece "card" ] >> Query.index 2 >> Query.has [ id "card-c2" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 0 >> Query.has [ dataPart "session", text "s1", text "story-1", id "card-c1" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 1 >> Query.has [ dataPart "session", text "s3", text "story-4", id "card-c3" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 2 >> Query.has [ dataPart "session", text "s2", text "post-7", id "card-c2" ]
                        ]
        , test "projects keep the order of their first ask ever posted, even when that session is fully sent" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", status = Sent, answer = "8080" } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ tag "h2" ] >> Query.index 0 >> Query.has [ text "/work/shop" ]
                        , Query.findAll [ tag "h2" ] >> Query.index 1 >> Query.has [ text "/work/blog" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 0 >> Query.has [ id "card-c3" ]
                        , Query.findAll [ dataPiece "board" ] >> Query.index 1 >> Query.has [ id "card-c2" ]
                        ]
        , test "a project whose sessions are all sent is not listed" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", status = Sent, answer = "8080" } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                        , Query.hasNot [ text "/work/shop" ]
                        , Query.has [ text "/work/blog" ]
                        ]
        , test "each listed session has a heading with its id" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ dataPiece "stack" ] >> Query.index 0 >> Query.has [ dataPart "session", text "s1", id "card-c1" ]
                        , Query.findAll [ dataPart "session", text "s1" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPart "session", text "s3" ] >> Query.count (Expect.equal 1)
                        ]
        , test "a session with no cards or only sent cards is not listed, nor a project left with no listed session" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/empty" []
                    , sessionIn "s2" "/work/done" [ { card | status = Sent, answer = "8080" } ]
                    , sessionIn "s3" "/work/live" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                        , Query.has [ text "/work/live" ]
                        , Query.hasNot [ text "/work/empty" ]
                        , Query.hasNot [ text "/work/done" ]
                        , Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ dataPiece "send" ] >> Query.count (Expect.equal 1)
                        ]
        , test "a board with the same seq as the current one leaves the page's model unchanged" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [] })) withBoard
                    |> Tuple.first
                    |> Main.encodeModel
                    |> Expect.equal (Main.encodeModel withBoard)
        , test "a board with the same seq but different units replaces the units" <|
            \_ ->
                withBoard
                    |> Main.update (Main.TabOpened "work")
                    |> Tuple.first
                    |> Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ unit ], sessions = [ session [ card ] ] }))
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.has [ id "work", text "dk-9" ]
        , test "a unit shows in the Work section with its id, project, standing, title and step" <|
            \_ ->
                workOf unit
                    |> Expect.all
                        [ Query.find [ tag "h2" ] >> Query.has [ exactText "Work" ]
                        , Query.has [ text "dk-9" ]
                        , Query.has [ text "docket" ]
                        , Query.has [ text "Style guide" ]
                        , Query.has [ text "working" ]
                        , Query.has [ text "review round 2" ]
                        ]
        , test "a unit blocked on the owner shows as blocked on you with its why" <|
            \_ ->
                workOf { unit | standing = "blocked", waitingOn = "human", why = "2 questions" }
                    |> Expect.all
                        [ Query.has [ text "blocked on you" ]
                        , Query.has [ text "2 questions" ]
                        ]
        , test "a unit blocked on a time shows as blocked until that time with its why" <|
            \_ ->
                workOf { unit | standing = "blocked", waitingOn = "2026-12-18T14:30:00+01:00", until = "14:30", why = "usage pause" }
                    |> Expect.all
                        [ Query.has [ text "blocked until 14:30" ]
                        , Query.has [ text "usage pause" ]
                        ]
        , test "a stopped unit shows stopped with the standing it was" <|
            \_ ->
                workOf { unit | stopped = True }
                    |> Query.find [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.find [ dataPart "standing" ] >> Query.has [ exactText "stopped" ]
                        , Query.find [ dataPart "was" ] >> Query.has [ exactText "working" ]
                        ]
        , test "a stopped unit blocked on the owner is stopped and was blocked on you" <|
            \_ ->
                workOf { unit | standing = "blocked", waitingOn = "human", stopped = True }
                    |> Query.find [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.has [ dataState "stopped" ]
                        , Query.find [ dataPart "was" ] >> Query.has [ exactText "blocked on you" ]
                        ]
        , test "a stopped unit blocked on a time was blocked until that time" <|
            \_ ->
                workOf { unit | standing = "blocked", waitingOn = "2026-12-18T14:30:00+01:00", until = "14:30", stopped = True }
                    |> Query.find [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.find [ dataPart "standing" ] >> Query.has [ exactText "stopped" ]
                        , Query.find [ dataPart "was" ] >> Query.has [ exactText "blocked until 14:30" ]
                        ]
        , test "a stopped plain blocked unit was blocked" <|
            \_ ->
                workOf { unit | standing = "blocked", stopped = True }
                    |> Query.find [ dataPart "was" ]
                    |> Query.has [ exactText "blocked" ]
        , test "a done unit shows ready to land with its branch and land question" <|
            \_ ->
                workOf { unit | standing = "done", branch = "dk-3-thing", land = "Land dk-3 on main?", leftovers = [] }
                    |> Query.find [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.has [ text "ready to land" ]
                        , Query.has [ text "dk-3-thing" ]
                        , Query.has [ text "Land dk-3 on main?" ]
                        ]
        , test "a landed unit shows its leftovers" <|
            \_ ->
                workOf { unit | standing = "landed", leftovers = [ "dk-4-x not on main" ] }
                    |> Query.find [ dataPiece "unit" ]
                    |> Expect.all
                        [ Query.has [ text "landed" ]
                        , Query.has [ text "dk-4-x not on main" ]
                        ]
        , test "a unit that is not stopped does not show stopped" <|
            \_ ->
                workOf unit
                    |> Query.hasNot [ text "stopped" ]
        , test "a board with a higher seq replaces the board" <|
            \_ ->
                withBoard
                    |> Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [], units = [], sessions = [ session [ { card | id = "c9" } ] ] }))
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ id "card-c9" ]
                        , Query.hasNot [ id "card-c1" ]
                        ]
        , test "a board with a lower seq replaces the board" <|
            \_ ->
                withBoard
                    |> Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 0, home = "", running = [], prefixes = [], units = [], sessions = [ session [ { card | id = "c9" } ] ] }))
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ id "card-c9" ]
                        , Query.hasNot [ id "card-c1" ]
                        ]
        , test "a typed answer survives a board with a new seq" <|
            \_ ->
                typed "c1" "no, drop it"
                    |> Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card ] ] }))
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ tag "textarea" ]
                    |> Query.has [ attribute (Html.Attributes.value "no, drop it") ]
        , test "toggling a detail open renders it with the open attribute" <|
            \_ ->
                withDetail
                    |> Main.update (Main.DetailToggled "c1" "Today" True)
                    |> Tuple.first
                    |> detailsOf
                    |> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
        , test "an open detail stays open after a board with a new seq" <|
            \_ ->
                withDetail
                    |> Main.update (Main.DetailToggled "c1" "Today" True)
                    |> Tuple.first
                    |> Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 3, home = "", running = [], prefixes = [], units = [], sessions = [ session [ cardWithDetail ] ] }))
                    |> Tuple.first
                    |> detailsOf
                    |> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
        , test "toggling a detail closed removes the open attribute" <|
            \_ ->
                withDetail
                    |> Main.update (Main.DetailToggled "c1" "Today" True)
                    |> Tuple.first
                    |> Main.update (Main.DetailToggled "c1" "Today" False)
                    |> Tuple.first
                    |> detailsOf
                    |> Query.hasNot [ attribute (Html.Attributes.attribute "open" "") ]
        , test "opening one card's detail leaves another card's detail of the same title closed" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ cardWithDetail, { cardWithDetail | id = "c2" } ] ] })) model
                    |> Tuple.first
                    |> Main.update (Main.DetailToggled "c1" "Today" True)
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ id "card-c2" ]
                    |> Query.find [ tag "details" ]
                    |> Query.hasNot [ attribute (Html.Attributes.attribute "open" "") ]
        , test "opening one detail leaves another title on the same card closed" <|
            \_ ->
                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ { card | details = [ { title = "Today", body = "a", bodyDoc = RichText.fromText "a", option = Nothing }, { title = "Later", body = "b", bodyDoc = RichText.fromText "b", option = Nothing } ] } ] ] })) model
                    |> Tuple.first
                    |> Main.update (Main.DetailToggled "c1" "Today" True)
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.findAll [ tag "details" ]
                    |> Query.index 1
                    |> Query.hasNot [ attribute (Html.Attributes.attribute "open" "") ]
        , test "DetailsKeyed, opening and closing the details, leaves the shown option details alone" <|
            \_ ->
                let
                    shown : Main.Model
                    shown =
                        withDetail
                            |> Main.update (Main.OptionDetailsKeyed "c1" "9090")
                            |> Tuple.first

                    opened : Main.Model
                    opened =
                        Main.update (Main.DetailsKeyed "c1") shown |> Tuple.first

                    closed : Main.Model
                    closed =
                        Main.update (Main.DetailsKeyed "c1") opened |> Tuple.first
                in
                [ opened.optionDetails, closed.optionDetails ]
                    |> Expect.equal [ Dict.fromList [ ( "c1", "9090" ) ], Dict.fromList [ ( "c1", "9090" ) ] ]
        , test "the toggle event on a detail produces the message with its open state" <|
            \_ ->
                withDetail
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ tag "details" ]
                    |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool True ) ] ) ]))
                    |> Event.expect (Main.DetailToggled "c1" "Today" True)
        , test "one failed poll leaves the board as it was, makes no request and shows no error" <|
            \_ ->
                let
                    failed : Main.Msg
                    failed =
                        Main.BoardLoaded Nothing (Err Http.NetworkError)
                in
                Expect.all
                    [ \m -> Main.update failed m |> Tuple.first |> .board |> Expect.equal m.board
                    , \m -> Main.requestsFor m failed |> Expect.equal []
                    , \m -> Main.update failed m |> Tuple.first |> Main.view |> Query.fromHtml |> Query.hasNot [ text "rror" ]
                    ]
                    withBoard
        , describe "the board's tag"
            [ test "before any board loaded, every board request is unconditional" <|
                \_ ->
                    Expect.all
                        [ \m -> Main.requestsFor m Main.Started |> Expect.equal [ Api.boardRequest "page-1" 0 Nothing, Api.backlogRequest "page-1" ]
                        , \m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)) |> Expect.equal [ Api.boardRequest "page-1" 0 Nothing ]
                        ]
                        model
            , test "once a board loaded with a tag, Started, Tick and a change's reply all send it" <|
                \_ ->
                    Expect.all
                        [ \m -> Main.requestsFor m Main.Started |> Expect.equal [ Api.boardRequest "page-1" 1 (Just "\"t1\""), Api.backlogRequest "page-1" ]
                        , \m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)) |> Expect.equal [ Api.boardRequest "page-1" 1 (Just "\"t1\"") ]
                        , \m -> requestsOnLanded m |> Expect.equal [ Api.boardRequest "page-1" 1 (Just "\"t1\"") ]
                        ]
                        withTaggedBoard
            , test "a later board replaces the tag" <|
                \_ ->
                    Main.update (Main.BoardLoaded (Just "\"t2\"") (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [], units = [], sessions = [] })) withTaggedBoard
                        |> Tuple.first
                        |> (\m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)))
                        |> Expect.equal [ Api.boardRequest "page-1" 2 (Just "\"t2\"") ]
            , test "a board loaded without a tag clears it" <|
                \_ ->
                    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [], units = [], sessions = [] })) withTaggedBoard
                        |> Tuple.first
                        |> (\m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)))
                        |> Expect.equal [ Api.boardRequest "page-1" 2 Nothing ]
            , test "a failed board request leaves the board and its tag as they were" <|
                \_ ->
                    let
                        failed : Main.Model
                        failed =
                            Main.update (Main.BoardLoaded Nothing (Err Http.NetworkError)) withTaggedBoard
                                |> Tuple.first
                    in
                    Expect.all
                        [ \m -> m.board |> Expect.equal withTaggedBoard.board
                        , \m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)) |> Expect.equal [ Api.boardRequest "page-1" 1 (Just "\"t1\"") ]
                        ]
                        failed
            , test "BoardUnchanged changes nothing, makes no request and keeps the tag" <|
                \_ ->
                    let
                        unchanged : Main.Model
                        unchanged =
                            Main.update Main.BoardUnchanged withTaggedBoard
                                |> Tuple.first
                    in
                    Expect.all
                        [ \m -> Main.encodeModel m |> Expect.equal (Main.encodeModel withTaggedBoard)
                        , \m -> Main.requestsFor m Main.BoardUnchanged |> Expect.equal []
                        , \m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)) |> Expect.equal [ Api.boardRequest "page-1" 1 (Just "\"t1\"") ]
                        ]
                        unchanged
            ]
        , describe "a changes reply"
            (List.map mergeRow mergeRows
                ++ [ test "a new card and a new session's card are drawn, and a card that arrives sent is not" <|
                        \_ ->
                            changed [ session [ { card | id = "c2", status = Sent }, { card | id = "c4" } ], sessionIn "s2" "/work/shop" [ { card | id = "c5" } ] ] twoSessions
                                |> Main.view
                                |> Query.fromHtml
                                |> Expect.all
                                    [ Query.has [ id "card-c1" ]
                                    , Query.hasNot [ id "card-c2" ]
                                    , Query.has [ id "card-c3" ]
                                    , Query.has [ id "card-c4" ]
                                    , Query.has [ id "card-c5" ]
                                    ]
                   , test "typed text, focus and typing on a card the changes leave out are kept" <|
                        \_ ->
                            changed [ session [ { card | id = "c2", status = Answered, answer = "8080" } ] ] typingOnTwo
                                |> focusAndTyped
                                |> Expect.equal ( Just "c1", Just "c1", Dict.fromList [ ( "c1", "half an answer" ) ] )
                   , test "a focused card that arrives withdrawn loses the focus, the typing and its typed text" <|
                        \_ ->
                            changed [ session [ { card | id = "c1", status = Withdrawn } ] ] typingOnTwo
                                |> focusAndTyped
                                |> Expect.equal ( Nothing, Nothing, Dict.empty )
                   , test "a pending scroll to the focused card is done with" <|
                        \_ ->
                            twoSessions
                                |> Main.update (Main.OptionKeyed "c1" "8080")
                                |> Tuple.first
                                |> changed [ session [ { card | id = "c4" } ] ]
                                |> .scrollPending
                                |> Expect.equal False
                   , test "the next requests ask for the changes since its seq, with its tag" <|
                        \_ ->
                            Main.update (Main.BoardChanged (Just "\"t2\"") { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 4, home = "", running = [], prefixes = [], units = [], sessions = [] }) withTaggedBoard
                                |> Tuple.first
                                |> Expect.all
                                    [ \m -> Main.requestsFor m Main.Started |> Expect.equal [ Api.boardRequest "page-1" 4 (Just "\"t2\""), Api.backlogRequest "page-1" ]
                                    , \m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)) |> Expect.equal [ Api.boardRequest "page-1" 4 (Just "\"t2\"") ]
                                    , \m -> requestsOnLanded m |> Expect.equal [ Api.boardRequest "page-1" 4 (Just "\"t2\"") ]
                                    ]
                   , test "it makes no request of its own" <|
                        \_ ->
                            Main.requestsFor withTaggedBoard (Main.BoardChanged (Just "\"t2\"") { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 4, home = "", running = [], prefixes = [], units = [], sessions = [] })
                                |> Expect.equal []
                   , test "one with a lower seq than the page's is stale and changes neither the board nor the tag" <|
                        \_ ->
                            Main.update (Main.BoardChanged (Just "\"t0\"") { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 0, home = "", running = [], prefixes = [ "bl" ], units = [], sessions = [ session [ { card | status = Sent } ] ] }) withTaggedBoard
                                |> Tuple.first
                                |> Expect.all
                                    [ \m -> Main.encodeModel m |> Expect.equal (Main.encodeModel withTaggedBoard)
                                    , \m -> Main.requestsFor m (Main.Tick (Time.millisToPosix 0)) |> Expect.equal [ Api.boardRequest "page-1" 1 (Just "\"t1\"") ]
                                    ]
                   ]
            )
        , describe "a waiting session"
            [ test "only its stack is flagged, with what it waits for and its message" <|
                \_ ->
                    viewOf [ waitingSession "permission prompt" [ { card | id = "c1" } ], sessionIn "s2" "/work/q" [ { card | id = "c2" } ] ]
                        |> Query.findAll [ dataPiece "stack" ]
                        |> Expect.all
                            [ Query.index 0 >> Query.find [ dataPart "waiting-for" ] >> Query.has [ exactText "waiting: permission prompt" ]
                            , Query.index 0 >> Query.find [ dataPart "waiting" ] >> Query.has [ text "I'll run the migration now." ]
                            , Query.index 1 >> Query.hasNot [ dataPart "waiting" ]
                            ]
            , test "with no card shown on the page it gets no stack and no flag" <|
                \_ ->
                    viewOf [ waitingSession "permission prompt" [ { card | id = "c1", status = Sent } ], sessionIn "s2" "/work/q" [ { card | id = "c2" } ] ]
                        |> Expect.all
                            [ Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                            , Query.hasNot [ dataPart "waiting" ]
                            ]
            , describe "after a changes reply"
                (List.map
                    (\( name, ( held, reply ), want ) ->
                        test name <|
                            \_ ->
                                Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ held [ card ] ] })) model
                                    |> Tuple.first
                                    |> changed [ reply [] ]
                                    |> .board
                                    |> .sessions
                                    |> Expect.equal [ want [ card ] ]
                    )
                    [ ( "a session that starts to wait is flagged", ( session, waitingSession "permission prompt" ), waitingSession "permission prompt" )
                    , ( "a session that waits for something else says so", ( waitingSession "permission prompt", waitingSession "input needed" ), waitingSession "input needed" )
                    , ( "a session that waits no more loses its flag", ( waitingSession "permission prompt", session ), session )
                    ]
                )
            ]
        , describe "a whole board at the page's seq, with its units and prefixes"
            (List.map sameSeqRow
                [ { name = "replaces the board when its tag differs", tag = Just "\"t2\"", want = [ "c9" ] }
                , { name = "is ignored when its tag is the same", tag = Just "\"t1\"", want = [ "c1" ] }
                , { name = "is ignored when it has no tag", tag = Nothing, want = [ "c1" ] }
                ]
            )
        , test "a whole board without the focused card clears focus, typing and its typed text, and keeps other typed text" <|
            \_ ->
                typingOnTwo
                    |> Main.update (Main.TypedChanged "c2" "another answer")
                    |> Tuple.first
                    |> loaded [ session [ { card | id = "c2" } ] ]
                    |> focusAndTyped
                    |> Expect.equal ( Nothing, Nothing, Dict.fromList [ ( "c2", "another answer" ) ] )
        , test "a poll tick makes the board request with the page id" <|
            \_ ->
                Main.requestsFor model (Main.Tick (Time.millisToPosix 0))
                    |> Expect.equal [ Api.boardRequest "page-1" 0 Nothing ]
        , test "the page loads the board on start with the page id it was given" <|
            \_ ->
                Main.requestsFor model Main.Started
                    |> Expect.equal [ Api.boardRequest "page-1" 0 Nothing, Api.backlogRequest "page-1" ]
        , test "the focused card's options carry the letters a, b, c, d in order, and an unfocused card none" <|
            \_ ->
                viewAfter
                    [ Main.BoardLoaded Nothing
                        (Ok
                            { notifications = Nothing
                            , reports = []
                            , schedulerOn = False
                            , schedulerRuns = []
                            , feed = []
                            , undo = Nothing
                            , seq = 1
                            , home = ""
                            , running = []
                            , prefixes = []
                            , units = []
                            , sessions =
                                [ session
                                    [ { card | id = "c1", options = [ "one", "two", "three", "four" ] }
                                    , { card | id = "c2", options = [ "five", "six" ] }
                                    ]
                                ]
                            }
                        )
                    , Main.CardFocused "c1"
                    ]
                    |> Expect.all
                        [ Query.find [ id "card-c1" ]
                            >> Query.find [ class "options" ]
                            >> Query.findAll [ tag "button" ]
                            >> Expect.all
                                [ Query.index 0 >> Query.has [ containing [ keycapOf "a" ] ]
                                , Query.index 1 >> Query.has [ containing [ keycapOf "b" ] ]
                                , Query.index 2 >> Query.has [ containing [ keycapOf "c" ] ]
                                , Query.index 3 >> Query.has [ containing [ keycapOf "d" ] ]
                                ]
                        , Query.find [ id "card-c2" ] >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the focused card's stack shows S-s in its Send button and no h l in its header, another stack shows no keycap" <|
            \_ ->
                viewAfter
                    [ Main.BoardLoaded Nothing
                        (Ok
                            { notifications = Nothing
                            , reports = []
                            , schedulerOn = False
                            , schedulerRuns = []
                            , feed = []
                            , undo = Nothing
                            , seq = 1
                            , home = ""
                            , running = []
                            , prefixes = []
                            , units = []
                            , sessions =
                                [ sessionIn "s1" "/work/p" [ { card | id = "c1" } ]
                                , sessionIn "s2" "/work/q" [ { card | id = "c2" } ]
                                ]
                            }
                        )
                    , Main.CardFocused "c1"
                    ]
                    |> Query.findAll [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.hasNot [ dataPart "stack-keys" ]
                        , Query.index 0 >> Query.find [ dataPiece "send" ] >> Query.has [ containing [ keycapOf "S-s" ] ]
                        , Query.index 1 >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        ]
        , test "with no card focused the Start here card and its stack header show no keycap, only the keys hint and the Report button do" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/p" [ { card | id = "c1" }, { card | id = "c2" } ]
                    , sessionIn "s2" "/work/q" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 2)
                        , Query.find [ dataPart "keys-hint" ] >> Query.has [ containing [ keycapOf "?" ] ]
                        , Query.find [ id "report-button" ] >> Query.has [ containing [ keycapOf "~" ] ]
                        , Query.find [ id "card-c1" ] >> Query.hasNot [ dataPart "move-keys" ]
                        , Query.find [ id "card-c1" ] >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        , Query.find [ id "card-c2" ] >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ dataPiece "stack" ]
                            >> Expect.all
                                [ Query.index 0 >> Query.has [ dataState "inactive" ]
                                , Query.index 0 >> Query.hasNot [ dataPart "active-label" ]
                                , Query.index 0 >> Query.hasNot [ dataPart "stack-keys" ]
                                , Query.index 0 >> Query.find [ dataPiece "send" ] >> Query.hasNot [ dataPiece "keycap" ]
                                , Query.index 1 >> Query.has [ dataState "inactive" ]
                                , Query.index 1 >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                                ]
                        ]
        , test "after j focuses the Start here card its stack is active with S-s and no h l" <|
            \_ ->
                viewAfter
                    [ Main.BoardLoaded Nothing
                        (Ok
                            { notifications = Nothing
                            , reports = []
                            , schedulerOn = False
                            , schedulerRuns = []
                            , feed = []
                            , undo = Nothing
                            , seq = 1
                            , home = ""
                            , running = []
                            , prefixes = []
                            , units = []
                            , sessions =
                                [ sessionIn "s1" "/work/p" [ { card | id = "c1" }, { card | id = "c2" } ]
                                , sessionIn "s2" "/work/q" [ { card | id = "c3" } ]
                                ]
                            }
                        )
                    , Main.CardFocused "c1"
                    ]
                    |> Query.findAll [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ dataState "active", dataPart "active-label" ]
                        , Query.index 0 >> Query.hasNot [ dataPart "stack-keys" ]
                        , Query.index 0 >> Query.find [ dataPiece "send" ] >> Query.has [ containing [ keycapOf "S-s" ] ]
                        , Query.index 1 >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                        ]
        , test "a card being typed in shows only the Enter and Esc hints, and its stack shows no h l or S-s" <|
            \_ ->
                viewAfter
                    [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ { card | id = "c1" } ] ] })
                    , Main.CardFocused "c1"
                    , Main.FieldFocused "c1"
                    ]
                    |> Expect.all
                        [ Query.find [ id "card-c1" ] >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 2)
                        , Query.find [ id "card-c1" ] >> Query.find [ dataPart "hint", containing [ keycapOf "Enter" ] ] >> Query.has [ text "use" ]
                        , Query.find [ id "card-c1" ] >> Query.find [ dataPart "hint", containing [ keycapOf "Esc" ] ] >> Query.has [ text "leave" ]
                        , Query.find [ dataPiece "stack" ] >> Query.has [ dataState "active", dataPart "active-label" ]
                        , Query.find [ dataPiece "stack" ] >> Query.hasNot [ dataPart "stack-keys" ]
                        , Query.find [ dataPiece "send" ] >> Query.hasNot [ dataPiece "keycap" ]
                        ]
        , test "the stack has S-s again, and still no h l, once the field is left" <|
            \_ ->
                viewAfter
                    [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ { card | id = "c1" } ] ] })
                    , Main.CardFocused "c1"
                    , Main.FieldFocused "c1"
                    , Main.TypingLeft "c1"
                    ]
                    |> Expect.all
                        [ Query.hasNot [ dataPart "stack-keys" ]
                        , Query.find [ dataPiece "send" ] >> Query.has [ containing [ keycapOf "S-s" ] ]
                        ]
        , test "the focused card's option with its own details shows S- and its letter" <|
            \_ ->
                viewAfter
                    [ Main.BoardLoaded Nothing
                        (Ok
                            { notifications = Nothing
                            , reports = []
                            , schedulerOn = False
                            , schedulerRuns = []
                            , feed = []
                            , undo = Nothing
                            , seq = 1
                            , home = ""
                            , running = []
                            , prefixes = []
                            , units = []
                            , sessions =
                                [ session
                                    [ { card
                                        | id = "c1"
                                        , options = [ "one", "two" ]
                                        , details = [ { title = "Why two", body = "Because.", bodyDoc = RichText.fromText "Because.", option = Just "two" } ]
                                      }
                                    ]
                                ]
                            }
                        )
                    , Main.CardFocused "c1"
                    ]
                    |> Query.find [ id "card-c1" ]
                    |> Query.find [ class "options" ]
                    |> Query.findAll [ tag "button" ]
                    |> Expect.all
                        [ Query.index 0 >> Query.hasNot [ containing [ keycapOf "S-a" ] ]
                        , Query.index 1 >> Query.has [ containing [ keycapOf "b" ], containing [ keycapOf "S-b" ] ]
                        ]
        , describe "the key list and the keys hint"
            [ test "the page starts with the key list closed and no key-list piece" <|
                \_ ->
                    Expect.all
                        [ \m -> keyListOf m |> Expect.equal (Ok False)
                        , \m -> Main.view m |> Query.fromHtml |> Query.hasNot [ dataPiece "key-list" ]
                        ]
                        model
            , test "KeyListToggled opens the list, and a second one closes it" <|
                \_ ->
                    Expect.all
                        [ \m -> keyListOf (Main.update Main.KeyListToggled m |> Tuple.first) |> Expect.equal (Ok True)
                        , \m -> keyListOf (appliedTo2 [ Main.KeyListToggled, Main.KeyListToggled ] m) |> Expect.equal (Ok False)
                        ]
                        model
            , test "KeyListClosed closes an open list and leaves a closed one closed" <|
                \_ ->
                    Expect.all
                        [ \m -> keyListOf (appliedTo2 [ Main.KeyListToggled, Main.KeyListClosed ] m) |> Expect.equal (Ok False)
                        , \m -> keyListOf (appliedTo2 [ Main.KeyListClosed ] m) |> Expect.equal (Ok False)
                        ]
                        model
            , test "an open list draws the key-list piece" <|
                \_ ->
                    viewAfter [ Main.KeyListToggled ]
                        |> Query.has [ dataPiece "key-list" ]
            , test "the Close button of the list produces KeyListClosed" <|
                \_ ->
                    viewAfter [ Main.KeyListToggled ]
                        |> Query.find [ dataPiece "key-list" ]
                        |> Query.find [ dataPart "close" ]
                        |> Event.simulate Event.click
                        |> Event.expect Main.KeyListClosed
            , test "an open list stays open when the card keys act" <|
                \_ ->
                    appliedTo [ Main.KeyListToggled, Main.CardFocused "c1", Main.CardMoved "c1" ]
                        |> keyListOf
                        |> Expect.equal (Ok True)
            , test "an open list is encoded as keyList true and a closed one as false" <|
                \_ ->
                    Expect.all
                        [ \_ -> keyListOf (appliedTo [ Main.KeyListToggled ]) |> Expect.equal (Ok True)
                        , \_ -> keyListOf withBoard |> Expect.equal (Ok False)
                        ]
                        ()
            , test "encodeModel and modelDecoder bring back an open list" <|
                \_ ->
                    appliedTo [ Main.KeyListToggled ]
                        |> Main.encodeModel
                        |> Decode.decodeValue Main.modelDecoder
                        |> Result.map keyListOf
                        |> Expect.equal (Ok (Ok True))
            , test "a page saved without keyList decodes to a closed list" <|
                \_ ->
                    Main.encodeModel (appliedTo [ Main.KeyListToggled ])
                        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                        |> Result.map (List.filter (\( name, _ ) -> name /= "keyList") >> Encode.object)
                        |> Result.withDefault Encode.null
                        |> Decode.decodeValue Main.modelDecoder
                        |> Result.map keyListOf
                        |> Expect.equal (Ok (Ok False))
            , test "the messages survive restore, so a report snapshot shows the open list" <|
                \_ ->
                    let
                        live : Main.Model
                        live =
                            appliedTo [ Main.KeyListToggled ]
                    in
                    Main.restore (Main.messages live) withBoard
                        |> Main.encodeModel
                        |> Expect.equal (Main.encodeModel live)
            , test "update records KeyListToggled and KeyListClosed in order" <|
                \_ ->
                    appliedTo2 [ Main.KeyListToggled, Main.KeyListClosed ] model
                        |> Main.messages
                        |> Expect.equal [ Main.KeyListToggled, Main.KeyListClosed ]
            , describe "one Escape closes one thing: the key list, then the bead, then the report box"
                (List.map
                    (\row ->
                        test row.name <|
                            \_ ->
                                appliedTo (row.open ++ [ Main.EscapePressed ])
                                    |> openThingsOf
                                    |> Expect.equal row.left
                    )
                    [ { name = "with a bead and the report box open, the bead closes and the report keeps its text"
                      , open = reportTyped ++ [ beadOpened ]
                      , left = { keyList = False, bead = False, report = Just "The total is off by one", file = False }
                      }
                    , { name = "with the key list, a bead and the report box open, the key list closes"
                      , open = reportTyped ++ [ beadOpened, Main.KeyListToggled ]
                      , left = { keyList = False, bead = True, report = Just "The total is off by one", file = False }
                      }
                    , { name = "with the key list and the report box open, the key list closes"
                      , open = reportTyped ++ [ Main.KeyListToggled ]
                      , left = { keyList = False, bead = False, report = Just "The total is off by one", file = False }
                      }
                    , { name = "with the key list and a bead open, the key list closes"
                      , open = [ beadOpened, Main.KeyListToggled ]
                      , left = { keyList = False, bead = True, report = Nothing, file = False }
                      }
                    , { name = "with a bead alone open, the bead closes"
                      , open = [ beadOpened ]
                      , left = { keyList = False, bead = False, report = Nothing, file = False }
                      }
                    , { name = "with the report box alone open, the box closes"
                      , open = reportTyped
                      , left = { keyList = False, bead = False, report = Nothing, file = False }
                      }
                    , { name = "with the key list and a file panel open, the key list closes"
                      , open = [ Main.FileOpened "s1" "web/cart.go" Nothing, Main.KeyListToggled ]
                      , left = { keyList = False, bead = False, report = Nothing, file = True }
                      }
                    ]
                )
            , test "the keys hint shows with nothing focused, with the keycap ? and the text keys" <|
                \_ ->
                    viewOf [ session [ card ] ]
                        |> Query.find [ dataPart "keys-hint" ]
                        |> Expect.all
                            [ Query.has [ containing [ keycapOf "?" ] ]
                            , Query.has [ text "keys" ]
                            ]
            , test "the keys hint shows with a card focused" <|
                \_ ->
                    viewAfter
                        [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card ] ] })
                        , Main.CardFocused "c1"
                        ]
                        |> Query.has [ dataPart "keys-hint" ]
            , test "the keys hint is gone while typing in an answer field, and back once the field is left" <|
                \_ ->
                    Expect.all
                        [ \_ ->
                            viewAfter
                                [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card ] ] })
                                , Main.CardFocused "c1"
                                , Main.FieldFocused "c1"
                                ]
                                |> Query.hasNot [ dataPart "keys-hint" ]
                        , \_ ->
                            viewAfter
                                [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card ] ] })
                                , Main.CardFocused "c1"
                                , Main.FieldFocused "c1"
                                , Main.TypingLeft "c1"
                                ]
                                |> Query.has [ dataPart "keys-hint" ]
                        ]
                        ()
            , test "the keys hint is gone while the report box is open, and back once it is closed" <|
                \_ ->
                    Expect.all
                        [ \_ -> viewAfter [ Main.ReportOpened ] |> Query.hasNot [ dataPart "keys-hint" ]
                        , \_ -> viewAfter [ Main.ReportOpened, Main.ReportClosed ] |> Query.has [ dataPart "keys-hint" ]
                        ]
                        ()
            ]
        , describe "key rules no browser test runs"
            [ test "with the key list open, typing and leaving the field leaves the list open and the card focused" <|
                \_ ->
                    appliedTo [ Main.KeyListToggled, Main.TypeKeyed "c1", Main.TypingLeft "c1" ]
                        |> Expect.all
                            [ keyListOf >> Expect.equal (Ok True)
                            , focusOf >> Expect.equal (Just "c1")
                            , typingOf >> Expect.equal Nothing
                            ]
            , test "picking by letter leaves the key list open" <|
                \_ ->
                    appliedTo [ Main.KeyListToggled, Main.CardFocused "c1", Main.OptionKeyed "c1" "9090" ]
                        |> keyListOf
                        |> Expect.equal (Ok True)
            , test "a focused card with eight options shows keycap g on the seventh, none on the eighth, and a click picks the eighth" <|
                \_ ->
                    viewAfter
                        [ Main.BoardLoaded Nothing
                            (Ok
                                { notifications = Nothing
                                , reports = []
                                , schedulerOn = False
                                , schedulerRuns = []
                                , feed = []
                                , undo = Nothing
                                , seq = 1
                                , home = ""
                                , running = []
                                , prefixes = []
                                , units = []
                                , sessions = [ session [ { card | options = [ "o1", "o2", "o3", "o4", "o5", "o6", "o7", "o8" ] } ] ]
                                }
                            )
                        , Main.CardFocused "c1"
                        ]
                        |> Query.find [ id "card-c1" ]
                        |> Query.find [ class "options" ]
                        |> Query.findAll [ tag "button" ]
                        |> Expect.all
                            [ Query.index 6 >> Query.has [ containing [ keycapOf "g" ] ]
                            , Query.index 7 >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                            , Query.index 7 >> Event.simulate Event.click >> Event.expect (Main.AnswerPressed "c1" "o8")
                            ]
            , test "restoring a DetailsKeyed message opens the card's details, as a report replay does" <|
                \_ ->
                    Main.restore [ Main.DetailsKeyed "c1" ] withDetail
                        |> detailsOf
                        |> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
            ]
        , describe "view rules no browser test runs"
            [ test "a card of an earlier source drawn below the cards shown shows its own briefing above it" <|
                \_ ->
                    let
                        briefed : String -> String -> String -> Board.Card
                        briefed cardId source briefing =
                            { card | id = cardId, source = source, briefing = briefing, briefingDoc = RichText.fromText briefing }

                        build : Board.Card
                        build =
                            briefed "c1" "build" "Before the port."

                        deploy : Board.Card
                        deploy =
                            briefed "c2" "deploy" "Before the host."

                        laterBuild : Board.Card
                        laterBuild =
                            briefed "c3" "build" "Before the branch."

                        briefingThenCard : String -> String -> Query.Single msg -> Expect.Expectation
                        briefingThenCard briefing cardId =
                            Query.children []
                                >> Expect.all
                                    [ Query.index 0 >> Query.has [ dataPart "briefing", containing [ text briefing ] ]
                                    , Query.index 1 >> Query.has [ id cardId ]
                                    ]
                    in
                    shownThen
                        [ session [ build, deploy ] ]
                        [ session [ build, laterBuild, deploy ] ]
                        |> Main.view
                        |> Query.fromHtml
                        |> Query.findAll [ dataPart "source" ]
                        |> Expect.all
                            [ Query.count (Expect.equal 3)
                            , Query.index 0 >> briefingThenCard "Before the port." "card-c1"
                            , Query.index 2 >> briefingThenCard "Before the branch." "card-c3"
                            ]
            , test "a picked card that is focused keeps keycaps a and b and shows no go back" <|
                \_ ->
                    viewAfter
                        [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ { card | status = Answered, answer = "8080" } ] ] })
                        , Main.CardFocused "c1"
                        ]
                        |> Query.find [ id "card-c1" ]
                        |> Expect.all
                            [ Query.has [ dataState "answered, picked", attribute (Html.Attributes.attribute "data-place" "focused") ]
                            , Query.find [ class "options" ]
                                >> Query.findAll [ tag "button" ]
                                >> Expect.all
                                    [ Query.index 0 >> Query.has [ containing [ keycapOf "a" ] ]
                                    , Query.index 1 >> Query.has [ containing [ keycapOf "b" ] ]
                                    ]
                            , Query.hasNot [ text "go back" ]
                            ]
            , test "a stack of two sources has one S-s keycap, and the other source's card has no keycap" <|
                \_ ->
                    viewAfter
                        [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card, { card | id = "c2" }, { card | id = "c3", source = "story-2" } ] ] })
                        , Main.CardFocused "c1"
                        ]
                        |> Expect.all
                            [ Query.findAll [ dataPiece "stack" ] >> Query.count (Expect.equal 1)
                            , Query.findAll [ dataPart "source" ] >> Query.count (Expect.equal 2)
                            , Query.findAll [ keycapOf "S-s" ] >> Query.count (Expect.equal 1)
                            , Query.hasNot [ dataPart "stack-keys" ]
                            , Query.find [ id "card-c3" ] >> Query.has [ attribute (Html.Attributes.attribute "data-place" "none") ]
                            , Query.find [ id "card-c3" ] >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                            ]
            , describe "a typed answer that holds a colon"
                (List.map
                    (\{ name, shown, answer } ->
                        test name <|
                            \_ ->
                                viewAfter
                                    (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card, { card | id = "c2", options = [ "use http://y:90", "no" ] } ] ] })
                                        :: shown
                                        ++ [ Main.TypedChanged "c2" answer ]
                                    )
                                    |> Query.find [ id "card-c2" ]
                                    |> Query.find [ tag "textarea" ]
                                    |> Query.has [ attribute (Html.Attributes.value answer) ]
                    )
                    [ { name = "the field holds all of it with no option's details shown", shown = [], answer = "3: use http://x:80" }
                    , { name = "the field holds all of it beside a shown option whose text holds a colon", shown = [ Main.OptionDetailsKeyed "c2" "use http://y:90" ], answer = "retry" }
                    ]
                )
            , test "text typed in a field and left answers nothing, and shows no Answered label and no typed chip" <|
                \_ ->
                    let
                        focused : Main.Model
                        focused =
                            appliedTo [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [], units = [], sessions = [ session threeCards ] }), Main.FieldFocused "c3" ]

                        written : Main.Model
                        written =
                            Main.update (Main.TypedChanged "c3" "retry twice") focused |> Tuple.first

                        left : Main.Model
                        left =
                            Main.update (Main.FieldBlurred "c3") written |> Tuple.first
                    in
                    Expect.all
                        [ \_ -> Main.requestsFor focused (Main.TypedChanged "c3" "retry twice") |> Expect.equal []
                        , \_ -> Main.requestsFor written (Main.FieldBlurred "c3") |> Expect.equal []
                        , \_ ->
                            Main.view left
                                |> Query.fromHtml
                                |> Query.find [ id "card-c3" ]
                                |> Expect.all
                                    [ Query.has [ dataState "open" ]
                                    , Query.hasNot [ class "answered-label" ]
                                    , Query.hasNot [ class "chip-typed" ]
                                    , Query.hasNot [ text "retry twice" ]
                                    , Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "retry twice") ]
                                    ]
                        ]
                        ()
            ]
        , describe "scroll rules no browser test runs"
            [ test "a board that arrives with no scroll pending leaves none pending, and after an answer's own board the next board finds none pending" <|
                \_ ->
                    let
                        nextBoard : Int -> Main.Msg
                        nextBoard seq =
                            Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [], sessions = [ session [ { card | status = Answered, answer = "8080" }, { card | id = "c2" } ] ] })

                        moved : Main.Model
                        moved =
                            appliedTo [ Main.CardMoved "c1" ]

                        unasked : Main.Model
                        unasked =
                            Main.update (nextBoard 2) moved |> Tuple.first

                        answered : Main.Model
                        answered =
                            appliedTo [ Main.CardFocused "c1", Main.OptionKeyed "c1" "8080" ]

                        answersOwn : Main.Model
                        answersOwn =
                            Main.update (nextBoard 2) answered |> Tuple.first

                        later : Main.Model
                        later =
                            Main.update (nextBoard 3) answersOwn |> Tuple.first
                    in
                    List.map scrollPendingOf [ moved, unasked, answered, answersOwn, later ]
                        |> Expect.equal [ Ok False, Ok False, Ok True, Ok False, Ok False ]
            ]
        , describe "Enter in a card's box, by device"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            gestured row.gestures (twoCardsOn row.page)
                                |> Expect.equal row.want
                )
                [ { name = "on a phone, Enter with the Shift the phone turned on by itself answers the card and focuses the next"
                  , page = Fixtures.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both of them.", Enters "c1" True ]
                  , want = answers "c1" "Both of them." (Just "c2")
                  }
                , { name = "on a phone, Enter alone answers the card"
                  , page = Fixtures.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", Enters "c1" False ]
                  , want = answers "c1" "Both" (Just "c2")
                  }
                , { name = "on a phone, a tap on Shift then Enter makes a new line"
                  , page = Fixtures.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", ShiftUp "c1", Enters "c1" True ]
                  , want = holds "Both\n"
                  }
                , { name = "on a phone, a tap on Shift that turns the phone's own Shift off, then Enter, makes a new line"
                  , page = Fixtures.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both of them.", ShiftDown "c1", ShiftUp "c1", Enters "c1" False ]
                  , want = holds "Both of them.\n"
                  }
                , { name = "on a phone, a letter typed after a tap on Shift lets Enter answer again"
                  , page = Fixtures.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", ShiftUp "c1", Types "c1" "BothS", Enters "c1" True ]
                  , want = answers "c1" "BothS" (Just "c2")
                  }
                , { name = "on a phone, a held Shift makes a new line at each of two Enters"
                  , page = Fixtures.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", Enters "c1" True, Enters "c1" True, ShiftUp "c1" ]
                  , want = holds "Both\n\n"
                  }
                , { name = "on a phone, a Shift pressed before the box lost focus still makes a new line"
                  , page = Fixtures.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", Leaves "c1", Focuses "c1", Enters "c1" False ]
                  , want = holds "Both\n"
                  }
                , { name = "on a phone, a Shift held as the box lost focus is not held once text is typed"
                  , page = Fixtures.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", Leaves "c1", Focuses "c1", Types "c1" "Both.", Enters "c1" True ]
                  , want = answers "c1" "Both." (Just "c2")
                  }
                , { name = "on a phone, a Shift tapped in one box does not count in another"
                  , page = Fixtures.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", Leaves "c1", Focuses "c2", Types "c2" "Port 8080", Leaves "c2", Focuses "c1", ShiftDown "c1", ShiftUp "c1", Leaves "c1", Focuses "c2", Enters "c2" False ]
                  , want = { sent = [ Api.answerRequest "page-1" "page-1:1" "c2" "Port 8080" ], c1 = Just "Both", focused = Just "c2" }
                  }
                , { name = "on a computer, Enter answers the card"
                  , page = model
                  , gestures = [ Focuses "c1", Types "c1" "Both", Enters "c1" False ]
                  , want = answers "c1" "Both" (Just "c2")
                  }
                , { name = "on a computer, Enter with Shift held makes a new line"
                  , page = model
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", Enters "c1" True ]
                  , want = holds "Both\n"
                  }
                , { name = "on a computer, Shift pressed and let go before Enter answers the card"
                  , page = model
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", ShiftUp "c1", Enters "c1" False ]
                  , want = answers "c1" "Both" (Just "c2")
                  }
                ]
            )
        , describe "what the page remembers of Shift"
            [ test "a box that lost focus with Shift held no longer holds it, and still counts it as pressed" <|
                \_ ->
                    gesturedModel [ Focuses "c1", ShiftDown "c1", Leaves "c1" ] (twoCardsOn Fixtures.phone)
                        |> shiftOf
                        |> Expect.equal ( [], [ "c1" ] )
            , test "a field filled from the card's typed chip no longer counts Shift as pressed" <|
                \_ ->
                    Fixtures.phone
                        |> appliedTo2
                            [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ { card | status = Answered, answer = "no, drop it" } ] ] })
                            , Main.CardFocused "c1"
                            , Main.ShiftPressed "c1"
                            , Main.ShiftReleased "c1"
                            , Main.ChipPressed "c1"
                            ]
                        |> (\m -> ( Dict.get "c1" m.typed, shiftOf m ))
                        |> Expect.equal ( Just "no, drop it", ( [], [] ) )
            , test "a field emptied by Use no longer counts Shift as pressed" <|
                \_ ->
                    twoCardsOn Fixtures.phone
                        |> appliedTo2
                            [ Main.TypedChanged "c1" "Both"
                            , Main.ShiftPressed "c1"
                            , Main.ShiftReleased "c1"
                            , Main.TypedUsed "c1"
                            ]
                        |> shiftOf
                        |> Expect.equal ( [], [] )
            , test "a saved page brings back which boxes hold Shift and which had it pressed" <|
                \_ ->
                    twoCardsOn Fixtures.phone
                        |> appliedTo2 [ Main.ShiftPressed "c1", Main.ShiftPressed "report", Main.ShiftReleased "report" ]
                        |> Main.encodeModel
                        |> Decode.decodeValue Main.modelDecoder
                        |> Result.map shiftOf
                        |> Expect.equal (Ok ( [ "c1" ], [ "c1", "report" ] ))
            , test "a phone's page with no Shift to remember writes only the keys a page wrote before Shift was remembered" <|
                \_ ->
                    Main.encodeModel Fixtures.phone
                        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                        |> Result.map (List.map Tuple.first >> List.sort)
                        |> Expect.equal (Ok [ "bead", "board", "file", "focused", "keyList", "open", "optionDetails", "page", "reportList", "scrollPending", "typed", "typing" ])
            , test "a page saved before Shift was remembered decodes with none, and not as a phone's" <|
                \_ ->
                    Decode.decodeString Main.modelDecoder pageSavedBeforeShift
                        |> Result.map (\m -> ( m.touch, shiftOf m ))
                        |> Expect.equal (Ok ( False, ( [], [] ) ))
            , describe "restoring a filed report keeps this page's device"
                (List.map
                    (\row ->
                        test row.name <|
                            \_ ->
                                Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = row.here, connection = Fixtures.connection }
                                    |> Tuple.first
                                    |> appliedTo2 [ Main.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = row.saved }) ]
                                    |> .touch
                                    |> Expect.equal row.here
                    )
                    [ { name = "a phone restoring a computer's page is still a phone", here = True, saved = Just model }
                    , { name = "a computer restoring a phone's page is still a computer", here = False, saved = Just Fixtures.phone }
                    , { name = "a phone replaying a report with no saved page is still a phone", here = True, saved = Nothing }
                    ]
                )
            ]
        , describe "the summary line"
            [ test "the page shows the heading Docket and counts the mockup board's cards over both stacks" <|
                \_ ->
                    pageOf (summaryLoaded mockupSessions)
                        |> Expect.all
                            [ Query.findAll [ tag "h1" ] >> Query.count (Expect.equal 1)
                            , Query.find [ dataPiece "bar" ] >> Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                            , summaryReads "2 stacks: 2 open, 2 answered, 1 parked"
                            ]
            , test "one stack is counted in the singular" <|
                \_ ->
                    pageOf (summaryLoaded [ sessionIn "invoice-flow" "/home/ba/workspace/shop" [ { card | id = "c1", source = "shop-42" } ] ])
                        |> summaryReads "1 stack: 1 open, 0 answered, 0 parked"
            , test "an empty board still shows the summary" <|
                \_ ->
                    pageOf (summaryLoaded [])
                        |> summaryReads "0 stacks: 0 open, 0 answered, 0 parked"
            , test "a sent card leaves the count once the board reloads with the changes" <|
                \_ ->
                    summaryLoaded mockupSessions
                        |> appliedTo2
                            [ Main.SendPressed "orm-post"
                            , Main.ChangeReplied "page-1:1" (Sync.Landed 2)
                            , Main.BoardChanged Nothing
                                { notifications = Nothing
                                , reports = []
                                , schedulerOn = False
                                , schedulerRuns = []
                                , feed = []
                                , undo = Nothing
                                , seq = 2
                                , home = ""
                                , running = []
                                , prefixes = [ "shop" ]
                                , units = []
                                , sessions = [ sessionIn "orm-post" "/home/ba/workspace/blog" [ { ormTyped | status = Sent } ] ]
                                }
                            ]
                        |> pageOf
                        |> summaryReads "2 stacks: 2 open, 1 answered, 1 parked"
            , test "a pick still on its way to docket is counted as answered" <|
                \_ ->
                    summaryLoaded mockupSessions
                        |> appliedTo2 [ Main.AnswerPressed "c2" "8080" ]
                        |> pageOf
                        |> summaryReads "2 stacks: 1 open, 3 answered, 1 parked"
            , describe "it counts only the cards the stacks show"
                (List.map
                    (\( name, sessions ) ->
                        test name <|
                            \_ ->
                                pageOf (summaryLoaded sessions)
                                    |> summaryReads "1 stack: 1 open, 0 answered, 0 parked"
                    )
                    [ ( "sent and withdrawn cards in a shown stack count nowhere"
                      , [ session [ card, { card | id = "c2", status = Sent }, { card | id = "c3", status = Withdrawn } ] ]
                      )
                    , ( "a stack whose cards are all sent or withdrawn is not counted"
                      , [ session [ card ]
                        , sessionIn "s2" "/work/p" [ { card | id = "c2", status = Sent }, { card | id = "c3", status = Withdrawn } ]
                        ]
                      )
                    ]
                )
            , test "the bar comes before the summary, which sits right above the lanes, with no Work section between them" <|
                \_ ->
                    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ unit ], sessions = [ session [ card ] ] })) model
                        |> Tuple.first
                        |> pageOf
                        |> Query.children []
                        |> Expect.all
                            [ Query.index -3 >> Query.has [ dataPiece "bar" ]
                            , Query.index -2 >> Query.has [ dataPiece "masthead" ]
                            , Query.index -1 >> Query.has [ dataPiece "lanes" ]
                            ]
            , test "while a report restores the bar's heading stays and no summary is shown" <|
                \_ ->
                    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection }
                        |> Tuple.first
                        |> pageOf
                        |> Expect.all
                            [ Query.find [ dataPiece "bar" ] >> Query.find [ tag "h1" ] >> Query.has [ exactText "Docket" ]
                            , Query.findAll [ dataPart "summary" ] >> Query.count (Expect.equal 0)
                            ]
            ]
        ]


type Gesture
    = Focuses String
    | Leaves String
    | Types String String
    | ShiftDown String
    | ShiftUp String
      -- A keydown of Enter, with the event's shiftKey.
    | Enters String Bool


type alias Outcome =
    { sent : List Api.Request, c1 : Maybe String, focused : Maybe String }


answers : String -> String -> Maybe String -> Outcome
answers id_ answer next =
    { sent = [ Api.answerRequest "page-1" "page-1:1" id_ answer ], c1 = Nothing, focused = next }


{-| Nothing answered, and c1 focused with this text in its box.
-}
holds : String -> Outcome
holds text_ =
    { sent = [], c1 = Just text_, focused = Just "c1" }


twoCardsOn : Main.Model -> Main.Model
twoCardsOn =
    appliedTo2 [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card, { card | id = "c2" } ] ] }) ]


shiftOf : Main.Model -> ( List String, List String )
shiftOf m =
    ( Set.toList m.shiftHeld, Set.toList m.shiftPressed )


gestured : List Gesture -> Main.Model -> Outcome
gestured gestures start =
    let
        ( end, sent ) =
            List.foldl gesture ( start, [] ) gestures
    in
    { sent = sent, c1 = Dict.get "c1" end.typed, focused = end.focused }


gesturedModel : List Gesture -> Main.Model -> Main.Model
gesturedModel gestures start =
    List.foldl gesture ( start, [] ) gestures |> Tuple.first


{-| One thing the owner does to a card's box on the drawn page, giving the model
and the requests made so far. An Enter the box sends nothing for is the
browser's: it adds a new line to the text.
-}
gesture : Gesture -> ( Main.Model, List Api.Request ) -> ( Main.Model, List Api.Request )
gesture done soFar =
    case done of
        Focuses id_ ->
            fire id_ (Event.custom "focus" (Encode.object [])) soFar

        Leaves id_ ->
            soFar
                |> fire id_ (Event.custom "focusout" (Encode.object []))
                |> fire id_ (Event.custom "blur" (Encode.object []))

        Types id_ text_ ->
            fire id_ (Event.input text_) soFar

        ShiftDown id_ ->
            fire id_ (Fixtures.keyDown "Shift" True) soFar

        ShiftUp id_ ->
            fire id_ (Fixtures.keyUp "Shift") soFar

        Enters id_ shift ->
            case Fixtures.onBox ("answer-" ++ id_) (Fixtures.keyDown "Enter" shift) (Tuple.first soFar) of
                Ok msg ->
                    sending msg soFar

                Err _ ->
                    fire id_ (Event.input (Maybe.withDefault "" (Dict.get id_ (Tuple.first soFar).typed) ++ "\n")) soFar


{-| The event on a card's box, which changes nothing when the box sends no message.
-}
fire : String -> ( String, Encode.Value ) -> ( Main.Model, List Api.Request ) -> ( Main.Model, List Api.Request )
fire id_ event soFar =
    Fixtures.onBox ("answer-" ++ id_) event (Tuple.first soFar)
        |> Result.map (\msg -> sending msg soFar)
        |> Result.withDefault soFar


sending : Main.Msg -> ( Main.Model, List Api.Request ) -> ( Main.Model, List Api.Request )
sending msg ( m, sent ) =
    ( Main.update msg m |> Tuple.first, sent ++ Main.requestsFor m msg )


earlierCards : Test
earlierCards =
    describe "the earlier card behind a follow-up's quote"
        [ test "a press on the quote asks docket for the earlier card" <|
            \_ ->
                followed
                    |> Expect.all
                        [ quoteOf "c2"
                            >> Query.find [ tag "button" ]
                            >> Event.simulate Event.click
                            >> Event.expect pressC2
                        , \m -> Main.requestsFor m pressC2 |> Expect.equal [ Api.earlierCardRequest "page-1" "c1" ]
                        ]
        , test "a press picks nothing and changes nothing on the board, and only that quote says Loading" <|
            \_ ->
                followed
                    |> appliedTo2 [ pressC2 ]
                    |> Expect.all
                        [ .board >> Expect.equal followed.board
                        , .typed >> Expect.equal Dict.empty
                        , quoteOf "c2" >> Query.has [ exactText "Loading" ]
                        , quoteOf "c3" >> Query.hasNot [ exactText "Loading" ]
                        ]
        , describe "what the quote that asked shows after its replies"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            followed
                                |> appliedTo2 row.steps
                                |> row.expect
                )
                [ { name = "the reply shows the earlier card in the quote that asked, and no other quote of it", steps = [ pressC2, loadedC2 ], expect = shownQuoteOfC2 }
                , { name = "a card with an unsent answer opens its earlier card too", steps = [ Main.AnswerPressed "c2" "9090", pressC2, loadedC2 ], expect = shownQuoteOfC2 }
                , { name = "a refused earlier card says why in the quote", steps = [ pressC2, refusedC2 ], expect = quoteOf "c2" >> Query.has [ exactText "Cannot reach the server" ] }
                , { name = "a good reply that comes after a refusal shows the earlier card in the open quote", steps = [ pressC2, pressC2, pressC2, refusedC2, loadedC2 ], expect = shownQuoteOfC2 }
                , { name = "a reply that comes after the quote was folded leaves it short", steps = [ pressC2, pressC2, loadedC2 ], expect = shortQuoteOfC2 }
                ]
            )
        , test "two follow-ups of one card fold independently" <|
            \_ ->
                followed
                    |> appliedTo2 [ pressC2, loadedC2, Main.EarlierPressed "c3" "c1", Main.EarlierLoaded "c3" (Ok earlierCard), pressC2 ]
                    |> Expect.all
                        [ quoteOf "c2" >> Query.hasNot [ exactText "The server needs a port" ]
                        , quoteOf "c3" >> Query.has [ exactText "The server needs a port" ]
                        ]
        , describe "a press on an open quote's question line folds it and asks for nothing"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            followed
                                |> appliedTo2 row.before
                                |> Expect.all
                                    [ \m -> Main.requestsFor m pressC2 |> Expect.equal []
                                    , appliedTo2 [ pressC2 ] >> shortQuoteOfC2
                                    ]
                )
                [ { name = "on its way", before = [ pressC2 ] }
                , { name = "shown", before = [ pressC2, loadedC2 ] }
                , { name = "refused", before = [ pressC2, refusedC2 ] }
                ]
            )
        , describe "a press after a fold asks for the earlier card again"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            followed
                                |> appliedTo2 row.before
                                |> (\m -> Main.requestsFor m pressC2)
                                |> Expect.equal [ Api.earlierCardRequest "page-1" "c1" ]
                )
                [ { name = "after it was shown", before = [ pressC2, loadedC2, pressC2 ] }
                , { name = "after it was refused", before = [ pressC2, refusedC2, pressC2 ] }
                ]
            )
        , test "an open quote stays open over a board refresh" <|
            \_ ->
                followed
                    |> appliedTo2 [ pressC2, loadedC2 ]
                    |> changed [ session [ followerCard "c2", followerCard "c3", { card | id = "c4" } ] ]
                    |> quoteOf "c2"
                    |> Query.has [ exactText "The server needs a port" ]
        , describe "a saved page holds which quotes are open and what they show"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            followed
                                |> appliedTo2 row.steps
                                |> decodedFrom
                                |> Expect.all
                                    [ quoteOf "c2" >> Query.has [ exactText row.shows ]
                                    , quoteOf "c3" >> Query.hasNot [ exactText row.shows ]
                                    ]
                )
                [ { name = "on its way", steps = [ pressC2 ], shows = "Loading" }
                , { name = "shown", steps = [ pressC2, loadedC2 ], shows = "The server needs a port" }
                , { name = "refused", steps = [ pressC2, refusedC2 ], shows = "Cannot reach the server" }
                ]
            )
        ]


followerCard : String -> Board.Card
followerCard cardId =
    { card | id = cardId, question = "Which host?", follows = Just { card = "c1", question = "Which port?", answer = "9090" } }


{-| A page with two open follow-ups, c2 and c3, of the sent card c1.
-}
followed : Main.Model
followed =
    Main.update (boardAt 1 [ session [ followerCard "c2", followerCard "c3" ] ]) model
        |> Tuple.first


earlierCard : Board.Card
earlierCard =
    { card | status = Sent, briefing = "The server needs a port", briefingDoc = RichText.fromText "The server needs a port" }


pressC2 : Main.Msg
pressC2 =
    Main.EarlierPressed "c2" "c1"


loadedC2 : Main.Msg
loadedC2 =
    Main.EarlierLoaded "c2" (Ok earlierCard)


refusedC2 : Main.Msg
refusedC2 =
    Main.EarlierLoaded "c2" (Err "Cannot reach the server")


quoteOf : String -> Main.Model -> Query.Single Main.Msg
quoteOf cardId m =
    Main.view m
        |> Query.fromHtml
        |> Query.find [ id ("card-" ++ cardId) ]
        |> Query.find [ dataPart "follows" ]


shownQuoteOfC2 : Main.Model -> Expect.Expectation
shownQuoteOfC2 =
    Expect.all
        [ quoteOf "c2"
            >> Expect.all
                [ Query.has [ exactText "The server needs a port" ]
                , Query.hasNot [ dataPart "follows-status" ]
                ]
        , quoteOf "c3" >> Query.hasNot [ exactText "The server needs a port" ]
        ]


shortQuoteOfC2 : Main.Model -> Expect.Expectation
shortQuoteOfC2 =
    quoteOf "c2"
        >> Expect.all
            [ Query.find [ tag "button" ] >> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "false") ]
            , Query.hasNot [ exactText "The server needs a port" ]
            , Query.hasNot [ dataPart "follows-status" ]
            ]


pageSavedBeforeShift : String
pageSavedBeforeShift =
    """{"page":"page-1","board":{"seq":1,"sessions":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":null,"file":null,"scrollPending":false,"keyList":false}"""


model : Main.Model
model =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection } |> Tuple.first


onWork : Main.Model
onWork =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "work", unsent = Nothing, touch = False, connection = Fixtures.connection } |> Tuple.first


{-| The requests set off when the page's first change, a Later on c1, lands.
-}
requestsOnLanded : Main.Model -> List Api.Request
requestsOnLanded before =
    Main.requestsFor
        (Main.update (Main.LaterPressed "c1") before |> Tuple.first)
        (Main.ChangeReplied "page-1:1" (Sync.Landed 5))


withTaggedBoard : Main.Model
withTaggedBoard =
    Main.update (Main.BoardLoaded (Just "\"t1\"") (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card ] ] })) model
        |> Tuple.first


withBoard : Main.Model
withBoard =
    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ card ] ] })) model
        |> Tuple.first


twoSessionsBoard : Board.Board
twoSessionsBoard =
    { notifications = Nothing
    , reports = []
    , schedulerOn = False
    , schedulerRuns = []
    , feed = []
    , undo = Nothing
    , seq = 3
    , home = ""
    , running = []
    , prefixes = [ "dk" ]
    , units = [ unit ]
    , sessions =
        [ session [ card, { card | id = "c2" } ]
        , sessionIn "s3" "/work/blog" [ { card | id = "c3" } ]
        ]
    }


twoSessions : Main.Model
twoSessions =
    Main.update (Main.BoardLoaded Nothing (Ok twoSessionsBoard)) model
        |> Tuple.first


typingOnTwo : Main.Model
typingOnTwo =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first)
        twoSessions
        [ Main.FieldFocused "c1", Main.TypedChanged "c1" "half an answer" ]


{-| The model after a changes reply at seq 4 holding these sessions.
-}
changed : List Board.Session -> Main.Model -> Main.Model
changed sessions m =
    Main.update (Main.BoardChanged Nothing { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 4, home = "", running = [], prefixes = [ "dk" ], units = [ unit ], sessions = sessions }) m
        |> Tuple.first


focusAndTyped : Main.Model -> ( Maybe String, Maybe String, Dict.Dict String String )
focusAndTyped m =
    ( m.focused, m.typing, m.typed )


type alias MergeRow =
    { name : String
    , changes : Board.Board
    , want : Board.Board
    }


mergeRow : MergeRow -> Test
mergeRow row =
    test row.name <|
        \_ ->
            Main.update (Main.BoardChanged Nothing row.changes) twoSessions
                |> Tuple.first
                |> .board
                |> Expect.equal row.want


mergeRows : List MergeRow
mergeRows =
    let
        base : Board.Board
        base =
            twoSessionsBoard

        answered : Board.Card
        answered =
            { card | id = "c2", status = Answered, answer = "8080" }

        blog : List Board.Card -> Board.Session
        blog cards =
            sessionIn "s3" "/work/blog" cards
    in
    [ { name = "replaces a changed card by its id, where it stands, and keeps the others"
      , changes = { base | seq = 4, sessions = [ session [ answered ] ] }
      , want = { base | seq = 4, sessions = [ session [ card, answered ], blog [ { card | id = "c3" } ] ] }
      }
    , { name = "appends a new card after its session's cards"
      , changes = { base | seq = 4, sessions = [ blog [ { card | id = "c4" } ] ] }
      , want = { base | seq = 4, sessions = [ session [ card, { card | id = "c2" } ], blog [ { card | id = "c3" }, { card | id = "c4" } ] ] }
      }
    , { name = "appends a new session after the sessions it has"
      , changes = { base | seq = 4, sessions = [ sessionIn "s2" "/work/shop" [ { card | id = "c4" } ] ] }
      , want = { base | seq = 4, sessions = base.sessions ++ [ sessionIn "s2" "/work/shop" [ { card | id = "c4" } ] ] }
      }
    , { name = "at the page's own seq replaces the units and prefixes and keeps every card"
      , changes = { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 3, home = "", running = [], prefixes = [ "bl" ], units = [ { unit | unit = "dk-10" } ], sessions = [] }
      , want = { base | prefixes = [ "bl" ], units = [ { unit | unit = "dk-10" } ] }
      }
    , { name = "with no units and no prefixes empties both"
      , changes = { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 4, home = "", running = [], prefixes = [], units = [], sessions = [] }
      , want = { base | seq = 4, home = "", running = [], prefixes = [], units = [] }
      }
    ]


sameSeqRow : { name : String, tag : Maybe String, want : List String } -> Test
sameSeqRow row =
    test row.name <|
        \_ ->
            Main.update (Main.BoardLoaded row.tag (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ { card | id = "c9" } ] ] })) withTaggedBoard
                |> Tuple.first
                |> .board
                |> .sessions
                |> List.concatMap .cards
                |> List.map .id
                |> Expect.equal row.want


typed : String -> String -> Main.Model
typed cardId text =
    Main.update (Main.TypedChanged cardId text) withBoard
        |> Tuple.first


cardWithDetail : Board.Card
cardWithDetail =
    { card | details = [ { title = "Today", body = "We log everything at info.", bodyDoc = RichText.fromText "We log everything at info.", option = Nothing } ] }


withDetail : Main.Model
withDetail =
    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = [ session [ cardWithDetail ] ] })) model
        |> Tuple.first


detailsOf : Main.Model -> Query.Single Main.Msg
detailsOf m =
    Main.view m |> Query.fromHtml |> Query.find [ tag "details" ]


keycapOf : String -> Selector
keycapOf label =
    Selector.all [ dataPiece "keycap", exactText label ]


{-| A board at seq 1 with s1's unit and s2's two open threads, and these
sessions running.
-}
runningLoaded : List Board.Running -> Main.Msg
runningLoaded running =
    Main.BoardLoaded Nothing
        (Ok
            { notifications = Nothing
            , reports = []
            , schedulerOn = False
            , schedulerRuns = []
            , feed = []
            , undo = Nothing
            , seq = 1
            , home = ""
            , prefixes = []
            , units = [ unitOf "dk-1" "docket" "s1" "Docket dispatch" ]
            , running = running
            , sessions = [ sessionIn "s2" "/w/docket" [ card, { card | id = "c2" } ] ]
            }
        )


dispatching : Board.Running
dispatching =
    let
        running : Board.Running
        running =
            Fixtures.running "s1"
    in
    { running | name = "Docket dispatch", status = "busy" }


planning : Board.Running
planning =
    let
        running : Board.Running
        running =
            Fixtures.running "s2"
    in
    { running | name = "Plan the backlog" }


fixing : Board.Running
fixing =
    let
        running : Board.Running
        running =
            Fixtures.running "s3"
    in
    { running | name = "Fix fonts", project = "shop", docket = "off" }


tidying : Board.Running
tidying =
    let
        running : Board.Running
        running =
            Fixtures.running "s4"
    in
    { running | name = "Tidy shelves", project = "shop" }


workUnit : String -> Board.Unit
workUnit unitId =
    { unit = unitId
    , project = "/work/p"
    , title = "A title"
    , standing = "working"
    , step = "a step"
    , waitingOn = ""
    , until = ""
    , why = "a why"
    , stopped = False
    , branch = ""
    , land = ""
    , leftovers = []
    , session = ""
    , sessionName = ""
    , progress = Nothing
    }


viewOf : List Board.Session -> Query.Single Main.Msg
viewOf sessions =
    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [], sessions = sessions })) model
        |> Tuple.first
        |> Main.view
        |> Query.fromHtml


unitOf : String -> String -> String -> String -> Board.Unit
unitOf id project sessionId name =
    let
        u : Board.Unit
        u =
            workUnit id
    in
    { u | project = project, session = sessionId, sessionName = name }


closedWorkOf : Board.Unit -> Query.Single Main.Msg
closedWorkOf u =
    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ u ], sessions = [] })) onWork
        |> Tuple.first
        |> Main.view
        |> Query.fromHtml
        |> Query.find [ id "work" ]


{-| The Work section with the unit's line clicked open.
-}
workOf : Board.Unit -> Query.Single Main.Msg
workOf u =
    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], units = [ u ], sessions = [] })) onWork
        |> Tuple.first
        |> Main.update (Main.UnitToggled u.project u.unit)
        |> Tuple.first
        |> Main.view
        |> Query.fromHtml
        |> Query.find [ id "work" ]


unit : Board.Unit
unit =
    { unit = "dk-9"
    , project = "docket"
    , title = "Style guide"
    , standing = "working"
    , step = "review round 2"
    , waitingOn = ""
    , until = ""
    , why = ""
    , stopped = False
    , branch = ""
    , land = ""
    , leftovers = []
    , session = ""
    , sessionName = ""
    , progress = Nothing
    }


card : Board.Card
card =
    { id = "c1"
    , source = "story-1"
    , briefing = "the server story; the docs carry on"
    , briefingDoc = RichText.fromText "the server story; the docs carry on"
    , question = "Which port?"
    , options = [ "8080", "9090" ]
    , recommendation = "Use 8080"
    , why = "It is free on every machine."
    , whyDoc = RichText.fromText "It is free on every machine."
    , details = []
    , status = Open
    , answer = ""
    , kind = ""
    , follows = Nothing
    }


session : List Board.Card -> Board.Session
session cards =
    sessionIn "s1" "/work/p" cards


sessionIn : String -> String -> List Board.Card -> Board.Session
sessionIn id project cards =
    { session = id, project = project, cards = cards, waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] }


{-| Session s1 waiting for this, with these cards.
-}
waitingSession : String -> List Board.Card -> Board.Session
waitingSession waitingFor cards =
    let
        base : Board.Session
        base =
            session cards
    in
    { base | waiting = Just { waitingFor = waitingFor, message = "I'll run the migration now.", messageDoc = RichText.fromText "I'll run the migration now." } }


{-| A page before the Send's steps and what it holds after them: the card ids in
page order, and the card the first j goes to.
-}
type alias OrderRow =
    { name : String
    , before : List Board.Session
    , steps : Main.Model -> Main.Model
    , want : List String
    , startsAt : String
    }


orderRow : OrderRow -> Test
orderRow row =
    test row.name <|
        \_ ->
            startBoardOf row.before
                |> row.steps
                |> Expect.all
                    [ pageOf >> cardsDrawn row.want
                    , .layout >> List.concatMap Tuple.second >> List.concatMap Tuple.second >> List.concatMap Tuple.second >> Expect.equal row.want
                    , appliedTo2 [ Main.CardFocused "gone" ] >> pressedJ >> Expect.equal (Ok (Main.CardMoved row.startsAt))
                    , decodedFrom >> pageOf >> cardsDrawn row.want
                    ]


{-| What j gives: with a focused card that is not shown, the first open card in
the order the keyboard goes.
-}
pressedJ : Main.Model -> Result Decode.Error Main.Msg
pressedJ m =
    Decode.decodeValue (Main.cardKeyDecoder m)
        (Encode.object
            [ ( "key", Encode.string "j" )
            , ( "ctrlKey", Encode.bool False )
            , ( "altKey", Encode.bool False )
            , ( "metaKey", Encode.bool False )
            , ( "shiftKey", Encode.bool False )
            , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
            ]
        )


cardsDrawn : List String -> Query.Single msg -> Expect.Expectation
cardsDrawn ids =
    Query.findAll [ dataPiece "card" ]
        >> Expect.all
            (Query.count (Expect.equal (List.length ids))
                :: List.indexedMap (\index cardId -> Query.index index >> Query.has [ id ("card-" ++ cardId) ]) ids
            )


{-| The page decoded from what this one saves.
-}
decodedFrom : Main.Model -> Main.Model
decodedFrom m =
    Main.encodeModel m
        |> Decode.decodeValue Main.modelDecoder
        |> Result.withDefault model


boardAt : Int -> List Board.Session -> Main.Msg
boardAt seq sessions =
    Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = [], prefixes = [], units = [], sessions = sessions })


answeredC1 : Board.Card
answeredC1 =
    { card | id = "c1", status = Answered, answer = "8080" }


sentC1 : Board.Card
sentC1 =
    { answeredC1 | status = Sent }


focusedOnC3 : List Board.Session -> Main.Model
focusedOnC3 sessions =
    startBoardOf sessions
        |> appliedTo2 [ Main.CardFocused "c3" ]


flagged : Board.Session -> Board.Session
flagged base =
    { base | waiting = (waitingSession "permission prompt" []).waiting }


pageOf : Main.Model -> Query.Single Main.Msg
pageOf m =
    Main.view m
        |> Query.fromHtml


summaryLoaded : List Board.Session -> Main.Model
summaryLoaded sessions =
    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [ "shop" ], units = [], sessions = sessions })) model
        |> Tuple.first


summaryReads : String -> Query.Single Main.Msg -> Expect.Expectation
summaryReads line view =
    view
        |> Query.find [ dataPiece "masthead" ]
        |> Query.find [ dataPart "summary" ]
        |> Query.has [ exactText line ]


{-| The epic's mockup board: two stacks, five cards.
-}
mockupSessions : List Board.Session
mockupSessions =
    [ sessionIn "invoice-flow"
        "/home/ba/workspace/shop"
        [ { card | id = "c1", source = "shop-42", options = [ "Round each line", "Round the total" ], status = Answered, answer = "Round each line" }
        , { card | id = "c2", source = "shop-42" }
        , { card | id = "c3", source = "shop-42" }
        ]
    , sessionIn "orm-post"
        "/home/ba/workspace/blog"
        [ ormTyped
        , { card
            | id = "c5"
            , source = "Draft: Why I stopped using an ORM"
            , question = "Include the benchmark chart, or link to the gist?"
            , options = [ "chart", "gist" ]
            , recommendation = "chart"
            , status = Later
          }
        ]
    ]


ormTyped : Board.Card
ormTyped =
    { card | id = "c4", source = "Draft: Why I stopped using an ORM", status = Answered, answer = "Five years of hand-written SQL" }


positionOf : String -> String -> Query.Single Main.Msg -> Expect.Expectation
positionOf cardId position view =
    view
        |> Query.find [ id ("card-" ++ cardId) ]
        |> Query.find [ class "position" ]
        |> Query.has [ exactText position ]


dataPiece : String -> Selector
dataPiece name =
    attribute (Html.Attributes.attribute "data-piece" name)


dataPart : String -> Selector
dataPart name =
    attribute (Html.Attributes.attribute "data-part" name)


dataState : String -> Selector
dataState name =
    attribute (Html.Attributes.attribute "data-state" name)


{-| s1 holds c1 and c2 in /work/shop, s3 holds c3 in /work/blog.
-}
threeCards : List Board.Card
threeCards =
    [ { card | id = "c1" }
    , { card | id = "c2", question = "Which title?" }
    , { card | id = "c3", question = "Keep the flag?" }
    ]


cardNamed : String -> Board.Card
cardNamed cardId =
    { card | id = cardId }


appliedTo : List Main.Msg -> Main.Model
appliedTo msgs =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) withBoard msgs


focusOf : Main.Model -> Maybe String
focusOf m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.field "focused" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


typingOf : Main.Model -> Maybe String
typingOf m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.field "typing" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


{-| The board with the given messages applied; a card whose id is c3 is in s3, the others in s1.
-}
focusView : List Main.Msg -> List Board.Card -> Query.Single Main.Msg
focusView msgs cards =
    let
        ( inS3, inS1 ) =
            List.partition (\c -> c.id == "c3") cards

        board : Board.Board
        board =
            { notifications = Nothing
            , reports = []
            , schedulerOn = False
            , schedulerRuns = []
            , feed = []
            , undo = Nothing
            , seq = 1
            , home = ""
            , running = []
            , prefixes = []
            , units = []
            , sessions =
                [ sessionIn "s1" "/work/shop" inS1
                , sessionIn "s3" "/work/blog" inS3
                ]
            }
    in
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model (Main.BoardLoaded Nothing (Ok board) :: msgs)
        |> Main.view
        |> Query.fromHtml


placeOn : String -> String -> Query.Single Main.Msg -> Expect.Expectation
placeOn cardId place view =
    view
        |> Query.find [ id ("card-" ++ cardId) ]
        |> Query.has [ attribute (Html.Attributes.attribute "data-place" place) ]


stackOfSession : String -> Query.Single Main.Msg -> Query.Single Main.Msg
stackOfSession name view =
    view
        |> Query.findAll [ dataPiece "stack", containing [ dataPart "session", exactText name ] ]
        |> Query.first


startBoard : List Board.Card -> Main.Model
startBoard cards =
    startBoardOf [ sessionIn "s1" "/work/shop" cards ]


shownThen : List Board.Session -> List Board.Session -> Main.Model
shownThen first later =
    List.foldl
        (\( seq, sessions ) m ->
            Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = [], prefixes = [], sessions = sessions, units = [] })) m
                |> Tuple.first
        )
        model
        [ ( 1, first ), ( 2, later ) ]


startBoardOf : List Board.Session -> Main.Model
startBoardOf sessions =
    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [], sessions = sessions, units = [] })) model
        |> Tuple.first


placesOf : List String -> Main.Model -> List Piece.Place
placesOf ids m =
    m.board.sessions
        |> List.concatMap .cards
        |> List.filter (\c -> List.member c.id ids)
        |> List.map (Main.placeOf m)


reporterView : (Main.Model -> Main.Model) -> Query.Single Main.Msg
reporterView change =
    Main.update Main.ReportOpened model
        |> Tuple.first
        |> change
        |> Main.view
        |> Query.fromHtml


reporterViewAfter : List Main.Msg -> Query.Single Main.Msg
reporterViewAfter msgs =
    reporterView (\m -> List.foldl (\msg acc -> Main.update msg acc |> Tuple.first) m msgs)


viewAfter : List Main.Msg -> Query.Single Main.Msg
viewAfter msgs =
    List.foldl (\msg acc -> Main.update msg acc |> Tuple.first) model msgs
        |> Main.view
        |> Query.fromHtml


typingInC1 : Main.Model
typingInC1 =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first)
        withBoard
        [ Main.FieldFocused "c1", Main.TypedChanged "c1" "80" ]


loaded : List Board.Session -> Main.Model -> Main.Model
loaded sessions m =
    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 2, home = "", running = [], prefixes = [], units = [], sessions = sessions })) m
        |> Tuple.first


scrollPendingOf : Main.Model -> Result Decode.Error Bool
scrollPendingOf m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.field "scrollPending" Decode.bool)


keyListOf : Main.Model -> Result Decode.Error Bool
keyListOf m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.field "keyList" Decode.bool)


reportTyped : List Main.Msg
reportTyped =
    [ Main.ReportOpened, Main.ReportTyped "The total is off by one" ]


beadOpened : Main.Msg
beadOpened =
    Main.BeadOpened "bl-3.1" "/work/blog"


{-| What Escape can close, with the report box's text while it is open.
-}
openThingsOf : Main.Model -> { keyList : Bool, bead : Bool, report : Maybe String, file : Bool }
openThingsOf m =
    { keyList = m.keyList
    , bead = m.bead /= Nothing
    , report = Maybe.map .text m.reporter
    , file = m.file /= Nothing
    }


appliedTo2 : List Main.Msg -> Main.Model -> Main.Model
appliedTo2 msgs start =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) start msgs


workBeadLink : Query.Single Main.Msg
workBeadLink =
    Main.update (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [], prefixes = [ "dk" ], units = [ unit ], sessions = [] })) onWork
        |> Tuple.first
        |> Main.view
        |> Query.fromHtml
        |> Query.find [ id "work" ]
        |> Query.find [ dataPiece "unit" ]
        |> Query.find [ dataPart "bead-link" ]


unitEnterEvent : Encode.Value
unitEnterEvent =
    Encode.object
        [ ( "target"
          , Encode.object
                [ ( "offsetLeft", Encode.float 10 )
                , ( "offsetTop", Encode.float 20 )
                , ( "offsetHeight", Encode.float 16 )
                ]
          )
        ]



-- AN IDLE SESSION ON THE WORK TAB


{-| Session s1 "Fix fonts" runs in project "shop", with docket on and no threads,
and docket flags it as idle since 10:42 UTC on the day of the page's last reply.
-}
idleOnWork : Test
idleOnWork =
    describe "an idle session on the Work tab"
        [ idleLine
        , idleRemove
        , idleRemoved
        , idleQuestion
        ]


idleLine : Test
idleLine =
    describe "its line"
        [ test "below the line stand the owner's message and the session's response with its bold, then Remove" <|
            \_ ->
                idleStart
                    |> idleAbout
                    |> Expect.all
                        [ Query.find [ dataPart "last-prompt" ] >> Query.has [ text "You:", text "Make the headings smaller" ]
                        , Query.find [ dataPart "last-response" ] >> Query.has [ text "Session:", text "Done: the headings are " ]
                        , Query.find [ dataPart "last-response" ] >> Query.find [ tag "strong" ] >> Query.has [ text "20 px" ]
                        , Query.find [ dataPart "remove" ] >> Query.has [ tag "button", exactText "Remove" ]
                        ]
        , test "its project's header is marked" <|
            \_ ->
                idleStart
                    |> headersMarked [ "true" ]
        , test "with no message and no response only Remove stands under the line" <|
            \_ ->
                idleWith [ idleRunning ] [ { idleFlagged | lastPrompt = Nothing, lastMessageDoc = [] } ]
                    |> idleAbout
                    |> Expect.all
                        [ Query.hasNot [ dataPart "last-prompt" ]
                        , Query.hasNot [ dataPart "last-response" ]
                        , Query.has [ dataPart "remove" ]
                        ]
        , describe "says since when it is idle in the place of the session file's status, marked"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            idleWith [ { idleRunning | status = row.status } ] [ { idleFlagged | idleSince = Just row.since } ]
                                |> statusReads row.want True
                )
                [ { name = "since today, for a file that says idle", status = "idle", since = idleAt 10 42, want = "idle since 10:42" }
                , { name = "since today, for a file that says busy", status = "busy", since = idleAt 10 42, want = "idle since 10:42" }
                , { name = "since the day before", status = "idle", since = idleAt -1 59, want = "idle since yesterday 23:59" }
                ]
            )
        , test "a session waiting in its terminal reads waiting with its reason, marked, with no messages and no Remove" <|
            \_ ->
                idleWith [ { idleRunning | status = "waiting", waitingFor = "permission prompt" } ] [ idleFlagged ]
                    |> Expect.all
                        [ statusReads "waiting: permission prompt" True
                        , nothingAbout
                        ]
        , test "when the session becomes busy the mark, the messages and Remove go, with no reload" <|
            \_ ->
                idleStart
                    |> appliedTo2 [ idleBoard 2 [ { idleRunning | status = "busy" } ] [] [] ]
                    |> Expect.all
                        [ statusReads "busy" False
                        , nothingAbout
                        , headersMarked [ "false" ]
                        , workTabReads "Work"
                        ]
        , test "a flagged session that no process holds keeps a line under its folder's project, with the mark, both messages and Remove" <|
            \_ ->
                idleWith [] [ idleFlagged ]
                    |> Expect.all
                        [ pageOf >> Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "name" ] >> Query.has [ exactText "shop" ]
                        , idleWorkLine >> Query.find [ dataPart "label" ] >> Query.has [ exactText "Fix fonts" ]
                        , statusReads "idle since 10:42" True
                        , idleAbout >> Query.has [ dataPart "last-prompt" ]
                        , idleAbout >> Query.has [ dataPart "last-response" ]
                        , idleAbout >> Query.has [ dataPart "remove" ]
                        ]
        , test "a press or a hover on a bead, or a press on a file, in the response is for the session and its project" <|
            \_ ->
                let
                    linked : Board.Session
                    linked =
                        { idleFlagged | lastMessageDoc = [ RichText.Paragraph [ RichText.Text "Fixed dk-9 in /w/shop/web/cart.go:12" ] ] }

                    response : Main.Model -> Query.Single Main.Msg
                    response =
                        idleAbout >> Query.find [ dataPart "last-response" ]
                in
                appliedTo2 [ Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "", running = [ idleRunning ], prefixes = [ "dk" ], units = [], sessions = [ linked ] }) ] onWork
                    |> Expect.all
                        [ response
                            >> Query.find [ dataPart "bead-link" ]
                            >> Event.simulate Event.click
                            >> Event.expect (Main.BeadOpened "dk-9" "/w/shop")
                        , response
                            >> Query.find [ dataPart "bead-link" ]
                            >> Event.simulate (Event.custom "mouseenter" unitEnterEvent)
                            >> Event.expect (Main.BeadHovered "dk-9" "/w/shop" { left = 10, bottom = 36 })
                        , response
                            >> Query.find [ dataPart "file-link" ]
                            >> Event.simulate Event.click
                            >> Event.expect (Main.FileOpened "s1" "/w/shop/web/cart.go" (Just 12))
                        ]
        , test "the browser's title does not count an idle session" <|
            \_ ->
                idleStart
                    |> Main.document
                    |> .title
                    |> Expect.equal "docket"
        , test "a session with lines in two projects shows the mark, the messages and Remove on both and marks both headers" <|
            \_ ->
                idleInTwo
                    |> Expect.all
                        [ eachAbout 2 (Query.has [ dataPart "last-prompt" ])
                        , eachAbout 2 (Query.has [ dataPart "last-response" ])
                        , eachAbout 2 (Query.has [ dataPart "remove" ])
                        , pageOf
                            >> Query.findAll [ dataPart "status", attribute (Html.Attributes.attribute "data-marked" "true") ]
                            >> Query.count (Expect.equal 2)
                        , headersMarked [ "true", "true" ]
                        ]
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
                    |> Event.expect (Main.RemovePressed "s1")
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
                [ ( "Yes", Main.RemoveConfirmed "s1" ), ( "No", Main.RemoveDeclined ) ]
            )
        , describe "the question and the Removed line call the session what its line does"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                asked : Main.Model
                                asked =
                                    idleWith [ { idleRunning | session = "s-1a2b3c4d5e", name = row.running } ]
                                        [ { idleFlagged | session = "s-1a2b3c4d5e", name = Nothing } ]
                                        |> appliedTo2 [ Main.RemovePressed "s-1a2b3c4d5e" ]
                            in
                            asked
                                |> Expect.all
                                    [ idleAbout >> Query.find [ dataPart "remove-question" ] >> Query.has [ exactText ("Remove " ++ row.want ++ " from the docket?") ]
                                    , appliedTo2 [ Main.RemoveConfirmed "s-1a2b3c4d5e" ]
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
                    asked : Main.Model
                    asked =
                        appliedTo2 [ Main.RemovePressed "s1" ] idleInTwo

                    yes : Int -> Main.Model -> Expect.Expectation
                    yes index =
                        pageOf
                            >> Query.findAll [ dataPart "about" ]
                            >> Query.index index
                            >> Query.find [ tag "button", containing [ exactText "Yes" ] ]
                            >> Event.simulate Event.click
                            >> Event.expect (Main.RemoveConfirmed "s1")
                in
                asked
                    |> Expect.all
                        [ eachAbout 2 (Query.has [ dataPart "remove-question" ])
                        , yes 0
                        , yes 1
                        , appliedTo2 [ Main.RemoveConfirmed "s1" ]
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
                    |> appliedTo2 [ idleLanded, idleBoard 3 [ { idleRunning | takesMessages = False } ] [] [] ]
                    |> Expect.all
                        [ statusReads "idle" False
                        , nothingAbout
                        ]
        , test "the line of a session no process holds goes with Removed" <|
            \_ ->
                let
                    removed : Main.Model
                    removed =
                        idleWith [] [ idleFlagged ]
                            |> appliedTo2 [ Main.RemovePressed "s1", Main.RemoveConfirmed "s1" ]
                in
                removed
                    |> Expect.all
                        [ idleAbout >> Query.find [ dataPart "removed" ] >> Query.has [ exactText "Removed Fix fonts" ]
                        , appliedTo2 [ idleLanded, idleBoard 3 [] [] [] ]
                            >> pageOf
                            >> Query.findAll [ dataPiece "work-session" ]
                            >> Query.count (Expect.equal 0)
                        ]
        , test "a refused remove says why, keeps the mark, the messages and Remove away, and shows Message and the messages not picked up again" <|
            \_ ->
                let
                    written : Board.Session
                    written =
                        { idleFlagged | messages = [ { batch = "b1", text = "Skip the docs", change = "" } ] }
                in
                idleWith [ idleRunning ] [ written ]
                    |> appliedTo2
                        [ Main.RemovePressed "s1"
                        , Main.RemoveConfirmed "s1"
                        , Main.ChangeReplied "page-1:1" (Sync.Refused "unknown session s1")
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
                                |> appliedTo2 (Main.ChangeReplied "page-1:1" (Sync.Refused "disk full") :: row.boards)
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
                cleared : Board.Running
                cleared =
                    { idleRunning | session = "s2", formerly = [ "s1" ] }

                asks : List Main.Msg
                asks =
                    [ idleBoard 2 [ { cleared | status = "busy" } ] [] []
                    , idleBoard 3 [ cleared ] [ { idleFlagged | session = "s2", idleSince = Nothing, cards = [ { sentC1 | status = Open } ] } ] []
                    ]

                idlesAgain : List Main.Msg
                idlesAgain =
                    asks ++ [ idleBoard 4 [ cleared ] [ { idleFlagged | session = "s2", cards = [ sentC1 ] } ] [] ]

                refused : Main.Msg
                refused =
                    Main.ChangeReplied "page-1:1" (Sync.Refused "disk full")

                removedOnStack : Main.Model
                removedOnStack =
                    appliedTo2
                        [ idleBoard 1 [ idleRunning ] [ idleWithThread ] []
                        , Main.ReplyTimed (Time.millisToPosix 1798207140000)
                        , Main.RemovePressed "s1"
                        , Main.RemoveConfirmed "s1"
                        , refused
                        , Main.TabOpened "work"
                        ]
                        model

                markedAndCounted : Main.Model -> Expect.Expectation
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
                                |> appliedTo2 row.boards
                                |> row.expect
                )
                [ { name = "pressed on Work, the line is drawn as the board has it at the new ask"
                  , from = appliedTo2 [ refused ] idleYes
                  , boards = asks
                  , expect = Expect.all [ statusReads "idle" False, nothingAbout ]
                  }
                , { name = "pressed on Work, the session is marked and counted when it idles after the new ask"
                  , from = appliedTo2 [ refused ] idleYes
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
                        List.foldl Fixtures.storageWrite
                            []
                            (Main.unsentWritesFor idleAsked (Main.RemoveConfirmed "s1")
                                ++ Main.unsentWritesFor idleYes (Main.ChangeReplied "page-1:1" (Sync.Refused "disk full"))
                            )
                in
                Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "work", unsent = Just (Encode.encode 0 (Encode.list identity held)), touch = False, connection = Fixtures.connection }
                    |> Tuple.first
                    |> appliedTo2 [ idleBoard 1 [ idleRunning ] [ idleFlagged ] [], Main.ReplyTimed (Time.millisToPosix 1798207140000) ]
                    |> Expect.all
                        [ statusReads "idle since 10:42" True
                        , idleAbout >> Query.hasNot [ dataPart "removed" ]
                        , idleAbout >> Query.has [ dataPart "remove" ]
                        ]
        , test "a removed session that goes on under a new id through /clear and goes idle is not marked or counted while the remove is pending, with Removed under its line" <|
            \_ ->
                let
                    cleared : Board.Running
                    cleared =
                        { idleRunning | session = "s2", formerly = [ "s1" ] }
                in
                idleYes
                    |> appliedTo2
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
                            appliedTo2
                                (idleBoard 1 [] [ row.session ] [ Fixtures.unitIn "docket" "s1" "dk-1" ]
                                    :: idleBoard 2 [] [ row.session ] []
                                    :: row.presses
                                )
                                onWork
                                |> decodedFrom
                                |> Expect.all
                                    [ pageOf >> Query.find [ dataPiece "work-project" ] >> Query.find [ dataPart "name" ] >> Query.has [ exactText "docket" ]
                                    , idleAbout >> Query.has [ dataPart row.shows ]
                                    ]
                )
                [ { name = "an idle line", session = idleFlagged, presses = [], shows = "remove" }
                , { name = "a Removed line", session = idleFlagged, presses = [ Main.RemovePressed "s1", Main.RemoveConfirmed "s1" ], shows = "removed" }
                , { name = "a landed line", session = landedClosable, presses = [], shows = "close" }
                ]
            )
        , test "a removed session that comes to wait in its terminal keeps its mark and is counted as blocked" <|
            \_ ->
                idleYes
                    |> appliedTo2 [ idleBoard 2 [ { idleRunning | status = "waiting", waitingFor = "permission prompt" } ] [ idleFlagged ] [] ]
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
                        List.foldl Fixtures.storageWrite [] (Main.unsentWritesFor idleAsked (Main.RemoveConfirmed "s1"))
                in
                Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "work", unsent = Just (Encode.encode 0 (Encode.list identity held)), touch = False, connection = Fixtures.connection }
                    |> Tuple.first
                    |> appliedTo2 [ idleBoard 1 [ idleRunning ] [ idleFlagged ] [] ]
                    |> idleAbout
                    |> Query.find [ dataPart "removed" ]
                    |> Query.has [ exactText "Removed Fix fonts", exactText "Not sent yet" ]
        , test "an open message box stays open with its text, and keeps the line when no process holds the session" <|
            \_ ->
                let
                    removed : Main.Model
                    removed =
                        idleStart
                            |> appliedTo2
                                [ Main.MessagePressed "s1" "shop"
                                , Main.MessageTyped "s1" "go on"
                                , Main.RemovePressed "s1"
                                , Main.RemoveConfirmed "s1"
                                ]

                    boxHeld : Main.Model -> Expect.Expectation
                    boxHeld =
                        pageOf >> Query.find [ id "message-box-s1" ] >> Query.has [ attribute (Html.Attributes.value "go on") ]
                in
                removed
                    |> Expect.all
                        [ boxHeld
                        , idleAbout >> Query.has [ dataPart "removed" ]
                        , appliedTo2 [ idleLanded, idleBoard 3 [] [] [] ] >> boxHeld
                        ]
        , describe "a remove pressed on a stack takes the mark, the messages and Remove off the Work tab and adds no Removed line"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            model
                                |> appliedTo2
                                    [ idleBoard 1 row.running [ idleWithThread ] []
                                    , Main.RemovePressed "s1"
                                    , Main.RemoveConfirmed "s1"
                                    , Main.TabOpened "work"
                                    ]
                                |> appliedTo2 row.boards
                                |> pageOf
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
        cleared : Board.Running
        cleared =
            { idleRunning | session = "s2", formerly = [ "s1" ] }

        goesOn : List Main.Msg
        goesOn =
            [ Main.ChangeReplied "page-1:1" (Sync.Refused "unknown session s1")
            , idleBoard 2 [ { cleared | status = "busy" } ] [] []
            , idleBoard 3 [ cleared ] [ { idleFlagged | session = "s2" } ] []
            ]

        fromWork : Main.Model
        fromWork =
            appliedTo2 goesOn idleYes

        fromStack : Main.Model
        fromStack =
            appliedTo2
                [ idleBoard 1 [ idleRunning ] [ idleWithThread ] []
                , Main.ReplyTimed (Time.millisToPosix 1798207140000)
                , Main.RemovePressed "s1"
                , Main.RemoveConfirmed "s1"
                , Main.TabOpened "work"
                ]
                model
                |> appliedTo2 goesOn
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
              , removedLine = pageOf >> Query.hasNot [ dataPart "removed" ]
              }
            ]
            ++ [ test "Remove and Yes on the new id shows Removed with Not sent yet in place of the old refusal, the mark, the messages and Remove" <|
                    \_ ->
                        fromWork
                            |> appliedTo2 [ Main.RemovePressed "s2", Main.RemoveConfirmed "s2" ]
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
                            |> appliedTo2
                                [ Main.RemovePressed "s2"
                                , Main.RemoveConfirmed "s2"
                                , Main.ChangeReplied "page-1:2" (Sync.Landed 4)
                                , idleBoard 5 [ cleared ] [] []
                                ]
                            |> Expect.all
                                [ statusReads "idle" False
                                , pageOf >> Query.hasNot [ dataPart "removed" ]
                                , pageOf >> Query.hasNot [ text "Not sent: unknown session s1" ]
                                ]
               ]
        )


idleQuestion : Test
idleQuestion =
    describe "the question about removing it"
        [ test "stays over a board that still has the session idle" <|
            \_ ->
                idleAsked
                    |> appliedTo2 [ idleBoard 2 [ idleRunning ] [ idleFlagged ] [] ]
                    |> idleAbout
                    |> Query.has [ dataPart "remove-question" ]
        , describe "goes on No or Escape, with Remove back and nothing removed"
            (List.map
                (\( name, msg ) ->
                    test name <|
                        \_ ->
                            idleAsked
                                |> appliedTo2 [ msg ]
                                |> idleAbout
                                |> Expect.all
                                    [ Query.has [ dataPart "remove" ]
                                    , Query.hasNot [ dataPart "remove-question" ]
                                    , Query.hasNot [ dataPart "removed" ]
                                    ]
                )
                [ ( "No", Main.RemoveDeclined ), ( "Escape", Main.EscapePressed ) ]
            )
        , describe "stays over later boards whose line still offers Remove for a landing"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            idleWith row.running [ row.asked ]
                                |> appliedTo2 (Main.RemovePressed "s1" :: row.boards)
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
                                |> appliedTo2
                                    [ idleBoard 1 [ idleRunning ] [ idleFlagged ] []
                                    , Main.RemovePressed "s1"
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
                            appliedTo2
                                [ idleBoard 1 [ { idleRunning | status = "busy" } ] [ busyWithThread ] []
                                , Main.RemovePressed "s1"
                                , idleBoard 2 row.running [ row.then_ ] []
                                ]
                                model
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
                                |> appliedTo2
                                    [ idleBoard 1 [ idleRunning ] [ row.asked ] []
                                    , Main.RemovePressed "s1"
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
                    |> appliedTo2 [ Main.RemovePressed "s1" ]
                    |> decodedFrom
                    |> appliedTo2 [ idleBoard 2 [ { idleRunning | status = "busy" } ] [ { idleRestartFailed | idleSince = Nothing } ] [] ]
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
                                restored : Main.Model
                                restored =
                                    idleWith [ idleRunning ] [ idleRestartFailed ]
                                        |> appliedTo2 [ Main.RemovePressed "s1" ]
                                        |> decodedWithHowAsked row.saved
                                        |> appliedTo2 [ idleBoard 2 [ idleRunning ] [ idleRestartFailed ] [] ]
                            in
                            restored
                                |> Expect.all
                                    [ askedOn "work-session"
                                    , appliedTo2 [ idleBoard 3 [ { idleRunning | status = "busy" } ] [ { idleRestartFailed | idleSince = Nothing } ] [] ]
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
                    busy : Main.Msg
                    busy =
                        idleBoard 2 [ { idleRunning | status = "busy" } ] [ busyWithThread ] []

                    restored : Main.Model
                    restored =
                        appliedTo2 [ busy, Main.RemovePressed "s1" ] model
                            |> decodedWithHowAsked []
                in
                restored
                    |> Expect.all
                        [ askedOn "stack"
                        , appliedTo2 [ busy ] >> askedOn "stack"
                        ]
        , describe "asked for a landing note, goes with the offer, and is not asked when Remove is offered again"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            idleWith [ idleRunning ] [ landingAsked ]
                                |> appliedTo2
                                    [ Main.RemovePressed "s1"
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
                                |> appliedTo2 [ idleBoard 2 row.running row.sessions [], idleBoard 3 [ idleRunning ] [ idleFlagged ] [] ]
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
decodedWithHowAsked : List ( String, Encode.Value ) -> Main.Model -> Main.Model
decodedWithHowAsked saved m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
        |> Result.map (List.filter (\( name, _ ) -> name /= "removingAsked") >> (\kept -> Encode.object (kept ++ saved)))
        |> Result.andThen (Decode.decodeValue Main.modelDecoder)
        |> Result.withDefault model


{-| The work line or stack of the one session asks about removing it.
-}
askedOn : String -> Main.Model -> Expect.Expectation
askedOn piece =
    pageOf
        >> Query.find [ dataPiece piece ]
        >> Query.find [ dataPart "remove-question" ]
        >> Query.has [ exactText "Remove Fix fonts from the docket?" ]


{-| s1 flagged idle and with an open thread, so that it has a stack too.
-}
idleWithThread : Board.Session
idleWithThread =
    { idleFlagged | cards = [ { sentC1 | status = Open } ] }


{-| s1 with an open thread, not idle.
-}
busyWithThread : Board.Session
busyWithThread =
    { idleFlagged | idleSince = Nothing, cards = [ { sentC1 | status = Open } ] }


{-| This time of day, UTC, on 25 December, the day of the page's last reply.
-}
idleAt : Int -> Int -> Time.Posix
idleAt hour minute =
    Time.millisToPosix (1798156800000 + (hour * 60 + minute) * 60000)


idleRunning : Board.Running
idleRunning =
    let
        base : Board.Running
        base =
            Fixtures.running "s1"
    in
    { base | name = "Fix fonts", project = "shop", takesMessages = True }


idleFlagged : Board.Session
idleFlagged =
    let
        base : Board.Session
        base =
            Fixtures.session []
    in
    { base
        | project = "/w/shop"
        , name = Just "Fix fonts"
        , idleSince = Just (idleAt 10 42)
        , lastPrompt = Just "Make the headings smaller"
        , lastMessageDoc = [ RichText.Paragraph [ RichText.Text "Done: the headings are ", RichText.Strong [ RichText.Text "20 px" ], RichText.Text " now." ] ]
    }


{-| s1 not idle: asked for its hand-off.
-}
landingAsked : Board.Session
landingAsked =
    { idleFlagged | idleSince = Nothing, firstPrompt = Just "fix it", landing = True, landNote = Just "waiting for hand-off" }


{-| s1 idle, its restart failed.
-}
idleRestartFailed : Board.Session
idleRestartFailed =
    { idleFlagged | firstPrompt = Just "fix it", landNote = Just "restart failed: rex could not open the tab: no such folder" }


{-| s1 landed, not idle, with its tab left open.
-}
landedClosable : Board.Session
landedClosable =
    { landingAsked | landing = False, landNote = Just "landed", closable = True }


idleBoard : Int -> List Board.Running -> List Board.Session -> List Board.Unit -> Main.Msg
idleBoard seq running sessions units =
    Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = running, prefixes = [], units = units, sessions = sessions })


idleWith : List Board.Running -> List Board.Session -> Main.Model
idleWith running sessions =
    appliedTo2 [ idleBoard 1 running sessions [], Main.ReplyTimed (Time.millisToPosix 1798207140000) ] onWork


idleStart : Main.Model
idleStart =
    idleWith [ idleRunning ] [ idleFlagged ]


{-| s1 with a unit, and so a line, in each of two projects.
-}
idleInTwo : Main.Model
idleInTwo =
    appliedTo2 [ idleBoard 1 [ idleRunning ] [ idleFlagged ] [ Fixtures.unitIn "docket" "s1" "dk-1", Fixtures.unitIn "shop" "s1" "dk-2" ] ] onWork


idleAsked : Main.Model
idleAsked =
    appliedTo2 [ Main.RemovePressed "s1" ] idleStart


idleYes : Main.Model
idleYes =
    appliedTo2 [ Main.RemoveConfirmed "s1" ] idleAsked


idleLanded : Main.Msg
idleLanded =
    Main.ChangeReplied "page-1:1" (Sync.Landed 2)


idleWorkLine : Main.Model -> Query.Single Main.Msg
idleWorkLine =
    pageOf >> Query.find [ dataPiece "work-session" ]


idleAbout : Main.Model -> Query.Single Main.Msg
idleAbout =
    idleWorkLine >> Query.find [ dataPart "about" ]


{-| There are this many lines' about slots, and each passes.
-}
eachAbout : Int -> (Query.Single Main.Msg -> Expect.Expectation) -> Main.Model -> Expect.Expectation
eachAbout count want =
    pageOf
        >> Query.findAll [ dataPart "about" ]
        >> Expect.all
            (Query.count (Expect.equal count)
                :: List.map (\index -> Query.index index >> want) (List.range 0 (count - 1))
            )


nothingAbout : Main.Model -> Expect.Expectation
nothingAbout =
    idleAbout >> childrenAre (List.repeat 6 Empty)


statusReads : String -> Bool -> Main.Model -> Expect.Expectation
statusReads words marked =
    idleWorkLine
        >> Query.find [ dataPart "status" ]
        >> Expect.all [ Query.has [ exactText words ], markedAs marked ]


markedAs : Bool -> Query.Single Main.Msg -> Expect.Expectation
markedAs marked =
    if marked then
        Query.has [ attribute (Html.Attributes.attribute "data-marked" "true") ]

    else
        Query.hasNot [ attribute (Html.Attributes.attribute "data-marked" "true") ]


headersMarked : List String -> Main.Model -> Expect.Expectation
headersMarked want =
    pageOf
        >> Query.findAll [ dataPart "header" ]
        >> Expect.all
            (Query.count (Expect.equal (List.length want))
                :: List.indexedMap
                    (\index marked -> Query.index index >> Query.has [ attribute (Html.Attributes.attribute "data-blocked" marked) ])
                    want
            )


workTabReads : String -> Main.Model -> Expect.Expectation
workTabReads words =
    pageOf
        >> Query.find [ dataPiece "tabs" ]
        >> Query.find [ attribute (Html.Attributes.href "/work") ]
        >> Query.has [ exactText words ]
